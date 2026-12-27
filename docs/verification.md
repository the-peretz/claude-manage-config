# Release verification

Local development evidence from 27 December 2026. This is a development preview. Tests use disposable roots, synthetic identities and local endpoints.

| Area | Evidence |
| --- | --- |
| Native build | macOS arm64, Go 1.27.5, Node 26. CLI, endpoint, management server and dashboard built using scripts/build.py. |
| Clean export | Built the web app and binaries from a clean Git index export and ran the Go suite. Cross-compiled all three Windows amd64 commands. |
| Linux arm64 | Go 1.27.5 container with a clean read-only source export passed the Go suite, signed delivery and generic MDM smoke tests. |
| Offline use | Compared CLI settings output for all three target choices against a Linux arm64 executable running in a read-only Alpine container with networking disabled. |
| Policy | Go tests cover schema agreement, YAML validation, target exceptions, agent names, plugin declarations, hooks, changed assets and reproducible settings. |
| Management | SQLite and a disposable PostgreSQL 16 instance exercised storage transactions. Tests cover conflicting writes, role checks, revocation, workspace isolation, Git review and audit redaction. |
| Dashboard | Chrome smoke tests exercised local login, draft refresh, agent file review, approval, mobile width and logout. Mock routes exercised provider links and callback exchange. |
| Delivery | A temporary server and endpoint exercised enrollment, signed installation, hash verification, managed agent content, uninstall and original file restoration. Unit tests exercise interrupted writes, recovery, tamper, replay, drift, thresholds and rollback. |
| Integrations | Synthetic GitHub API, OIDC and SAML providers, and OTLP HTTP collector. macOS script execution used temporary directories. Parsed PowerShell syntax locally. |
| Container | Compose configuration, image build, dashboard response, authenticated login restart and recreation without the bootstrap password checked with a temporary project and volume. |
| Dependency and source checks | Go module verification, go vet, govulncheck with Go 1.27.5, npm audit and Gitleaks history scan. Upgrade from the local Go 1.27.3 toolchain removed the scan findings. |

## Upgrade and concurrency rehearsal

The upgrade test used development snapshot 3a08f80 and a cold SQLite backup with its signing key. Both a previously upgraded endpoint and an older endpoint accepted the higher-numbered recovery package under the original public key. A Go race-detector test with 500 revisions and 24 device reports, two in flight at once, completed without initial conflicts on a single server. Multiple server instances and administration writes can still produce HTTP 409.

## Before public release

- Run the serialized CI workflow on native Windows, macOS and Linux. Test installation paths, service startup, file permissions and restoration on disposable machines. A successful cross-build does not establish runtime support.
- Validate settings, plugin resolution, guard behavior and managed agent discovery in supported Claude Code versions. Cowork support is unverified and no dedicated Cowork renderer is provided.
- Use a disposable protected GitHub repository, live identity provider tenants and a trusted metrics collector. Verify branch rules, session cookies, provider configuration, failure handling and access revocation end to end.
- Test Jamf, Intune and JumpCloud package delivery, upgrades, verification and removal on enrolled devices. The adapters invoke signed installation and do not synchronize vendor inventories.
- Run an upgrade rehearsal against a backup from the previous release when one exists. Test restoration of the database and signing trust. Test large histories and concurrent device reports before a fleet rollout.
- Review dependency license obligations, distribution notices, security contact and repository settings before publishing any release. Complete independent security review. Review signing-key provisioning, account lifecycle and network access controls.
