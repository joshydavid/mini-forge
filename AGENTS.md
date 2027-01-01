# AGENTS.md

Instructions for any AI agent working in this repo. Read this first.

## What this is

Mini Forge — a miniature internal developer platform. Teams register a service, deploy a version, watch its health from one dashboard.

Stack: Go backend (REST 8080 + gRPC 50051), React/TypeScript frontend (Vite 5173), PostgreSQL, Redis, K3s, Helm, Podman, local registry at <YOUR-VM-IP-ADDRESS>:5000.

## Build, test, run

Backend, from `backend/`:

```bash
go vet ./...
go test ./...
go build ./...
```

Frontend, from `frontend/`:

```bash
bun run dev
```

Run the backend:

```bash
go run ./cmd/server
```

## Forge CLI

Binary name is `forge`, not `mini-forge`. VM-only, Linux ARM64.

```bash
cd backend
go build -o forge ./cli
cp forge ~/go/bin/forge
forge services
forge deploy <service> <version>
```

Do not build a darwin binary. Do not commit the binary to git.

## Commits

Use a lowercase conventional commit title, a blank line, and a detailed
lowercase body. Explain the problem or motivation, how the change addresses
it, and what users or maintainers will notice. Include relevant verification
results and any important limitations. Use short paragraphs and wrap the body
at about 72 characters. Preserve the spelling and case of required trailers.

```
feat(canary): add canary deploys to deployer

deploying directly to stable can expose users to a broken release
before the new pods pass their readiness checks.

start one canary replica and wait for kubectl rollout status to
succeed before promoting it. remove the canary if the check fails
so the previous stable version keeps serving traffic.

unit tests cover successful promotion and cleanup after a failed
readiness check.
```

Types: `feat`, `fix`, `test`, `ci`, `docs`, `chore`, `refactor`.

One commit per change. Batch multi-file changes in one commit. Never commit built binaries.

## Deploys — canary

New versions deploy as a 1-replica canary first, health-gated, promoted only if healthy, otherwise deleted with stable untouched.

Manual steps, for debugging only — the deployer in `backend/internal/deployer/deploy.go` does this automatically:

```bash
podman build -t <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version> backend/services/<name>/
podman push --tls-verify=false <YOUR-VM-IP-ADDRESS>:5000/<team>/<name>:<version>
helm install <name>-canary backend/charts/service/ --set name=<name>-canary --set image=<YOUR-VM-IP-ADDRESS>:5000/<team>/<name> --set tag=<version> --set replicas=1
kubectl rollout status deployment/<name>-canary --timeout=120s
helm upgrade --install <name> backend/charts/service/ --set name=<name> --set image=<YOUR-VM-IP-ADDRESS>:5000/<team>/<name> --set tag=<version>
helm uninstall <name>-canary
```

Team is lowercased, spaces become dashes. Image format is `<registry>/<team>/<name>:<version>`. Tags are immutable — a rollback means deploying an old tag, not reusing a tag.

## Registry

Registry at <YOUR-VM-IP-ADDRESS>:5000, container `registry`, volume `mini-forge-registry`.

```bash
curl localhost:5000/v2/
curl localhost:5000/v2/_catalog
curl localhost:5000/v2/<team>/<name>/tags/list
```

`_catalog` is best-effort and can return empty after deletes. Per-repo `tags/list` is authoritative. Images live in the volume, not the container.

## Helm

Chart at `backend/charts/service/`. Deployer overrides name, image, and tag with `--set` on every deploy. `values.yaml` must keep name, image, tag, replicas, and port. `imagePullPolicy` is `IfNotPresent`.

Never edit the rendered deployment directly with kubectl — change the chart or the `--set` values instead.

## Kubernetes

Cluster is K3s, single node `vm`.

```bash
kubectl get pods
kubectl describe pod <pod-name>
kubectl logs <pod-name>
kubectl rollout status deployment/<name>
kubectl get services
kubectl get endpoints <service>
```

ClusterIP is stable, Endpoints change when Pods are replaced. A Pod in `Error` while terminating is usually just shutdown, not the new version failing.

## Tests

Unit tests only, no live Postgres, Redis, K3s, or registry. Mock the store and cache interfaces. Table-driven tests, one `*_test.go` per package, standard `testing` package only, no new dependencies.

Handlers depend on interfaces (`ServiceStore`, `Cache`), not concrete types — keep it that way, it is what makes them testable.

## Skills

Agent skills live in `.agents/skills/`: `canary-deploy`, `registry-ops`, `helm-chart`, `k8s-ops`, `forge-cli-build`. Read the relevant skill before doing that task.
