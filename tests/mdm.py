"""Smoke test the packaged MDM wrappers without a vendor account."""
import os
from pathlib import Path
import platform
import shutil
import subprocess
import tempfile

repo = Path(__file__).resolve().parents[1]
target = {"Darwin": "macos", "Linux": "linux", "Windows": "windows"}[platform.system()]
suffix = ".exe" if os.name == "nt" else ""
with tempfile.TemporaryDirectory() as temp:
    stage = Path(temp) / "CMC package"
    shutil.copytree(repo / "deploy/mdm", stage)
    managed = Path(temp) / "Managed files"

    def run(*args, cwd=stage, stdout=None):
        subprocess.run(list(args), check=True, cwd=cwd, stdout=stdout, timeout=120)

    for cmd in ("cli", "agent"):
        run("go", "build", "-p", "1", "-o", stage / (cmd + suffix), "./cmd/" + cmd, cwd=repo)
    run(stage / ("agent" + suffix), "keygen", "-private", "../signing.key",
        "-public", "signing.pub")
    with (stage / "release.json").open("wb") as output:
        run(stage / ("cli" + suffix), "package", repo / "examples/managed.yaml",
            "--target", target, "--workspace", "test", "--sequence", "1",
            "--key", "../signing.key", stdout=output)
    for action in ["install", "verify", "uninstall"]:
        if os.name == "nt":
            run("pwsh", "-NoProfile", "-File", "Manage.ps1", action, managed, "test")
        elif target == "macos":
            run("sh", "jamf.sh", "/", "machine", "user", stage, action, managed, "test")
        else:
            run("sh", "manage.sh", action, managed, "test")
    assert not (managed / "managed-settings.json").exists()
