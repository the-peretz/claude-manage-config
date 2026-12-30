"""Verify a local build archive without touching installed settings."""

import hashlib
import json
import sys
import zipfile
from pathlib import Path

if not __debug__:
    raise RuntimeError("Release checks require Python assertions")

archive = Path(sys.argv[1])
digest = hashlib.sha256(archive.read_bytes()).hexdigest()
assert archive.with_suffix(".zip.sha256").read_text() == f"{digest}  {archive.name}\n"
with zipfile.ZipFile(archive) as z:
    assert z.testzip() is None
    # One commit date for every entry, not the ZIP default of 1980.
    dates = {info.date_time for info in z.infolist()}
    assert len(dates) == 1 and min(dates) > (1980, 1, 1, 0, 0, 0)
    names = z.namelist()
    assert len(set(names)) == len(names)
    assert all(".." not in Path(n).parts and not n.startswith("/") for n in names)
    assert all(not n.endswith((".key", ".db", ".env", ".pem")) for n in names)
    suffix = ".exe" if "windows" in archive.name else ""
    for name in ("cmc", "agent", "cmc-server"):
        assert z.getinfo("bin/" + name + suffix).file_size > 100000
    for name in (
        "web/dist/index.html",
        "README.md",
        "LICENSE",
        "SECURITY.md",
        "examples/managed.yaml",
        "docs/verification.md",
        "docs/release-review.png",
        "schemas/policy.json",
    ):
        assert z.getinfo(name).file_size > 0
    manifest = json.loads(z.read("manifest.json"))
    for path, checksum in manifest["files"].items():
        assert hashlib.sha256(z.read(path)).hexdigest() == checksum
    assert set(manifest["files"]) == set(names) - {"manifest.json"}
    notices = z.read("THIRD_PARTY_NOTICES.txt").decode()
    for name in (
        "github.com/crewjam/saml",
        "modernc.org/sqlite",
        "react-dom",
        "lucide-react",
    ):
        assert name in notices
    print(archive.name, len(names), "entries verified")
