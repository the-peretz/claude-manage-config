"""Verify packaged server metrics against a disposable OTLP collector."""

import json
import os
import platform
import secrets
import socket
import subprocess as sp
import tempfile
import time
import urllib.request
from pathlib import Path

if not __debug__:
    raise RuntimeError("Enable assertions for integration tests")
root = Path(__file__).resolve().parents[1]

host = platform.system().lower()
arch = {"arm64": "arm64", "aarch64": "arm64", "x86_64": "amd64"}[
    platform.machine().lower()
]
if host not in ("darwin", "linux"):
    raise SystemExit("Requires a Unix host")
with tempfile.TemporaryDirectory(dir=root / "dist") as temp:
    d = Path(temp)

    def run(*args, **kw):
        return sp.run(args, cwd=d, timeout=kw.pop("timeout", 30), check=True, **kw)

    run("unzip", "-q", str(root / "dist" / f"cmc-{host}-{arch}.zip"))
    (d / "collector.yaml").write_text("""receivers:
  otlp:
    protocols:
      http:
        endpoint: 0.0.0.0:4318
exporters:
  debug:
    verbosity: detailed
service:
  pipelines:
    metrics:
      receivers: [otlp]
      exporters: [debug]
""")
    collector = run(
        "docker",
        "run",
        "--rm",
        "--cpus",
        "1",
        "--memory",
        "384m",
        "-d",
        "-p",
        "127.0.0.1::4318",
        "-v",
        str(d / "collector.yaml") + ":/collector.yaml:ro",
        "otel/opentelemetry-collector:0.145.0",
        "--config=/collector.yaml",
        text=True,
        stdout=sp.PIPE,
        timeout=120,
    ).stdout.strip()
    print("Disposable collector", collector, flush=True)
    try:
        port = (
            run("docker", "port", collector, "4318/tcp", capture_output=True, text=True)
            .stdout.strip()
            .split(":")[-1]
        )
        env = {k: v for k, v in os.environ.items() if not k.startswith("CMC_")}
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            addr = "127.0.0.1:" + str(sock.getsockname()[1])
        env.update(
            CMC_ADDR=addr,
            CMC_PASSWORD=secrets.token_hex(16),
            CMC_OTLP_METRICS_URL="http://127.0.0.1:" + port + "/v1/metrics",
        )
        with sp.Popen(["./bin/cmc-server"], env=env, cwd=d) as server:
            try:
                print("Disposable server", server.pid, flush=True)
                time.sleep(2)
                if server.poll() is not None:
                    raise RuntimeError("startup failed")
                token = ""

                def api(route, **kw):
                    req = urllib.request.Request(
                        "http://" + addr + "/api/" + route,
                        data=json.dumps(kw).encode() if kw else None,
                        headers={
                            "Content-Type": "application/json",
                            "Authorization": "Bearer " + token,
                        },
                    )
                    with urllib.request.urlopen(req, timeout=5) as response:
                        return json.load(response)

                token = api("login", username="admin", password=env["CMC_PASSWORD"])[
                    "token"
                ]
                draft = api(
                    "drafts",
                    target="linux",
                    yaml=(d / "examples/managed.yaml").read_text(),
                    **api("version"),
                )
                api("approve", id=draft["candidate"]["id"], version=draft["version"])
                time.sleep(2)
                r = run("docker", "logs", collector, text=True, capture_output=True)
                logs = r.stdout + r.stderr
                assert all(v in logs for v in ["cmc.events", "draft", "approve"])
                assert all(
                    v not in logs
                    for v in [token, env["CMC_PASSWORD"], "demo.txt", "Review changes"]
                )
                print("Packaged server and OTLP collector passed")
            finally:
                if server.poll() is None:
                    server.terminate()
                    server.wait(timeout=6)
    finally:
        run("docker", "stop", "-t", "3", collector)
