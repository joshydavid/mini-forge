import json
import pathlib
import subprocess
import tempfile
import time

import requests
from websockets.sync.client import connect

url = "http://127.0.0.1:5173/dashboard"
profile_root = pathlib.Path.home() / "snap/chromium/common"
with tempfile.TemporaryDirectory(
    dir=profile_root if profile_root.exists() else None, ignore_cleanup_errors=True
) as profile:
    p = subprocess.Popen(
        [
            "chromium",
            "--headless",
            "--disable-background-networking",
            "--no-first-run",
            "--disable-gpu",
            "--disable-extensions",
            "--remote-debugging-port=0",
            "--user-data-dir=" + profile,
            url,
        ],
        stderr=subprocess.DEVNULL,
    )
    try:
        portfile = pathlib.Path(profile) / "DevToolsActivePort"
        for _ in range(80):
            if portfile.exists():
                break
            if p.poll() != None:
                raise RuntimeError("Chromium exited")
            time.sleep(0.25)
        port = portfile.read_text().splitlines()[0]
        pages = requests.get(
            "http://127.0.0.1:" + port + "/json/list", timeout=5
        ).json()
        page = next(t for t in pages if t["type"] == "page")
        with connect(page["webSocketDebuggerUrl"], open_timeout=8) as ws:

            def evaluate(expr):
                ws.send(
                    json.dumps(
                        {
                            "id": 1,
                            "method": "Runtime.evaluate",
                            "params": {"expression": expr, "returnByValue": True},
                        }
                    )
                )
                while True:
                    data = json.loads(ws.recv(timeout=8))
                    if data.get("id") == 1:
                        return data["result"]["result"].get("value")

            for _ in range(60):
                if evaluate('document.body.innerText.includes("forge-e2e-a")'):
                    break
                time.sleep(0.5)
            else:
                raise RuntimeError("Dashboard failed to load test service")
            evaluate(
                'Array.from(document.querySelectorAll("button")).find(el=>el.innerText.includes("forge-e2e-a")).click()'
            )
            prev = None
            for _ in range(210):
                text = evaluate("document.body.innerText")
                summary = evaluate(
                    'Array.from(document.querySelectorAll("button")).filter(el=>el.innerText.includes("forge-e2e-")).map(el=>el.innerText.split("\\n").slice(0,2).join(" "))'
                )
                if prev != summary:
                    print(summary)
                    prev = summary
                if "The previous release was restored and verified" in text:
                    print("PASS recovered status in dashboard")
                    break

                time.sleep(2)
            else:
                raise RuntimeError("Rollback message not seen")
    finally:
        p.terminate()
        p.wait(timeout=10)
