#!/usr/bin/env bash
# VM-only operational checks. Run with --help for prerequisites and side effects.
set -euo pipefail
cd "$(dirname "$0")/.."
export PYTHONPATH="$PWD/llm/src"
python=llm/.venv/bin/python
case "${1:-}" in
  -h|--help)
    cat <<'HELP'
Run on the Mini Forge VM with the API running and the assistant environment
installed (cd backend/llm && uv sync --frozen). Run from the repository root.

backend/scripts/workflow.sh [service ...]
    Run isolated checks, then inspect the local stack and idle services
    (default apple-tv). No deployments or database writes.
backend/scripts/workflow.sh --live
    Run real deployments on the current K3s cluster. Creates forge-e2e-a
    and forge-e2e-b, intentionally fails readiness on those services, checks
    recovery and invokes the Ask Forge tool without contacting a model.
    Leaves both test releases, registry tags and history for inspection.
backend/scripts/workflow.sh --watch
    Optional browser check. Run in another terminal during the failure
    stage of --live with Chromium and Vite running on localhost:5173.
HELP
    exit 0 ;;
  --live) mode=deploy ;;
  --watch) mode=dashboard ;;
  -*) echo "Unknown option. Use --help." >&2; exit 2 ;;
  *) mode=verify ;;
esac
if [[ ! -x "$python" ]]; then
  echo "Missing backend/llm/.venv. Run uv sync --frozen from backend/llm." >&2
  exit 1
fi
if [[ "$mode" == deploy ]]; then
  # Keep compilation off the VM's root filesystem during the live rollout.
  cache=$(mktemp -d /dev/shm/forge-live.XXXXXXXX)
  export GOCACHE="$cache"
  trap 'rm -rf -- "$cache"' EXIT
fi
"$python" -u "scripts/workflow/$mode.py" "$@"
