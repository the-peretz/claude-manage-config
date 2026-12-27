"""Generate Homebrew and Scoop metadata from a complete tagged build."""
import hashlib
import json
from pathlib import Path
import re
import sys


def generate(tag):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?", tag):
        raise SystemExit("Expected a version tag such as v1.2.3")
    dist = Path("dist")
    homepage = "https://github.com/the-peretz/claude-manage-config"
    version = tag[1:]

    def package(target):
        path = dist / f"cmc-{target}.zip"
        with path.open("rb") as f:
            digest = hashlib.file_digest(f, "sha256").hexdigest()
        if path.with_suffix(".zip.sha256").read_text().strip() != f"{digest}  {path.name}":
            raise SystemExit(f"Checksum mismatch for {path.name}")
        return f"{homepage}/releases/download/{tag}/{path.name}", digest

    description = "Review and distribute Claude Code policies"
    formula = f'''class ClaudeManageConfig < Formula
  desc "{description}"
  homepage "{homepage}"
  version "{version}"
  license "Apache-2.0"
'''
    for system, os_name in [("macos", "darwin"), ("linux", "linux")]:
        formula += f"\n  on_{system} do\n"
        for cpu, arch in [("arm", "arm64"), ("intel", "amd64")]:
            url, digest = package(f"{os_name}-{arch}")
            formula += f'''    on_{cpu} do
      url "{url}"
      sha256 "{digest}"
    end
'''
        formula += "  end\n"
    formula += '''
  def install
    bin.install "bin/cmc", "bin/agent" => "cmc-agent"
    libexec.install "bin/cmc-server", "web", "THIRD_PARTY_NOTICES.txt"
    (bin/"cmc-server").write_env_script libexec/"cmc-server", CMC_WEB: libexec/"web/dist"
  end
end
'''
    scoop = dict(version=version, description=description, homepage=homepage,
                 license="Apache-2.0", architecture={},
                 bin=["bin\\cmc.exe", ["bin\\agent.exe", "cmc-agent"], "bin\\cmc-server.exe"],
                 notes="Set CMC_WEB to $dir\\web\\dist before starting cmc-server. Use an absolute CMC_DATABASE path outside the install directory.")
    for key, arch in [("64bit", "amd64"), ("arm64", "arm64")]:
        url, digest = package(f"windows-{arch}")
        scoop["architecture"][key] = {"url": url, "hash": digest}
    (dist / "claude-manage-config.rb").write_text(formula, encoding="utf-8")
    (dist / "claude-manage-config.json").write_text(json.dumps(scoop, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    generate(sys.argv[1])
