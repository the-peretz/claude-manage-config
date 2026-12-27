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

Use a long unique bootstrap password. Remove it from the environment after provisioning. Changing bootstrap variables does not update existing accounts. Changing the workspace key selects a separate workspace and may initialize a new one. Back up the database before upgrades. Startup runs schema migrations automatically. Use an account with permission to create tables in the selected schema. Restrict access to database files and backups. They include policy source, password hashes, credential hashes and audit history.

## Authorization

See [Connected workflow](api.md) for login, review and settings. Send a JSON body of at most 1 MiB. Every role can read state, including policy source. An editor or admin can submit drafts. An approver can approve releases. An owner manages settings, service credentials and local accounts. Grant combinations explicitly. Usernames beginning with `service/` are reserved.

| Request | Access | JSON fields |
| --- | --- | --- |
| POST /api/accounts | Owner | version, username, password, roles (array of owner, admin, editor, approver or viewer) |
| POST /api/tokens | Owner | version, roles (same list excluding owner) |
| POST /api/revoke | Owner or the credential itself | version, id |
| POST /api/logout | Current credential | Empty object |

Login returns a bearer token and its public ID. Sessions last 12 hours. Service token creation returns the token, public ID and resulting version. Store the token immediately in a secret manager. It expires after 30 days unless revoked sooner. Logout revokes the calling token. Owners can identify service credentials by public ID in audit events. Other roles see event times and actions with actors and IDs redacted.

Authenticated clients can use `GET /api/version` to retrieve only the current numeric workspace version, for example `{"version":3}`.

Administrative writes, login, logout and stage transitions advance the workspace version. Routine device reports use a separate storage generation, so an unchanged rollout does not invalidate a human review. Requests containing duplicate JSON fields are rejected. The server stores the validated rollout with explicit defaults before computing its revision ID. A conflicting write returns HTTP 409. Reload state and review the changes before submitting again. Mutations return the updated state except login, service credential creation and logout. Credentials and policy contents never appear in audit events.

## Approval and storage

The default mode is dashboard. Submitting a new draft replaces the pending candidate. Changing approval mode clears it. Both actions preserve approved history. The revision ID binds the workspace, base version, release number, renderer version, source, target, rendered output, rollout and approval mode. Git mode requires a positive pull request number and a configured verifier that confirms the exact candidate was reviewed and merged. Without that adapter, the server rejects Git approvals.

The database stores a versioned document per workspace. The API exposes the current candidate, active release, approved history, audit records and devices through `GET /api/state`. The server compares the database version at commit time, including after upstream verification. For storage integration tests set `CMC_TEST_POSTGRES` to a disposable PostgreSQL URL and run `GOMAXPROCS=2 go test -p 1 -timeout 90s -v ./internal/storage`. The test writes synthetic rows.
