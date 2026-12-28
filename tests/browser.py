"""Run after npm ci and npm run build in web. Requires Chrome and Go."""
import os
import pathlib
import secrets
import socket
import subprocess
import tempfile
import time

root = pathlib.Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory(dir=root) as tmp:
    binary = pathlib.Path(tmp, "server")
    subprocess.run(["go", "build", "-p", "1", "-o", binary, "./cmd/server"],
                   cwd=root, check=True, timeout=180)
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:%d" % listener.getsockname()[1]
    env = {k: v for k, v in os.environ.items() if not k.startswith("CMC_")}
    env.update(CMC_ADDR=addr, CMC_TEST_URL="http://" + addr,
               CMC_PASSWORD=secrets.token_hex(24), CMC_DATABASE=tmp + "/test.db")
    with subprocess.Popen([binary], cwd=root, env=env) as server:
        try:
            print("Testing disposable server", server.pid, flush=True)
            time.sleep(1)
            if server.poll() is not None:
                raise RuntimeError("Server did not start")
            subprocess.run(["npm", "test"], cwd=root / "web", env=env,
                           check=True, timeout=240)
        finally:
            if server.poll() is None:
                server.terminate()
                server.wait(timeout=10)
