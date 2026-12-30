"""Install a native CMC build for the current user. Requires Python 3.12+."""

import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
import tempfile
import urllib.request
import zipfile


SOURCE = Path(__file__).resolve().parents[1]
HOME = Path.home() / ".claude-manage-config"
VERSIONS = HOME / "versions"
ACTIVE = HOME / "active"
WINDOWS = os.name == "nt"
COMMANDS = {"cmc": "cmc", "cmc-agent": "agent", "cmc-server": "cmc-server"}
BINARIES = {f"bin/{name}" + (".exe" if WINDOWS else "") for name in COMMANDS.values()}
REQUIRED = BINARIES | {"web/dist/index.html", "LICENSE"}
RELEASES = "https://github.com/the-peretz/claude-manage-config/releases/download"
LIMIT = 256 * 1024 * 1024


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def target():
    system = platform.system().lower()
    machine = platform.machine().lower()
    arch = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}
    require(system in ("darwin", "linux", "windows") and machine in arch, "Unsupported host")
    return f"{system}-{arch[machine]}"


def plain(path):
    require(not path.is_symlink() and not path.is_junction(), f"Refusing link at {path}")
    return path


def payload(name):
    return name in REQUIRED or name == "THIRD_PARTY_NOTICES.txt" or bool(
        re.fullmatch(r"web/dist/assets/[a-zA-Z0-9_-]+\.(js|css)", name)
    )


def source_files():
    system, arch = target().split("-")
    env = dict(os.environ, GOOS=system, GOARCH=arch)
    subprocess.run([sys.executable, SOURCE / "scripts/build.py"], cwd=SOURCE,
                   env=env, check=True, timeout=2400)
    names = REQUIRED | {
        path.relative_to(SOURCE).as_posix()
        for path in (SOURCE / "web/dist").rglob("*") if plain(path).is_file()
    }
    require(all(map(payload, names)), "Unexpected web build layout")
    return {name: plain(SOURCE / name).read_bytes() for name in names}


def download(url, limit):
    with urllib.request.urlopen(url, timeout=45) as response:
        require(response.url.startswith("https://"), "Expected HTTPS release")
        data = response.read(limit + 1)
    require(len(data) <= limit, "Oversized release download")
    return data


def archive_files(args):
    expected = args.sha256
    if args.release is not None:
        require(re.fullmatch(r"v[0-9]+(?:\.[0-9]+){2}(?:-[\w.-]+)?", args.release),
                "Expected a release tag such as v1.2.3")
        name = f"cmc-{target()}.zip"
        url = f"{RELEASES}/{args.release}/{name}"
        if not expected:
            expected = download(url + ".sha256", 1024).decode().strip().removesuffix("  " + name)
        data = download(url, LIMIT)
    else:
        path = args.archive
        if not expected:
            expected = Path(str(path) + ".sha256").read_text().strip().removesuffix("  " + path.name)
        require(path.stat().st_size <= LIMIT, "Oversized archive")
        data = path.read_bytes()
    require(digest(data) == expected.lower(), "Archive SHA-256 mismatch")
    files = {}
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        names = z.namelist()
        require(len(set(names)) == len(names) and "manifest.json" in names, "Invalid ZIP entries")
        require(sum(info.file_size for info in z.infolist()) <= LIMIT, "Oversized ZIP contents")
        manifest = json.loads(z.read("manifest.json"))
        require(isinstance(manifest, dict) and manifest.get("target") == target(), "Wrong platform")
        checks = manifest.get("files")
        require(isinstance(checks, dict) and set(checks) == set(names) - {"manifest.json"},
                "Incomplete ZIP manifest")
        for name, checksum in checks.items():
            content = z.read(name)
            require(digest(content) == checksum, f"Checksum mismatch for {name}")
            if payload(name):
                files[name] = content
            elif name.startswith("web/dist/"):
                raise ValueError("Unexpected web distribution layout")
    return files


def launchers():
    for command, binary in COMMANDS.items():
        if WINDOWS:
            script = """@echo off
setlocal DisableDelayedExpansion
set "CMC_VERSION="
set /p "CMC_VERSION="<"%~dp0..\\active" || exit /b 1
set "CMC_DIR=%~dp0..\\versions\\%CMC_VERSION%"
"""
            if command == "cmc-server":
                script += """if not defined CMC_WEB set "CMC_WEB=%CMC_DIR%\\web\\dist"
if not defined CMC_DATABASE set "CMC_DATABASE=%~dp0..\\data\\cmc.db"
"""
            script += f'"%CMC_DIR%\\bin\\{binary}.exe" %*\nexit /b %errorlevel%\n'
            yield HOME / "bin" / (command + ".cmd"), script.replace("\n", "\r\n").encode()
        else:
            script = """#!/bin/sh
set -eu
root="$HOME/.claude-manage-config"
IFS= read -r version < "$root/active"
dir="$root/versions/$version"
"""
            if command == "cmc-server":
                script += """export CMC_WEB="${CMC_WEB:-$dir/web/dist}"
export CMC_DATABASE="${CMC_DATABASE:-$root/data/cmc.db}"
"""
            script += f'exec "$dir/bin/{binary}" "$@"\n'
            yield HOME / "bin" / command, script.encode()


