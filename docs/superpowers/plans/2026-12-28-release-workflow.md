# Release workflow implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development with the steps below.

**Goal:** Let editors select rollout stages and inspect the exact server output without replacing the pending candidate. Let administrators retrieve signed packages directly from release history.

**Architecture:** Keep the existing draft format, approval model and signing path. Use the same Go handler for preview and submission through the revision digest, then return before mutation on preview. Use one rollout JSON value in React so the visual controls and advanced text cannot diverge.

**Tech stack:** Go net/http, React, TypeScript, diff, Vite.

### Task 1 — Build a stage editor

- [x] Create web/src/RolloutEditor.tsx and web/src/rollout.css. Export a default component receiving `{value:string,onChange:(value:string)=>void,target:string,devices:Record<string,unknown>[],history:{id:string,target:string}[]}`.
- [x] Render stages in order. Include searchable enrolled device choices, per-stage windows, success and failure percentages, automatic advancement, optional recovery revision and rollback thresholds. New stages begin with `{devices:[],windowSeconds:300,minSuccess:100,maxFailure:0,automatic:false}`. Leave the initial plan empty.
- [x] Preserve invalid or extended JSON for manual correction. Surface unavailable devices after target changes, prevent duplicate assignments and keep raw JSON editable. Use explicit non-submitting controls. Review against internal/control/delivery.go and docs/rollouts.md.

### Task 2 — Preview and deliver

- [x] Update internal/control/server.go to share `case "/api/drafts", "/api/preview":` through the digest. Return `{"revision":rev,"signingConfigured":len(s.SigningKey)==ed25519.PrivateKeySize}` for preview before any draft append, event, commit or package generation. Preserve the authenticated editor/admin gate and workspace version check. Add sorted `packageIds` for admin responses to state using only keys with nonempty package data.
- [x] Integrate RolloutEditor in web/src/App.tsx. Offer explicit preview in New draft. Compare rendered settings and managed assets with the active revision including deletions, show device and stage totals, signing readiness, and warn before replacing a pending review. Invalidate the displayed result on edits or version changes. Preserve explicit submit for existing users.
- [x] In release history allow admins to download available packages with an authenticated GET to /api/package?id=ID. Save original response bytes as a Blob, revoke temporary URLs, and surface errors without exposing tokens.
- [x] Update docs/api.md, docs/editor.md, docs/rollouts.md and README.md. Explain the dashboard behavior, preview limitations and source availability relative to beta.1.

### Task 3 — Review and integrate

- [x] Use separate specification and quality reviews. Resolve any material findings before integration. User requested no tests. Run `python3 scripts/build.py` with bounded resources to produce the dashboard and binaries.
- [x] Run `git diff --cached --check` and `gitleaks git --staged --redact --no-banner .`. Expect clean staged changes. Commit with [skip ci], fast-forward the public main branch and push. Confirm the remote SHA. Leave the existing beta tag and its assets unchanged.

The dashboard and three native commands built successfully. No test suites or runtime checks were run.
