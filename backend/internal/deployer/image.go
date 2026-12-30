package deployer

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

// prepareImage reuses previously published tags, including when deploying an
// older version. Only a confirmed manifest miss permits a build and push.
func (d *Deployer) prepareImage(ctx context.Context, team, name, version string) error {
	lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	url := "http://" + d.Registry + "/v2/" + NormalizeTeam(team) + "/" + name + "/manifests/" + version
	req, err := http.NewRequestWithContext(lookup, http.MethodHead, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json, application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.docker.distribution.manifest.list.v2+json")
	client := http.Client{Transport: d.registryTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("registry manifest lookup: %w", err)
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
	default:
		return fmt.Errorf("registry manifest lookup returned %d", resp.StatusCode)
	}
	image := d.ImageName(team, name, version)
	if out, err := d.runCmd(ctx, "podman", "build", "-t", image, filepath.Join(d.ServicesDir, name)); err != nil {
		return fmt.Errorf("podman build: %w: %s", err, out)
	}
	if out, err := d.runCmd(ctx, "podman", "push", "--tls-verify=false", image); err != nil {
		return fmt.Errorf("podman push: %w: %s", err, out)
	}
	return nil
}
