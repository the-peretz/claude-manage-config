# Management server

Build the dashboard with `npm ci` and `npm run build` from `web`. From the repository root, set `CMC_PASSWORD` through a secret manager or a hidden shell prompt and run `go run ./cmd/server`. Open http://127.0.0.1:8080 and sign in as `admin`. Use Go 1.27.5 or later. The server speaks HTTP. Terminate HTTPS at a trusted proxy and isolate the HTTP listener when serving remote clients.

| Variable | Default | Purpose |
| --- | --- | --- |
| CMC_ADDR | 127.0.0.1:8080 | HTTP listener |
| CMC_WEB | web/dist | Public static files only. Keep the database and secrets outside this directory. |
| CMC_DATABASE | data/cmc.db | Local SQLite path for a single instance, or a PostgreSQL URL beginning with `postgres://` or `postgresql://` |
| CMC_WORKSPACE | local | Workspace key shared by instances serving the same workspace |
| CMC_USERNAME | admin | Initial local account with every role |
| CMC_PASSWORD | unset | Initial nonblank password of up to 72 bytes |

Use a long unique bootstrap password. Remove it from the environment after provisioning. Changing bootstrap variables does not update existing accounts. Changing the workspace key selects a separate workspace and may initialize a new one. Back up the database before upgrades. Startup runs schema migrations automatically. Use an account with permission to create tables in the selected schema. On macOS and Linux the server creates a SQLite database with mode 0600 and tightens an existing one, logging a warning if it cannot. A `file:` URI is used as configured. Restrict access to database files and backups. They include policy source, password hashes, credential hashes and audit history.

## Authorization

See [Connected workflow](api.md) for login, review and settings. Send a JSON body of at most 1 MiB. Every role can read state, including policy source. An editor or admin can submit drafts. An approver can approve releases. An owner manages settings, service credentials and local accounts. Grant combinations explicitly. Usernames beginning with `service/` are reserved.

| Request | Access | JSON fields |
| --- | --- | --- |
| POST /api/accounts | Owner | version, username, password, roles (array of owner, admin, editor, approver or viewer) |
| POST /api/accounts/roles | Owner | version, username, roles (full replacement, empty array disables login) |
| POST /api/tokens | Owner | version, roles (same list excluding owner) |
| POST /api/revoke | Owner or the credential itself | version, id |
| POST /api/logout | Current credential | Empty object |

Login returns a bearer token and its public ID. Sessions last 12 hours. Service token creation returns the token, public ID and resulting version. Store the token immediately in a secret manager. It expires after 30 days unless revoked sooner. Logout revokes the calling token. Owners can identify service credentials by public ID in audit events. Other roles see event times and actions with actors and IDs redacted.

Authenticated clients can use `GET /api/version` to retrieve only the current numeric workspace version, for example `{"version":3}`.

Administrative writes, login, logout and stage transitions advance the workspace version. Routine device reports use a separate storage generation, so an unchanged rollout does not invalidate a human review. Requests containing duplicate JSON fields are rejected. The server stores the validated rollout with explicit defaults before computing its revision ID. A write that names an outdated version returns HTTP 409. Reload state and review the changes before submitting again. Mutations return the updated state except login, service credential creation and logout. Credentials and policy contents never appear in audit events.

Each instance applies writes one at a time, so routine device reports and other writes that leave the version unchanged do not make a write fail. When instances share a database and another one saves first, the server reloads and applies the change again if the version is still the same, waiting a short random time before each retry, up to ten attempts in total. Sign-in, sign-out and device reports carry no version and are applied again from the latest workspace. A request returns HTTP 409 if every attempt loses. In Git mode the merge is verified once, and the version, candidate and credential are checked again before the approval is saved.

## Manage workspace access

In beta.2, owners can open **Settings** to create accounts and manage roles. Use a unique password of up to 72 UTF-8 bytes. Set up [SSO mappings](sso.md) separately if needed. Permissions are additive and each role must be explicitly assigned.

| Role | Access |
| --- | --- |
| Viewer | Read workspace policies, release history, device inventory and redacted audit activity. All enabled accounts have this visibility. |
| Editor | Preview and submit drafts. |
| Approver | Approve a candidate and advance a staged rollout. |
| Admin | Preview and submit drafts, manage devices and download signed packages. |
| Owner | Manage accounts, service credentials, integrations and approval settings. View audit identities. |

Use a matching dashboard and server build on every instance. The beta.1 server predates account disabling. Do not rely on it to enforce disabled accounts if you downgrade.

An owner cannot edit their own roles. Have a second owner handle those changes. Keep a local owner account available for recovery. For separation of duties, give editors and approvers different accounts.

Changing roles signs the affected user out. Disabling an account removes its roles and blocks local and SSO sign-in. The account, password hash and historical records remain. To restore access, assign the intended roles again. Review existing SSO mappings before restoring an account. Service tokens and device credentials have separate lifecycles and must be revoked separately.

## Approval and storage

The default mode is dashboard. Submitting a new draft replaces the pending candidate. Changing approval mode clears it. Both actions preserve approved history. The revision ID binds the workspace, base version, release number, renderer version, source, target, rendered output, rollout and approval mode. Git mode requires a positive pull request number and a configured verifier that confirms the exact candidate was reviewed and merged. Without that adapter, the server rejects Git approvals.

The database stores a versioned document per workspace. Submitted drafts other than the pending candidate are not kept. A request with an unknown credential is refused without reading that document unless the workspace has changed. Restart every instance after restoring a database. A device may then report drift from a release that the restored database does not hold. The server records the drift without an observed release, and the device can install its assignment again. The API exposes the current candidate, active release, approved history, audit records and devices through `GET /api/state`. The server compares the database version at commit time, including after upstream verification. For storage integration tests set `CMC_TEST_POSTGRES` to a disposable PostgreSQL URL and run `GOMAXPROCS=2 go test -p 1 -timeout 90s -v ./internal/storage`. The test writes synthetic rows.

## Audit and notifications

Beta.2 includes search and filters in **Audit**. Start with an action such as `paused` or `automatic recovery`, then narrow the date range. Owners can search by actor or paste a revision ID. Other roles can search only the values visible to them. Use **Refresh workspace** to load recent audit events.

The dashboard bell shows up to 50 deployment events. It checks for updates on sign-in, when opened, on return to a visible tab and every minute while visible. Scheduling, cancellation, expiry, new assignments, approval requests between stages, pauses, completions, automatic recovery, drift and installation or restoration failures appear here. Older records remain in **Audit**.

Read state lasts only for the current dashboard session. Existing events start as read. The feed never refreshes a draft or release decision on your behalf. Refresh the workspace before acting on an alert. Owners can separately [route future events to Slack, Teams and webhooks](integrations.md#deployment-notifications). The routes start disabled. Back up the database before starting beta.2. Migration 2 adds the delivery queue and profile bindings. Older servers reject the upgraded schema.
