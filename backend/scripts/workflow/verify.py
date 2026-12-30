import json
import os
import re
import subprocess
import sys
from unittest.mock import patch
from urllib.parse import unquote, urlparse

import requests
from dotenv import dotenv_values

failed = []


def run(*args):
    return subprocess.check_output(args, timeout=150, text=True).strip()


def check(label, fn):
    try:
        detail = fn()
        print("PASS", label, detail or "")
    except (
        ValueError,
        RuntimeError,
        KeyError,
        IndexError,
        OSError,
        subprocess.SubprocessError,
    ) as error:
        failed.append(label)
        print("FAIL", label, str(error))


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def chat():
    from mini_forge_llm.tools import deploy_service

    with patch("mini_forge_llm.tools.requests.post") as post:
        r = post.return_value
        for state in (
            "healthy",
            "queued",
            "deploying",
            "failed",
            "rolled_back",
            "rollback_failed",
        ):
            r.headers = {"Idempotency-Replayed": "true"}
            r.status_code = 202 if state == "queued" else 201
            r.json.return_value = {"status": state}
            reply = deploy_service.invoke({"name": "checkout", "version": "v1.0.0"})
            require("No new rollout" in reply and "status=" + state in reply, state)


config = dotenv_values(".env")
u = urlparse(config["DATABASE_URL"])


def db(sql):
    require(u.hostname in ("localhost", "127.0.0.1", "::1"), "expected local DB")
    env = dict(
        os.environ,
        PGHOST=u.hostname,
        PGPORT=str(u.port or 5432),
        PGDATABASE=u.path[1:],
        PGUSER=unquote(u.username),
        PGPASSWORD=unquote(u.password or ""),
        PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=5s",
        PGCONNECT_TIMEOUT="3",
    )
    return subprocess.check_output(
        ["psql", "-XAt", "-v", "ON_ERROR_STOP=1", "-c", sql],
        env=env,
        text=True,
        timeout=10,
    ).strip()


def schema():
    rule = db(
        "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='deployments'::regclass AND conname='deployments_status_check' AND convalidated"
    )
    require(
        all(
            "'" + s + "'" in rule
            for s in (
                "rollback_failed",
                "rolled_back",
                "queued",
                "deploying",
                "healthy",
                "failed",
            )
        ),
        "rollback constraint missing",
    )


def stable(service):
    require(re.fullmatch("[a-z0-9][a-z0-9-]*", service), "invalid service")
    row = db(
        f"SELECT version FROM deployments JOIN services s ON s.id=service_id WHERE s.name='{service}' AND status='healthy' ORDER BY deployments.id DESC LIMIT 1"
    )
    history = json.loads(run("helm", "history", service, "-o", "json"))
    require(history[-1]["status"] == "deployed", "Helm release not deployed")
    values = json.loads(run("helm", "get", "values", service, "-o", "json"))
    image, tag = values["image"], values["tag"]
    check(
        service + " PostgreSQL history",
        lambda: require(row == tag, f"last healthy DB version {row!r}, Helm {tag}"),
    )
    registry = config.get("MINI_FORGE_REGISTRY") or "localhost:5000"
    require(image.startswith(registry + "/"), "unexpected registry")
    repo = image.split("/", 1)[1]

    def registry_check():
        tags = requests.get(
            f"http://{registry}/v2/{repo}/tags/list", timeout=5, allow_redirects=False
        )
        tags.raise_for_status()
        require(tag in (tags.json()["tags"] or []), "missing registry tag")

    check(service + " registry tag", registry_check)
    run("kubectl", "rollout", "status", "deployment/" + service, "--timeout=10s")
    actual = run(
        "kubectl",
        "get",
        "deployment",
        service,
        "-o",
        "jsonpath={.spec.template.spec.containers[0].image}",
    )
    require(actual == image + ":" + tag, "Kubernetes image mismatch")
    require(
        not run(
            "kubectl",
            "get",
            "deployment",
            service + "-canary",
            "--ignore-not-found",
            "-o",
            "name",
        ),
        "canary still present",
    )
    return f"{tag}, revision {history[-1]['revision']}, ready, no canary"


print("Phase 2: isolated checks")
check(
    "deployment workflow",
    lambda: run(
        "go",
        "test",
        "-race",
        "-count=3",
        "./internal/deployer",
        "./internal/handlers",
        "./internal/store",
        "./cli/cmd",
    ),
)
check("Ask Forge replay responses", chat)
check(
    "dashboard types",
    lambda: run(
        "bun",
        "../frontend/node_modules/typescript/bin/tsc",
        "-b",
        "../frontend/tsconfig.json",
    ),
)
print("Phase 3: read-only checks on idle services")
check("rollback schema", schema)
for service in sys.argv[1:] or ["apple-tv"]:
    check(service, lambda service=service: stable(service))


def http_check(path):
    requests.get(
        config["MINI_FORGE_URL"] + path, headers={"X-Team": "platform"}, timeout=6
    ).raise_for_status()


for path in ["/healthz", "/api/v1/services", "/metrics"]:
    check(path, lambda path=path: http_check(path))
check("Redis", lambda: require(run("redis-cli", "ping") == "PONG", "not ready"))
check(
    "K3s",
    lambda: run("kubectl", "wait", "--for=condition=Ready", "node/vm", "--timeout=10s"),
)
check(
    "disk pressure",
    lambda: run(
        "kubectl",
        "wait",
        "--for=condition=DiskPressure=false",
        "node/vm",
        "--timeout=10s",
    ),
)
print("Failed groups:", failed)
sys.exit(bool(failed))
