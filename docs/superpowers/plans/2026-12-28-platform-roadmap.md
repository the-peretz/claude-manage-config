# Platform improvements implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Deliver five independently reviewable upgrades to the public platform without changing the existing beta.

**Architecture:** Start at main commit b80aaaa. Reuse versioned workspace writes, the existing review digest and signed device assignments. Each linked plan defines a usable increment and the controls that must survive integration.

**Tech stack:** Go, SQLite and PostgreSQL, React, TypeScript, Vite, Playwright.

---

## Implementation sequence and scope

These five increments are implemented for source builds. Each increment received a scope review and a code quality review. The individual plan checklists describe the original tasks and acceptance scenarios. Runtime verification remains open under the verification policy below. The existing beta packages predate this work.

| Order | Plan | Operator outcome | Prerequisite |
| --- | --- | --- | --- |
| 1 | [Policy import and export](2026-12-28-policy-transfer.md) | Move a YAML policy between workspaces and preview it before review | Existing draft preview |
| 2 | [Device groups and departments](2026-12-28-device-groups.md) | Target a department or pilot group and inspect the exact devices | Existing rollout editor |
| 3 | [Scheduling](2026-12-28-maintenance-windows.md) | Control assignment times without weakening approval or recovery | Existing rollout engine, integrate frozen membership from 2 when present |
| 4 | [Outbound notifications](2026-12-28-outbound-alerts.md) | Route committed deployment events to approved channels | Existing notification feed, include scheduling actions when present |
| 5 | [Compliance reports](2026-12-28-compliance-reports.md) | Download timestamped evidence for a fleet or department | Existing device reports, optional filters from 2 |

The numbering follows implementation order. Policy transfer is the smallest change. Targeting before scheduling makes it possible to explain precisely who receives a scheduled change. Reports come last so their scope and exceptions reflect the other work. Steps 1 and 4 can ship independently. Coordinate changes to shared files, particularly web/src/App.tsx and internal/control/server.go.

## Integration checklist

- [x] Start a separate branch for each increment, stacking changes from the public main baseline. Read the linked plan, [platform design](../specs/2026-12-27-platform-design.md) and [contracts](contracts.md). Keep the private repository untouched.
- [x] Use one implementer per task. Review the diff against its acceptance examples, then review maintainability, data exposure, permissions and compatibility. Resolve material issues before merging.
- [x] Keep all new JSON fields optional for old documents. Do not regenerate historical IDs, signatures or approved revision contents. Old clients can continue to submit ungrouped, unscheduled rollouts. Deploy matching UI and server versions.
- [x] Document backup and rollback before the storage or schedule changes. Stop older replicas before enabling scheduled assignments. Older servers may ignore new fields and assign early. Roll back only after draining or cancelling schedules and reconciling device sequences. Restore a compatible database and key set together.
- [x] Build with `GOMAXPROCS=2 GOFLAGS=-p=1 python3 scripts/build.py`. Expect a bundled dashboard and three native commands. Run `git diff --cached --check` and `gitleaks git --staged --redact --no-banner .` before each scoped commit.

## Verification policy

The current instruction skips test runs. Commands and fixtures in the linked plans are for later verification if that instruction changes. Run one bounded job at a time. For a Go fixture, add the named case first, observe the missing behavior, then implement and rerun. Browser checks use `python3 tests/browser.py` once after building, with the existing disposable server, Chrome cleanup and `web/tests/*.test.mjs` convention. Limit the Node test runner to one worker. Use synthetic accounts and loopback sinks. Never send live messages, roll out real policies or publish a release as a verification step.

## End-to-end acceptance example

A Linux pilot has two Finance devices and one Engineering device. Import a policy, target Finance, inspect the two frozen IDs, schedule a Tuesday UTC window, then approve. Moving another device to Finance must leave the two reviewed IDs unchanged. Check that assignment waits for the window. After one verified report and one drift report, a configured destination should receive the drift event. The report for those two assigned devices must show one verified, one drift and 50% verified. The PDF must identify its capture time and the population used. Keep current-department filters separate from the original release cohort.

## Boundaries

Directory synchronization, automatic policy merging, guaranteed endpoint install times, recurring calendars and third-party compliance certification are separate decisions. Existing signed packages and the external audit request remain scoped to their original revisions. A follow-up audit would need to include the new source changes.
