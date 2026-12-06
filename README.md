# 🚀 Mini Forge

<img width="1736" height="990" alt="Mini Forge" src="https://github.com/user-attachments/assets/9d1a498e-3dab-4f84-bf46-57bf7519c9f1" />
<br />
<br />

A small internal developer platform — a miniature Forge. Teams register a
service, deploy a version, and watch its status (healthy / deploying /
failed) from one dashboard.

## Architecture

```mermaid
flowchart LR
    U[Engineer] --> D[React Frontend<br/>list services, create service<br/>show deployment status]
    U --> C[forge CLI<br/>Cobra, Go<br/>forge services, deploy]
    D --> A[Go API<br/>REST 8080 + gRPC 50051<br/>X-Team auth, Idempotency-Key]
    C --> A
    A --> P[(PostgreSQL<br/>services, deployments)]
    A --> R[(Redis Cache<br/>service list, 60s TTL<br/>invalidate on write)]
    A --> DEP[Deployer<br/>internal/deployer]
    DEP --> B[Podman build<br/>services name Dockerfile]
    B --> REG[(Registry<br/>YOUR-VM-IP:5000<br/>team/name:tag)]
    REG --> H[Helm<br/>charts/service]
    H --> K[K3s on the VM<br/>runs API + frontend pods]
    K --> POD[Service Pod<br/>apple-tv, healthz Ready]
    K --> DEP
    DEP --> P
    P --> A
    A --> D
    A --> C
```

## Deploy flow

Deploys go through a canary: the new version runs as a 1-replica canary, health-gated on rollout status, promoted only if healthy, otherwise deleted with stable untouched.

```mermaid
sequenceDiagram
    actor E as Engineer
    participant C as forge CLI / Frontend
    participant A as Go API
    participant D as PostgreSQL
    participant R as Redis
    participant DEP as Deployer
    participant REG as Registry
    participant K as Helm + K3s
    participant P as Service Pod
    E->>C: forge deploy apple-tv v1.0.9
    C->>A: POST /api/v1/services/apple-tv/deployments
    A->>D: Insert deployment row, status deploying
    A->>R: Invalidate service list cache
    A-->>C: 201 Created, deploying
    A->>DEP: Deploy team, apple-tv, v1.0.9
    DEP->>REG: Podman build + push apple-tv:v1.0.9
    DEP->>K: Helm install apple-tv-canary, 1 replica
    K->>P: Start canary pod
    P-->>K: healthz Ready, 1/1
    DEP->>K: Rollout status canary, timeout 120s
    K-->>DEP: Successfully rolled out
    DEP->>K: Helm upgrade apple-tv, tag v1.0.9
    K->>P: Start new stable pod, terminate old
    P-->>K: healthz Ready, 1/1
    DEP->>K: Rollout status stable, timeout 120s
    K-->>DEP: Successfully rolled out
    DEP->>K: Helm uninstall apple-tv-canary
    DEP-->>A: Deploy succeeded
    A->>D: Update deployment row, status healthy
    A->>R: Invalidate service list cache
    E->>C: forge services
    C->>A: GET /api/v1/services
    A->>D: Read latest version + status
    A-->>C: apple-tv, v1.0.9, healthy
```

## Plan (10 steps)

1. Go API scaffold + health endpoint
2. PostgreSQL schema + migrations
3. Go REST endpoints + auth stub + Redis cache
4. gRPC alongside REST
5. React frontend (reads served from cache)
6. Helm + Terraform
7. CI/CD + canary / blue-green
8. Observability including cache metrics + circuit breaker in deploy worker (wrap rollout-status call, 1–2s timeout, fallback to last-known status from Postgres, log state changes)
9. LLM / agentic add-on
10. Polish + resume bullet + STAR story

## Why

Learning the platform engineer's job hands-on: making something
complicated feel simple. Runs free on the Ubuntu VM (k3s, GitHub Actions).
