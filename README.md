# mini-forge

A small Forge-like internal developer platform — code to production, in miniature.

Built as interview prep for a Forward Deployed Software Engineer role on Apple's Forge team (Platforms Engineering, ETS, Singapore). The goal is not a toy demo: it's a working platform service that other developers could actually deploy against, built the way Forge builds it — from the physical fleet up to the surfaces engineering teams build against.

## What it is

A platform that lets teams register a service, deploy it, and watch it run:

- Register a service and its deployments
- Deploy via a CI/CD pipeline with progressive delivery (canary / blue-green)
- Observe it with structured logs, metrics, and traces

## Structure

```
mini-forge/
  backend/     # Go API, REST + gRPC
  frontend/    # React / TypeScript
  db/          # PostgreSQL schema + migrations
  charts/      # Helm chart
  infra/       # Terraform
  .github/     # CI/CD
```

## Stack

- **Backend:** Go, REST + gRPC
- **Frontend:** React + TypeScript
- **Database:** PostgreSQL
- **Platform:** Kubernetes, Helm, Terraform
- **Delivery:** CI/CD with canary / blue-green progressive delivery
- **Observability:** structured logging, metrics, traces (Prometheus / OpenTelemetry)

## How it's built

One bite-size step per weekend session (~60 mins, Sat + Sun):

1. Go backend API scaffold + health endpoint
2. PostgreSQL schema + migrations
3. REST endpoints + auth/RBAC stub
4. gRPC service alongside REST
5. React/TypeScript frontend
6. Helm chart + Terraform
7. CI/CD pipeline + canary/blue-green
8. Observability — metrics, structured logs, traces
9. LLM / agentic add-on (monthly)
10. Polish + resume bullet + STAR story

## Learning rule

I decide the design first, write the core logic myself, and use an LLM agent for boilerplate only. If I can't explain it back in plain words, it wasn't learned.

## Status

In progress — started November 2026.
