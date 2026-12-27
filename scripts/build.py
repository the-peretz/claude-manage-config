"""Build the dashboard and native executables from a source checkout."""
import os
from pathlib import Path
import subprocess


root = Path(__file__).resolve().parents[1]
web = root / "web"
npm = "npm.cmd" if os.name == "nt" else "npm"
env = dict(os.environ, GOMAXPROCS="2", CGO_ENABLED="0")

subprocess.run([npm, "ci", "--no-audit", "--no-fund"], cwd=web, env=env,
               check=True, timeout=300)
subprocess.run([npm, "run", "build"], cwd=web, env=env, check=True, timeout=180)

output = root / "bin"
output.mkdir(exist_ok=True)
suffix = ".exe" if os.name == "nt" else ""
for command, name in (("cli", "cmc"), ("server", "cmc-server"), ("agent", "agent")):
    subprocess.run(["go", "build", "-p", "1", "-trimpath", "-o", output / (name + suffix),
                    "./cmd/" + command], cwd=root, env=env, check=True, timeout=600)