def check_launchers():
    for path, data in launchers():
        if plain(path).exists():
            require(path.read_bytes() == data, f"Preserving changed launcher at {path}")


def activate(history):
    check_launchers()
    for path, data in launchers():
        if not path.exists():
            with path.open("xb") as out:
                out.write(data)
            path.chmod(0o700)
    with tempfile.TemporaryDirectory(dir=HOME) as temp:
        pointer = Path(temp) / "active"
        pointer.write_bytes(("\n".join(history) + "\n").encode())
        pointer.replace(ACTIVE)
    print(f"Active build {history[0]}\nCommand directory {HOME / 'bin'}")


def verify(version):
    directory = plain(VERSIONS / version)
    receipt = plain(directory / "receipt.json").read_bytes()
    require(digest(receipt) == version, f"Changed receipt at {directory}")
    checks = json.loads(receipt)
    require(isinstance(checks, dict) and REQUIRED <= checks.keys(), "Invalid receipt")
    for name, checksum in checks.items():
        require(payload(name), "Unexpected receipt entry")
        path = directory
        for component in name.split("/"):
            path = plain(path / component)
        require(digest(path.read_bytes()) == checksum, f"Preserving changed file at {path}")
    return checks


def install(files, history):
    require(REQUIRED <= files.keys() and all(files.values()), "Incomplete installation")
    receipt = json.dumps({k: digest(v) for k, v in files.items()}, sort_keys=True).encode()
    version = digest(receipt)
    destination = plain(VERSIONS / version)
    if destination.exists():
        require(version in history, f"Unmanaged directory at {destination}")
        verify(version)
    else:
        with tempfile.TemporaryDirectory(dir=VERSIONS) as temp:
            for name, data in files.items():
                path = Path(temp) / name
                path.parent.mkdir(parents=True, exist_ok=True)
                with path.open("xb") as out:
                    out.write(data)
                path.chmod(0o700 if name in BINARIES else 0o600)
            (Path(temp) / "receipt.json").write_bytes(receipt)
            Path(temp).rename(destination)
    activate([version] + [item for item in history if item != version])


def uninstall(history):
    receipts = {version: verify(version) for version in history}
    for path, _ in launchers():
        path.unlink(missing_ok=True)
    for version, checks in receipts.items():
        directory = VERSIONS / version
        for name in checks:
            (directory / name).unlink()
        (directory / "receipt.json").unlink()
        for subdir in ("web/dist/assets", "web/dist", "web", "bin", "."):
            path = plain(directory / subdir)
            if path.is_dir() and not any(path.iterdir()):
                path.rmdir()
    ACTIVE.unlink()
    print(f"Removed CMC programs. Data and additional files remain under {HOME}")


def run(args):
    history = ACTIVE.read_bytes().decode().splitlines() if plain(ACTIVE).exists() else []
    require(len(set(history)) == len(history) and all(
        re.fullmatch("[0-9a-f]{64}", item) for item in history
    ), "Invalid installation history")
    check_launchers()
    if args.action == "uninstall":
        require(history, "No active installation")
        uninstall(history)
    elif args.action == "rollback":
        require(len(history) > 1, "No previous installation")
        verify(history[1])
        activate([history[1], history[0], *history[2:]])
    else:
        files = archive_files(args) if args.archive or args.release is not None else source_files()
        install(files, history)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", nargs="?", default="install",
                        choices=("install", "upgrade", "rollback", "uninstall"))
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--archive", type=Path, help="Local package ZIP")
    group.add_argument("--release", help="Published GitHub release tag")
    parser.add_argument("--sha256", help="Trusted ZIP digest instead of its .sha256 sidecar")
    args = parser.parse_args()
    if args.sha256 is not None and (not (args.archive or args.release) or
                                    not re.fullmatch("[0-9a-fA-F]{64}", args.sha256)):
        parser.error("--sha256 needs a package and a 64-digit hex digest")
    if args.action in ("rollback", "uninstall") and (args.archive or args.release):
        parser.error("This action does not accept a package")
    require(sys.version_info >= (3, 12), "Use Python 3.12 or newer")
    require(WINDOWS or os.geteuid() != 0, "Run as your normal user, without sudo")
    for path in (HOME, HOME / "bin", VERSIONS, HOME / "data"):
        plain(path).mkdir(mode=0o700, exist_ok=True)
    # mkdir leaves the mode of an existing directory unchanged.
    if not WINDOWS:
        for path in (HOME, HOME / "data"):
            path.chmod(0o700)
    lock = HOME / ".install-lock"
    lock.mkdir(mode=0o700)
    try:
        run(args)
    finally:
        lock.rmdir()


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.SubprocessError, zipfile.BadZipFile) as error:
        sys.exit(f"CMC installer failed: {error}")
