---
name: clean-state
description: Use when resetting Mini Forge deployment data, running smoke tests after changes, or troubleshooting stale state with reset.sh and verify.sh.
---

# Clean state skill — Mini Forge

## When to use
Wiping deployments to start clean, smoke-testing the whole stack
after a change, or debugging "it worked before, now it doesn't".

## The two scripts
- `backend/scripts/reset.sh [service] [team]` — defaults
  `apple-tv` / `apple-services-engineering`. `all` wipes everything.
  Asks for confirmation first.
- `backend/scripts/verify.sh` — 10 checks, prints `✓` / `✗`,
  exits 1 if any fail. Run after any backend/infra change.

## What reset.sh does — and does NOT do
Does:
- Helm uninstall + `kubectl delete deployment` for the service
- Delete the service's images from the registry + garbage-collect
- `DELETE FROM deployments` in Postgres
- `redis-cli DEL "services:list"`

Does NOT:
- Delete the service itself — only its deployments.
- Restart the API server — Go metrics counters are in-memory, so
  they keep counting until the server restarts.
- Clear Prometheus — scraped history lives in the
  `mini-forge-prometheus` volume. Grafana will still show old data.
- Clear Grafana — dashboards live in the `mini-forge-grafana` volume.

## Full clean slate (all three layers)
```bash
./backend/scripts/reset.sh apple-tv apple-services-engineering
# Ctrl+C the API server, then restart it — counters reset to 0
go run ./cmd/server
# Only if you want Grafana history gone too:
podman rm -f prometheus
podman volume rm mini-forge-prometheus
./backend/scripts/setup-observability.sh
forge deploy apple-tv v1.0.0
```

## verify.sh — the 10 checks
1. API `/healthz`
2. API services list (with `X-Team: platform`)
3. API `/metrics`
4. Postgres `SELECT 1` (via `DATABASE_URL` from `backend/.env`)
5. Redis `ping`
6. Registry `/v2/_catalog`
7. K3s node Ready
8. K3s `apple-tv` pod Running
9. Prometheus `/-/healthy`
10. Grafana `/api/health`

All URLs default to `localhost` — the script runs on the VM.
`DATABASE_URL` is required; it fails loudly if `backend/.env` is missing it.

## Troubleshooting map
- `verify.sh` fails on API: is the server running? `go run ./cmd/server`
- Fails on Postgres/Redis: are they up? Check `podman ps`, and that
  `backend/.env` is sourced (verify.sh does this itself).
- Fails on registry: is the `registry` container running?
- Fails on K3s pod: `kubectl get pods -l app=apple-tv` — check the
  pod logs, and that the registry image exists.
- Fails on Prometheus/Grafana: did `setup-observability.sh` run?
  Check `podman ps` and `http://localhost:9090/targets`.
- Dashboard shows old data after a reset: expected — see above.
  Prometheus history is not reset by `reset.sh`.
- Deployments list order looks wrong after a reset + redeploy:
  see the queued-deploys skill — order is by semver version, not
  by ID or `deployed_at`, because parallel deploys race for IDs.
