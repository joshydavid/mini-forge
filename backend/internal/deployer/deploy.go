package deployer

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Deployer builds the image, imports it into k3s, then rolls it out.
type Deployer struct {
	ChartPath   string // e.g. "charts/service"
	ServicesDir string // e.g. "services", relative to backend/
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

func (d *Deployer) Deploy(ctx context.Context, name, version string) error {
	image := "localhost/" + name + ":" + version

	// 1. Build the image from services/<name>/Dockerfile
	build := exec.CommandContext(ctx, "podman", "build",
		"-t", image, filepath.Join(d.ServicesDir, name))
	if out, err := run(build); err != nil {
		return fmt.Errorf("podman build: %w: %s", err, out)
	}

	// 2. Import it into k3s's containerd
	tarPath := "/tmp/" + name + "-" + version + ".tar"

	// podman save refuses to write over an existing archive
	// ("docker-archive doesn't support modifying existing images"),
	// so remove the tar left by a previous deploy of this version.
	if err := os.Remove(tarPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("rm old tar: %w", err)
	}
	// Clean up the tar after this deploy, success or failure,
	// so /tmp doesn't fill up with stale archives.
	defer os.Remove(tarPath)

	save := exec.CommandContext(ctx, "podman", "save", image, "-o", tarPath)
	if out, err := run(save); err != nil {
		return fmt.Errorf("podman save: %w: %s", err, out)
	}
	importCmd := exec.CommandContext(ctx, "sudo", "k3s", "ctr", "images", "import", tarPath)
	if out, err := run(importCmd); err != nil {
		return fmt.Errorf("k3s ctr import: %w: %s", err, out)
	}

	// 3. Helm upgrade + wait for rollout
	helm := exec.CommandContext(ctx, "helm", "upgrade", "--install", name, d.ChartPath,
		"--set", "name="+name,
		"--set", "image=localhost/"+name,
		"--set", "tag="+version)
	if out, err := run(helm); err != nil {
		return fmt.Errorf("helm upgrade: %w: %s", err, out)
	}

	rollout := exec.CommandContext(ctx, "kubectl", "rollout", "status",
		"deployment/"+name, "--timeout=120s")
	if out, err := run(rollout); err != nil {
		return fmt.Errorf("rollout status: %w: %s", err, out)
	}
	return nil
}

func run(cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}
