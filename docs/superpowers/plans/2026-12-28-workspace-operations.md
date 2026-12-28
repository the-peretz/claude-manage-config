# Workspace operations implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development with the checkboxes below.

**Goal:** Manage dashboard access, find audit records and follow deployment progress without leaving the workspace.

**Architecture:** Retain the existing JSON storage format. Accounts with explicitly empty roles are disabled. Reuse append-only audit positions for notifications without modifying workspace versions, exposing private account details or automatically refreshing pending decisions.

**Tech stack:** Go net/http, React, TypeScript, Vite.

### Task 1 — Owner access and deployment feed

- [ ] Modify internal/control/server.go and create internal/control/operations.go. Add an owner-only sorted `accounts` array of `{username,roles}` and `currentUser` to authenticated workspace state. Never serialize auth.Account, password fields or credential hashes.
- [ ] Reuse POST /api/accounts for creation. Add versioned owner-only POST /api/accounts/roles with username and explicit roles. Validate unique known roles, reject null, missing roles and self-edits. Empty array disables login, including SSO. Revoke sessions belonging to the affected user and record a change in the same transaction. Re-enabling requires selecting roles. Keep service tokens separate.
- [ ] Implement authenticated GET /api/notifications returning `{total,events:[{sequence,at,action,actor,id}]}`. Use the 1-based audit index as sequence, total as audit length. Include the latest 50 assignment, pause, approval-needed, completion, recovery, drift, failure and restoration failure events newest first. Match non-owner redaction. No writes.

### Task 2 — Dashboard tools

- [ ] Update web/src/App.tsx and add web/src/Operations.tsx and web/src/operations.css. In Settings let owners create accounts, edit roles, disable or restore access. Confirm access changes and clear passwords. Use the same versioned change path. Protect the current user.
- [ ] Replace the Audit table with newest-first paginated search over visible values, action and date filters, clear controls and result counts. Preserve redaction.
- [ ] Add a deployment bell with recent events, an unread badge and mark-read control. Keep read position local to this session. Read /api/notifications on initial load, open and every 60 seconds while visible. Cancel requests and timers on logout or unmount. Display failures. Never replace workspace state from this feed.

### Task 3 — Integrate

- [ ] Document routes, role behavior, notification limits and privacy in docs/api.md, docs/server.md and README.md. Distinguish source from beta.1.
- [ ] Obtain specification and code reviews, run `python3 scripts/build.py` with limited workers, `git diff --cached --check` and `gitleaks git --staged --redact --no-banner .`. Expect clean output. Skip test suites per user direction.
- [ ] Commit with [skip ci], fast-forward public main and push. Compare the GitHub main SHA to local HEAD, remove the temporary worktree and leave the current prerelease unchanged.
