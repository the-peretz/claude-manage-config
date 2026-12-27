# Claude Manage Config v1 design

27 December 2026 · Proposed specification for review · Apache License 2.0

## Purpose and scope

An administrator can define Claude policies once, preview their effect, distribute them to macOS, Windows and Linux, and tell which machines actually applied them. A team can start with local YAML and the CLI, then use the same configuration engine from a self-hosted service.

This is an independent rewrite. Use original code, generic examples and synthetic test data. Exclude private history, deployment artifacts, credentials, identifiers and organization-specific policies. All features below belong to the first public release. The six phases are internal milestones.

**Planning boundary.** This document defines the platform contracts and the first implementation unit, Phase 1. Plan only Phase 1 next. Each later phase needs its own detailed design and test plan against these contracts before implementation.

## Components and ownership

| Location | Responsibility |
| --- | --- |
| `cmd/cli` | Offline validation, rendering and comparison. Later, authenticated submission to the API. |
| `cmd/server` | Go HTTP API, authorization, release workflow and audit history |
| `cmd/agent` | Enrolled device client, periodic reconciliation and reporting |
| `internal/policy`, `schemas` | Versioned YAML model, validation and deterministic target rendering |
| `internal/hooks`, `internal/agents` | Managed Claude hooks and assistant definitions, separate from the device service |
| `internal/deployment` | Packaging, signing, verification, installation, drift detection and recovery |
| `internal/auth`, `internal/storage` | Identities, permissions, migrations and transactional state changes |
| `internal/integrations`, `internal/telemetry` | Git, device management and optional OpenTelemetry adapters |
| `web` | React and TypeScript interface using the same API as connected CLI clients |
| `deploy`, `examples`, `docs`, `tests`, `.github` | Docker Compose, installation assets, sample policies, guidance, test suites and CI |

The dashboard and connected CLI submit drafts to the API. The server calls the shared Go library to render the exact policy under review. The standalone CLI calls it directly, without a database, network or server. Offline builds have a separate trust boundary. Enrolled devices accept only releases authorized by their workspace.

SQLite supports a single server instance with persistent local storage. PostgreSQL supports shared server storage. Both use versioned migrations and the same transaction and uniqueness rules. Persist workspaces, memberships, drafts, immutable revision snapshots, approvals, release manifests, assignments, device observations and audit events. Scope every resource and query to its workspace. Keep secrets and signing keys outside exported configuration and release history.

## Phase 1 contract

The first usable slice takes one local YAML document and emits a reproducible settings preview for a specified target. It never installs files, runs hooks, signs packages or connects to a service. The proposed executable name is `cmc`.

```yaml
apiVersion: v1
name: engineering
targets: [macos, windows, linux]
permissions:
  ask:
    - "Bash(*)"
  deny:
    - "Read(./.env)"
```

- Require exactly these four top-level fields in the initial schema. Name is a lowercase slug of 1–63 letters, digits or internal hyphens. Targets are a nonempty unique subset of the three values shown.
- Permissions accepts only `allow`, `ask` and `deny`. Require at least one rule. Each present list contains unique, nonblank strings without surrounding whitespace. Reject identical rules across lists. Treat distinct rules as opaque strings and preserve list order. Validation makes no claim about semantic overlaps or host enforcement.
- Reject unknown fields, unsupported versions, duplicate keys, YAML aliases, multiple documents, nulls and type coercions. Return diagnostics with the field path and source location when available. Avoid echoing sensitive values.
- `cmc validate policy.yaml` checks the versioned schema and cross-field rules. `cmc render policy.yaml --target linux` also checks target membership and emits a JSON object containing just the permissions object. Sort object keys, use two-space indentation, UTF-8, LF and one trailing newline. Omit absent lists. Identical output across targets is expected for this portable subset.
- `cmc diff old.yaml new.yaml --target linux` renders both inputs with the same rules and writes a unified diff using stable labels `old` and `new` without timestamps. Equal outputs produce empty stdout. A successful diff exits 0 even when changes exist. All commands reserve stdout for results, write diagnostics to stderr, and exit 2 for usage or validation errors and 1 for I/O or internal failures. Never emit partial output for invalid input.
- Keep the schema and Go implementation aligned through shared valid and invalid fixtures. Extend the schema in later phases with optional fields and explicit target capability checks. Reject unsupported combinations before packaging. Preserve rendering of existing v1 inputs.

**Acceptance.** From a clean checkout, build the Go CLI and run unit and CLI tests with synthetic fixtures. Compare exact output bytes for every target, reordered mapping keys and repeated runs. Include missing files, malformed input, conflicting rules, excluded targets and unchanged and changed diffs. Run the built CLI with network disabled and a read-only input directory. Confirm no machine settings or user files change. Include a quick start and the Apache 2.0 license text in this phase.

## Policy and release lifecycle

