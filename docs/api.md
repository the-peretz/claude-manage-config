# Connected workflow

Run the web app on the same origin as the Go API. Use HTTPS outside loopback. Clients send `Authorization: Bearer <token>` on authenticated requests. Responses use JSON. Errors contain an `error` string. Only one workspace is served per instance.

| Request | Body or result |
| --- | --- |
| POST /api/login | Send username and password. Receive token. |
| GET /api/state | Return the workspace state visible to the caller. |
| POST /api/drafts | Send version, yaml, target and optional rollout. |
| POST /api/approve | Send version, id and optional pull request number pr. |
| POST /api/settings | Send version and mode (`git` or `dashboard`). |
| POST /api/integrations | Owners send version and a full integrations selection, for example `{"version":5,"integrations":{"git":"engineering","metrics":"","sso":true}}`. |

Owners receive `integrations` in the workspace state. The `git`, `metrics` and `providers` arrays list available choices. The `selected` object contains the current values. An empty profile name disables that service. See [integration settings](integrations.md).

The state contains `workspace`, numeric `version`, `mode`, `roles` (lowercase strings), `candidate`, `active`, `devices` and `audit`. The two revision objects may be absent. Each contains `id`, `yaml`, `target`, `rendered` (formatted JSON text) and `status`. Devices and audit are arrays. Edits and approvals use the last observed workspace version. Reload after a conflict and inspect the new revision before resubmitting.

Credentials stay in memory in the dashboard. The CLI reads its bearer token from `CMC_TOKEN` and origin from `CMC_URL`. Do not put tokens in command history.
