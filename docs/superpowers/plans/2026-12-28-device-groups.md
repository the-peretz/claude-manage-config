# Device groups and department policies implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Let administrators maintain departments and groups, then let editors release distinct policies to each cohort.

**Architecture:** Use one optional department and multiple named groups per device. An editor selects a department or group in a rollout stage, and the server stores the resolved IDs alongside the selector in the reviewed revision.

**Tech stack:** Go workspace document, React fleet inventory, TypeScript rollout editor.

---

### Task 1 — Maintain membership

Create `internal/control/groups.go` and `internal/control/groups_test.go`. Modify `internal/control/delivery.go` (Device), `internal/control/server.go` (state view and versioned writes).

- [ ] Add TestGroupMembership using the `request` helper from server_test.go. Cover admin, non-admin, stale version, unknown ID, revoked ID and a batch with one bad ID. The entire batch must be atomic.
- [ ] Extend Device with optional `Department string` and `Groups []string` using lower-case JSON names and omitempty. Derive the directory from current membership. A group disappears after its last member leaves. The old empty values mean unclassified.
- [ ] Add versioned admin-only POST /api/devices/membership with the body below. Validate the entire input before changing any device. A missing department or groups key preserves that field. Empty string clears a department, empty array clears groups. Reject null or a request with neither change.

```json
{"version":12,"devices":["fin-01","fin-02"],"department":"finance","groups":["pilot","laptops"]}
```

- [ ] Use the same device identifiers as enrollment. Require 1–500 distinct devices, up to 32 groups per device and lowercase slugs matching `^[a-z0-9][a-z0-9-]{0,47}$`. Reject duplicates and sort groups. Record one `membership changed` audit event per changed device and commit once. Never rewrite existing assignments or candidate membership.
- [ ] Add `web/src/Membership.tsx` and integrate with `web/src/Fleet.tsx` and `web/src/App.tsx`. Show department and group filters, explicit device selection and admin-only bulk edits. Confirm how many devices will have their memberships replaced. Clear selection after refresh, removal or success.

### Task 2 — Freeze recipients

Modify `internal/control/delivery.go` (Stage, plan), `internal/control/json.go` (freezeRollout) and `internal/control/groups.go`. Keep existing explicit device stages valid.

- [ ] Add optional `Selector *Selector` to Stage with JSON name `selector,omitempty`. Use two fields `kind` and `name`. Accept exactly one source per incoming stage, either explicit device IDs or one selector. Example input follows.

```json
{"stages":[{"selector":{"kind":"department","name":"finance"},"windowSeconds":300,"minSuccess":100,"maxFailure":0}]}
```

- [ ] Resolve in freezeRollout before the revision digest. Split strict decoding and plan validation into helpers. The resolution loop for an already validated selector is below.

```go
ids := []string{}
for id, dev := range d.Fleet {
    if dev.Revoked || dev.Target != r.Target { continue }
    if (sel.Kind == "department" && dev.Department == sel.Name) ||
        (sel.Kind == "group" && slices.Contains(dev.Groups, sel.Name)) {
        ids = append(ids, id)
    }
}
slices.Sort(ids)
```

- [ ] Reject empty matches and overlap across stages with actionable errors. Keep selector and sorted resolved IDs in the frozen JSON. Existing explicit device ordering stays unchanged. In approval and stage advancement use only frozen IDs. Never call selector resolution on a stored plan.
- [ ] At approval reject a revoked, missing or wrong-platform frozen device. Immediately before every forward assignment, including a delayed first stage, revalidate all frozen IDs for that stage in the same generation-checked transaction. If a device becomes ineligible, pause that stage with an audit event before assigning anyone in it. On a generation conflict reload and revalidate before retry. Require a new reviewed plan. A changed group alone never adds or removes recipients.
- [ ] Add TestGroupFreeze. For Finance Linux A and B and Finance Windows C, a Linux selector yields A and B. Move B to Sales and add D after submission. The frozen candidate retains A and B. A new draft resolves A and D.

### Task 3 — Department policy workflow

Modify `web/src/RolloutEditor.tsx`, `web/src/App.tsx`, `docs/rollouts.md`, `docs/api.md`. Create `web/tests/groups.test.mjs`.

- [ ] Add a stage source picker for devices, department or group. Show the selected platform, matching IDs, excluded devices and overlap errors. Teach the raw JSON parser about selector stages. Render the server-resolved list and count on preview and review.
- [ ] When copying a frozen draft into the editor, default to explicit IDs by removing selector metadata from the editable copy. Offer “Resolve current members” explicitly, clearing the old IDs. Show changed membership before resubmission.
- [ ] Demonstrate separate Finance and Engineering policies through two sequential reviewed releases. A release targets one platform. Wait for the first rollout to finish before starting another. Devices outside the new cohort keep their assignments. Display each device's assigned revision. When targeting already assigned devices, show the prior revision and warn that the new assignment replaces the entire policy.
- [ ] Document the choice of snapshot targeting. New members require another review. Do not silently merge policies across groups. Test the review list, explicit re-resolution and non-admin read-only view.
- [ ] When [verification is enabled](2026-12-28-platform-roadmap.md#verification-policy), run `go test -p 1 -timeout 90s ./internal/control -run 'TestGroup'` then `python3 tests/browser.py`. Expect stable frozen IDs, atomic authorization failures and no extra assignments. Commit with `git commit -m "Target reviewed releases by department and device group"`.
