# Signed configuration delivery

Build the endpoint with Go 1.27.5 or later from the repository root. Generate the workspace signing key once on a trusted administrative machine, outside the checkout and any web directory.

```sh
go build -o agent ./cmd/agent
./agent keygen -private signing.key -public signing.pub
```

Both files contain standard base64 with a trailing newline. Key generation refuses existing destinations. Configure the server with the 64-byte Ed25519 private key. Distribute the 32-byte public key independently to endpoints, for example through a protected management profile. Protect its integrity and keep the private key off endpoints. Use a different key for each workspace.

## Offline installation

For managed fleets, follow the [MDM deployment guide](mdm.md) for staging, detection and removal.

An administrator can download the exact signed response from `GET /api/package?id=REVISION` using bearer authentication. Transfer that response unchanged as `release.json`. Keep the trusted public key separate. The agent checks the signature, workspace, native target and release sequence. A bundle includes the complete contents of `managed-settings.json` and optional `.claude/agents/<slug>.md` files. The installer never executes them.

Use an existing local directory under exclusive administrative control. Protect the entire tree from untrusted writers, including on Windows through directory ACLs. The example uses a disposable root. Choose a location appropriate for the consuming software when deploying. Verification checks files on disk and cannot establish whether a client loaded them.

```sh
mkdir -m 700 demo-root
./agent install -root demo-root -workspace local -public signing.pub -bundle release.json
./agent verify -root demo-root -workspace local -public signing.pub
./agent uninstall -root demo-root -workspace local -public signing.pub
```

On Windows build with `go build -o agent.exe ./cmd/agent`, create a protected directory in advance and use `.\agent.exe` with the same arguments. A zero exit status indicates success. The verifier compares installed bytes with the signed local receipt. Reapplying the identical release repairs drift. Review and save any local edits first. Older releases and conflicting content at the same sequence are rejected even after uninstall. Distribute an approved higher sequence for a rollback.

## Enrolled operation

Have an administrator provision a unique device using `POST /api/enroll` with the current workspace version, device ID and native target (`macos`, `windows` or `linux`). Supply the returned bearer token as `CMC_DEVICE_TOKEN` through a secret manager. Use the server origin without a path. HTTP is permitted on loopback for development. Redirects are rejected.

```sh
./agent poll -root demo-root -workspace local -public signing.pub -server https://config.example.org
./agent run -root demo-root -workspace local -public signing.pub -server https://config.example.org
```

Use `poll` for one attempt or supervise `run` as a foreground process. Successful checks repeat every minute. Failed requests back off from one second to five minutes. The agent recovers interrupted changes under a local lock before contacting the server. A missing assignment or unavailable service leaves the last committed configuration in place. Drift is reported against the observed release before repair. If the service rejects the drift report, reconciliation stops until the next poll. Verified reports include lowercase SHA-256 hashes of the observed files. Reports exclude file contents.

Stop the service and remove its assignment before uninstalling. Otherwise a subsequent poll may reinstall the assigned release.

## Recovery

The installer stages replacements and recovery copies on the destination volume. Each file is renamed separately. Readers can see mixed versions during an update. A protected `.cmc-state` file records ownership, original bytes, basic file modes and the signed release. Uninstall refuses drift, restores preexisting contents and removes only files introduced by the installer. It leaves directories, the sequence record and the operating system lock file in place. Preserve these records. Additional metadata such as ownership, ACLs and extended attributes requires separate backups.

If an update fails, the installer reverses completed changes. After a process interruption, run `verify` with the same root, workspace and key. The next poll, verify, install or uninstall uses `.cmc-journal` to recover unfinished writes. A first installation interrupted before commit can leave no installation to verify. The operating system releases the lock when the owner exits. If restoration fails, stop polling, preserve the directory including hidden files, correct storage or permission problems and retry verification before resuming. Recover from an administrative backup if the journal or receipt is damaged. Protect backups as sensitive data.

### Maintenance windows

[Schedules](rollouts.md#schedule-new-assignments) control when the server assigns new content. The agent can fetch and install assigned content later, even after the window closes. Offline installation and emergency recovery remain possible outside the window.
