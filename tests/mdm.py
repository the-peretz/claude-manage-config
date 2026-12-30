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

    if os.name != "nt":
        def wrapper(action, root):
            return subprocess.run(["sh", "manage.sh", action, root, "test"], cwd=stage,
                                  umask=0o027, capture_output=True, text=True, timeout=120)

        def mode(path):
            return path.stat().st_mode & 0o777

        nested = Path(temp) / "new parent" / "managed"
        assert wrapper("install", nested).returncode == 0
        for directory in [nested.parent, nested, nested / ".claude", nested / ".claude/agents"]:
            assert mode(directory) == 0o755, (directory, oct(mode(directory)))
        assert mode(nested / "managed-settings.json") == 0o644
        assert wrapper("verify", nested).returncode == 0

        nested.chmod(0o750)
        for action in ["install", "verify"]:
            result = wrapper(action, nested)
            assert result.returncode != 0 and "chmod o+rx" in result.stderr, result
        assert mode(nested) == 0o750
        assert wrapper("uninstall", nested).returncode == 0
        assert not (nested / "managed-settings.json").exists()

        existing = Path(temp) / "existing"
        existing.mkdir()
        existing.chmod(0o750)
        result = wrapper("install", existing)
        assert result.returncode != 0 and "chmod o+rx" in result.stderr, result
        assert mode(existing) == 0o750 and not (existing / "managed-settings.json").exists()
