package deployer

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joshydavid/mini-forge/backend/internal/metrics"
)

// Deployer builds the image, imports it into k3s, then rolls it out.
type Deployer struct {
	ChartPath   string // e.g. "charts/service"
	ServicesDir string // e.g. "services", relative to backend/
	Registry    string // e.g. "localhost:5000"
	Breaker     *CircuitBreaker
	execFn      func(ctx context.Context, name string, args ...string) (string, error)
}

// NormalizeTeam converts a team name to lowercase with spaces replaced by dashes.
func NormalizeTeam(team string) string {
	return strings.ToLower(strings.ReplaceAll(team, " ", "-"))
}

// ImageRepo returns the registry image repository "<registry>/<normalized-team>/<name>".
func (d *Deployer) ImageRepo(team, name string) string {
	return d.Registry + "/" + NormalizeTeam(team) + "/" + name
}

// ImageName returns the full image reference "<registry>/<normalized-team>/<name>:<version>".
func (d *Deployer) ImageName(team, name, version string) string {
	return d.ImageRepo(team, name) + ":" + version
}

func (d *Deployer) runCmd(ctx context.Context, name string, args ...string) (string, error) {
	if d.execFn != nil {
		return d.execFn(ctx, name, args...)
	}
	return run(exec.CommandContext(ctx, name, args...))
}

// REAL PLATFORM VERSION — not used in this demo:
//
// In real Forge, the service code is NOT in our repo.
// The checkout team owns their own repo, and the platform
// clones it at the requested version tag, then builds from
// the clone. Our demo skips this and builds from the local
// services/<name>/ folder instead, because the dummy
// checkout code lives in this same repo.
//
// func cloneServiceRepo(ctx context.Context, repoURL, version string) (string, error) {
//     dir, err := os.MkdirTemp("", "mini-forge-*")
//     if err != nil {
//         return "", err
//     }
//     clone := exec.CommandContext(ctx, "git", "clone",
//         "--depth", "1", "--branch", version, repoURL, dir)
//     if out, err := run(clone); err != nil {
//         return "", fmt.Errorf("git clone %s: %w: %s", repoURL, err, out)
//     }
//     return dir, nil
// }
//
// Then in Deploy, instead of building services/<name>:
//     srcDir, err := cloneServiceRepo(ctx, repoURL, version)
//     if err != nil { return err }
//     defer os.RemoveAll(srcDir)
//     build := exec.CommandContext(ctx, "podman", "build",
//         "-t", image, srcDir)
//
// To wire it up for real, the handler would need to pass
// svc.RepoURL (the Repo URL field from the Create Service
// form) into runDeploy, and runDeploy into Deployer.Deploy.
// The version here is the git tag, e.g. "v1.3.0".

func (d *Deployer) Deploy(ctx context.Context, team, name, version string) error {
	start := time.Now()
	image := d.ImageName(team, name, version)

	finish := func(status, canaryResult string) {
		metrics.DeployDuration.WithLabelValues(name).Observe(time.Since(start).Seconds())
		metrics.DeploymentsTotal.WithLabelValues(name, status).Inc()
		metrics.CanaryPromotionsTotal.WithLabelValues(name, canaryResult).Inc()
		slog.Info("deploy finished",
			"service", name,
			"team", team,
			"version", version,
			"outcome", status,
			"canary", canaryResult,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}

	// 1. Build the image from services/<name>/Dockerfile
	if out, err := d.runCmd(ctx, "podman", "build",
		"-t", image, filepath.Join(d.ServicesDir, name)); err != nil {
		finish("failed", "not_started")
		return fmt.Errorf("podman build: %w: %s", err, out)
	}

	// 2. Push it to the local registry
	if out, err := d.runCmd(ctx, "podman", "push",
		"--tls-verify=false", image); err != nil {
		finish("failed", "not_started")
		return fmt.Errorf("podman push: %w: %s", err, out)
	}

	// 3. Canary: install <name>-canary, 1 replica, new tag
	canary := name + "-canary"
	if err := d.deployCanary(ctx, team, name, canary, version); err != nil {
		d.deleteCanary(ctx, canary) // clear any partial install
		finish("failed", "not_started")
		return err
	}
	// Canary is temporary on every path from here: promoted,
	// failed health gate, or failed promote.
	defer d.deleteCanary(ctx, canary)

	// 4. Health gate: wait for canary to be Ready
	if out, err := d.rolloutStatus(ctx, canary); err != nil {
		finish("failed", "deleted")
		return fmt.Errorf("canary rollout status: %w: %s", err, out)
	}

	// 5. Promote: helm upgrade stable to the new version
	if out, err := d.runCmd(ctx, "helm", "upgrade", "--install", name, d.ChartPath,
		"--set", "name="+name,
		"--set", "image="+d.ImageRepo(team, name),
		"--set", "tag="+version); err != nil {
		finish("failed", "deleted")
		return fmt.Errorf("helm upgrade: %w: %s", err, out)
	}

	if out, err := d.rolloutStatus(ctx, name); err != nil {
		finish("failed", "deleted")
		return fmt.Errorf("rollout status: %w: %s", err, out)
	}

	// 6. Cleanup happens in the deferred deleteCanary above.
	finish("healthy", "promoted")
	return nil
}

// deployCanary installs a second Deployment, <name>-canary,
// 1 replica, with the new image tag. It is NOT attached to
// the stable Service — the chart's Service selector uses
// the release name, so apple-tv-canary gets its own selector.
func (d *Deployer) deployCanary(ctx context.Context, team, name, canary, version string) error {
	// upgrade --install, not install: a canary release leaked by a
	// crashed or cancelled deploy is upgraded to the new tag
	// instead of blocking every later deploy with a name clash.
	if out, err := d.runCmd(ctx, "helm", "upgrade", "--install", canary, d.ChartPath,
		"--set", "name="+canary,
		"--set", "image="+d.ImageRepo(team, name),
		"--set", "tag="+version,
		"--set", "replicas=1"); err != nil {
		return fmt.Errorf("helm upgrade canary: %w: %s", err, out)
	}
	return nil
}

// deleteCanary is best-effort: log its error, the caller already
// has the real error to return. WithoutCancel so cleanup still
// runs when the deploy context was cancelled or timed out.
func (d *Deployer) deleteCanary(ctx context.Context, canary string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if out, err := d.runCmd(ctx, "helm", "uninstall", canary); err != nil {
		slog.Warn("canary cleanup failed", "canary", canary, "error", err, "output", out)
	}
}

func run(cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

func (d *Deployer) rolloutStatus(ctx context.Context, deployment string) (string, error) {
	if d.Breaker == nil {
		return d.runCmd(ctx, "kubectl", "rollout", "status",
			"deployment/"+deployment, "--timeout=120s")
	}
	var out string
	err := d.Breaker.Call(func() error {
		var cmdErr error
		out, cmdErr = d.runCmd(ctx, "kubectl", "rollout", "status",
			"deployment/"+deployment, "--timeout=120s")
		return cmdErr
	})
	return out, err
}
