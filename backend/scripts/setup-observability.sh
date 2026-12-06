#!/usr/bin/env bash
# Mini Forge observability setup — Prometheus + Grafana, with volumes.
# Run from the mini-forge repo root. Safe to re-run: it recreates the
# containers but keeps the data in the named volumes.
set -euo pipefail

# Resolve the repo root from the script's own location, not the cwd.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$REPO_ROOT"

[ -f "backend/prometheus.yml" ] || {
  echo "error: backend/prometheus.yml not found in $REPO_ROOT" >&2
  exit 1
}

# Display URLs only — the browser runs on your Mac, not the VM.
# Computed at runtime, never hardcoded.
HOST_IP="${VM_HOST:-$(hostname -I | awk '{print $1}')}"
PROMETHEUS_PORT=9090
GRAFANA_PORT=3000

wait_for_health() {
  local name="$1" url="$2"
  for _ in $(seq 1 30); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      echo "$name is healthy."
      return 0
    fi
    sleep 1
  done
  echo "error: $name did not become healthy at $url" >&2
  return 1
}

start_container() {
  local name="$1" volume="$2" mount="$3" image="$4"
  shift 4
  podman run -d --name "$name" --network host \
    -v "$volume:$mount" "$@" "$image"
}

echo "== creating volumes (no-op if they exist) =="
podman volume create mini-forge-prometheus || true
podman volume create mini-forge-grafana || true

echo "== removing old containers (data stays in the volumes) =="
podman rm -f prometheus grafana 2>/dev/null || true

echo "== starting prometheus =="
start_container prometheus mini-forge-prometheus /prometheus \
  docker.io/prom/prometheus:latest \
  -v ./backend/prometheus.yml:/etc/prometheus/prometheus.yml

echo "== starting grafana =="
start_container grafana mini-forge-grafana /var/lib/grafana \
  docker.io/grafana/grafana:latest

echo "== waiting for health =="
wait_for_health "Prometheus" "http://localhost:$PROMETHEUS_PORT/-/healthy"
wait_for_health "Grafana" "http://localhost:$GRAFANA_PORT/api/health"

echo "== done =="
echo "Prometheus: http://$HOST_IP:$PROMETHEUS_PORT  (target localhost:8080)"
echo "Grafana:    http://$HOST_IP:$GRAFANA_PORT  (admin / admin on first login, then change it)"
echo "Next: deploy once to generate metrics, then run backend/scripts/setup-grafana-dashboard.sh"
