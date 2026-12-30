"""Build allowlisted ZIPs from tracked source and a freshly compiled dashboard."""

import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
import time
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
os.chdir(root)
env = dict(os.environ, GOMAXPROCS="2", CGO_ENABLED="0", GOWORK="off", GOFLAGS="-p=1")


def output(*args):
    return subprocess.check_output(args, env=env, text=True, timeout=180).strip()


def licenses(name, directory):
    matches = sorted(
        p
        for p in directory.iterdir()
        if p.is_file() and p.name.upper().startswith(("LICENSE", "NOTICE", "COPYING"))
    )
    if not matches:
        raise RuntimeError(f"No license text for {name}")
    return "".join(
        f"\n=== {name} / {p.name} ===\n\n" + p.read_text(encoding="utf-8") + "\n"
        for p in matches
    )


def notices():
    modules = output(
        "go",
        "list",
        "-deps",
        "-f",
        "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}",
        "./cmd/...",
    )
    result = licenses(
        output("go", "env", "GOVERSION"), Path(output("go", "env", "GOROOT"))
    )
    for entry in sorted(set(modules.splitlines())):
        if entry:
            name, version, directory = entry.split(" ", 2)
            result += licenses(name + " " + version, Path(directory))
    packages = json.loads(Path("web/package-lock.json").read_text())["packages"]
    for path, pkg in sorted(packages.items()):
        if path and not pkg.get("dev"):
            result += licenses(
                path.removeprefix("node_modules/") + " " + pkg["version"],
                Path("web", path),
            )
            # Pako distributes the zlib notice in source headers only.
            if path == "node_modules/pako":
                source = Path("web", path, "lib/zlib/deflate.js").read_text(encoding="utf-8")
                start = source.index("// (C)")
                end = source.index("\n\n", start)
                notice = source[start:end]
                if "This notice may not be removed" not in notice:
                    raise RuntimeError("Review the bundled pako zlib license")
                result += "\n=== pako / zlib ===\n\n" + notice + "\n"
    return result.encode()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def commit_time():
    """Date of the checked-out commit in UTC, within the range ZIP can record."""
    moment = time.gmtime(int(output("git", "log", "-1", "--format=%ct")))
    return min(max(tuple(moment[:6]), (1980, 1, 1, 0, 0, 0)), (2107, 12, 31, 23, 59, 58))


def build(target, *, run_tests=True):
    system, arch = target.split("-")
    env.update(GOOS=system, GOARCH=arch)
    files = {}
    tracked = output(
        "git",
        "ls-files",
        "--",
        "LICENSE",
        "README.md",
        "SECURITY.md",
        "CONTRIBUTING.md",
        "docs/*.md",
        "docs/release-review.png",
        "examples/*.yaml",
        "schemas/*.json",
        "deploy/mdm/Manage.ps1",
        "deploy/mdm/README.md",
        "deploy/mdm/jamf.sh",
        "deploy/mdm/manage.sh",
    ).splitlines()
    for name in tracked:
        if name.startswith("docs/superpowers/"):
            continue
        if Path(name).is_symlink() or Path(name).suffix not in (
            "",
            ".md",
            ".yaml",
            ".json",
            ".sh",
            ".ps1",
            ".png",
        ):
            raise ValueError(name)
        files[name] = Path(name).read_bytes()
    for path in Path("web/dist").rglob("*"):
        if path.is_file():
            if path.is_symlink() or path.suffix not in {".html", ".js", ".css"}:
                raise ValueError(path)
            files[path.as_posix()] = path.read_bytes()
    files["THIRD_PARTY_NOTICES.txt"] = notices()
    with tempfile.TemporaryDirectory(dir="dist") as tmp:
        for src, cmd in (("cli", "cmc"), ("server", "cmc-server"), ("agent", "agent")):
            dest = Path(tmp) / (cmd + (".exe" if system == "windows" else ""))
            subprocess.run(
                [
                    "go",
                    "build",
                    "-trimpath",
                    "-buildvcs=false",
                    "-o",
                    dest,
                    "./cmd/" + src,
                ],
                env=env,
                check=True,
                timeout=480,
            )
            files["bin/" + dest.name] = dest.read_bytes()
    metadata = dict(
        target=target,
        revision=output("git", "rev-parse", "HEAD"),
        files={name: digest(data) for name, data in files.items()},
    )
    files["manifest.json"] = (
        json.dumps(metadata, indent=2, sort_keys=True) + "\n"
    ).encode()
    dest = Path("dist", "cmc-" + target + ".zip")
    modified = commit_time()
    with zipfile.ZipFile(dest, "w") as archive:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name, modified)
            info.create_system = 3
            info.external_attr = (
                0o100755
                if name.startswith("bin/") or name.endswith(".sh")
                else 0o100644
            ) << 16
            archive.writestr(
                info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=5
            )
    dest.with_suffix(".zip.sha256").write_bytes(
        f"{digest(dest.read_bytes())}  {dest.name}\n".encode()
    )
    if run_tests:
        subprocess.run(
            [sys.executable, "tests/release.py", str(dest)], timeout=45, check=True
        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "targets", nargs="*", help="OS-architecture pairs, defaults to this host"
    )
    parser.add_argument(
        "--build-only", action="store_true", help="Skip tests/release.py for each ZIP"
    )
    args = parser.parse_args()
    targets = args.targets or [
        output("go", "env", "GOHOSTOS") + "-" + output("go", "env", "GOHOSTARCH")
    ]
    if output("git", "status", "--porcelain", "--untracked-files=normal"):
        raise SystemExit("Package a clean Git checkout")
    npm = "npm.cmd" if os.name == "nt" else "npm"
    subprocess.run(
        [npm, "ci", "--no-audit", "--no-fund"], cwd="web", check=True, timeout=240
    )
    subprocess.run([npm, "run", "build"], cwd="web", check=True, timeout=180)
    Path("dist").mkdir(exist_ok=True)
    for target in targets:
        if target not in {
            s + "-" + a
            for s in ("darwin", "linux", "windows")
            for a in ("amd64", "arm64")
        }:
            raise SystemExit("Unsupported target")
        build(target, run_tests=not args.build_only)
