# Claude Manage Config v0.1.0-beta.2

Use this prerelease on disposable machines with sample policies. You can preview YAML locally, review changes in a self-hosted dashboard and evaluate signed policy delivery. An independent security audit is still outstanding.

## Before upgrading

**Stop all server replicas and back up the database and matching keys before starting beta.2.** Startup applies schema migration 2, even with notifications disabled. Beta.1 cannot read the upgraded database. Deploy the dashboard and server together. Before downgrading, cancel or drain scheduled work, disable notification routes and reconcile device sequences. Restore a compatible backup and keys together. Replaying a queue can repeat messages.

## Changes since beta.1

- Import and export YAML, preview policy changes and download signed packages from release history.
- Manage workspace accounts and roles, search the audit trail and follow deployment events in the dashboard.
- Target departments and groups with reviewed device lists. Schedule assignments using UTC maintenance windows. Offline devices can install later.
- Route events to Slack, Teams Workflows and webhooks. Delivery starts disabled and requires operator-provisioned destinations.
- Review current assignment evidence and download sensitive, unsigned PDF reports as an administrator.

## Download and verify

Choose a ZIP and its matching `.zip.sha256` file from the [release assets](https://github.com/the-peretz/claude-manage-config/releases/tag/v0.1.0-beta.2).

| Platform | x86-64 | ARM64 |
| --- | --- | --- |
| macOS | `cmc-darwin-amd64.zip` | `cmc-darwin-arm64.zip` |
| Linux | `cmc-linux-amd64.zip` | `cmc-linux-arm64.zip` |
| Windows | `cmc-windows-amd64.zip` | `cmc-windows-arm64.zip` |

In the download directory, substitute your filename in the command for your system.

```sh
# macOS
shasum -a 256 -c cmc-darwin-arm64.zip.sha256
# Linux
sha256sum -c cmc-linux-amd64.zip.sha256
```

In Windows PowerShell run

```powershell
$zip = 'cmc-windows-amd64.zip'
$expected = ((Get-Content "$zip.sha256" -Raw) -split '\s+')[0]
if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $expected) { throw 'Checksum mismatch' }
```

Stop if verification fails. A checksum from the same release detects corruption. Confirm the digest through an independent trusted channel to check authenticity.

## Try a local preview

Extract the verified ZIP into an empty folder. From that folder run

```sh
./bin/cmc validate examples/managed.yaml
./bin/cmc render examples/managed.yaml --target linux
```

Use `.\bin\cmc.exe` on Windows. These commands leave machine settings unchanged. See the [installation guide](https://github.com/the-peretz/claude-manage-config/blob/v0.1.0-beta.2/docs/installation.md) for Homebrew, Scoop, the Python installer and dashboard setup.

## Limitations and signing

- This build skipped test suites, release smoke tests and live integration checks. Native installation, upgrades, identity providers and MDM delivery remain unverified for this beta. Device reports confirm file installation only. Claude Code enforcement depends on the client version. Cowork is unverified.
- Windows and macOS binaries are unsigned. macOS builds are also unnotarized. Your OS may block execution. Keep platform protections enabled. Signing requires a trusted Windows code signing certificate and access to its private key, or an Apple Developer ID Application certificate and private key plus Apple notarization credentials for macOS.
- Policy delivery requires a separate signing key and a trusted public key provisioned on endpoints. Protect signing keys outside the checkout and keep privileged agent files under administrator control.

## Roll back

Stop the server and back up the database and signing material before upgrading. Keep the prior binaries and dashboard together. For a ZIP install, switch back to the previous extracted folder. For the Python installer, run `python3 scripts/install.py rollback` if a previous build exists. For package managers, reinstall the previous trusted package if available. Restore a compatible database backup before restarting if the schema changed. Reverting the server leaves endpoint policies in place. Deliver a higher-numbered signed recovery package to revert deployed changes.