1. An editor submits a draft with its base revision. Reject stale writes. Resolve settings, permissions, configurable guard exceptions, hooks, Claude agents, plugins and optional telemetry for each selected target. Report incompatible fields by target. Package only declared assets and reject paths outside the input root.
2. Freeze a candidate containing source revision, renderer version, payload digests, target groups, rollout rules and approval mode. Show the rendered changes in Release Review, the default dashboard page. Devices, policies, releases, settings and audit history remain directly accessible.
3. Each workspace uses one approval path. Git mode requires a reviewed pull request and verified merge to the configured protected branch. Verify the merged content matches the reviewed candidate. Dashboard mode records an authorized approval against the candidate digest in the API. Reject stale, duplicate or cross-workspace approval events. Editing the candidate or changing modes requires fresh review. Existing deployed releases retain their history.
4. Sign the approved manifest with a workspace key and bind the payload hashes, target platforms, workspace and monotonic release number. Keep private keys outside bundles. Bootstrap trusted public keys independently. Verify the signature, hashes, scope, target and version before changing files. Reapplying the current verified version may repair drift. Reject older versions.
5. Advance through ordered groups using manual gates or automatic checks. Record every transition and its actor. The first assigned stage may start after approval. A successful signing operation alone never marks a device compliant.
6. Recover locally on apply failure. Fleet rollback creates a higher-numbered release containing a known-good payload. Manual rollback follows the active approval path. Automatic rollback requires the original approval to bind the exact recovery payload and trigger conditions. Without that authorization, pause for review.

Release Review shows the revision diff, validation results, approval route, target counts, stage status and recovery actions. Fleet health separates verified matches, drift, failed applications and unknown status. Surface the last observation time and revision for each device.

## Delivery and failure handling

- **Endpoint service.** Enroll a device with a narrowly scoped identity. Periodically fetch its assignment over authenticated transport, verify, stage, apply and report observed hashes. Retain the last working configuration during outages. Retry transient failures with bounded backoff. Record drift before attempting authorized reconciliation.
- **Agentless installation.** Provide packages and install, verify and uninstall instructions for JumpCloud, Jamf, Intune, generic MDM and offline delivery on applicable platforms. Reuse the same verifier. Only a trusted observation of the installed state establishes compliance. Delivery receipts alone leave status unknown.
- **Local recovery.** Preflight permissions, back up affected files and track ownership. Stage changes before replacement. Restore on partial failure and surface restoration failures separately. Uninstall preserves unrelated files and flags locally modified managed files before removal.
- **Rollout decisions.** Freeze stage membership on assignment. Count each device once using its latest valid report for this release. Divide confirmed successes and explicit failures by all assigned devices. Missing or stale reports count toward neither numerator. Configure minimum success, maximum failure, observation window and optional rollback trigger per stage. Reject empty stages. Evaluate rollback first, then pause if failures exceed the limit. At window end advance automatically only if the success threshold is met and the gate is automatic. Otherwise require review. Default to manual gates with automatic rollback disabled.

## Identity and privacy

Support local accounts, OIDC, SAML and revocable service credentials. Enforce authorization at the API for every operation. Owners manage workspace trust, identities and approval settings. Administrators manage policies, devices and integrations. Editors create drafts. Approvers authorize releases and rollbacks. Viewers inspect dashboards and redacted audit records. Assign multiple roles explicitly when needed. Limit service credentials to specific workspace actions. Device identities can read their own assignments and report only their own state.

Keep operational reports separate from optional telemetry. Disable telemetry by default. When enabled, export selected events and metrics to an administrator-configured OpenTelemetry destination. Exclude prompt content, tool inputs, credentials and file contents by default. Export failures must never block policy application. Audit authentication changes, approvals, deployments and recovery without recording secrets.

## Delivery sequence and release evidence

| Phase | Required evidence |
| --- | --- |
| 1. Foundation | Offline CLI passes the contract above on all three operating systems. |
| 2. Management | Test authentication, role and workspace isolation, both approval paths, stale edits, replayed events, migrations on both databases and the dashboard review flow. |
| 3. Endpoints | Test signed delivery, tampering, wrong targets, downgrade rejection, offline recovery, drift, staged progression, both rollback paths and uninstall on native runners. |
| 4. Claude management | Verify rendered settings, hooks, guards, plugins and managed Claude agents against supported clients. Publish a capability matrix for Claude Code and Cowork. Fail explicitly for unsupported combinations. |
| 5. Integrations | Verify Git provider events, OIDC and SAML sign-in, MDM installation and removal, telemetry opt-in, data redaction and collector outages. Exercise real integrations in controlled test environments. |
| 6. Public readiness | Verify standalone binaries and Docker Compose from a clean installation. Complete security and dependency review, secret and identifier checks, upgrade and recovery tests, README, contribution guide, security reporting policy and license checks. |

Publication, external repository creation and production deployment are separate actions. This design authorizes none of them.
