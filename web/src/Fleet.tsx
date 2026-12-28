import { Membership, memberships, selectors } from "./Membership";
import { useEffect, useRef, useState } from "react";
import { Copy, Monitor, Plus, ShieldOff } from "lucide-react";
import "./fleet.css";

type Entry = Record<string, unknown>;
type Props = {
  devices: Entry[];
  audit: Entry[];
  workspace: string;
  roles: string[];
  version: number;
  request: (path: string, body?: unknown) => Promise<any>;
  refresh: () => Promise<void>;
};

const platforms = { linux: "Linux", macos: "macOS", windows: "Windows" };
const states = {
  verified: "Verified",
  drift: "Drift",
  failed: "Failed",
  restore_failed: "Restore failed",
  stale: "Stale",
  pending: "Awaiting report",
  unassigned: "Unassigned",
  revoked: "Revoked",
};
type Health = keyof typeof states;
const reports = ["verified", "drift", "failed", "restore_failed"] as const;

function inventory(devices: Entry[]) {
  const now = Date.now();
  return devices
    .map((device) => {
      const at = Date.parse(String(device.at));
      const last = at > 0 ? new Date(at) : null;
      const report = reports.find((key) => key === device.status);
      const health: Health = device.revoked
        ? "revoked"
        : !device.assigned
          ? "unassigned"
          : last && now - at > 15 * 60_000
            ? "stale"
            : (report ?? "pending");
      return {
        ...memberships(device),
        id: String(device.id),
        target: String(device.target) as keyof typeof platforms,
        assigned: String(device.assigned || ""),
        observed: String(device.observed || ""),
        last,
        health,
      };
    })
    .sort((a, b) => a.id.localeCompare(b.id));
}

function CopyButton({ value, label }: { value: string; label: string }) {
  const [result, setResult] = useState("");
  return (
    <>
      <button
        type="button"
        className="quiet"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            setResult("Copied");
          } catch {
            setResult("Clipboard unavailable. Select and copy manually.");
          }
        }}
      >
        <Copy />
        Copy {label}
      </button>
      <span role="status">{result}</span>
    </>
  );
}

function Credentials({
  token,
  target,
  workspace,
  close,
}: {
  token: string;
  target: string;
  workspace: string;
  close: () => void;
}) {
  const [show, setShow] = useState(false);
  const windows = target === "windows";
  // Only interpolate simple workspace identifiers into the shell example.
  const name = /^[\w.-]+$/.test(workspace) ? workspace : "WORKSPACE_ID";
  const command =
    (windows ? ".\\agent.exe" : "./agent") +
    " run -root demo-root -workspace " +
    name +
    " -public signing.pub -server " +
    location.origin;
  return (
    <>
      <p>
        Save this token now. You cannot retrieve it after closing this window.
        Inject it as <code>CMC_DEVICE_TOKEN</code> through the device’s secret
        manager.
      </p>
      <div className="fleet-secret">
        <code>{show ? token : "••••••••••••••••••••"}</code>
        <div className="actions">
          <button className="quiet" onClick={() => setShow(!show)}>
            {show ? "Hide" : "Reveal"}
          </button>
          <CopyButton value={token} label="token" />
        </div>
      </div>
      <h3>Start the agent {windows ? "in PowerShell" : "in a shell"}</h3>
      <p>
        Install the native agent and trusted workspace public key separately.
        Replace demo-root with an existing protected directory. Use the server’s
        HTTPS origin for remote devices.
      </p>
      {name !== workspace && (
        <p>
          Replace WORKSPACE_ID with the shell-quoted workspace name{" "}
          <code>{workspace}</code>.
        </p>
      )}
      <pre>{command}</pre>
      <div className="actions">
        <CopyButton value={command} label="command" />
      </div>
      <p>
        Include this ID in a rollout for the same platform. Refresh Devices
        after assignment to check the first report.
      </p>
      <button onClick={close}>I saved the token</button>
    </>
  );
}

