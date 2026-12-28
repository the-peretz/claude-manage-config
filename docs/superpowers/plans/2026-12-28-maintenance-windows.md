# Scheduled deployments and maintenance windows implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Schedule a rollout for a future instant and limit new assignments to reviewed maintenance windows.

**Architecture:** Extend the existing Plan with an optional schedule. The existing server evaluation loop, device reports and manual advance route use the same time gate. Persist waiting state with the workspace so restarts require no local timers.

**Tech stack:** Go time, SQLite and PostgreSQL optimistic commits, React, TypeScript.

---

### Task 1 — Freeze a concrete schedule

Create `internal/control/schedule.go` and `internal/control/schedule_test.go`. Modify `internal/control/delivery.go` (Plan and Progress) and `internal/control/json.go` (freezeRollout).

- [ ] Write TestScheduleBounds using injected UTC times at one second before opening, exactly opening, exactly closing and after the final window. Add an unscheduled control case.
- [ ] Use `Schedule *Schedule` with JSON tag `schedule,omitempty` on Plan. Accept a start instant alone, windows alone, or both. Require explicit RFC3339 offsets, whole seconds and at most 32 ordered non-overlapping one-time windows. Normalize timestamps to UTC before hashing. Reject empty schedules, end before or equal to start, windows shorter than 60 seconds and configurations with no usable future interval at submission. Never reject stored schedules solely because time has passed.

```json
{
  "stages":[{"devices":["pilot-01"],"windowSeconds":300,"minSuccess":100,"maxFailure":0}],
  "schedule":{"notBefore":"2027-01-05T08:00:00Z","windows":[
    {"start":"2027-01-05T08:00:00Z","end":"2027-01-05T09:00:00Z"},
    {"start":"2027-01-06T08:00:00Z","end":"2027-01-06T09:00:00Z"}
  ]}
}
```

- [ ] Define `Schedule.NotBefore *time.Time` and `Schedule.Windows []Window` with Window.Start and Window.End of type time.Time. Call the following pure gate from all forward assignment paths. Validation rejects windows that end at or before notBefore.

```go
func gate(s *Schedule, now time.Time) string {
    if s == nil { return "open" }
    if s.NotBefore != nil && now.Before(*s.NotBefore) { return "scheduled" }
    if len(s.Windows) == 0 { return "open" }
    for _, w := range s.Windows {
        if now.Before(w.Start) { return "scheduled" }
        if now.Before(w.End) { return "open" }
    }
    return "expired"
}
```

### Task 2 — Gate only new assignments

Modify `internal/control/delivery.go` (prepare, advance, evaluate, RunRollouts), `internal/control/server.go` (approve, advance and cancel), `internal/control/operations.go` (feed) and `internal/control/schedule_test.go`.

- [ ] Preserve the one-progress-per-workspace rule. Require the approver to explicitly confirm replacement of any nonterminal rollout before approving a scheduled one. Block the reverse replacement of a pending schedule without the same confirmation. Bind confirmation to the expected active ID and version. Reject an already expired candidate before signing.
- [ ] Keep the approved revision as Active, separate from individual devices’ Assigned values. Store `Progress.Index=-1` and status `scheduled` until first assignment. Never index stages with -1. Before any later assignment use the last assigned index, preserve its Started timestamp and remember the next stage with an optional pending index. Do not reset the observation window while waiting.
- [ ] The first stage needs the original approval. For later stages require the preceding gate to pass. A manual advance outside the window returns 409 and records no latent manual approval. Show the next opening and require another click. Automatic stages recheck current reports at opening, including freshness. A paused stage still needs manual intervention.
- [ ] Evaluate recovery and failure thresholds even when the next assignment is waiting. A preauthorized emergency rollback can occur outside windows. Never delay the completion of an already assigned final stage. If no window remains for an unassigned stage, record `schedule expired` once, stop further expansion and preserve observation for any required recovery of exposed devices.
- [ ] Add versioned approver-only `POST /api/schedule/cancel` with active revision ID. Cancel future assignments, retain current assignments and recovery monitoring, and audit `schedule cancelled`. Changes to time bounds require a new draft. Do not treat cancellation as uninstall. Include scheduled, cancelled and expired transitions in the notification feed.
- [ ] Use the ticker only to wake RunRollouts. Read an injectable UTC clock immediately before each actual forward assignment, after loading the latest state and checking every frozen recipient of that stage for existence, platform and revocation. Never use the timestamp queued by the ticker. An ineligible recipient pauses the entire stage before any member is assigned. Use the same generation-checked commit for eligibility and assignment. A conflict requires a fresh load, clock and eligibility check.
- [ ] Add TestScheduleDelayedTick for a tick queued before closing but processed after closing, plus TestScheduleRevokedPilot for a revoked device in a delayed first stage. Neither may assign a single device.
- [ ] Persist transitions once via existing generation comparison. A concurrent loser reloads before retrying, never sends side effects before commit. Test restart, two competing evaluators, late reports, manual gating, cancellation, missing key and a missed window. A service returning during a later allowed window may assign once.

### Task 3 — Explain timing at the decision point

Create `web/src/ScheduleEditor.tsx` and `web/tests/schedule.test.mjs`. Modify `web/src/RolloutEditor.tsx`, `web/src/App.tsx`, `docs/rollouts.md`, `docs/api.md` and `docs/agent.md`.

- [ ] Add UTC date and time fields, local-time previews and an ordered window list. Keep schedule fields through stage edits and JSON round trips. Show the normalized schedule, next permitted start, frozen recipient count and current stage in review. Distinguish “Approved, waiting for assignment” from “Installed”.
- [ ] Guard progress display for negative and pending indices. Disable advance when waiting, expose cancel to approvers and show the last server evaluation time. Explain the 15-second evaluation cadence, observation duration and emergency recovery exception.
- [ ] State prominently that windows control assignment time. An offline agent can fetch already assigned content later. Offline package download and manual installation are separate operations. Require endpoint-side enforcement as a separate project if installation itself must be restricted.
- [ ] When [verification is enabled](2026-12-28-platform-roadmap.md#verification-policy), run `go test -p 1 -timeout 90s ./internal/control -run 'TestSchedule|TestRollout'` and then `python3 tests/browser.py`. Expect zero assignments before opening and exactly one transition on competing ticks. Commit with `git commit -m "Schedule approved rollout assignments in UTC windows"`.
