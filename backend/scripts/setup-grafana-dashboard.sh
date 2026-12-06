#!/bin/bash
# Mini Forge Grafana dashboard.
# Creates the Prometheus data source (if missing) and the Mini Forge
# dashboard with stat panels on top and timeseries panels below.
# Run from the mini-forge repo root (or backend/).
# Requires: GRAFANA_PASS set to your current Grafana admin password.
# All URLs default to localhost — this script runs on the VM, and
# Grafana/Prometheus both run with --network host.
set -euo pipefail

GRAFANA_URL="${GRAFANA_URL:-http://localhost:3000}"
PROMETHEUS_URL="${PROMETHEUS_URL:-http://localhost:9090}"
GRAFANA_USER="${GRAFANA_USER:-admin}"
GRAFANA_PASS="${GRAFANA_PASS:-admin}"

grafana() {
  curl -fsS -u "$GRAFANA_USER:$GRAFANA_PASS" "$@"
}

echo "== creating Prometheus data source =="
grafana -X POST "$GRAFANA_URL/api/datasources" \
  -H "Content-Type: application/json" \
  -d "{\"name\": \"Prometheus\", \"type\": \"prometheus\", \"access\": \"proxy\", \"url\": \"$PROMETHEUS_URL\", \"isDefault\": true}" \
  || echo "(data source may already exist, continuing)"

DS_UID=$(grafana "$GRAFANA_URL/api/datasources/name/Prometheus" \
  | python3 -c "import sys, json; print(json.load(sys.stdin)['uid'])")
echo "Prometheus data source UID: $DS_UID"

echo "== creating dashboard =="
# Build the dashboard JSON in Python so there is no escaped-JSON-in-bash.
# Panels are defined once, in one place, as data — not as six copies
# of the same datasource block.
DS_UID="$DS_UID" python3 - <<'PY' > /tmp/mini-forge-dashboard.json
import json, os

uid = os.environ["DS_UID"]
ds = {"type": "prometheus", "uid": uid}
avg_duration = (
    "rate(mini_forge_deploy_duration_seconds_sum[5m])"
    " / rate(mini_forge_deploy_duration_seconds_count[5m])"
)
stat_opts = {
    "reduceOptions": {"values": False, "calcs": ["lastNotNull"]},
    "orientation": "auto", "textMode": "auto", "colorMode": "value",
    "graphMode": "none", "justifyMode": "auto",
}

def stat(pid, title, expr, x, unit=None):
    return {
        "id": pid, "title": title, "type": "stat", "datasource": ds,
        "gridPos": {"h": 4, "w": 8, "x": x, "y": 0},
        "targets": [{"datasource": ds, "expr": expr, "refId": "A"}],
        "fieldConfig": {"defaults": {"unit": unit} if unit else {}, "overrides": []},
        "options": stat_opts,
    }

def series(pid, title, expr, x, y, w=12, unit=None):
    return {
        "id": pid, "title": title, "type": "timeseries", "datasource": ds,
        "gridPos": {"h": 8, "w": w, "x": x, "y": y},
        "targets": [{"datasource": ds, "expr": expr, "refId": "A"}],
        "fieldConfig": {"defaults": {"unit": unit} if unit else {}, "overrides": []},
    }

dashboard = {
    "dashboard": {
        "title": "Mini Forge",
        "uid": "mini-forge",
        "tags": ["mini-forge"],
        "timezone": "browser",
        "panels": [
            stat(4, "Total deployments", "sum(mini_forge_deployments_total)", 0),
            stat(5, "Total canary promotions", "sum(mini_forge_canary_promotions_total)", 8),
            stat(6, "Avg deploy duration", avg_duration, 16, unit="s"),
            series(1, "Deployments", "mini_forge_deployments_total", 0, 4),
            series(2, "Canary promotions", "mini_forge_canary_promotions_total", 12, 4),
            series(3, "Avg deploy duration (s)", avg_duration, 0, 12, w=24, unit="s"),
        ],
    },
    "overwrite": True,
}
print(json.dumps(dashboard))
PY

grafana -X POST "$GRAFANA_URL/api/dashboards/db" \
  -H "Content-Type: application/json" \
  -d @/tmp/mini-forge-dashboard.json

echo ""
echo "Dashboard created: $GRAFANA_URL/d/mini-forge/mini-forge"