function DeviceDialog({
  devices,
  workspace,
  version,
  request,
  refresh,
  revoke,
  close,
}: Props & { revoke: string; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [id, setId] = useState(revoke);
  const [target, setTarget] = useState("linux");
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [revoked, setRevoked] = useState(false);
  const duplicate = !revoke && devices.some((device) => device.id === id);
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  async function submit() {
    setBusy(true);
    setError("");
    try {
      if (revoke) await request("revoke-device", { version, id });
      else {
        const result = await request("enroll", { version, id, target });
        setToken(result.token);
      }
    } catch (e) {
      setError(
        e instanceof Error
          ? e.message
          : "Request failed. Refresh the workspace.",
      );
      setBusy(false);
      return;
    }
    try {
      await refresh();
      if (revoke) close();
    } catch {
      if (revoke) setRevoked(true);
      setError(
        "Change saved. Refresh the workspace to see the latest devices.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <dialog
      className="fleet-dialog panel"
      ref={dialog}
      aria-labelledby="device-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!busy && !token) close();
      }}
    >
      {!revoke && (
        <div className="fleet-kicker">
          Step {token ? 2 : 1} of 2 · {workspace}
        </div>
      )}
      <h2 id="device-title">
        {revoked
          ? "Token revoked"
          : revoke
            ? "Revoke " + id + "?"
            : token
              ? "Provision " + id
              : "Enroll device"}
      </h2>
      {error && <div role="alert">{error}</div>}
      {revoked ? (
        <button onClick={close}>Close</button>
      ) : token ? (
        <Credentials {...{ token, target, workspace, close }} />
      ) : (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (!duplicate && !busy) void submit();
          }}
        >
          {revoke ? (
            <p>
              This permanently disables the device token. Installed files remain
              on disk. Re-enrollment requires a new ID.
            </p>
          ) : (
            <>
              <label>
                Device ID
                <input
                  required
                  maxLength={80}
                  pattern={"[A-Za-z0-9._\\-]+"}
                  placeholder="pilot-01"
                  value={id}
                  onChange={(e) => setId(e.target.value)}
                  disabled={busy}
                />
              </label>
              <p>
                {duplicate
                  ? "This ID is already in use. Choose a new ID."
                  : "Use up to 80 letters, digits, dots, underscores or hyphens."}
              </p>
              <label>
                Native platform
                <select
                  value={target}
                  onChange={(e) => setTarget(e.target.value)}
                  disabled={busy}
                >
                  {Object.entries(platforms).map(([key, name]) => (
                    <option key={key} value={key}>
                      {name}
                    </option>
                  ))}
                </select>
              </label>
            </>
          )}
          <div className="actions">
            <button
              disabled={busy || duplicate}
              className={revoke ? "fleet-danger" : ""}
            >
              {revoke ? "Revoke token" : "Create token"}
            </button>
            <button
              type="button"
              className="quiet"
              disabled={busy}
              onClick={close}
            >
              Cancel
            </button>
          </div>
        </form>
      )}
    </dialog>
  );
}

function RevisionID({ value }: { value: string }) {
  if (!value) return <>—</>;
  return (
    <details>
      <summary>
        <code>{value.slice(0, 10)}</code>
      </summary>
      <code>{value}</code>
    </details>
  );
}

