"""Rehearse SQLite upgrade and rollback from a Git snapshot, not a release."""
from contextlib import contextmanager
import json
import os
from pathlib import Path
import platform
import secrets
import shutil
import socket
import subprocess
import tempfile
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
SNAPSHOT = "3a08f8003a5186c6e6b7179fc207724d26e3dbe4"
TARGET = {"Darwin": "macos", "Linux": "linux", "Windows": "windows"}[platform.system()]
ENV = {k: v for k, v in os.environ.items() if not k.startswith("CMC_")}
ENV.update(GOMAXPROCS="2", GOWORK="off")


def build(source, command, output):
    subprocess.run(["go", "build", "-p", "1", "-o", output, "./cmd/" + command],
                   cwd=source, env=ENV, check=True, timeout=180)
    return output


@contextmanager
def server(binary, data, password, bootstrap=False):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        host = sock.getsockname()
    addr = "127.0.0.1:%d" % host[1]
    env = dict(ENV, CMC_ADDR=addr, CMC_SIGNING_KEY="signing.key")
    if bootstrap:
        env["CMC_PASSWORD"] = password
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    token = ""

    def api(route, **fields):
        req = urllib.request.Request("http://" + addr + "/api/" + route,
                                     data=json.dumps(fields).encode() if fields else None,
                                     headers={"Content-Type": "application/json",
                                              "Authorization": "Bearer " + token})
        with opener.open(req, timeout=5) as response:
            return response.read() if route.startswith("package?") else json.load(response)

    with subprocess.Popen([binary], cwd=data, env=env) as child:
        try:
            print("Disposable server", binary.name, child.pid, flush=True)
            deadline = time.monotonic() + 15
            while child.poll() is None:
                try:
                    with socket.create_connection(host, timeout=1):
                        break
                except OSError:
                    if time.monotonic() >= deadline:
                        raise TimeoutError("server startup timed out")
                    time.sleep(0.1)
            else:
                raise RuntimeError("server exited during startup")
            token = api("login", username="admin", password=password)["token"]
            yield api
        finally:
            # Only signal our unreaped child, whose PID cannot be reused.
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    if child.poll() is None:
                        child.kill()
                    child.wait(timeout=5)


def approve(api, policy):
    draft = api("drafts", yaml=policy, target=TARGET, **api("version"))
    revision = draft["candidate"]["id"]
    api("approve", id=revision, version=draft["version"])
    active = api("state")["active"]
    if active["id"] != revision or active["status"] != "approved":
        raise AssertionError("wrong active revision")
    package = api("package?id=" + revision)
    manifest = json.loads(package)["manifest"]
    if manifest["id"] != revision or manifest["sequence"] != active["sequence"]:
        raise AssertionError("package does not match revision")
    return active, package


def check_history(api, *releases):
    state = api("state")
    if state["history"] != [r for r, _ in releases] or state["active"] != releases[-1][0]:
        raise AssertionError("release history or active revision changed")
    for revision, package in releases:
        if api("package?id=" + revision["id"]) != package:
            raise AssertionError("signed bytes changed")


def rehearse(temp):
    source = temp / "snapshot"
    source.mkdir()
    archive = temp / "previous.tar"
    subprocess.run(["git", "archive", "--output", archive, SNAPSHOT],
                   cwd=ROOT, check=True, timeout=30)
    subprocess.run(["tar", "-xf", archive], cwd=source, check=True, timeout=30)
    suffix = ".exe" if os.name == "nt" else ""
    previous = build(source, "server", temp / ("previous" + suffix))
    current = build(ROOT, "server", temp / ("current" + suffix))
    agent = build(ROOT, "agent", temp / ("agent" + suffix))
    live = temp / "live"
    live.mkdir()
    public = temp / "trusted.pub"
    subprocess.run([agent, "keygen", "-private", live / "signing.key", "-public", public],
                   cwd=temp, env=ENV, check=True, timeout=10)
    password = secrets.token_hex(24)
    policy = (source / "examples/managed.yaml").read_text()
    with server(previous, live, password, bootstrap=True) as api:
        original = approve(api, policy)
        check_history(api, original)

    # Cold copy includes the SQLite database, any sidecars and the private key.
    backup = shutil.copytree(live, temp / "backup")
    with server(current, live, password) as api:
        check_history(api, original)
        updated = approve(api, policy.replace("demo.txt", "updated.txt"))
        check_history(api, original, updated)
        if updated[0]["sequence"] != original[0]["sequence"] + 1:
            raise AssertionError("release sequence interrupted")

    restored = shutil.copytree(backup, temp / "restored")
    with server(previous, restored, password) as api:
        check_history(api, original)
        # Reconcile the missing sequence in isolation before exposing the server.
        replay = approve(api, updated[0]["yaml"])
        rollback = approve(api, policy)
        check_history(api, original, replay, rollback)
        if rollback[0]["sequence"] <= updated[0]["sequence"]:
            raise AssertionError("rollback must be newer than every exposed release")

    # Authenticate both upgrade paths against the original public key.
    for name, path in (("upgraded", (original, updated, rollback)), ("restored", (original, rollback))):
        managed = temp / ("managed-" + name)
        managed.mkdir()
        for _, package in path:
            (temp / "release.json").write_bytes(package)
            subprocess.run([agent, "install", "-workspace", "local", "-root", managed,
                            "-public", public, "-bundle", "release.json"],
                           cwd=temp, env=ENV, check=True, timeout=15)
        if (managed / "managed-settings.json").read_bytes() != original[0]["rendered"].encode():
            raise AssertionError("recovered settings differ from original")


if __name__ == "__main__":
    scratch = ROOT / ".superpowers"
    scratch.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=scratch) as directory:
        rehearse(Path(directory))
    print("SQLite upgrade and restore from snapshot 3a08f80 passed")
