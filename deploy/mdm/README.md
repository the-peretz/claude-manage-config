# Scripted MDM delivery

See the [MDM deployment guide](../../docs/mdm.md) for the support matrix, pilot setup and version-specific Intune detection.

These adapters run one signed installation, verification or removal. They do not create a service or connect to a vendor API. Use a protected package directory and a dedicated, administrator-controlled managed root. Provision the target-native agent executable and signing.pub via a trusted channel. Deliver release.json separately. Never stage a signing private key. While [replacing the signing key](../../docs/agent.md#replace-the-signing-key), stage the old public key as previous.pub and remove it afterwards. Keep the executable, public key and scripts available for removal.

## Generic MDM and JumpCloud

Stage manage.sh, agent, signing.pub and release.json in the protected package directory. On macOS or Linux use a command like the following, substituting your protected paths and workspace. Use the same wrapper with verify and uninstall. JumpCloud can invoke this through its command runner. Windows commands use Manage.ps1 with the same arguments.

```sh
/bin/sh /opt/cmc/manage.sh install /etc/claude-code engineering
/bin/sh /opt/cmc/manage.sh verify /etc/claude-code engineering
```

## Jamf

Run jamf.sh as a policy script after staging the package. Set parameters 4 through 7 to the absolute package directory, action, protected managed directory and workspace name. Use separate policies for install, verify and uninstall.

## Intune

Package Manage.ps1 and agent.exe as an administrator-controlled Win32 application. Provision the public key independently and deploy the signed release to the application directory. Invoke the staged script using an absolute path. Use verify to check installed files and uninstall for removal. For upgrades also match the expected bundle digest as described in the guide. Verification writes a success message on exit 0. For example, run this command in PowerShell after provisioning.

```powershell
& 'C:\Program Files\CMC\Manage.ps1' -Action install -Root 'C:\Program Files\ClaudeCode' -Workspace engineering
```

Treat vendor success receipts as delivery evidence only. The server does not ingest vendor receipts. Keep the protected root and local recovery state intact through upgrades. Test each action on a disposable device first.