export function Fleet(
  props: Props & { busy: boolean; change: (path: string, body: Entry) => void },
) {
  const rows = inventory(props.devices);
  const admin = props.roles.includes("admin");
  const [dialog, setDialog] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("");
  const [department, setDepartment] = useState("");
  const [group, setGroup] = useState("");
  const [selection, setSelection] = useState<string[]>([]);
  const directory = selectors(props.devices);
  useEffect(() => {
    if (department && !directory.department.includes(department))
      setDepartment("");
    if (group && !directory.group.includes(group)) setGroup("");
  }, [department, group, props.devices]);
  useEffect(
    () => setSelection([]),
    [props.devices, department, group, filter, query],
  );
  const visible = rows.filter(
    (row) =>
      (!department || row.department === department) &&
      (!group || row.groups.includes(group)) &&
      (!filter || row.health === filter) &&
      row.id.toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <section className="fleet panel">
      <div className="row">
        <h2>Device inventory · {rows.length}</h2>
        {admin && (
          <button onClick={() => setDialog("")}>
            <Plus />
            Enroll device
          </button>
        )}
      </div>
      {admin && dialog !== null && (
        <DeviceDialog
          {...props}
          revoke={dialog}
          close={() => setDialog(null)}
        />
      )}
      {!rows.length ? (
        <div className="empty">
          <Monitor size={36} />
          <h2>No devices enrolled</h2>
          <p>
            {admin
              ? "Enroll a device to include it in a rollout."
              : "An administrator can enroll devices in this workspace."}
          </p>
        </div>
      ) : (
        <>
          <div className="fleet-filters">
            <input
              type="search"
              aria-label="Search device IDs"
              placeholder="Search by device ID"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <select
              aria-label="Filter by health"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            >
              <option value="">All statuses</option>
              {Object.entries(states).map(([key, label]) => (
                <option key={key} value={key}>
                  {label} ({rows.filter((row) => row.health === key).length})
                </option>
              ))}
            </select>
          </div>
          <div className="membership-fields">
            <label>
              Department
              <select
                value={department}
                onChange={(e) => setDepartment(e.target.value)}
              >
                <option value="">All departments</option>
                {directory.department.map((n) => (
                  <option key={n}>{n}</option>
                ))}
              </select>
            </label>
            <label>
              Group
              <select value={group} onChange={(e) => setGroup(e.target.value)}>
                <option value="">All groups</option>
                {directory.group.map((n) => (
                  <option key={n}>{n}</option>
                ))}
              </select>
            </label>
          </div>
          {admin && selection.length > 0 && (
            <Membership
              selected={selection}
              busy={props.busy}
              change={props.change}
              clear={() => setSelection([])}
            />
          )}
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  {admin && <th>Select</th>}
                  <th>Device ID</th>
                  <th>Membership</th>
                  <th>Platform</th>
                  <th>Health</th>
                  <th>Assigned</th>
                  <th>Observed</th>
                  <th>Last report</th>
                  {admin && <th>Access</th>}
                </tr>
              </thead>
              <tbody>
                {visible.map((row) => (
                  <tr key={row.id}>
                    {admin && (
                      <td>
                        <input
                          type="checkbox"
                          aria-label={"Select " + row.id}
                          disabled={
                            row.health === "revoked" ||
                            (!selection.includes(row.id) &&
                              selection.length >= 500)
                          }
                          checked={selection.includes(row.id)}
                          onChange={(e) =>
                            setSelection(
                              e.target.checked
                                ? [...selection, row.id]
                                : selection.filter((id) => id !== row.id),
                            )
                          }
                        />
                      </td>
                    )}
                    <td>
                      <strong>{row.id}</strong>
                    </td>
                    <td>
                      {row.department || "—"}
                      <br />
                      {row.groups.join(", ")}
                    </td>
                    <td>{platforms[row.target]}</td>
                    <td>
                      <span className="chip" data-health={row.health}>
                        {states[row.health]}
                      </span>
                    </td>
                    <td>
                      <RevisionID value={row.assigned} />
                    </td>
                    <td>
                      <RevisionID value={row.observed} />
                    </td>
                    <td>{row.last?.toLocaleString() ?? "Never"}</td>
                    {admin && (
                      <td>
                        {row.health !== "revoked" && (
                          <button
                            className="quiet"
                            aria-label={"Revoke " + row.id}
                            onClick={() => setDialog(row.id)}
                          >
                            <ShieldOff />
                            Revoke
                          </button>
                        )}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {!visible.length && <p>No devices match these filters.</p>}
          <small>
            Refresh to update health. Reports older than 15 minutes are stale.
            Expand revision IDs to see the full value.
          </small>
        </>
      )}
    </section>
  );
}

function AuditChart({ audit }: { audit: Entry[] }) {
  const day = 86400000;
  const start = Math.floor(Date.now() / day) * day - 6 * day;
  const days = Array.from({ length: 7 }, (_, i) => ({
    label: new Date(start + i * day).toLocaleDateString(undefined, {
      month: "short",
      day: "numeric",
      timeZone: "UTC",
    }),
    total: 0,
    changes: 0,
  }));
  const actions = new Map<string, number>();
  for (const event of audit ?? []) {
    const bucket =
      days[Math.floor((Date.parse(String(event.at)) - start) / day)];
    if (!bucket) continue;
    const action = String(event.action);
    bucket.total++;
    if (reports.some((key) => key === action)) bucket.changes++;
    actions.set(action, (actions.get(action) ?? 0) + 1);
  }
  const max = Math.max(1, ...days.map((d) => d.total));
  return (
    <section className="panel">
      <div className="row">
        <h2>Workspace activity</h2>
        <span>Last 7 days · UTC</span>
      </div>
      <div className="fleet-days">
        {days.map(({ label, total, changes }) => (
          <div key={label}>
            <strong>{total}</strong>
            <svg
              width="100%"
              height="124"
              viewBox="0 0 1 100"
              preserveAspectRatio="none"
              aria-hidden="true"
            >
              <rect
                width="1"
                y={100 - (total / max) * 100}
                height={(total / max) * 100}
                fill="#91acc5"
              />
              <rect
                width="1"
                y={100 - (changes / max) * 100}
                height={(changes / max) * 100}
                fill="#08715c"
              />
            </svg>
            <span>{label}</span>
            <span
              className="fleet-changes"
              aria-label={changes + " report changes"}
            >
              {changes}
            </span>
          </div>
        ))}
      </div>
      <p>
        Daily audit totals include{" "}
        <b className="fleet-changes">report changes</b> and all other actions.
        Repeated reports with the same status and observed revision do not
        create audit events.
      </p>
      <div className="fleet-counts">
        {[
          "draft",
          "approve",
          "stage assigned",
          "completed",
          "automatic recovery",
          "enroll",
          "revoke device",
          ...reports,
        ].map((action) => (
          <span key={action}>
            {action.replace("_", " ")}{" "}
            <strong>{actions.get(action) ?? 0}</strong>
          </span>
        ))}
      </div>
    </section>
  );
}

export function Telemetry({ devices, audit }: Props) {
  const rows = inventory(devices);
  const active = rows.filter((row) => row.health !== "revoked");
  const count = (...keys: Health[]) =>
    active.filter((row) => keys.includes(row.health)).length;
  const assigned = active.length - count("unassigned");
  const verified = count("verified");
  const groups = [
    { label: "Verified", value: verified, color: "#08715c" },
    { label: "Drift", value: count("drift"), color: "#db8924" },
    {
      label: "Failed or restore failed",
      value: count("failed", "restore_failed"),
      color: "#bb4343",
    },
    { label: "Stale", value: count("stale"), color: "#687e9c" },
    { label: "Awaiting report", value: count("pending"), color: "#bccad7" },
  ];
  return (
    <div className="fleet fleet-dashboard">
      <section className="panel">
        <h2>Assignment health</h2>
        <div className="fleet-health">
          <svg viewBox="0 0 120 120" aria-hidden="true">
            <circle
              cx="60"
              cy="60"
              r="50"
              fill="none"
              strokeWidth="12"
              stroke="#edf2f6"
            />
            {assigned > 0 &&
              groups.map(({ label, value, color }, i) => (
                <circle
                  key={label}
                  cx="60"
                  cy="60"
                  r="50"
                  fill="none"
                  strokeWidth="12"
                  stroke={color}
                  transform="rotate(-90 60 60)"
                  pathLength={assigned}
                  strokeDasharray={value + " " + assigned}
                  strokeDashoffset={
                    -groups.slice(0, i).reduce((sum, g) => sum + g.value, 0)
                  }
                />
              ))}
            <text
              x="60"
              y="62"
              textAnchor="middle"
              fontSize="20"
              fontWeight="700"
              fill="#142b3b"
            >
              {assigned ? Math.floor((verified * 100) / assigned) + "%" : "—"}
            </text>
            <text x="60" y="76" textAnchor="middle" fontSize="9" fill="#526476">
              verified
            </text>
          </svg>
          <div>
            {groups.map(({ label, value, color }) => (
              <div className="fleet-key" key={label}>
                <svg width="12" height="12" aria-hidden="true">
                  <circle cx="6" cy="6" r="5" fill={color} />
                </svg>
                {label}
                <strong>{value}</strong>
              </div>
            ))}
          </div>
        </div>
        <small>
          {verified} of {assigned} assigned devices verified. Reports expire
          after 15 minutes. Refresh for a new snapshot.
        </small>
      </section>
      <section className="panel">
        <h2>Enrolled by platform</h2>
        {Object.entries(platforms).map(([key, label]) => {
          const total = active.filter((row) => row.target === key).length;
          return (
            <div className="fleet-platform" key={key}>
              <div className="fleet-key">
                {label}
                <strong>{total}</strong>
              </div>
              <svg width="100%" height="10" aria-hidden="true">
                <rect width="100%" height="10" rx="5" fill="#edf2f6" />
                <rect
                  width={(total / (active.length || 1)) * 100 + "%"}
                  height="10"
                  rx="5"
                  fill="#08715c"
                />
              </svg>
            </div>
          );
        })}
        <small>
          {active.length} enrolled · {count("unassigned")} unassigned ·{" "}
          {rows.length - active.length} revoked and excluded
        </small>
      </section>
      <AuditChart audit={audit} />
    </div>
  );
}
