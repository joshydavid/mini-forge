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

Behind the scenes, Mini Forge builds the image, pushes it to the registry, runs a 1-replica canary, promotes it only if healthy, and shows the live status in the dashboard.
Otherwise, simply run `forge service apple-tv` in the terminal to check the live status without opening the dashboard.

One command, safe rollout, no manual `kubectl`

## Architecture

<img width="1600" height="1705" alt="mini-forge-architecture-llm" src="https://github.com/user-attachments/assets/d0a00c50-6717-460c-93e1-92af22199851" />

## How it Works

Deploys go through a canary: the new version runs as a 1-replica canary, health-gated on rollout status, promoted only if healthy, otherwise deleted with stable untouched.

Rollout status goes through a circuit breaker: 3 failures opens it for 30s, then it probes again. Structured JSON logs and Prometheus metrics cover requests, deploys, canary promotions and cache hit rate.

Ask Forge is an AI agent behind a FastAPI bridge. It calls the same Go REST API through three tools, `get_services`, `get_service` and `deploy_service`, so a chat deploy goes through the same canary, circuit breaker and metrics as a dashboard deploy.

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
    L->>A: POST /api/v1/services/apple-tv/deployments
    A->>A: slog JSON request log
    A->>D: Insert deployment row, status deploying
    A->>R: Invalidate service list cache
    A-->>L: 201 Created, deploying
    A->>DEP: Deploy team, apple-tv, v1.0.27
    DEP->>REG: Podman build + push apple-tv:v1.0.27
    DEP->>K: Helm install apple-tv-canary, 1 replica
    K->>P: Start canary pod
    P-->>K: healthz Ready, 1/1
    DEP->>CB: Rollout status canary
    CB->>K: kubectl rollout status, timeout 120s
    K-->>CB: Successfully rolled out
    CB-->>DEP: Healthy, failures reset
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
    L->>G: tool result
    G-->>L: final answer
    L-->>F: reply + tool calls
    F-->>UI: reply
    UI-->>E: apple-tv healthy v1.0.27
```

## Tech Stack

| Layer | Tech |
|---|---|
| Backend | Go, REST + gRPC |
| CLI | Cobra (Go) |
| Frontend | React + TypeScript, Vite, Tailwind, Bun, assistant-ui |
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
| Podman | — | Build images, run supporting containers |
| K3s | `v1.37.2` | Runs the service pods |
| Helm | — | Deploys services to K3s |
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

# 2. run the API
cd backend
go run ./cmd/server
# REST on :8080, gRPC on :50051

# 3. run the LLM assistant
# put GOOGLE_API_KEY in backend/llm/.env first
cd backend/llm
uv run mini-forge-llm
# FastAPI on :8000, POST /chat

# 4. run the frontend
cd frontend
bun run dev
# Vite on :5173

# 5. build the CLI
./scripts/build-forge.sh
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
