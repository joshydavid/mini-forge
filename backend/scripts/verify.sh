#!/bin/bash
# Usage: ./backend/scripts/verify.sh
#   Checks every Mini Forge piece and reports OK / FAIL.
#   Runs on the VM — all service URLs default to localhost.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# Load backend/.env if present (DATABASE_URL, MINI_FORGE_URL, ...).
if [ -f "$REPO_ROOT/backend/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  source "$REPO_ROOT/backend/.env"
  set +a
fi

API_URL="${MINI_FORGE_URL:-http://localhost:8080}"
REGISTRY="${MINI_FORGE_REGISTRY:-localhost:5000}"
PROMETHEUS_URL="${PROMETHEUS_URL:-http://localhost:9090}"
GRAFANA_URL="${GRAFANA_URL:-http://localhost:3000}"
DB_URL="${DATABASE_URL:?DATABASE_URL is not set in backend/.env}"

PASS=0
FAIL=0

check() {
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then
    echo "✓ $name"; PASS=$((PASS + 1))
  else
    echo "✗ $name"; FAIL=$((FAIL + 1))
  fi
}

check_url() {
  check "$1" curl -fsS "$2"
}

echo "Mini Forge — verify"
echo "—————————"

# API
check_url "API healthz ($API_URL/healthz)" "$API_URL/healthz"
check "API services list (X-Team: platform)" \
  curl -fsS -H "X-Team: platform" "$API_URL/api/v1/services"

# Metrics
check_url "API /metrics" "$API_URL/metrics"

# Postgres + Redis
check "Postgres (DATABASE_URL)" psql "$DB_URL" -c "SELECT 1;"
check "Redis ping" redis-cli ping

# Registry
check_url "Registry catalog ($REGISTRY/v2/_catalog)" "http://$REGISTRY/v2/_catalog"

# K3s
check "K3s node Ready" \
  bash -c 'kubectl get nodes --no-headers | grep -q " Ready"'
check "K3s apple-tv pod Running" \
  bash -c 'kubectl get pods -l app=apple-tv --no-headers 2>/dev/null | grep -q "Running"'

# Prometheus + Grafana
check_url "Prometheus ($PROMETHEUS_URL/-/healthy)" "$PROMETHEUS_URL/-/healthy"
check_url "Grafana ($GRAFANA_URL/api/health)" "$GRAFANA_URL/api/health"

echo "—————————"
echo "$PASS passed, $FAIL failed"
[ "$FAIL" -gt 0 ] && exit 1
exit 0
