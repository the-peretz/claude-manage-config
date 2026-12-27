"""Verify managed agent discovery offline with a disposable Linux Claude Code client."""

import base64
import json
import platform
import subprocess as sp
import tarfile
import tempfile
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
        return sp.run(args, cwd=d, timeout=kw.pop("timeout", 45), check=True, **kw)

    run("unzip", "-q", str(root / "dist" / f"cmc-{host}-{arch}.zip"))
    run("docker", "image", "inspect", "golang:1.27.5", stdout=sp.DEVNULL)
    run("./bin/cmc", "validate", "examples/managed.yaml")
    run("./bin/agent", "keygen", "-private", "secret.key", "-public", "pub")
    (d / "examples/managed.yaml").write_text(
        (d / "examples/managed.yaml")
        .read_text()
        .replace("name: review", "name: cmc-isolated-review")
        .replace("Review changes", "Unique CMC verification agent")
    )
    bundle = run(
        "./bin/cmc",
        "package",
        "examples/managed.yaml",
        "--workspace",
        "test",
        "--target",
        "linux",
        "--key",
        "secret.key",
        "--sequence",
        "1",
        capture_output=True,
    )
    managed = d / "managed"
    for rel, data in json.loads(bundle.stdout)["manifest"]["files"].items():
        path = managed / rel
        if not path.resolve().is_relative_to(managed):
            raise ValueError("invalid asset path")
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(base64.b64decode(data))
    machine = run(
        "docker",
        "info",
        "--format",
        "{{.Architecture}}",
        capture_output=True,
        text=True,
    ).stdout.strip()
    linux_arch = {
        "aarch64": "arm64",
        "arm64": "arm64",
        "x86_64": "x64",
        "amd64": "x64",
    }[machine]
    pkg = run(
        "npm",
        "pack",
        "--ignore-scripts",
        "--silent",
        "--fetch-retries=0",
        f"@anthropic-ai/claude-code-linux-{linux_arch}@2.1.358",
        capture_output=True,
        text=True,
        timeout=90,
    )
    with tarfile.open(d / pkg.stdout.strip()) as archive:
        member = next(m for m in archive if m.name.endswith("/claude") and m.isfile())
        (d / "claude").write_bytes(archive.extractfile(member).read())
    (d / "claude").chmod(0o755)
    req = (
        json.dumps(
            {
                "type": "control_request",
                "request_id": "test",
                "request": {"subtype": "initialize"},
            }
        )
        + "\n"
    )
    args = [
        "docker",
        "run",
        "--rm",
        "--network",
        "none",
        "--memory",
        "2g",
        "--cpus",
        "2",
        "--cap-drop",
        "ALL",
        "--user",
        "10001:10001",
        "--read-only",
        "--tmpfs",
        "/tmp:rw,mode=1777",
        "-e",
        "HOME=/tmp",
        "-e",
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
        "-e",
        "DISABLE_AUTOUPDATER=1",
        "-v",
        str(d / "claude") + ":/client:ro",
        "-v",
        str(managed) + ":/etc/claude-code:ro",
        "-w",
        "/tmp",
        "-i",
        "golang:1.27.5",
        "timeout",
        "25",
        "/client",
        "-p",
        "--input-format",
        "stream-json",
        "--output-format",
        "stream-json",
        "--verbose",
        "--strict-mcp-config",
    ]
    (d / "empty").mkdir()
    for enabled in [False, True]:
        cmd = [
            arg.replace(str(managed) + ":", str(d / "empty") + ":")
            if not enabled
            else arg
            for arg in args
        ]
        r = sp.run(
            cmd,
            cwd=d,
            timeout=40,
            input=req,
            capture_output=True,
            text=True,
            check=True,
        )
        msgs = [json.loads(line) for line in r.stdout.splitlines()]
        init = next(
            x["response"]["response"]
            for x in msgs
            if x.get("type") == "control_response"
        )
        agents = [a for a in init["agents"] if a["name"] == "cmc-isolated-review"]
        assert bool(agents) == enabled
        if enabled:
            assert agents[0]["description"] == "Unique CMC verification agent"
        print(
            "Claude Code",
            init.get("claude_code_version"),
            "managed",
            enabled,
            "matching agents",
            len(agents),
        )
