<a id="top"></a>

# 🔨 Mini Forge

<img width="1736" height="990" alt="mini-forge" src="https://github.com/user-attachments/assets/3570e854-b4ba-4019-92ec-41216d5870ee" />
<br />
<br />

A small internal developer platform. A miniature Forge. Teams register a service, deploy a version, and watch its status from one dashboard.

## Problem

Deploying a service means touching too many things by hand - building an image, pushing it to a registry, writing Helm values, running `kubectl`, then checking if the pod is actually healthy. Every deploy is a manual checklist, and a bad release can break the live service before anyone notices.

## Solution

Mini Forge hides all of that behind one platform. An engineer registers a service, then deploys it from the dashboard, from the terminal with `forge deploy apple-tv v1.0.25`, or by asking the Ask Forge assistant in plain English: "deploy apple-tv v1.0.27".

Mini Forge reuses a published image or builds it once, tests a single canary replica and promotes it only after Kubernetes reports it ready. If promotion breaks an existing healthy release, Mini Forge attempts to restore the previous Helm revision.
Otherwise, simply run `forge service apple-tv` in the terminal to check the live status without opening the dashboard.

One command, safe rollout, no manual `kubectl`

## Architecture

<img width="1600" height="1705" alt="mini-forge-architecture-llm" src="https://github.com/user-attachments/assets/d0a00c50-6717-460c-93e1-92af22199851" />

## How it Works

### Deployments and retries

Each service has its own first-in, first-out queue. A new request returns `201` with `deploying` when idle or `202` with `queued` while another rollout runs. Different services can deploy concurrently. The dashboard refreshes every five seconds while it sees active work.

If the network drops after submission, repeat the same command. The CLI uses a deterministic key for each service and version. Supply an explicit key for a new attempt at a previously requested version.

```bash
forge deploy checkout v1.3.0
forge deploy checkout v1.3.0             # retrieve the original attempt
forge deployments checkout               # inspect the outcome
forge deploy checkout v1.3.0 --idempotency-key checkout-v1.3.0-attempt-2
```

The [REST API](backend/openapi.yaml) accepts an optional `Idempotency-Key` header. Matching retries return the original deployment ID and current status with `Idempotency-Replayed: true`, even during a rollout. Matching retries always return `200 OK`, including while queued. Reusing a key with a different service, version or `deployed_by` returns `409`. Without a key, each submission creates a new attempt.

**Run one API instance.** PostgreSQL stores deployment history and keys. The queue lives in memory. After a restart, inspect interrupted deployments in Helm and Kubernetes before submitting a fresh attempt. Replaying an old key cannot restart a worker.

### Promotion and recovery

1. Record the existing Helm revision. Reject a new attempt targeting the current stable tag or a release outside the deployed state.
2. Check the manifest in the local HTTP registry. Reuse published tags. Build and push only after a `404`. Other lookup failures stop deployment. Use a new tag for changed code and keep one publisher per service.
3. Install or upgrade the one-replica canary and check its rollout. Before promotion, verify readiness of any previous stable deployment and confirm the Helm snapshot is unchanged.
4. Upgrade stable and check its rollout. If promotion fails after creating the expected new revision, roll back to the recorded revision and verify both Kubernetes readiness and Helm state. Cleanup of the canary is best effort.

| Latest attempt | Meaning |
|---|---|
| `healthy` | The requested release passed the stable rollout check. |
| `failed` | The attempt failed without a verified rollback. A failed canary leaves stable untouched. A first install has no rollback target. |
| `rolled_back` | The requested version failed and the previous release was restored and verified. |
| `rollback_failed` | Recovery was unsafe, failed or could not be verified. Inspect `helm history <name>` and `kubectl rollout status deployment/<name>` before retrying. |

The latest version in deployment history identifies the **attempted** image. After a rollback, use `helm get values <name>` to see the restored tag. Metrics count the unsuccessful attempt as failed even when recovery succeeds.

