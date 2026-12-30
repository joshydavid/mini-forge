"""Tools the LLM agent can call. Each one is a plain function
that talks to the Mini-Forge Go API over REST."""

import os

import requests
from dotenv import load_dotenv
from langchain_core.tools import tool

load_dotenv()

BASE = os.getenv("MINI_FORGE_API", "http://localhost:8080")
HEADERS = {"X-Team": os.getenv("MINI_FORGE_TEAM", "platform")}


@tool
def get_services() -> str:
    """List all services with their latest version and status."""
    
    r = requests.get(f"{BASE}/api/v1/services", headers=HEADERS, timeout=10)
    return r.text


@tool
def get_service(name: str) -> str:
    """Get one service by name, e.g. apple-tv, with version and status."""

    r = requests.get(f"{BASE}/api/v1/services/{name}", headers=HEADERS, timeout=10)
    return r.text


@tool
def deploy_service(name: str, version: str) -> str:
    """Deploy a service version, e.g. deploy apple-tv v1.0.26.
    Version must be vX.Y.Z. This starts a real canary deploy."""

    headers = {
        **HEADERS,
        "Idempotency-Key": f"llm-agent-{name}-{version}",
    }
    r = requests.post(
        f"{BASE}/api/v1/services/{name}/deployments",
        headers=headers,
        json={"version": version, "deployed_by": "llm-agent"},
        timeout=10,
    )

    if r.headers.get("Idempotency-Replayed") == "true":
        return (
            f"status={r.json()['status']}: existing deployment of {name} {version}. "
            f"No new rollout started. API response: {r.text}"
        )

    if r.status_code == 202:
        return (
            f"status=queued: deploy of {name} {version} is queued, "
            "waiting for the current deployment to finish. "
            f"API response: {r.text}"
        )

    if r.status_code == 201:
        return (
            f"status=deploying: deploy of {name} {version} started. "
            f"API response: {r.text}"
        )

    return f"status=error http={r.status_code}: {r.text}"
