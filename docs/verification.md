# Release verification

The 28 December source build adds policy transfer, group targeting, assignment windows, notification routes and compliance reporting. The native commands and dashboard compiled. The verification below does not cover these additions. Runtime checks, database migration exercises, live provider acceptance and visual PDF inspection remain open.

## MDM package checks on 30 December 2026

The [MDM support matrix](mdm.md#what-has-been-checked) records beta.2 archive checks and local macOS ARM64 wrapper results. Enrolled vendor deployments remain open.

## Earlier development checks

Historical evidence from before the visual editor, fleet dashboard, profile settings and installer changes. Those additions have not undergone the checks below.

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
| Container | Compose configuration, image build, dashboard response, authenticated login, restart and recreation without the bootstrap password checked with a temporary project and volume. |
| Dependency and source checks | Go module verification, go vet, govulncheck with Go 1.27.5, npm audit and Gitleaks history scan. Upgrade from the local Go 1.27.3 toolchain removed the scan findings. |

## Upgrade and concurrency rehearsal

The upgrade test used development snapshot 3a08f80 and a cold SQLite backup with its signing key. Both a previously upgraded endpoint and an older endpoint accepted the higher-numbered recovery package under the original public key. A Go race-detector test with 500 revisions and 24 device reports, two in flight at once, completed without initial conflicts on a single server. Each instance applies its writes one at a time and retries a save that loses against another instance. Administrative requests that name an outdated version, and writes that lose every attempt, still return HTTP 409.

## Distribution checks

Built and checksum-verified ZIPs for macOS, Linux and Windows on arm64 and amd64. Each ZIP includes native commands, the web dashboard, configuration examples, documentation, a file manifest and license notices. No code signing or notarization was performed.

A disposable Linux arm64 Claude Code 2.1.358 client listed exactly one uniquely named managed agent with the expected description. The same client listed no matching agent with an empty directory. The container ran without network access. This test covers agent discovery only.

The packaged macOS server sent draft and approval events to OpenTelemetry Collector 0.145.0 on loopback. Its debug output contained the expected metric and neither the generated credentials nor the sampled policy strings.

Chrome completed OIDC sign-in against disposable Keycloak 26.2.5 and the packaged Linux arm64 server. The mapped viewer received HTTP 403 on a settings change. Logout succeeded and the revoked session returned HTTP 401. Both services used loopback with a temporary self-signed certificate. Cross-site cookie behavior and production TLS remain unverified.

## Before public release

- Run the serialized CI workflow on native Windows, macOS and Linux. Test installation paths, service startup, file permissions and restoration on disposable machines. A successful cross-build does not establish runtime support.
- Validate settings, plugin resolution, guard behavior and managed agent discovery in supported Claude Code versions. Cowork support is unverified and no dedicated Cowork renderer is provided.
- Use a disposable protected GitHub repository, live identity provider tenants and a trusted metrics collector. Verify branch rules, session cookies, provider configuration, failure handling and access revocation end to end.
- Test Jamf, Intune and JumpCloud package delivery, upgrades, verification and removal on enrolled devices. The adapters invoke signed installation and do not synchronize vendor inventories.
- Run an upgrade rehearsal against a backup from the previous release when one exists. Test restoration of the database and signing trust. Test large histories and concurrent device reports before a fleet rollout.
- Review dependency license obligations, distribution notices, security contact and repository settings before publishing any release. Complete independent security review. Review signing-key provisioning, account lifecycle and network access controls.
