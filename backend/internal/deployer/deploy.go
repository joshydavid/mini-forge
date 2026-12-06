package deployer

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Deployer builds the image, imports it into k3s, then rolls it out.
type Deployer struct {
	ChartPath   string // e.g. "charts/service"
	ServicesDir string // e.g. "services", relative to backend/
	Registry    string // e.g. "YOUR-VM-IP:5000"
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
	team = strings.ToLower(strings.ReplaceAll(team, " ", "-"))
	image := d.Registry + "/" + team + "/" + name + ":" + version

	// 1. Build the image from services/<name>/Dockerfile
	build := exec.CommandContext(ctx, "podman", "build",
		"-t", image, filepath.Join(d.ServicesDir, name))
	if out, err := run(build); err != nil {
		return fmt.Errorf("podman build: %w: %s", err, out)
	}

	// 2. Push it to the local registry
	push := exec.CommandContext(ctx, "podman", "push",
		"--tls-verify=false", image)
	if out, err := run(push); err != nil {
		return fmt.Errorf("podman push: %w: %s", err, out)
	}

	// 3. Canary: install <name>-canary, 1 replica, new tag
	canary := name + "-canary"
	if err := d.deployCanary(ctx, team, name, canary, version); err != nil {
		return err
	}

	// 4. Health gate: wait for canary to be Ready
	// If this fails, delete the canary and stop — stable untouched
	rolloutCanary := exec.CommandContext(ctx, "kubectl", "rollout", "status",
		"deployment/"+canary, "--timeout=120s")
	if out, err := run(rolloutCanary); err != nil {
		d.deleteCanary(ctx, canary) // best-effort cleanup
		return fmt.Errorf("canary rollout status: %w: %s", err, out)
	}

	// 5. Promote: helm upgrade stable to the new version
	helm := exec.CommandContext(ctx, "helm", "upgrade", "--install", name, d.ChartPath,
		"--set", "name="+name,
		"--set", "image="+d.Registry+"/"+team+"/"+name,
		"--set", "tag="+version)
	if out, err := run(helm); err != nil {
		d.deleteCanary(ctx, canary)
		return fmt.Errorf("helm upgrade: %w: %s", err, out)
	}

	rollout := exec.CommandContext(ctx, "kubectl", "rollout", "status",
		"deployment/"+name, "--timeout=120s")
	if out, err := run(rollout); err != nil {
		d.deleteCanary(ctx, canary)
		return fmt.Errorf("rollout status: %w: %s", err, out)
	}

	// 6. Cleanup: canary did its job, delete it
	d.deleteCanary(ctx, canary)
	return nil
}

// deployCanary installs a second Deployment, <name>-canary,
// 1 replica, with the new image tag. It is NOT attached to
// the stable Service — the chart's Service selector uses
// the release name, so apple-tv-canary gets its own selector.
func (d *Deployer) deployCanary(ctx context.Context, team, name, canary, version string) error {
	helm := exec.CommandContext(ctx, "helm", "install", canary, d.ChartPath,
		"--set", "name="+canary,
		"--set", "image="+d.Registry+"/"+team+"/"+name,
		"--set", "tag="+version,
		"--set", "replicas=1")
	if out, err := run(helm); err != nil {
		return fmt.Errorf("helm install canary: %w: %s", err, out)
	}
	return nil
}

// deleteCanary is best-effort: ignore its error, the caller
// already has the real error to return.
func (d *Deployer) deleteCanary(ctx context.Context, canary string) {
	helm := exec.CommandContext(ctx, "helm", "uninstall", canary)
	run(helm)
}

func run(cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}
