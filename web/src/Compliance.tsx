import { useLayoutEffect, useState, useRef } from "react";
import { selectors } from "./Membership";
import {
  statuses,
  criteria,
  rate,
  limitations,
  type Snapshot,
  type Filters,
} from "./evidence";
import "./compliance.css";

const size = 25;
export default function Compliance({
  request,
  devices,
  revisions,
}: {
  request: (
    path: string,
    body?: unknown,
    signal?: AbortSignal,
  ) => Promise<Snapshot>;
  devices: Record<string, unknown>[];
  revisions: string[];
}) {
  const [filters, setFilters] = useState<Filters>({});
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [page, setPage] = useState(0);
  const [error, setError] = useState("");
  const [pdfError, setPdfError] = useState(false);
  const [exporting, setExporting] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const worker = useRef<Worker | null>(null);
  function cancel() {
    worker.current?.terminate();
    worker.current = null;
    setExporting(false);
  }
  function reload(next: Filters) {
    pending.current?.abort();
    cancel();
    setPdfError(false);
    setSnapshot(undefined);
    setError("");
    setPage(0);
    setFilters({ ...next });
  }
  useLayoutEffect(() => {
    const controller = new AbortController();
    pending.current = controller;
    const query = new URLSearchParams(filters).toString();
    request(
      "reports/compliance" + (query ? "?" + query : ""),
      undefined,
      controller.signal,
    )
      .then((s) => {
        if (!controller.signal.aborted) setSnapshot(s);
      })
      .catch(() => {
        if (!controller.signal.aborted)
          setError(
            "Could not load evidence. Refresh the report or sign in again.",
          );
      });
    return () => {
      controller.abort();
      worker.current?.terminate();
      worker.current = null;
    };
  }, [filters, request]);
  function download(s: Snapshot) {
    if (worker.current) return;
    setPdfError(false);
    setExporting(true);
    function fail() {
      cancel();
      setPdfError(true);
    }
    try {
      const w = new Worker(new URL("./compliancePdf.ts", import.meta.url), {
        type: "module",
      });
      worker.current = w;
      w.onerror = w.onmessageerror = () => {
        if (worker.current === w) fail();
      };
      w.onmessage = ({ data }) => {
        if (worker.current !== w) return;
        if (!(data instanceof Uint8Array)) {
          fail();
          return;
        }
        try {
          const url = URL.createObjectURL(
            new Blob([new Uint8Array(data)], { type: "application/pdf" }),
          );
          setTimeout(() => URL.revokeObjectURL(url), 1000);
          const link = document.createElement("a");
          link.href = url;
          link.download = "cmc-compliance-" + s.asOf.slice(0, 10) + ".pdf";
          link.click();
          cancel();
        } catch {
          fail();
        }
      };
      w.postMessage(s);
    } catch {
      fail();
    }
  }
  const options = {
    platform: ["linux", "macos", "windows"],
    ...selectors(devices),
    revision: revisions,
  };
  const names = {
    platform: "Platform",
    department: "Current department",
    group: "Current group",
    revision: "Reviewed cohort",
  };
  return (
    <section className="panel evidence">
      <div className="row">
        <h2>Fleet compliance</h2>
        <div className="actions">
          <button className="quiet" onClick={() => reload(filters)}>
            Refresh report
          </button>
          {exporting ? (
            <button onClick={cancel}>Cancel PDF</button>
          ) : (
            <button
              disabled={!snapshot}
              onClick={() => snapshot && download(snapshot)}
            >
              Download PDF
            </button>
          )}
        </div>
      </div>
      <p>{limitations}</p>
      <div className="criteria">
        {(Object.keys(names) as (keyof Filters)[]).map((k) =>
          options[k].length || filters[k] ? (
            <label key={k}>
              {names[k]}
              <select
                value={filters[k] ?? ""}
                onChange={(e) => {
                  const next = { ...filters };
                  if (e.target.value) next[k] = e.target.value;
                  else delete next[k];
                  reload(next);
                }}
              >
                <option value="">All</option>
                {filters[k] && !options[k].includes(filters[k]!) && (
                  <option value={filters[k]}>{filters[k]}</option>
                )}
                {options[k].map((v) => (
                  <option key={v} value={v}>
                    {v}
                  </option>
                ))}
              </select>
            </label>
          ) : null,
        )}
      </div>
      {error ? (
        <p role="alert">{error}</p>
      ) : !snapshot ? (
        <p role="status">Loading evidence…</p>
      ) : (
        <>
          <div className="evidence-summary">
            <h3>{rate(snapshot)}</h3>
            {snapshot.assigned > 0 && (
              <progress
                aria-label="Verified assignments"
                value={snapshot.verified}
                max={snapshot.assigned}
              />
            )}
          </div>
          <p>
            {snapshot.workspace} · {snapshot.asOf} UTC · Review version{" "}
            {snapshot.version}
          </p>
          <p>{criteria(snapshot)}</p>
          <dl className="evidence-counts">
            {statuses.map((status) => (
              <div key={status}>
                <dt>{status.replaceAll("_", " ")}</dt>
                <dd>{snapshot.counts[status] ?? 0}</dd>
              </div>
            ))}
          </dl>
          <p>
            Only matching verified observations within{" "}
            {snapshot.freshnessSeconds / 60} minutes count. Revoked, unassigned,
            missing and superseded devices are outside the denominator. The
            unsigned PDF contains sensitive identifiers for all matching
            devices.
          </p>
          {pdfError && (
            <p role="alert">PDF generation failed. Try a smaller scope.</p>
          )}
          {!snapshot.rows.length ? (
            <p>No matching devices.</p>
          ) : (
            <>
              <div className="scroll">
                <table>
                  <thead>
                    <tr>
                      {[
                        "Device",
                        "Platform",
                        "Department / groups",
                        "Assigned",
                        "Observed",
                        "Report (UTC)",
                        "Status",
                      ].map((h) => (
                        <th key={h}>{h}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {snapshot.rows
                      .slice(page * size, (page + 1) * size)
                      .map((r) => (
                        <tr key={r.id}>
                          <td>{r.id}</td>
                          <td>{r.platform ?? "—"}</td>
                          <td>
                            {r.department || "—"} /{" "}
                            {r.groups?.join(", ") || "—"}
                          </td>
                          <td>{r.assigned || "—"}</td>
                          <td>{r.observed || "—"}</td>
                          <td>{r.at || "—"}</td>
                          <td>
                            <strong
                              className={
                                r.status === "verified" ? "chip" : "exception"
                              }
                            >
                              {r.status}
                            </strong>
                          </td>
                        </tr>
                      ))}
                  </tbody>
                </table>
              </div>
              <div className="row">
                <button
                  className="quiet"
                  disabled={!page}
                  onClick={() => setPage(page - 1)}
                >
                  Previous
                </button>
                {page * size + 1}–
                {Math.min(snapshot.rows.length, (page + 1) * size)} of{" "}
                {snapshot.rows.length}
                <button
                  className="quiet"
                  disabled={(page + 1) * size >= snapshot.rows.length}
                  onClick={() => setPage(page + 1)}
                >
                  Next
                </button>
              </div>
            </>
          )}
        </>
      )}
    </section>
  );
}
