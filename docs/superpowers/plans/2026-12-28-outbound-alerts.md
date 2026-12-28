# Slack, Teams and webhook notifications implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Let workspace owners route selected deployment events to trusted destinations with visible delivery status.

**Architecture:** Use the existing deployment event list and an SQL outbox saved with the workspace transaction. A cancellable worker sends only committed events. Delivery failures leave approved rollouts and the dashboard bell available.

**Tech stack:** Go net/http, SQLite, PostgreSQL, React, Slack incoming webhooks and Teams Workflows.

---

### Task 1 — Server-provisioned destinations

Modify `cmd/server/profiles.go`, `cmd/server/main.go`, `internal/control/integrations.go` and `internal/control/server.go`. Create `internal/integrations/alerts.go` and `internal/integrations/alerts_test.go`.

- [ ] Extend CMC_INTEGRATIONS_FILE with named destinations. Resolve URLs and generic bearer credentials from server environment variables. Render only names, provider type and nonsecret delivery status in owner settings. Use synthetic examples.

```json
{"notificationLabel":"operations","notifications":{
  "ops":{"type":"slack","urlEnv":"CMC_OPS_SLACK"},
  "support":{"type":"teams","urlEnv":"CMC_SUPPORT_FLOW"},
  "events":{"type":"webhook","urlEnv":"CMC_EVENTS_URL","tokenEnv":"CMC_EVENTS_TOKEN"}
}}
```

- [ ] Require HTTPS, no userinfo, no URL fragments and no redirects. Only accept operator-provisioned destinations. Require a dedicated outbound network policy for approved hosts and block unintended internal services. Keep secret URLs, query strings, provider responses and bearer values out of state, logs, metrics and audit.
- [ ] Use owner-only versioned `POST /api/notification-routes` with `{"version":7,"routes":[{"profile":"ops","actions":["paused","failed"]}]}`. Store routes in a separate private Document field so changing existing integrations cannot erase them. Empty list disables all. Reject duplicate routes, missing profiles, unknown actions and stale versions. Audit configuration changes using profile names only.
- [ ] Extract the deployment-action allowlist in internal/control/operations.go. Use it for the bell and external routing. Add scheduling actions only when the scheduler exists. Keep destinations off by default. Changes apply only to future events.

### Task 2 — Commit once, deliver asynchronously

Modify `internal/storage/store.go` (migrate and Save) and `internal/control/server.go` (save). Create `internal/storage/outbox.go`, `internal/storage/outbox_test.go`, `internal/control/alerts.go` and `internal/control/alerts_test.go`.

- [ ] Add migration 2 for both databases. Preserve Store.Save as a wrapper around SaveWithAlerts for existing callers. Insert rows after the generation check and before tx.Commit. Use bound parameters. Do not update human review versions when claiming or finishing jobs.

```sql
CREATE TABLE cmc_alerts (
  workspace TEXT NOT NULL, seq BIGINT NOT NULL, profile TEXT NOT NULL,
  action TEXT NOT NULL, occurred BIGINT NOT NULL, status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, due BIGINT NOT NULL,
  lease_until BIGINT NOT NULL DEFAULT 0, lease_id TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (workspace, seq, profile)
);
CREATE INDEX cmc_alerts_due ON cmc_alerts(workspace,status,due);
```

- [ ] Use UTC Unix seconds. Build one row per matching profile from the full unsent audit slice `d.Audit[d.sent:]`, using its original one-based audit index. Never rely on the bell's 50-item display limit or replay old events after enabling routes. A workspace conflict must roll back the outbox insert.
- [ ] Claim one due row at a time with a conditional update on the key and expired lease, check RowsAffected, use a unique lease ID and a 30-second lease. Finish only with the same lease ID. Release the database connection before network I/O. Recheck routing before dispatch. Cancel queued work on removal and require a new profile name for destination changes.
- [ ] Run one bounded worker per server with context cancellation and a 5-second request timeout. Retry timeouts, 429 and 5xx with jitter and delays of 30 seconds, 2 minutes and 10 minutes. Respect longer Retry-After delays within a 24-hour delivery deadline. Treat other 4xx and redirects as terminal. Retain terminal rows for seven days and prune in small batches. Expire outstanding rows at the deadline. Do not create audit events for delivery outcomes.
- [ ] Expose pending count, last successful acceptance and last failure category per profile via owner-only GET /api/notification-routes. Distinguish transport acceptance from a human reading the message. At-least-once delivery can produce duplicates after a crash.

### Task 3 — Provider adapters and settings

Modify `web/src/Integrations.tsx`, `web/src/App.tsx`, `docs/integrations.md`, `docs/api.md`. Create `web/src/NotificationRoutes.tsx` and `web/tests/alerts.test.mjs`.

- [ ] Use a fixed, operator-approved workspace label and a stable event reference. Do not include policy text, user identities, device names or tokens. Encode typed objects with encoding/json. Example bodies follow in Slack, Teams and generic order.

```json
{"text":"CMC · Operations · Rollout paused · Event 42"}
```
```json
{"type":"message","attachments":[{"contentType":"application/vnd.microsoft.card.adaptive","content":{"type":"AdaptiveCard","version":"1.2","body":[{"type":"TextBlock","text":"CMC · Operations · Rollout paused · Event 42","wrap":true}]}}]}
```
```json
{"schema":"cmc.event.v1","eventId":"operations-42","action":"paused","at":"2027-01-05T08:05:00Z"}
```

- [ ] Use notificationLabel from the operator file, constrained to lowercase ASCII letters, digits and hyphens, 1–48 characters. Require unique stable labels across workspaces sharing a receiver. Use the generic event ID as an Idempotency-Key header. Send bearer credentials only to the matching generic profile. Use [Slack's incoming webhook instructions](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/) and [Teams Workflows](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/add-incoming-webhook). Document a Teams workflow co-owner and supported trigger authentication. Do not assume that a tenant permits anonymous triggers.
- [ ] Build an owner-only settings form with destination checkboxes, event filters, status and a local sample preview. Never send a message on setup or save. Include a warning about already in-flight requests on disable.
- [ ] Add TestAlertPayload, TestAlertLease and TestAlertCommit using synthetic TLS receivers and a fake clock. Cover rollback, two workers, restart, deduplication key, disabled routes, redaction, timeout, provider throttling and a receiver rejecting credentials. Include both database engines when available.
- [ ] When [verification is enabled](2026-12-28-platform-roadmap.md#verification-policy), run `go test -p 1 -timeout 90s ./internal/storage ./internal/control ./internal/integrations -run TestAlert`, then `python3 tests/browser.py`. Expect no requests on failed commits or disabled routes. Commit with `git commit -m "Route committed deployment events to approved destinations"`.