Each worker allows ten minutes per deployment, with a separate three-minute recovery budget. Normal rollout checks have a 120-second timeout and a shared circuit breaker that opens for 30 seconds after three consecutive failures. Recovery verifies readiness directly so an open breaker cannot prevent verification.

### Ask Forge

Ask Forge renders each conversation turn with [OpenUI](https://www.openui.com/docs/surfaces/react). The agent chooses tools and the client composes their results into interactive cards. Model text and tool data stay outside the OpenUI program. Approval buttons use the confirmation ID issued by the chat server.

- **Inspect** with “show all services”. Filter by status and choose a service to see its latest attempt. **History** shows up to ten recent deployments, newest first. A failed attempt offers a retry for its exact version.
- **Prepare a release** with **Deploy a version**. Pick a service and enter a tag, then review the request in chat. If you ask to deploy or retry with missing details, the agent can open this form in its reply. Confirm or cancel before Ask Forge submits it.
- **Deploy** with “deploy checkout v1.3.0”. Repeating the request uses the original Ask Forge deployment key and returns that attempt’s current status.
- **Retry** with “retry checkout v1.3.0”. Choose **Confirm retry** to start a fresh attempt for the same tag. Each confirmation gets its own key. If the API connection drops or times out, Ask Forge resends once with the same key. If the outcome is still unknown, check deployment history before approving another attempt.

```mermaid
sequenceDiagram
    actor E as Engineer
    participant UI as Dashboard / Ask Forge / Forge CLI
    participant F as FastAPI /chat
    participant L as LangGraph agent
    participant G as LLM
    participant A as Go API
    participant D as PostgreSQL
    participant R as Redis
    participant DEP as Deployer
    participant CB as Circuit Breaker
    participant REG as Registry
    participant K as Helm + K3s
    participant P as Service Pod
    participant O as Prometheus / Grafana
    E->>UI: deploy apple-tv v1.0.27
    UI->>F: POST /chat
    F->>L: invoke message
    L->>G: prompt + tools
    G-->>L: tool call deploy_service
    L-->>UI: Request confirmation through chat
    E->>UI: Approve deployment
    UI->>F: POST /chat/resume
    F->>L: Resume approved tool call
    L->>A: POST /api/v1/services/apple-tv/deployments
    A->>A: slog JSON request log
    A->>D: Insert deployment row, status deploying
    A->>R: Invalidate service list cache
    A-->>L: Return deployment ID and status
    L-->>F: Deployment accepted
    F-->>UI: Show initial status
    A->>DEP: Deploy team, apple-tv, v1.0.27
    DEP->>K: Snapshot stable Helm release
    DEP->>REG: Check manifest, build and push if absent
    DEP->>K: Helm upgrade or install apple-tv-canary, 1 replica
    K->>P: Start canary pod
    P-->>K: healthz Ready, 1/1
    DEP->>CB: Rollout status canary
    CB->>K: kubectl rollout status, timeout 120s
    K-->>CB: Successfully rolled out
    CB-->>DEP: Healthy, failures reset
    DEP->>K: Verify previous readiness and revision
    DEP->>K: Helm upgrade apple-tv, tag v1.0.27
    K->>P: Start new stable pod, terminate old
    P-->>K: healthz Ready, 1/1
    DEP->>CB: Rollout status stable
    CB->>K: kubectl rollout status, timeout 120s
    K-->>CB: Successfully rolled out
    CB-->>DEP: Healthy
    DEP->>K: Helm uninstall apple-tv-canary
    DEP->>DEP: slog deploy finished, metrics updated
    DEP-->>A: Deploy succeeded
    A->>D: Update deployment row, status healthy
    A->>R: Invalidate service list cache
    O->>A: Scrape /metrics every 15s
    UI->>A: Refresh deployment history
    A-->>UI: apple-tv healthy v1.0.27
```

## Continuous integration

Pull requests targeting `main` and pushes to `main` run three parallel [GitHub Actions jobs](.github/workflows/ci.yml).

- **Go** checks formatting, runs vet, tests with the race detector, reports coverage and builds the backend and standalone example modules.
- **Frontend** installs from the frozen Bun lockfile, runs ESLint, checks TypeScript and builds with Vite.
- **Infrastructure** validates skill metadata, lints the chart and renders stable and canary releases to check images, replicas, probes, ports and selectors.

The checks use mocks and local chart rendering. They do not deploy to a cluster.

## Tech Stack

| Layer | Tech |
|---|---|
| Backend | Go, REST + gRPC |
| CLI | Cobra (Go) |
| Frontend | React + TypeScript, Vite, Tailwind, Bun, OpenUI |
| LLM | Python, LangGraph, FastAPI, Gemini |
| Data | PostgreSQL, Redis |
| Platform | K3s, Helm, Podman, Container Registry, Terraform |
| Observability | Prometheus, Grafana, structured JSON logs (slog) |

## Setup

**Prerequisites**

| Component | Version | For |
|---|---|---|
| Ubuntu VM (UTM, Apple Virtualization) | `26.04.1 LTS ARM64, 6GB RAM, 4 cores` | Where everything runs |
| Go | `1.26.8` | API + forge CLI |
| PostgreSQL client | psql | Apply database migrations |
| Podman | — | Build images, run supporting containers |
| K3s | `v1.37.2` | Runs the service pods |
| Helm | 3.22.1 | Deploys services to K3s |
| Terraform | — | Provision registry, PostgreSQL, Redis, Prometheus, Grafana |
| Bun | — | Frontend dev server |
| uv | — | Python LLM service |

```bash
# 0. copy the example env file and fill in your own values
cp backend/.env.example backend/.env

# 1. provision supporting infrastructure
# registry, PostgreSQL, Redis, Prometheus, Grafana
systemctl --user enable --now podman.socket
cp infra/terraform.tfvars.example infra/terraform.tfvars
# set postgres_password in infra/terraform.tfvars to match backend/.env
cd infra
terraform init
terraform apply
cd ..

# Fresh database only. Export DATABASE_URL from backend/.env first.
for migration in backend/db/migrations/*.sql; do
  psql "${DATABASE_URL:?Export DATABASE_URL first}" -v ON_ERROR_STOP=1 -f "$migration" || exit 1
done

# 2. run the REST API on :8080
cd backend
go run ./cmd/server

# Optional gRPC API on :50051 in another terminal from the repository root
cd backend
go run ./cmd/grpcserver

# 3. run the LLM assistant in a new terminal from the repository root
# put GOOGLE_API_KEY in backend/llm/.env first
cd backend/llm
uv run mini-forge-llm
# FastAPI on :8000, POST /chat

# 4. run the frontend in a new terminal from the repository root
cd frontend
bun install --frozen-lockfile
bun run dev
# Vite on :5173

# 5. build the CLI from the repository root on the ARM64 VM
./backend/scripts/build-forge.sh
forge services
forge service apple-tv
forge deploy apple-tv v1.0.25
```

**Check what's running in K3s**

```bash
# pods, deployments, and services
kubectl get pods
kubectl get deployments
kubectl get services

# is a rollout finished yet?
kubectl rollout status deployment/apple-tv --timeout=120s

# what did a pod print?
kubectl logs deployment/apple-tv

# reach a service from your Mac
kubectl port-forward --address 0.0.0.0 deployment/apple-tv 8081:8080
# then open http://<YOUR-VM-IP-ADDRESS>:8081/healthz

# what Helm releases exist?
helm list
```

---

<p align="center">
    <img width="150" height="150" alt="joshua" src="https://github.com/user-attachments/assets/658f2324-dd08-4ced-ad7b-71cf75e467bf" />
</p>

<p align="center">
  Built by <strong>Joshua Ang</strong><br />
  Infrastructure Software Engineer<br />
  <a href="https://github.com/joshydavid">GitHub</a> · <a href="https://linkedin.com/in/joshydavid">LinkedIn</a> · <a href="https://joshydavid.com">joshydavid.com</a>
</p>

<p align="right"><a href="#top">↑ Back to top</a></p>
