---
layout: default
title: Deploy Claude Code policies with MDM
---

# Deploy Claude Code policies with MDM

Use an existing device manager to deliver a signed policy to macOS, Windows or Linux. **CMC beta.2 supports script-based deployment.** Your manager distributes files, selects devices, schedules execution and collects results. The wrappers call the CMC executable once. They create no service, enroll no devices and make no vendor API calls.

## Choose a delivery model

| You need | Use |
| --- | --- |
| Jamf, Intune, JumpCloud or another tool to own targeting and timing | Use the signed package workflow below. Track results in the device manager. |
| CMC groups, staged assignments, maintenance windows, drift reports or compliance PDFs | Use MDM to provision the executable and trusted key, then [enroll each device](agent.md#enrolled-operation) and supervise the agent. Give each device its own token through a secret manager. |

Choose one writer for each managed directory. An offline package can be installed outside a CMC assignment window. Anyone able to deliver it to a matching workspace and platform can target devices beyond the reviewed cohort. Restrict distribution in your manager. Offline installs send no reports to CMC.

## What has been checked

| Path | Evidence for beta.2 |
| --- | --- |
| Generic shell on macOS | Local signed deployment on Apple silicon passed. |
| Jamf Pro on macOS | The policy script passed locally with simulated Jamf arguments. A Jamf tenant was not involved. |
| Intune on Windows | The detection example accepted the expected receipt and rejected an older one using PowerShell on macOS with local paths. The Windows wrapper passed a syntax check. Windows execution and Intune delivery remain unverified. |
| JumpCloud Commands | Uses the shell or PowerShell wrapper. Vendor delivery remains unverified. |
| Generic shell on Linux | Packaged for x86-64 and ARM64. A [previous Linux ARM64 check](verification.md) predates beta.2. |

On 30 December 2026 the release ZIPs for all six targets were checked for the native executable and wrappers. Both local macOS runs used temporary directories, synthetic keys and the packaged ARM64 binaries. They covered install, verify, upgrade, wrong-workspace and downgrade rejection, drift detection, repair and restoration of an original file. These checks establish file behavior only. Pilot on an enrolled device before expanding scope.

## Prepare one pilot

1. Download the correct [beta.2 ZIP and checksum](beta.md#download-and-verify). Verify the archive and extract it. The ZIP contains the tools. You supply your own signed policy. Windows and macOS binaries are unsigned and macOS builds are unnotarized. Follow your organization's software approval process.
2. [Set up signing](agent.md) and approve a policy for the pilot OS. For offline delivery leave the rollout blank. As an admin, open **Releases → Release history → Download signed package**. Save the unchanged bytes as `release.json`. For isolated fleets use the [offline CLI](quick-start.md) with a separate key and increasing sequences.
3. Stage the files below in a persistent, administrator-controlled directory outside the managed directory. Provision the public key independently. Never distribute the private key, a server password or a shared device token. Protect the scripts, executable and every parent directory against replacement by ordinary users.
4. Back up the managed directory, including permissions and hidden files. Check for other policy sources. Use a disposable pilot and the exact workspace name used when signing. The examples use `engineering`.

| From the ZIP or operator | Place together in staging |
| --- | --- |
| macOS or Linux | `bin/agent` as executable `agent` and `deploy/mdm/manage.sh` as `manage.sh` |
| Windows | `bin/agent.exe` and `deploy/mdm/Manage.ps1` as `agent.exe` and `Manage.ps1` |
| Operator | Trusted `signing.pub` and signed `release.json` for the selected OS |

Use the [Claude Code managed settings directory](https://code.claude.com/docs/en/managed-settings) as the root. The installer writes `managed-settings.json` beneath it.

| Native OS | Managed directory | Signed target |
| --- | --- | --- |
| macOS | `/Library/Application Support/ClaudeCode` | `macos` |
| Windows | `C:\Program Files\ClaudeCode` | `windows` |
| Linux | `/etc/claude-code` | `linux` |

Keep the managed tree locally writable only by administrators. Allow the intended users to read policy files. Restrict access to recovery data, which may contain original file contents. On macOS and Linux, `manage.sh` creates a missing managed directory and its parents with mode 0755. It leaves existing directories unchanged, and `install` and `verify` fail if other users cannot read and enter the managed directory. Correct it with `chmod o+rx`. Check the parent directories too. `verify` also reports managed files and agent directories that other users cannot read, and `install` repairs them. On Windows review inherited ACLs before deploying. Check that your client can read the required files after each change.

## Jamf Pro

Stage the macOS files first, for example under `/Library/Management/CMC`. Add `deploy/mdm/jamf.sh` from the ZIP as a [Jamf Pro policy script](https://learn.jamf.com/r/en-US/jamf-pro-documentation-current/Running_Scripts_Using_a_Policy). Run it after staging and scope the policy to the pilot Mac.

| Script parameter | Example value |
| --- | --- |
| 4 | `/Library/Management/CMC` |
| 5 | `install` |
| 6 | `/Library/Application Support/ClaudeCode` |
| 7 | `engineering` |

Enter each value as one parameter without shell quotes. Use a second policy with parameter 5 set to `verify`. Check its exit status in Jamf. Reserve `uninstall` for a separately scoped removal policy.

## Microsoft Intune

Use a [Win32 app](https://learn.microsoft.com/en-us/intune/app-management/deployment/add-win32) in System context with the correct CPU architecture. Use a prerequisite package or your organization's installer to persist the staged files under `C:\Program Files\CMC`. Keep them available after the Intune cache is cleared. Refresh the signed bundle before calling install on upgrades. Provision the key separately. The wrapper alone does not copy files from the cache.

Use this install command once staging is complete. For the uninstall command change only `-Action install` to `-Action uninstall`. Keep your normal PowerShell signing policy.

```powershell
powershell.exe -NoProfile -NonInteractive -File "C:\Program Files\CMC\Manage.ps1" -Action install -Root "C:\Program Files\ClaudeCode" -Workspace engineering
```

### Detect the intended release

`verify` compares disk contents with the installed signed receipt. A valid previous release still passes after staging a new file. For version-specific detection, compute `(Get-FileHash .\release.json -Algorithm SHA256).Hash` on the trusted admin machine. Pin that value in a custom detection script for this app version. The example below reads the beta.2 receipt format. Review it before upgrading the executable.

```powershell
$ErrorActionPreference = 'Stop'
$expected = 'REPLACE_WITH_THE_64_HEX_DIGIT_BUNDLE_HASH'
$root = 'C:\Program Files\ClaudeCode'
try {
    if ($expected -notmatch '^[a-fA-F0-9]{64}$') { exit 1 }
    & 'C:\Program Files\CMC\agent.exe' verify -root $root -workspace engineering -public 'C:\Program Files\CMC\signing.pub'
    if ($LASTEXITCODE -ne 0) { exit 1 }
    $receipt = Get-Content -LiteralPath (Join-Path $root '.cmc-state') -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($receipt.Removed) { exit 1 }
    $bytes = [Convert]::FromBase64String($receipt.Bundle)
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $actual = [BitConverter]::ToString($sha.ComputeHash($bytes)).Replace('-', '') }
    finally { $sha.Dispose() }
    if ($actual -ne $expected) { exit 1 }
    Write-Output 'Verified expected CMC policy'
    exit 0
} catch { exit 1 }
```

Intune expects exit 0, output on stdout and no stderr for successful detection. Never print the receipt or original file contents. Retire the old required assignment when superseding an app so it does not repeatedly attempt a downgrade.

## JumpCloud and other command runners

Stage files before invoking a [JumpCloud command](https://jumpcloud.com/support/run-ad-hoc-commands-on-devices-in-the-mtp) or equivalent privileged job. On Windows use the PowerShell command above. On Linux run the following as root. For macOS substitute the macOS root and staging directory from the Jamf example.

```sh
set -eu
/bin/sh /opt/cmc/manage.sh install /etc/claude-code engineering
/bin/sh /opt/cmc/manage.sh verify /etc/claude-code engineering
```

## Confirm, upgrade and remove

- **Confirm** the intended bundle was installed and verification exited 0. Run `/status` inside Claude Code as a pilot user. Check which managed source is active and confirm a harmless expected setting. Higher-priority policies can override file settings. See [Claude Code policy precedence](https://code.claude.com/docs/en/managed-settings).
- **Upgrade** by staging a reviewed, higher-sequence package for the same workspace and OS. Run install and verify again. Keep the same root, trusted key and recovery records. To revert policy content, sign it with a new higher sequence.
- **Remove** the install assignment and stop any polling first. Run the same wrapper with `uninstall` and the original root, workspace and key. Confirm that previous files were restored. Keep the sequence record. Do not delete the managed directory.
- **If verification fails**, check the OS, workspace, trusted key, bundle and file permissions. Preserve any local edits and hidden recovery files. Removal refuses changed content. After review, reinstalling the same signed bundle can repair drift. Follow the [recovery guide](agent.md#recovery) before retrying an interrupted operation.

## Replace the signing key

Follow the [key replacement steps](agent.md#replace-the-signing-key). In the staging directory, rename the old `signing.pub` to `previous.pub` and add the new `signing.pub`. `manage.sh` and `Manage.ps1` pass `previous.pub` to the agent when the file is present. Approve and stage a new release for each platform, because packages signed with the old key are rejected. Run install and verify, then delete `previous.pub` from the devices. Keep it until then, including for devices where the policy was removed.

A custom detection script that calls the agent directly, such as the Intune example, also needs `-previous` with the old key file until the new release is installed.

[Operator guides](index.md) · [Release verification](verification.md)
