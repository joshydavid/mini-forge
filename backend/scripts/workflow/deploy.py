import contextlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import requests
from dotenv import dotenv_values

if sys.argv[1:] != ["--live"]:
    raise SystemExit(
        "Use scripts/workflow.sh --live to opt in to two real test deployments."
    )
os.environ["MINI_FORGE_API"] = "http://127.0.0.1:8080"
from mini_forge_llm.tools import deploy_service

env = dotenv_values(".env")
api = "http://127.0.0.1:8080/api/v1/services"
registry = env["MINI_FORGE_REGISTRY"]
team = "forge-e2e"
run = str(int(time.time()))
a, b = "forge-e2e-a", "forge-e2e-b"
session = requests.Session()
session.headers.update({"X-Team": team})


def require(ok, msg):
    if not ok:
        raise RuntimeError(msg)


def command(*args):
    return subprocess.check_output(args, timeout=60, text=True).strip()


def version(n):
    return "v1." + run + "." + str(n)


def submit(name, n, replay=False):
    v = version(n)
    r = session.post(
        api + "/" + name + "/deployments",
        json={"version": v, "deployed_by": team},
        headers={"Idempotency-Key": name + "-" + v},
        timeout=10,
    )
    require(r.status_code in (201, 202), r.text)
    require((r.headers.get("Idempotency-Replayed") == "true") == replay, "replay flag")
    d = r.json()
    print(name, v, d["id"], d["status"], "replay" if replay else "")
    return d


def rows(name):
    r = session.get(api + "/" + name + "/deployments", timeout=6)
    r.raise_for_status()
    return r.json()


def wait(name, d, want):
    last = None
    for _ in range(450):
        matches = [r for r in rows(name) if r["id"] == d["id"]]
        require(len(matches) == 1, "missing deployment")
        state = matches[0]["status"]
        if state != last:
            print(name, d["version"], state)
        last = state
        if state == want:
            return
        require(state in ("queued", "deploying"), "expected " + want + " got " + state)
        time.sleep(2)
    raise TimeoutError(name)


def snapshot(name):
    h = json.loads(command("helm", "status", name, "-o", "json"))
    require(h["info"]["status"] == "deployed", "bad helm status")
    return h["version"], h["config"]["tag"]


def verify(name, expected):
    rev, v = snapshot(name)
    require(v == version(expected), "wrong tag " + v)
    command("kubectl", "rollout", "status", "deployment/" + name, "--timeout=15s")
    actual = command(
        "kubectl",
        "get",
        "deployment",
        name,
        "-o",
        "jsonpath={.spec.template.spec.containers[0].image}",
    )
    require(actual == registry + "/" + team + "/" + name + ":" + v, actual)
    require(
        not command(
            "kubectl",
            "get",
            "deployment",
            name + "-canary",
            "--ignore-not-found",
            "-o",
            "name",
        ),
        "canary leaked",
    )
    print("Verified", name, "Helm revision", rev, "ready", v, "canary removed")
    return rev


def digest(name, n):
    r = requests.head(
        "http://" + registry + "/v2/" + team + "/" + name + "/manifests/" + version(n),
        headers={
            "Accept": "application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"
        },
        timeout=5,
    )
    r.raise_for_status()
    return r.headers["Docker-Content-Digest"]


usage = shutil.disk_usage(".")
require(
    usage.free > max(usage.total * 0.115, usage.total * 0.10 + 500_000_000),
    "insufficient disk headroom for live tests",
)
node = json.loads(command("kubectl", "get", "node", "vm", "-o", "json"))
conditions = {c["type"]: c["status"] for c in node["status"]["conditions"]}
require(
    conditions["DiskPressure"] == "False" and conditions["Ready"] == "True",
    "node unhealthy",
)
require(
    all(
        not item["status"].get("unavailableReplicas")
        for item in json.loads(command("kubectl", "get", "deploy", "-o", "json"))[
            "items"
        ]
    ),
    "unavailable deployment",
)
with tempfile.TemporaryDirectory() as tmp, contextlib.ExitStack() as stack:
    src = Path("scripts/workflow/probe.go")
    subprocess.run(
        ["go", "build", "-ldflags=-s -w", "-o", tmp + "/app", str(src)],
        env=dict(os.environ, CGO_ENABLED="0"),
        check=True,
    )
    for name in (a, b):
        path = Path("services") / name
        path.mkdir()
        stack.callback(path.rmdir)
        stack.callback((path / "app").unlink, missing_ok=True)
        stack.callback((path / "Dockerfile").unlink, missing_ok=True)
        shutil.copy(tmp + "/app", path / "app")
        (path / "Dockerfile").write_text(
            'FROM scratch\nCOPY app /app\nENTRYPOINT ["/app"]\n'
        )
        r = session.get(api + "/" + name, timeout=5)
        if r.status_code == 404:
            require(
                not command(
                    "helm",
                    "list",
                    "--all",
                    "--short",
                    "--filter",
                    "^" + name + "(-canary)?$",
                ),
                "name in use",
            )
            r = session.post(
                api,
                json={"name": name, "owner_team": team, "repo_url": "local://" + team},
                timeout=5,
            )
        r.raise_for_status()
        require(
            r.json()["owner_team"] == team
            and r.json()["repo_url"] == "local://" + team,
            "service collision",
        )
        require(
            not any(x["status"] in ("deploying", "queued") for x in rows(name)), "busy"
        )
    first = submit(a, 1)
    require(submit(a, 1, True)["id"] == first["id"], "duplicate")
    other = submit(b, 1)
    require(first["status"] == other["status"] == "deploying", "not concurrent")
    second = submit(a, 2)
    third = submit(a, 3)
    require(second["status"] == third["status"] == "queued", "not queued")
    require(submit(a, 2, True)["id"] == second["id"], "duplicate queued")
    wait(a, first, "healthy")
    wait(b, other, "healthy")
    wait(a, second, "healthy")
    wait(a, third, "healthy")
    require(
        [r["id"] for r in rows(a)[:3]] == [third["id"], second["id"], first["id"]],
        "unexpected history",
    )
    require(submit(a, 1, True)["id"] == first["id"], "duplicate completed")
    oldA = verify(a, 3)
    oldB = verify(b, 1)
    fingerprint = digest(a, 1)
    stable = submit(a, 4)
    canary = submit(b, 5)
    wait(a, stable, "rolled_back")
    wait(b, canary, "failed")
    require(verify(a, 3) == oldA + 2, "expected rollback revision")
    require(verify(b, 1) == oldB, "canary changed stable")
    # Allow the optional browser observer to see the terminal state before tag reuse.
    time.sleep(10)
    reply = deploy_service.invoke({"name": a, "version": version(1)})
    require("status=deploying" in reply, reply)
    latest = rows(a)[0]
    require(
        latest["deployed_by"] == "llm-agent" and latest["version"] == version(1),
        "missing Ask Forge row",
    )
    wait(a, latest, "healthy")
    reply = deploy_service.invoke({"name": a, "version": version(1)})
    require("status=healthy" in reply and "No new rollout" in reply, reply)
    print("Ask Forge tool deployed and replayed", latest["id"])
    verify(a, 1)
    require(digest(a, 1) == fingerprint, "digest changed")
    print("PASS live workflow", run)
