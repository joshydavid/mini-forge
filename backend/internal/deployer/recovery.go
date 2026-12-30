package deployer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrRolledBack indicates that the requested deployment failed but the prior revision recovered.
	ErrRolledBack = errors.New("stable release rolled back")
	// ErrRollbackFailed indicates that recovery could not be safely completed or verified.
	ErrRollbackFailed = errors.New("stable rollback failed")
)

// Only decode the fields we need. Helm status also returns manifests and
// potentially sensitive values, so never include its raw output in errors.
type release struct {
	Name    string
	Version int
	Info    struct{ Status string }
	Config  struct{ Name, Image, Tag string }
}

func (d *Deployer) stableRelease(ctx context.Context, name, image string) (release, error) {
	// An empty successful lookup is the only evidence of a first install.
	// Include pending and failed releases so they cannot masquerade as absent.
	out, err := d.runCmd(ctx, "helm", "list", "--all", "--short", "--filter", "^"+regexp.QuoteMeta(name)+"$")
	if err != nil {
		return release{}, fmt.Errorf("list stable release: %w", err)
	}
	if strings.TrimSpace(out) == "" {
		return release{}, nil
	}
	if strings.TrimSpace(out) != name {
		return release{}, errors.New("unexpected stable release listing")
	}
	return d.releaseStatus(ctx, name, image)
}

func (d *Deployer) releaseStatus(ctx context.Context, name, image string) (release, error) {
	out, err := d.runCmd(ctx, "helm", "status", name, "--output", "json")
	if err != nil {
		return release{}, fmt.Errorf("stable helm status: %w", err)
	}
	var r release
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return release{}, fmt.Errorf("decode stable helm status: %w", err)
	}
	if r.Name != name || r.Version < 1 || r.Config.Name != name || r.Config.Image != image || r.Config.Tag == "" {
		return release{}, errors.New("unexpected stable release identity or revision")
	}
	return r, nil
}

func (d *Deployer) promote(ctx context.Context, name, image, version string, previous release) error {
	if previous.Version > 0 {
		if out, err := d.rolloutStatus(ctx, name); err != nil {
			return fmt.Errorf("previous stable rollout status: %w: %s", err, out)
		}
	}
	// The canary can take minutes. Refuse to overwrite a release changed
	// by another operator since the original snapshot.
	latest, err := d.stableRelease(ctx, name, image)
	if err != nil {
		return err
	}
	if latest != previous {
		return errors.New("stable release changed before promotion")
	}
	var failure error
	if out, err := d.runCmd(ctx, "helm", "upgrade", "--install", name, d.ChartPath,
		"--set", "name="+name, "--set", "image="+image, "--set", "tag="+version); err != nil {
		failure = fmt.Errorf("helm upgrade: %w: %s", err, out)
	} else if out, err := d.rolloutStatus(ctx, name); err != nil {
		failure = fmt.Errorf("rollout status: %w: %s", err, out)
	}
	if failure == nil || previous.Version == 0 {
		return failure
	}
	// A timeout during promotion must not cancel recovery.
	recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()
	current, err := d.releaseStatus(recovery, name, image)
	if err == nil && current == previous {
		// Helm may have failed before creating a new revision.
		return failure
	}
	if err == nil {
		err = d.restore(recovery, previous, current, version)
	}
	if err != nil {
		return fmt.Errorf("%w: %w: %w", failure, ErrRollbackFailed, err)
	}
	return fmt.Errorf("%w: %w to revision %d", failure, ErrRolledBack, previous.Version)
}

func (d *Deployer) restore(ctx context.Context, previous, current release, version string) error {
	// Never undo an intervening deployment, even if the target tag matches.
	if current.Version != previous.Version+1 || current.Config.Tag != version {
		return errors.New("stable release changed during promotion")
	}
	switch current.Info.Status {
	case "deployed", "failed", "pending-upgrade":
	default:
		return fmt.Errorf("unexpected promotion status %q", current.Info.Status)
	}
	name := previous.Name
	if out, err := d.runCmd(ctx, "helm", "rollback", name, strconv.Itoa(previous.Version), "--timeout=120s"); err != nil {
		return fmt.Errorf("helm rollback: %w: %s", err, out)
	}
	// The failed promotion may have opened the circuit breaker. Always
	// verify recovery directly, under the independent recovery deadline.
	if out, err := d.runCmd(ctx, "kubectl", "rollout", "status", "deployment/"+name, "--timeout=120s"); err != nil {
		return fmt.Errorf("verify rollback readiness: %w: %s", err, out)
	}
	restored, err := d.releaseStatus(ctx, name, previous.Config.Image)
	if err != nil {
		return err
	}
	if restored.Version != current.Version+1 || restored.Info.Status != "deployed" || restored.Config.Tag != previous.Config.Tag {
		return errors.New("could not confirm restored stable revision")
	}
	return nil
}
