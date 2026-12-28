# Fleet compliance and downloadable PDFs implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Show which devices have fresh evidence for their assigned release and export exactly the reviewed snapshot.

**Architecture:** Compute a single server-timestamped, read-only snapshot from the current workspace document. Render the screen and PDF from the same response. Avoid new storage, external rendering services and browser print dialogs.

**Tech stack:** Go, React, TypeScript, dynamically imported pdf-lib and the existing package notice generator.

---

### Task 1 — Define the evidence and denominator

Create `internal/control/compliance.go` and `internal/control/compliance_test.go`. Modify `internal/control/server.go` after bearer authentication and before generic POST handling.

- [ ] Write TestComplianceSnapshot using a fixed UTC time. Include revoked, unassigned, fresh verified, stale verified, mismatched observed, failed, drift and missing observations. Use the loaded Document, not the state view that replaces stale statuses with unknown.
- [ ] Modify internal/control/delivery.go in both advance and recoverRelease. Reset the newly assigned device’s At to time.Time{}, Observed to the empty string and Status to unknown together with Assigned. A new assignment must start without evidence. Keep previous reports in audit history to the extent already recorded. For existing snapshots with unknown status, suppress old observation IDs and timestamps in the report. Never clear data on a read.
- [ ] Add TestComplianceReassignment for a new assignment and a recovery assignment after a stale report. Both start pending without an observation time and become verified only after the corresponding report.
- [ ] Implement the following classification rule. Treat drift with an old observed ID as drift because recordReport deliberately records the older observation. Compare against the device's own assignment. Do not compare every department to the most recently approved global revision.

```go
func evidence(d Device, now time.Time) string {
    switch {
    case d.Revoked:
        return "revoked"
    case d.Assigned == "":
        return "unassigned"
    case d.Status == "unknown" || d.At.IsZero() || d.At.After(now):
        return "pending"
    case now.Sub(d.At) > 15*time.Minute:
        return "stale"
    case d.Status == "drift", d.Status == "failed", d.Status == "restore_failed":
        return d.Status
    case d.Status == "verified" && d.Observed == d.Assigned:
        return "verified"
    default:
        return "pending"
    }
}
```

- [ ] Count non-revoked assigned devices in the denominator. Count only verified devices in the numerator. Return both integers. Show one decimal place and “No assigned devices” for a zero denominator. Report revoked and unassigned separately. A fresh observation exactly 15 minutes old still qualifies.
- [ ] Add admin-only GET /api/reports/compliance. Allow optional platform, department, group and revision query parameters with intersection semantics. Validate known target values, valid slugs and approved revision IDs. If groups are absent omit those controls and reject unsupported filters. Never silently widen scope.
- [ ] A revision filter uses the union of frozen rollout IDs, including later superseded devices. Label this as current evidence for the reviewed cohort. Classify a currently assigned device on a different revision as superseded and count it separately outside the selected revision denominator. Include a distinct missing-device count and flag missing records as exceptions. A release without frozen recipients has an empty cohort. Department and group filters reflect current membership and must be labeled accordingly.
- [ ] Return `{workspace,asOf,version,filters,freshnessSeconds:900,verified,assigned,counts,rows}` with rows sorted by device ID. Use a single now value. Rows contain only ID, platform, relevant group labels, assigned and observed IDs, report time and status. Never include account information, secrets, source YAML, prompts, paths or audit actors. Use the existing no-store response header.

### Task 2 — Dashboard and direct download

Create `web/src/Compliance.tsx`, `web/src/compliance.css` and `web/src/compliancePdf.ts`. Modify `web/src/App.tsx`, `web/package.json` and `web/package-lock.json`.

- [ ] Add an admin-only Reports tab, applied filter summary, UTC capture time, scope, counts, paginated evidence and exception rows. Explain that this is point-in-time evidence of installed file state. The system cannot attest client enforcement, regulatory certification or historical uptime.
- [ ] On changed filters clear the exportable snapshot immediately. Cancel outdated requests. On refresh failure show an error and disable export until a successful load. Distinguish a busy page from an empty result. Capture the exact snapshot object on download and include all matching rows, regardless of table pagination.
- [ ] In web, run `npm install --save-exact pdf-lib` during implementation. Review the locked dependency tree and distribution notices. Load it only on download. Keep the PDF generator in a separate module. Use standard PDF fonts with an explicit reversible ASCII escape for unsupported characters. Label escaped identifiers and wrap long IDs without truncation.
- [ ] Start each document with the report name, workspace, UTC timestamp, applied criteria, totals, freshness rule and limitations. Use landscape pages with repeated column headings and page numbers. Reserve footer space and add pages before a row crosses the margin. Avoid splitting a device row across pages.
- [ ] Use a worker for large exports. Disable repeated clicks during generation, support cancellation by terminating the worker on navigation or logout, and release the object URL. Bundle the worker as JavaScript via Vite. No remote fonts or PDF service. Use the following download pattern after producing bytes.

```ts
const bytes = await pdf.save();
const url = URL.createObjectURL(new Blob([new Uint8Array(bytes)], {type:"application/pdf"}));
const link = document.createElement("a");
link.href = url;
link.download = "cmc-compliance-" + snapshot.asOf.slice(0, 10) + ".pdf";
link.click();
setTimeout(() => URL.revokeObjectURL(url), 1000);
```

### Task 3 — Evidence consistency and distribution

Create `web/tests/compliance.test.mjs` and `docs/compliance.md`. Modify `docs/index.md`, `docs/api.md` and `README.md`. Inspect `scripts/package.py` and `scripts/install.py` before shipping the new dependency.

- [ ] Document who can download files, where they are saved, the definition of each status, retention guidance and what a superseded device means. State that exported files are sensitive and unsigned. Keep the access rule explicit. Existing workspace readers still see inventory through state.
- [ ] Add TestComplianceAccess for 401, non-admin 403, admin 200, restrictive filters, malformed criteria and no mutation. In the browser fixture capture the displayed time, refresh the underlying data independently, then download. Confirm the PDF matches the displayed snapshot including filters, numerator and denominator. Include a multipage fixture and a long workspace name.
- [ ] When [verification is enabled](2026-12-28-platform-roadmap.md#verification-policy), run `go test -p 1 -timeout 90s ./internal/control -run TestCompliance`, then `python3 tests/browser.py`. Expect 50.0% for one fresh match and one drift. Inspect PDF readability and page breaks with a local viewer using synthetic data.
- [ ] Check that all production dependency notices are bundled and all lazy chunks and worker files satisfy the package and installer allowlists. If dependencies omit license files, obtain reviewed notices before distribution. Keep archive allowlists narrow. Commit with `git commit -m "Report current assignment evidence and export PDF snapshots"`.
