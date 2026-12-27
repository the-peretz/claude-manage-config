# Install and upgrade CMC

Run the installer from a trusted source checkout as your normal user. It supports macOS, Linux and Windows on x86-64 and ARM64. Use Python 3.12 or newer. Source builds also need Go 1.27.5 or a compatible patched toolchain, Node.js 22.12+ and npm. The build downloads dependencies and replaces the checkout's generated binaries, dashboard and npm dependencies.

## Install from source

From the repository root on macOS or Linux run

```sh
python3 scripts/install.py
```

In Windows PowerShell run

```powershell
py -3 scripts/install.py
```

The installer prints the active build ID and command directory. It leaves shell profiles, system settings, services and Claude policies alone. It never enrolls this machine. Keep the checkout for future management commands.

## Use a prebuilt package

With a trusted local ZIP from [the package builder](https://github.com/the-peretz/claude-manage-config/blob/main/scripts/package.py) and its adjacent `.zip.sha256` file, you only need Python. Choose the host package, for example

```sh
python3 scripts/install.py --archive dist/cmc-linux-amd64.zip
```

Windows users can run `py -3 scripts/install.py --archive dist/cmc-windows-amd64.zip`. Apple silicon uses `cmc-darwin-arm64.zip`. Use the architecture of your Python process.

For a **published** [GitHub release](https://github.com/the-peretz/claude-manage-config/releases) with matching ZIPs and checksums, replace the example tag with the actual tag. Draft releases and CI artifacts are unavailable through this command.

```sh
python3 scripts/install.py --release v1.2.3
```

Both modes verify the ZIP SHA-256, target and manifest file hashes before installation. A checksum obtained alongside a package protects against corruption. For independent verification pass `--sha256` with a trusted 64-digit hexadecimal ZIP digest in place of the sidecar. Only binaries, dashboard files and license notices are installed from a ZIP.

## Run the programs

Add the printed directory to your user PATH or invoke the launchers by their full paths. To try the commands in the current shell on macOS or Linux run

```sh
export PATH="$HOME/.claude-manage-config/bin:$PATH"
cmc validate examples/managed.yaml
```

In PowerShell run

```powershell
$env:Path = "$HOME\.claude-manage-config\bin;$env:Path"
cmc.cmd validate examples/managed.yaml
```

The launchers are `cmc`, `cmc-server` and `cmc-agent` with a `.cmd` suffix on Windows. Use `cmc-agent` for the `agent` executable in the [endpoint guide](agent.md). Keep privileged endpoint deployments separate from these user-writable tools.

For the first server start, set `CMC_PASSWORD` through your secret manager or a hidden prompt as described in the [README](https://github.com/the-peretz/claude-manage-config/blob/main/README.md). Run `cmc-server` and open [the dashboard](http://127.0.0.1:8080). Stop with Ctrl+C and remove the password variable after bootstrap. The launcher selects the active dashboard and defaults to SQLite at `~/.claude-manage-config/data/cmc.db`. Set `CMC_DATABASE` to an absolute path or PostgreSQL connection string to reuse an existing [database](server.md). Existing checkout databases and Compose volumes stay separate. An explicit `CMC_WEB` overrides the bundled dashboard.

## Upgrade, roll back or remove

Stop running CMC processes and back up your database before changing versions. From a checkout at the desired revision run

```sh
python3 scripts/install.py upgrade
```

This rebuilds the current checkout. To upgrade from a package, append the same `--archive` or `--release` options used for installation. On Windows replace `python3` with `py -3` throughout. Each distinct build stays in `~/.claude-manage-config/versions` under a content hash. Reinstalling identical files reuses the existing build.

```sh
python3 scripts/install.py rollback
```

Rollback swaps the active and previous builds after verifying the previous files. Running it twice switches back. It leaves database migrations and endpoint policies in place. Confirm schema compatibility or restore a compatible backup before restarting an older server.

```sh
python3 scripts/install.py uninstall
```

Uninstall checks managed files before deleting the launchers and recorded builds. It preserves additional files, the data directory and externally managed settings. Remove any PATH entry you added. If a launcher or managed file has changed, save your edits elsewhere and restore the recorded bytes before retrying. If installation was interrupted, confirm no installer is running before removing the empty `~/.claude-manage-config/.install-lock` directory. Preserve unrecognized build directories for inspection.

## Package manager distribution

The version tag workflow prepares a Homebrew formula for macOS and Linux and a Scoop manifest for Windows. Both use the six release ZIP checksums. They are draft assets for maintainer review. No public tap or bucket is required for the Python installation above.

After publishing the corresponding ZIPs, maintainers can place `claude-manage-config.rb` in the `Formula` directory of a trusted Homebrew tap or `claude-manage-config.json` in a Scoop bucket. Use a stable absolute `CMC_DATABASE` path outside the package directory. The formula sets the dashboard directory. With Scoop, set `$env:CMC_WEB = Join-Path (scoop prefix claude-manage-config) 'web\dist'` in PowerShell before starting the server. Manage upgrades through the same package manager used for installation.
