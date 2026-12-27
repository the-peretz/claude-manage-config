"""Exercise a real server and agent on one host using a disposable managed root."""
import json
import os
from pathlib import Path
import platform
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.request

root = Path(__file__).resolve().parents[1]
target = {"Darwin": "macos", "Linux": "linux", "Windows": "windows"}[platform.system()]
suffix = ".exe" if os.name == "nt" else ""
with tempfile.TemporaryDirectory() as temp:
    path = Path(temp)
    env = {k: v for k, v in os.environ.items() if not k.startswith("CMC_")}
    for name in ("agent", "server"):
        subprocess.run(["go", "build", "-p", "1", "-o", path / (name + suffix),
                        "./cmd/" + name], cwd=root, timeout=180, check=True)
    agent = str(path / ("agent" + suffix))
    server = str(path / ("server" + suffix))
    subprocess.run([agent, "keygen", "-private", "key", "-public", "pub"],
                   cwd=path, timeout=10, check=True)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    env.update(CMC_ADDR=addr, CMC_PASSWORD=secrets.token_hex(20), CMC_SIGNING_KEY="key")
    token = ""

    def api(route, **fields):
        req = urllib.request.Request("http://" + addr + "/api/" + route,
                                     data=json.dumps(fields).encode() if fields else None,
                                     headers={"Content-Type": "application/json",
                                              "Authorization": "Bearer " + token})
        with urllib.request.urlopen(req, timeout=5) as response:
            return json.load(response)

    with subprocess.Popen([server], env=env, cwd=path) as process:
        try:
            print("Disposable server", process.pid, flush=True)
            time.sleep(1)
            if process.poll() is not None:
                raise RuntimeError("startup failed")
            token = api("login", username="admin", password=env["CMC_PASSWORD"])["token"]
            env["CMC_DEVICE_TOKEN"] = api("enroll", id="sample", target=target,
                                          **api("version"))["token"]
            rollout = {"stages": [{"devices": ["sample"], "windowSeconds": 1,
                                   "minSuccess": 100}]}
            draft = api("drafts", yaml=(root / "examples/managed.yaml").read_text(),
                        target=target, rollout=rollout, **api("version"))
            api("approve", id=draft["candidate"]["id"], version=draft["version"])
            managed = path / "managed"
            managed.mkdir()
            settings = managed / "managed-settings.json"
            settings.write_text("{}")

            def invoke(action, *extra):
                subprocess.run([agent, action, "-workspace", "local", "-root", managed,
                                "-public", "pub", *extra], cwd=path, check=True,
                               env=env, timeout=20)

            invoke("poll", "-server", "http://" + addr)
            invoke("verify")
            assert "permissions" in json.loads(settings.read_text())
            assert api("state")["devices"][0]["status"] == "verified"
            assets = list((managed / ".claude/agents").glob("*.md"))
            assert assets
            for name, content in draft["candidate"]["assets"].items():
                assert (managed / name).read_bytes() == content.encode()
            invoke("uninstall")
            assert not any(asset.exists() for asset in assets)
            assert settings.read_text() == "{}"
        finally:
            if process.poll() is None:
                process.terminate()
                process.wait(timeout=10)
