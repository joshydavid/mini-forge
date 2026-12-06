---
name: registry-ops
description: list, push, pull, and delete images in the local registry
---

# Registry Operations

Manage images in the local Mini-Forge container registry.

- **Address**: `<YOUR-VM-IP-ADDRESS>:5000`
- **Container name**: `registry`
- **Volume**: `mini-forge-registry`
- **Persistence**: Images live in the volume, not the container — only `podman volume rm mini-forge-registry` deletes them.

## Inspect & List

- **Check registry is up**:
  ```bash
  curl localhost:5000/v2/
  ```
- **List repositories** (best-effort; can return empty after deletes):
  ```bash
  curl localhost:5000/v2/_catalog
  ```
- **List tags** (authoritative):
  ```bash
  curl localhost:5000/v2/<team>/<name>/tags/list
  ```
- **List on disk**:
  ```bash
  podman exec registry ls /var/lib/registry/docker/registry/v2/repositories
  ```

## Push & Pull

- **Push**:
  ```bash
  podman push --tls-verify=false <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version>
  ```
- **Pull**:
  ```bash
  podman pull --tls-verify=false <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version>
  ```

## Delete an Image

1. **Get the manifest digest**:
   ```bash
   curl -I -H 'accept: application/vnd.docker.distribution.manifest.v2+json' http://localhost:5000/v2/<team>/<name>/manifests/<tag>
   ```
2. **Delete the manifest**:
   ```bash
   curl -X DELETE http://localhost:5000/v2/<team>/<name>/manifests/<digest>
   ```
3. **Run garbage collection**:
   ```bash
   podman exec registry registry garbage-collect /etc/docker/registry/config.yml
   ```
4. **Remove the empty repo folder**:
   ```bash
   podman exec registry rm -rf /var/lib/registry/docker/registry/v2/repositories/<team>/<name>
   ```
