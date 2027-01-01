"""Tools the LLM agent can call. Each one is a plain function
that talks to the Mini-Forge Go API over REST."""

import json
import os
from urllib.parse import quote

import requests
from dotenv import load_dotenv
from langchain_core.runnables import RunnableConfig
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
def get_deployments(name: str) -> str:
    """Show a service's ten most recent deployment attempts, newest first."""
    r = requests.get(
        f"{BASE}/api/v1/services/{quote(name, safe='')}/deployments",
        headers=HEADERS,
        timeout=10,
    )
    if not r.ok:
        return r.text
    # Tool messages carry text. Keep the rows as JSON so the bridge can
    # recover the same structured result for both empty and populated lists.
    rows = r.json()
    return json.dumps((rows or [])[:10])


@tool
def prepare_deployment(name: str = "", version: str = "", retry: bool = False) -> str:
    """Display a release form when the user asks to deploy or retry with missing details.

    Prefill only values the user provided. This tool performs no deployment.
    """
    return "Release form displayed. Wait for the user to review and submit the details."


@tool
def deploy_service(name: str, version: str) -> str:
    """Deploy a service version, e.g. deploy apple-tv v1.0.26.
    Version must be vX.Y.Z. This starts a real canary deploy."""

    return _submit_deploy(name, version, f"llm-agent-{name}-{version}")


@tool
def retry_deploy(name: str, version: str, config: RunnableConfig) -> str:
    """Start a fresh attempt for an explicitly requested retry of a service version (vX.Y.Z)."""
    # The checkpointed confirmation survives a lost response or a resumed tool call.
    confirmation_id = config["configurable"]["confirmation_id"]
    return _submit_deploy(name, version, f"llm-agent-retry-{confirmation_id}")


def _submit_deploy(name: str, version: str, key: str) -> str:
    headers = {**HEADERS, "Idempotency-Key": key}
    for attempt in range(2):
        try:
            r = requests.post(
                f"{BASE}/api/v1/services/{name}/deployments",
                headers=headers,
                json={"version": version, "deployed_by": "llm-agent"},
                timeout=10,
            )
            break
        except (requests.Timeout, requests.ConnectionError, requests.exceptions.ChunkedEncodingError):
            if attempt:
                return (
                    f"status=unknown: could not confirm submission of {name} {version}. "
                    "Check deployment history before requesting a new attempt."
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
