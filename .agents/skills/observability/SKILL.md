---
name: observability
description: Use when setting up Prometheus and Grafana for Mini Forge, checking /metrics and deployment counters, or troubleshooting missing or incorrect dashboard data.
---

# Observability skill — Mini Forge

## When to use
Prometheus / Grafana, /metrics, deploy counters, dashboard panels,
or when Grafana shows No data / wrong data.

## Stack
- Go API exposes `/metrics` (promhttp, outside auth mux, next to /healthz)
- Custom metrics in `backend/internal/metrics/metrics.go` (promauto):
  - `mini_forge_deployments_total{service,status}`
  - `mini_forge_deploy_duration_seconds{service}` (histogram, buckets 1,5,10,30,60,120)
  - `mini_forge_canary_promotions_total{service,result}` (promoted/deleted/not_started)
- Counters are in-memory in the Go process — they reset on server restart.
- Prometheus scrapes `localhost:8080` every 15s (`backend/prometheus.yml`).
  Never hardcode the VM IP in prometheus.yml — Prometheus runs with
  `--network host`, so localhost is the API.
- Grafana data source is Prometheus at `http://localhost:9090`.

## Setup (run on the VM, from repo root)
```bash
./backend/scripts/setup-observability.sh   # Prometheus + Grafana, with volumes
forge deploy apple-tv v1.0.0               # generate metrics
GRAFANA_PASS=<password> ./backend/scripts/setup-grafana-dashboard.sh
```

## Volumes — data survives recreates, not volume deletes
- `mini-forge-prometheus:/prometheus`, `mini-forge-grafana:/var/lib/grafana`
- `podman rm -f prometheus` deletes the container only, data stays.
- `podman volume rm mini-forge-prometheus` deletes the data. Only do
  this when you intentionally want a clean slate, and restart the API
  server first so the in-memory counters reset to 0 too.
- `reset.sh` clears Postgres/K8s/registry/Redis only — it does NOT
  clear Prometheus or the Go counters.

## Dashboard
- UID `mini-forge`, 3 stat panels on top (Total deployments,
  Total canary promotions, Avg deploy duration) + 3 timeseries below.
- Panels MUST have a Prometheus datasource. If a panel's data source
  is `-- Grafana --` with query type `Random Walk`, it is fake test
  data — the dashboard JSON had no `"datasource"` field. Fix by
  re-running `setup-grafana-dashboard.sh` (it creates the datasource
  and wires its UID into every panel).
- Dashboard script uses `curl -fsS`, not `curl -s` — a 401 must fail,
  not print "Dashboard created" falsely.
- Grafana admin password is NOT `admin` after first login — use
  `GRAFANA_PASS=<current password>`, or reset it:
  `podman exec grafana grafana-cli admin reset-admin-password admin`

## Troubleshooting
- Grafana "No data": Prometheus data was wiped (container recreated
  without a volume) or the server restarted (counters reset). Deploy
  once, wait 15s for a scrape, refresh.
- Target DOWN in Prometheus: check `http://localhost:9090/targets`.
  Prometheus must run with `--network host`; `localhost:8080` only
  works then.
- Deployments panel shows a wavy line / negative values: it is not
  querying `mini_forge_*` — check the panel query in Edit mode.
  Real counters are steps (0,1,2…), never negative, never continuous.
- `mini_forge_deployments_total` in Prometheus is the source of truth
  for whether metrics work. If that query returns a clean number,
  Prometheus is fine and the Grafana panel query is wrong.
