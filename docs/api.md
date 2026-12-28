# Connected workflow

Run the web app on the same origin as the Go API. Use HTTPS outside loopback. Clients send `Authorization: Bearer <token>` on authenticated requests. Responses use JSON. Errors contain an `error` string. Only one workspace is served per instance.

| Request | Body or result |
| --- | --- |
| POST /api/login | Send username and password. Receive token. |
| GET /api/state | Return the workspace state visible to the caller. |
| GET /api/notifications | Return recent deployment events for the authenticated workspace. |
| POST /api/accounts | Owners create an account with version, username, password and roles. |
| POST /api/accounts/roles | Owners replace another account’s roles with version, username and roles. |
| POST /api/preview | Editors and admins send the draft body. Receive `revision` and `signingConfigured` without saving. Available in source builds after beta.1. |
| GET /api/package?id=REVISION | Admins receive the signed package as raw JSON. Preserve its exact bytes. |
| POST /api/drafts | Send version, yaml, target and optional rollout. |
| POST /api/approve | Send version, id and optional pull request number pr. |
| POST /api/settings | Send version and mode (`git` or `dashboard`). |
| POST /api/integrations | Owners send version and a full integrations selection, for example `{"version":5,"integrations":{"git":"engineering","metrics":"","sso":true}}`. |

Preview validates the selected target, YAML, rollout stages and recovery choice against the current workspace version. The response contains the proposed revision, including its rendered settings and optional assets. Its ID does not reserve a revision or create an approvable candidate. Submit separately to `/api/drafts`. After HTTP 409, reload state and compare again. A configured signing key indicates server configuration only. Preview does not attempt signing or delivery.

On source builds after beta.1, admins can use `packageIds` in the state response to identify downloadable revisions. Treat an absent list as empty.

Owners receive `integrations` in the workspace state. The `git`, `metrics` and `providers` arrays list available choices. The `selected` object contains the current values. An empty profile name disables that service. See [integration settings](integrations.md).

The state contains `workspace`, numeric `version`, `mode`, `roles` (lowercase strings), `candidate`, `active`, `devices` and `audit`. The two revision objects may be absent. Each contains `id`, `yaml`, `target`, `rendered` (formatted JSON text) and `status`. Devices and audit are arrays. Edits and approvals use the last observed workspace version. Reload after a conflict and inspect the new revision before resubmitting.

Credentials stay in memory in the dashboard. The CLI reads its bearer token from `CMC_TOKEN` and origin from `CMC_URL`. Do not put tokens in command history.

## Account changes and deployment events

These additions are available in source builds after beta.1. Owners receive `currentUser` and a sorted `accounts` list in workspace state. Each entry contains only `username` and `roles`. To grant review access, send the following body to `POST /api/accounts/roles` using the current workspace version and an existing username.

```json
{"version":7,"username":"reviewer","roles":["viewer","approver"]}
```

The array replaces all previous roles. Send `"roles":[]` to disable the account. Missing or null roles are rejected. A successful change revokes existing sessions for that account. See [workspace access](server.md#manage-workspace-access) for the role list.

`GET /api/notifications` returns `total`, the length of the full audit log, and `events`, up to 50 matching records in newest-first order. Each event has `sequence` (its one-based position in the audit log), `at`, `action`, `actor` and `id`. Sequence numbers can have gaps. The feed includes assignments, pauses, stages awaiting approval, completion, automatic recovery, drift, installation failures and restoration failures. It follows the audit log’s redaction rules. Reading it does not update the workspace or the review version.

## Device membership and targeting

On main, admins can POST to `/api/devices/membership` with the current version and 1–500 distinct enrolled devices. Unknown, revoked or repeated IDs reject the whole request. Omit a field to preserve it. Use an empty department string or empty group list to clear it. Names use 1–48 lowercase ASCII letters, digits and hyphens, starting with a letter or digit. Supply up to 32 distinct groups.

```json
{"version":12,"devices":["fin-01","fin-02"],"department":"finance","groups":["pilot","laptops"]}
```

For each preview or submitted rollout stage, provide either `devices` or a selector with kind `department` or `group`. Stored plans include the selector and its resolved IDs. To resubmit, choose one source. See [targeting](rollouts.md#target-a-department-or-group).

```json
{"stages":[{"selector":{"kind":"department","name":"finance"},"windowSeconds":300,"minSuccess":100,"maxFailure":0}]}
```

## Scheduled assignments

In source builds the optional rollout field `schedule` accepts `notBefore`, `windows`, or both. Use RFC3339 timestamps with an explicit offset, to whole seconds. Ordered one-time windows include the opening instant and exclude the closing instant. Use 1–32 disjoint windows of at least one minute each. Choose future dates appropriate to your deployment. The server normalizes timestamps to UTC during preview and submission.

```json
{"stages":[{"devices":["pilot-01"],"windowSeconds":300,"minSuccess":100,"maxFailure":0}],"schedule":{"notBefore":"2030-01-05T08:00:00Z","windows":[{"start":"2030-01-05T08:00:00Z","end":"2030-01-05T09:00:00Z"}]}}
```

In state, `serverTime` is the snapshot time. A progress index of -1 means no stage has been assigned. Later stages may have a zero-based `pendingIndex`. When either a nonterminal rollout or its replacement is scheduled, send `replaceActiveId` with the reviewed active release ID to `POST /api/approve`. The candidate ID and workspace version remain required.

Approvers can send `{"version":9,"id":"ACTIVE_REVISION_ID"}` to `POST /api/schedule/cancel` to stop future scheduled assignments. See [timing and recovery](rollouts.md#schedule-new-assignments).

For scheduled rollouts, `progress.lastEvaluatedAt` records the last committed decision. The optional `schedulerCheckedAt` shows the latest periodic check on the responding replica for the current release and review version. It resets on restart. Idle checks do not write to the database.

## Notification routes

Owners can use `GET /api/notification-routes` for the review version, workspace label, available actions, profile names and types, delivery status and saved routes. Credentials remain on the server. Replace the full route list with `POST /api/notification-routes` using the current version.

```json
{"version":7,"routes":[{"profile":"ops","actions":["paused","failed"]}]}
```

An empty routes array disables delivery. Reload after a version conflict. [Destination setup and delivery semantics](integrations.md#deployment-notifications) apply to both databases.

## Fleet evidence

Admins can request `GET /api/reports/compliance?platform=linux&department=finance&group=pilot`. Each criterion is optional. Use `revision` with an approved release ID for current evidence about its frozen cohort. Filters intersect. The response includes workspace, asOf, version, filters, freshnessSeconds, verified, assigned, counts and rows. The [report guide](compliance.md) defines statuses and exclusions. The dashboard renders a PDF locally from this response.
