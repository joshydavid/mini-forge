# 🚀 Mini Forge

<img width="1736" height="990" alt="Mini Forge" src="https://github.com/user-attachments/assets/9d1a498e-3dab-4f84-bf46-57bf7519c9f1" />
<br />
<br />

A small internal developer platform — a miniature Forge. Teams register a
service, deploy a version, and watch its status (healthy / deploying /
failed) from one dashboard.

## Architecture

```mermaid
flowchart TB
    U["Engineer<br/>uses the dashboard"] --> FE["React Frontend<br/>list services · create service<br/>show deployment status"]
    FE --> API["Go API<br/>REST + gRPC"]
    API --> R["Redis Cache<br/>service & deployment status<br/>TTL + invalidate on write"]
    API --> DB[("PostgreSQL<br/>services · deployments")]
    R -.->|"cache miss"| DB
    API --> K["k3s on the VM<br/>runs API + frontend pods"]
    K --> LB["Kubernetes Service<br/>load-balances across pods"]
    GH["GitHub Actions<br/>CI / CD"] -->|"build → canary → promote"| K
    API --> O["Observability<br/>logs · metrics · traces<br/>incl. cache hit rate"]
    R --> O
    API --> LLM["LLM ops assistant<br/>tool calling · MCP eval"]
```

## Deploy flow

```mermaid
sequenceDiagram
    actor E as Engineer
    participant F as Frontend
    participant A as Go API
    participant R as Redis
    participant D as PostgreSQL
    participant K as k3s
    E->>F: Register service
    F->>A: POST /services
    A->>D: Insert service
    A->>R: Invalidate service list
    E->>F: Deploy v2
    F->>A: POST /deployments
    A->>K: Roll out canary
    K-->>A: Healthy
    A->>D: Record deployment
    E->>F: Check status
    F->>A: GET /services
    A->>R: Cache hit? serve it
    R-->>A: Status (fast)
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
