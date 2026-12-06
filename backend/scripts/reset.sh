#!/bin/bash
set -e

# Usage: ./backend/scripts/reset.sh [service-name] [team]
#   Defaults: service=apple-tv, team=apple-services-engineering
#   Use "all" as service to wipe every service
#   Reads DATABASE_URL + MINI_FORGE_REGISTRY from backend/.env

SERVICE="${1:-apple-tv}"
TEAM="${2:-apple-services-engineering}"

if [ -f "$(dirname "$0")/../.env" ]; then
  set -a
  source "$(dirname "$0")/../.env"
  set +a
fi

DB_URL="${DATABASE_URL:?DATABASE_URL is not set in backend/.env}"

echo "Resetting $SERVICE ($TEAM)..."
read -p "This deletes K3s pods, all registry tags, + deployment history for $SERVICE. Continue? [y/N] " confirm
[ "$confirm" != "y" ] && [ "$confirm" != "Y" ] && echo "Aborted." && exit 0

# 1. Delete K3s deployment + pods (helm uninstall removes both)
echo "Deleting K3s deployment..."
helm uninstall "$SERVICE" 2>/dev/null || true
helm uninstall "$SERVICE-canary" 2>/dev/null || true
kubectl delete deployment "$SERVICE" --ignore-not-found=true
kubectl delete deployment "$SERVICE-canary" --ignore-not-found=true

# 2. Delete registry images
echo "Deleting registry images..."
if [ "$SERVICE" = "all" ]; then
  podman exec registry rm -rf /var/lib/registry/docker/registry/v2/repositories/*
else
  podman exec registry rm -rf "/var/lib/registry/docker/registry/v2/repositories/$TEAM/$SERVICE"
fi
podman exec registry registry garbage-collect /etc/docker/registry/config.yml || true
podman restart registry

# 3. Delete deployment history in Postgres
echo "Deleting deployment history..."
if [ "$SERVICE" = "all" ]; then
  psql "$DB_URL" -c "DELETE FROM deployments;"
else
  psql "$DB_URL" -c "DELETE FROM deployments WHERE service_id = (SELECT id FROM services WHERE name = '$SERVICE');"
fi

# 4. Clear Redis cache
echo "Clearing Redis cache..."
redis-cli DEL "services:list" || true

echo ""
echo "Done. $SERVICE is clean — no pods, no registry tags, no deployment history."
echo "Next: forge deploy $SERVICE v1.0.0"
echo "Note: restart the API server to reset the in-memory metrics counters."