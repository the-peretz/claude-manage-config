# Implementation contracts and acceptance scenarios

## 1. Offline validation

Use shared schema fixtures for both valid and rejected policies. Build the binary for Linux, mount the example directory read-only in a network-disabled container and compare stdout with local rendering. Run all native jobs before declaring release readiness.

## 2. Control plane

Use one configured workspace per server instance with explicit workspace keys on all persisted snapshots. Persist a versioned document per workspace with a conditional SQL update inside a transaction. A stale version returns a conflict. Store hashed credentials separately from API responses. Serve the compiled dashboard and JSON API on the same origin. Protect administrative actions with server-side permissions and require the submitted revision identifier on every transition.

CLI submit reads the YAML file and sends it over an authenticated local or TLS connection. The dashboard displays candidate and active settings, review state, device reports and audit events. Both clients submit through the same validation function. Re-render on the server. Gate Git approval behind a provider interface returning the verified merged revision. Use a test double until Phase 5. Without an adapter, deny Git approval.

Tests exercise unauthenticated access, token revocation, denied roles, workspace separation, stale drafts, changed mode, duplicate approvals, verified Git success and failed verification. Run a second reader on the SQLite file and exercise the same contract with a disposable PostgreSQL database. Test login, draft creation and approval through the browser API.

## 3. Endpoint contract

Bind an Ed25519 signature to a serialized manifest containing workspace, target, monotonic sequence and exact content. Authenticate polling with per-device credentials. The assignment binds device ID and target to the active stage. Reject scope mismatches before writing to a trusted root. Preserve original files, stage updates on the same volume and restore on errors. Persist the last applied version independently of drift. Use the same installer for local files and HTTP delivery.

Use test directories to simulate successful installation, stale versions, tamper, wrong workspace, interrupted writes, modified files at uninstall and repair. Freeze assigned IDs per stage. Test boundary times, unknown and expired reports, failure thresholds, manual gates and higher numbered recovery releases. Test server restart during an incomplete rollout. Verify no arbitrary process is launched by the installer.

## 4. Claude features

Extend the v1 schema with optional typed sections. Materialize validated settings and named assets at fixed relative paths. Reject collisions, unsupported platform features and paths outside the managed root. Keep guard exemptions explicit and reviewable. Pass every rendered byte through the same revision and signing boundary. Validate synthetic fixtures with each supported client before claiming enforcement.

Exercise round trips for each feature through CLI, API and package installation. Keep the original golden fixtures. Test unknown plugins, asset traversal, asset deletion, guard exceptions and hook failure behavior. Document which features apply to each target and client.

## 5. Integration boundaries

Map a verified provider identity to a provisioned role in the configured workspace. Bind sign-in requests to a short-lived, single-use state and validate the configured issuer, audience and callback. Keep local sign-in available. Git verification must associate a reviewed, merged change with the exact frozen candidate and protected branch. Fail closed on provider errors.

Test synthetic provider success and rejection, expiry, replay, account mapping, wrong branch, changed content and unavailable upstream. Send only explicit operational counters to the configured OTLP collector with bounded timeouts. Capture exports in a test collector and assert sensitive input is absent. Test disabled and unreachable collectors. Run installation scripts against temporary paths and lint PowerShell and shell assets. Exercise each actual MDM product separately with authorized test devices before publishing support claims.

## 6. Distribution

Build web assets in a Node stage and binaries in a Go stage. Run the server without root privileges with persistent writable data mounted separately. Document trust bootstrap and local-only startup. Verify Compose parsing, image build and API readiness in an isolated project, then remove test resources. Exercise native workflows serially across operating systems. Publish no packages.

Check tracked source for private identifiers, credentials, accidental build products and unlicensed material. Record local test evidence and mark unexecuted native, client, identity and MDM scenarios explicitly in docs/verification.md. Verify the documented quick start from a clean checkout.
