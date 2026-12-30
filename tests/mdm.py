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

    def manage(action):
        if os.name == "nt":
            run("pwsh", "-NoProfile", "-File", "Manage.ps1", action, managed, "test")
        elif target == "macos":
            run("sh", "jamf.sh", "/", "machine", "user", stage, action, managed, "test")
        else:
            run("sh", "manage.sh", action, managed, "test")

    for action in ["install", "verify", "uninstall"]:
        manage(action)
    assert not (managed / "managed-settings.json").exists()

    # Replace the signing key while the record is still signed with the old one.
    manage("install")
    (stage / "signing.pub").rename(stage / "previous.pub")
    run(stage / ("agent" + suffix), "keygen", "-private", "../new.key",
        "-public", "signing.pub")
    manage("verify")
    with (stage / "release.json").open("wb") as output:
        run(stage / ("cli" + suffix), "package", repo / "examples/managed.yaml",
            "--target", target, "--workspace", "test", "--sequence", "2",
            "--key", "../new.key", stdout=output)
    manage("install")
    (stage / "previous.pub").unlink()
    manage("verify")
    manage("uninstall")
    assert not (managed / "managed-settings.json").exists()
