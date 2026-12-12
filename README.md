<a id="top"></a>

# 🔨 Mini Forge

<img width="1736" height="990" alt="Mini Forge" src="https://github.com/user-attachments/assets/9d1a498e-3dab-4f84-bf46-57bf7519c9f1" />
<br />
<br />

A small internal developer platform. A miniature Forge. Teams register a service, deploy a version, and watch its status from one dashboard.

## Problem

Deploying a service means touching too many things by hand - building an image, pushing it to a registry, writing Helm values, running `kubectl`, then checking if the pod is actually healthy. Every deploy is a manual checklist, and a bad release can break the live service before anyone notices.

## Solution

Mini Forge hides all of that behind one platform. An engineer registers a service, then deploys it from the dashboard or from the terminal with `forge deploy apple-tv v1.0.25`

Behind the scenes, Mini Forge builds the image, pushes it to the registry, runs a 1-replica canary, promotes it only if healthy, and shows the live status in the dashboard.
Otherwise, simply run `forge service apple-tv` in the terminal to check the live status without opening the dashboard.

One command, safe rollout, no manual `kubectl`

## Architecture

<img width="3600" height="6976" alt="mini-forge-architecture-hires" src="https://github.com/user-attachments/assets/d2e07e9e-6d31-498b-a7f9-e347762de76e" />

## How it Works

Deploys go through a canary: the new version runs as a 1-replica canary, health-gated on rollout status, promoted only if healthy, otherwise deleted with stable untouched.

Rollout status goes through a circuit breaker: 3 failures opens it for 30s, then it probes again. Structured JSON logs and Prometheus metrics cover requests, deploys, canary promotions and cache hit rate.

```mermaid
sequenceDiagram
    actor E as Engineer
    participant C as forge CLI / Frontend
    participant A as Go API
    participant D as PostgreSQL
    participant R as Redis
    participant DEP as Deployer
    participant CB as Circuit Breaker
    participant REG as Registry
    participant K as Helm + K3s
    participant P as Service Pod
    participant O as Prometheus / Grafana
    E->>C: forge deploy apple-tv v1.0.25
    C->>A: POST /api/v1/services/apple-tv/deployments
    A->>A: slog JSON request log
    A->>D: Insert deployment row, status deploying
    A->>R: Invalidate service list cache
    A-->>C: 201 Created, deploying
    A->>DEP: Deploy team, apple-tv, v1.0.25
    DEP->>REG: Podman build + push apple-tv:v1.0.25
    DEP->>K: Helm install apple-tv-canary, 1 replica
    K->>P: Start canary pod
    P-->>K: healthz Ready, 1/1
    DEP->>CB: Rollout status canary
    CB->>K: kubectl rollout status, timeout 120s
    K-->>CB: Successfully rolled out
    CB-->>DEP: Healthy, failures reset
    DEP->>K: Helm upgrade apple-tv, tag v1.0.25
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
    E->>C: forge services
    C->>A: GET /api/v1/services
    A->>R: Get service list, hit or miss metric
    alt cache miss
        A->>D: Read latest version + status
        A->>R: Set service list, 60s TTL
    end
    A-->>C: apple-tv, v1.0.25, healthy
```

## Tech Stack

| Layer | Tech |
|---|---|
| Backend | Go, REST + gRPC |
| CLI | Cobra (Go) |
| Frontend | React + TypeScript, Vite, Tailwind, Bun |
| Data | PostgreSQL, Redis |
| Platform | K3s, Helm, Podman, Docker registry |
| Observability | Prometheus, Grafana, structured JSON logs (slog) |

## Setup

**Prerequisites**

| Component | Version | For |
|---|---|---|
| Ubuntu VM (UTM, Apple Virtualization) | `26.04.1 LTS ARM64, 6GB RAM, 4 cores` | Where everything runs |
| Go | `1.26.8` | API + forge CLI |
| Podman | — | Build images, run the registry |
| K3s | `v1.37.2` | Runs the service pods |
| Helm | — | Deploys services to K3s |
| PostgreSQL | — | Services + deployments |
| Redis | — | Service list cache, 60s TTL |
| Bun | — | Frontend dev server |
| Registry | `registry:2` on `:5000` | Image store, `YOUR-VM-IP:5000` |

```bash
# 0. copy the example env file and fill in your own values
cp backend/.env.example backend/.env

# 1. start the local registry
podman run -d --name registry -p 5000:5000 \
  -v mini-forge-registry:/var/lib/registry \
  --restart=always registry:2

# 2. run the API
cd backend
go run ./cmd/server
# REST on :8080, gRPC on :50051

# 3. run the frontend
cd frontend
bun run dev
# Vite on :5173

# 4. build the CLI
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

—

<p align="center">
    <img width="150" height="150" alt="joshua" src="https://github.com/user-attachments/assets/658f2324-dd08-4ced-ad7b-71cf75e467bf" />
</p>

<p align="center">
  Built by <strong>Joshua Ang</strong><br />
  Infrastructure Software Engineer<br />
  <a href="https://github.com/joshydavid">GitHub</a> · <a href="https://linkedin.com/in/joshydavid">LinkedIn</a> · <a href="https://joshydavid.com">joshydavid.com</a>
</p>

<p align="right"><a href="#top">↑ Back to top</a></p><img width="3600" height="6976" alt="mini-forge-architecture-hires" src="https://github.com/user-attachments/assets/ab162e46-65ac-4692-906c-329152a24a17" />