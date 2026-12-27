import React, { useState } from "react";
import { createRoot } from "react-dom/client";
import { diffLines } from "diff";
import {
  Activity,
  Layers,
  GitPullRequest,
  Monitor,
  History,
  Settings,
  RefreshCw,
  LogOut,
  Plus,
  ArrowRight,
  Check,
  ShieldCheck,
} from "lucide-react";
import "./style.css";
import PolicyEditor from "./PolicyEditor";
import Integrations, { type Options } from "./Integrations";
import { Fleet, Telemetry } from "./Fleet";

type Revision = {
  assets?: Record<string, string>;
  mode: string;
  id: string;
  yaml: string;
  target: string;
  rendered: string;
  status: string;
  rollout?: unknown;
};
type Entry = Record<string, unknown>;
type State = {
  integrations?: Options;
  workspace: string;
  version: number;
  roles: string[];
  mode: string;
  active?: Revision;
  candidate?: Revision;
  devices: Entry[];
  audit: Entry[];
  history?: Revision[];
  progress?: { index: number; status: string; stages: { devices: string[] }[] };
};
const nav = [
  ["Releases", GitPullRequest],
  ["Devices", Monitor],
  ["Telemetry", Activity],
  ["Audit", History],
  ["Settings", Settings],
] as const;
const example =
  'apiVersion: v1\nname: engineering\ntargets: [linux, macos, windows]\npermissions:\n  ask:\n    - "Bash(*)"\n';
async function api(path: string, token: string, body?: unknown) {
  const res = await fetch("/api/" + path, {
    method: body ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: JSON.stringify(body),
    redirect: "error",
  });
  const result = await res.json();
  if (!res.ok)
    throw Error(result.error || "Request failed. Refresh and try again.");
  return result;
}

function Records({ rows }: { rows: Entry[] }) {
  if (!rows?.length) return <p>No records yet.</p>;
  const keys = Array.from(new Set(rows.flatMap(Object.keys)));
  return (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            {keys.map((k) => (
              <th key={k}>{k}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {keys.map((k) => (
                <td key={k}>
                  {typeof r[k] === "object"
                    ? JSON.stringify(r[k])
                    : String(r[k] ?? "—")}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
function App() {
  const [state, setState] = useState<State>();
  const [token, setToken] = useState("");
  const [tab, setTab] = useState("Releases");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(false);
  const [yaml, setYaml] = useState(example);
  const [target, setTarget] = useState("linux");
  const [pr, setPr] = useState("");
  const [rollout, setRollout] = useState("");
  async function perform(fn: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setBusy(false);
    }
  }
  function change(path: string, body?: Entry) {
    void perform(async () => {
      const next = await api(
        path,
        token,
        body ? { ...body, version: state?.version } : undefined,
      );
      setState(next);
      setPr("");
      if (path === "integrations")
        setProviders(
          next.integrations.selected.sso ? next.integrations.providers : [],
        );
      if (path === "approve" || path === "advance") setTab("Releases");
    });
  }
  const [providers, setProviders] = useState<string[]>([]);
  React.useEffect(() => {
    void api("sso/providers", "")
      .then((data) => setProviders(data.providers || []))
      .catch(() => setProviders([]));
    if (location.hash === "#sso") {
      history.replaceState(null, "", location.pathname);
      void perform(async () => {
        const session = await api("sso/exchange", "", {});
        const current = await api("state", session.token);
        setToken(session.token);
        setState(current);
      });
    }
  }, []);
  const request = React.useCallback(
    (path: string, body?: unknown) => api(path, token, body),
    [token],
  );
  const refresh = React.useCallback(async () => {
    const next = await request("state");
    setState((old) => (old && next.version >= old.version ? next : old));
  }, [request]);
  const alert = error && <div role="alert">{error}</div>;
  const brand = (
    <strong className="brand">
      <Layers size={24} /> Claude Manage Config
    </strong>
  );
  if (!state)
    return (
      <main className="login">
        <form
          className="panel"
          onSubmit={(e) => {
            e.preventDefault();
            const data = Object.fromEntries(new FormData(e.currentTarget));
            void perform(async () => {
              const session = await api("login", "", data);
              const current = await api("state", session.token);
              setToken(session.token);
              setState(current);
            });
          }}
        >
          {brand}
          <h1>Sign in</h1>
          <label>
            Username
            <input name="username" autoComplete="username" required />
          </label>
          <label>
            Password
            <input
              name="password"
              type="password"
              autoComplete="current-password"
              required
            />
          </label>
          {alert}
          <button disabled={busy}>
            Sign in <ArrowRight />
          </button>
          {providers.map((name) => (
            <a
              className="provider"
              key={name}
              href={"/api/sso/start?provider=" + encodeURIComponent(name)}
            >
              Sign in with {name.toUpperCase()}
            </a>
          ))}
        </form>
      </main>
    );
  const { active, candidate, roles, mode } = state;
  const shared = {
    devices: state.devices,
    audit: state.audit || [],
    roles,
    version: state.version,
    workspace: state.workspace,
    request,
    refresh,
  };
  const current = candidate || active;
  const pending = candidate && candidate.id !== active?.id;
  const stageDevices =
    state.progress?.stages[state.progress.index]?.devices || [];
  const assigned = state.devices.filter((d) =>
    stageDevices.includes(String(d.id)),
  );
  function files(r?: Revision): Record<string, string> {
    return r ? { "managed-settings.json": r.rendered, ...r.assets } : {};
  }
  const before = files(pending ? active : undefined),
    after = files(current);
  const paths = Object.keys({ ...before, ...after }).sort();
  return (
    <>
      <header>
        {brand}
        <span>{state.workspace}</span>
        <button
          onClick={() => {
            void api("logout", token, {}).catch(() =>
              setError(
                "Session closed locally. Server sign-out was not confirmed.",
              ),
            );
            setToken("");
            setEditing(false);
            setState(undefined);
            setYaml(example);
            setPr("");
            setRollout("");
            setTab("Releases");
            setError("");
          }}
          disabled={busy}
        >
          <LogOut />
          Sign out
        </button>
      </header>
      <div className="wrap">
        <nav>
          {nav.map(([name, Icon]) => (
            <button
              key={name}
              aria-current={tab === name ? "page" : undefined}
              onClick={() => {
                setTab(name);
                setError("");
              }}
            >
              <Icon />
              {name}
            </button>
          ))}
        </nav>
        <main>
          <div className="row">
            <h1>{tab === "Releases" ? "Release review" : tab}</h1>
            <div className="actions">
              <button
                className="quiet"
                title="Refresh workspace"
                aria-label="Refresh workspace"
                onClick={() => change("state")}
                disabled={busy}
              >
                <RefreshCw />
              </button>
              {(roles.includes("editor") || roles.includes("admin")) &&
                tab === "Releases" && (
                  <button
                    onClick={() => {
                      if (!editing) {
                        setEditing(true);
                        setYaml(current?.yaml || example);
                        setTarget(current?.target || "linux");
                        setRollout(
                          current?.rollout
                            ? JSON.stringify(current.rollout, null, 2)
                            : "",
                        );
                      }
                      setTab("New draft");
                    }}
                  >
                    <Plus />
                    {editing ? "Resume draft" : "New draft"}
                  </button>
                )}
            </div>
          </div>
          {alert}
          {tab === "New draft" && (
            <form
              className="panel"
              onSubmit={(e) => {
                e.preventDefault();
                void perform(async () => {
                  const next = await api("drafts", token, {
                    yaml,
                    target,
                    version: state.version,
                    rollout: rollout.trim() ? JSON.parse(rollout) : undefined,
                  });
                  setEditing(false);
                  setState(next);
                  setTab("Releases");
                });
              }}
            >
              <button
                type="button"
                className="quiet"
                onClick={() => {
                  setEditing(false);
                  setTab("Releases");
                }}
              >
                Discard local edits
              </button>
              <PolicyEditor
                yaml={yaml}
                setYaml={setYaml}
                target={target}
                setTarget={setTarget}
                onTemplate={() => setRollout("")}
              />
              <label>
                Rollout JSON (optional)
                <textarea
                  rows={3}
                  value={rollout}
                  onChange={(e) => setRollout(e.target.value)}
                />
              </label>
              <button disabled={busy}>
                Submit draft <ArrowRight />
              </button>
            </form>
          )}
          {tab === "Releases" &&
            (current ? (
              <div className="grid">
                <section className="panel code">
                  <div className="row">
                    <h2>{pending ? "Policy changes" : "Active release"}</h2>
                    <span className="chip">{current.target}</span>
                  </div>
                  {paths.map((path) => (
                    <section key={path}>
                      <h3>
                        {path}{" "}
                        {!(path in after)
                          ? "· Deleted"
                          : pending && !(path in before)
                            ? "· Added"
                            : ""}
                      </h3>
                      <pre>
                        {diffLines(before[path] || "", after[path] || "").map(
                          (l, i) => (
                            <span
                              className={
                                l.added ? "added" : l.removed ? "removed" : ""
                              }
                              key={i}
                            >
                              {l.value
                                .replace(
                                  /^/gm,
                                  l.added ? "+ " : l.removed ? "− " : "  ",
                                )
                                .trimEnd() + "\n"}
                            </span>
                          ),
                        )}
                      </pre>
                    </section>
                  ))}
                  <details>
                    <summary>Source YAML</summary>
                    <pre>{current.yaml}</pre>
                  </details>
                  {current.rollout != null && (
                    <details open>
                      <summary>Rollout</summary>
                      <pre>{JSON.stringify(current.rollout, null, 2)}</pre>
                    </details>
                  )}
                </section>
                <aside className="panel">
                  <h2>Release details</h2>
                  <small>Revision</small>
                  <code>{current.id}</code>
                  <small>Status</small>
                  <b>{current.status}</b>
                  <small>Approval path</small>
                  <b>{current.mode}</b>
                  {pending && roles.includes("approver") && (
                    <form
                      onSubmit={(e) => {
                        e.preventDefault();
                        change("approve", {
                          id: current.id,
                          ...(mode === "git" ? { pr: Number(pr) } : {}),
                        });
                      }}
                    >
                      {mode === "git" && (
                        <label>
                          Pull request number
                          <input
                            required
                            type="number"
                            min={1}
                            value={pr}
                            onChange={(e) => setPr(e.target.value)}
                          />
                        </label>
                      )}
                      <button disabled={busy}>
                        <Check />
                        {mode === "git" ? "Verify merge" : "Approve release"}
                      </button>
                    </form>
                  )}
                </aside>
              </div>
            ) : (
              <section className="panel empty">
                <ShieldCheck size={44} />
                <h2>No releases yet</h2>
                <p>
                  Submit a policy draft to review its settings before
                  deployment.
                </p>
              </section>
            ))}
          {tab === "Releases" && active && state.progress && (
            <section className="panel history">
              <h2>
                Stage {state.progress.index + 1} of{" "}
                {state.progress.stages.length} · {state.progress.status}
              </h2>
              <code>{active.id}</code>
              <p>
                {assigned.length} targeted ·{" "}
                {assigned.filter((d) => d.status === "verified").length}{" "}
                verified ·{" "}
                {assigned.filter((d) => d.status === "unknown").length} unknown
                ·{" "}
                {
                  assigned.filter(
                    (d) => d.status !== "verified" && d.status !== "unknown",
                  ).length
                }{" "}
                need attention
              </p>
              {roles.includes("approver") &&
                state.progress.status === "awaiting approval" && (
                  <button
                    disabled={busy}
                    onClick={() => change("advance", { id: active.id })}
                  >
                    Advance rollout
                  </button>
                )}
            </section>
          )}
          {tab === "Releases" && !!state.history?.length && (
            <section className="panel history">
              <h2>Release history</h2>
              {state.history
                .slice()
                .reverse()
                .map((r) => (
                  <details key={r.id}>
                    <summary>
                      {r.target} · {r.id.slice(0, 16)} · {r.status}
                    </summary>
                    <code>{r.id}</code>
                    {Object.entries(files(r)).map(([name, text]) => (
                      <section key={name}>
                        <h3>{name}</h3>
                        <pre>{text}</pre>
                      </section>
                    ))}
                    {(roles.includes("editor") || roles.includes("admin")) && (
                      <button
                        disabled={editing || busy}
                        onClick={() => {
                          setEditing(true);
                          setYaml(r.yaml);
                          setTarget(r.target);
                          setRollout("");
                          setTab("New draft");
                        }}
                      >
                        Use as recovery draft
                      </button>
                    )}
                  </details>
                ))}
            </section>
          )}
          {tab === "Devices" && <Fleet {...shared} />}
          {tab === "Telemetry" && <Telemetry {...shared} />}
          {tab === "Audit" && (
            <section className="panel">
              <Records rows={state.audit} />
            </section>
          )}
          {tab === "Settings" && (
            <section className="panel">
              <h2>Approval path</h2>
              <p>Changing the approval path requires fresh review.</p>
              {["dashboard", "git"].map((m) => (
                <button
                  className="mode"
                  key={m}
                  disabled={
                    busy ||
                    !roles.includes("owner") ||
                    mode === m ||
                    (m === "git" &&
                      !state.integrations?.git.includes(
                        state.integrations.selected.git,
                      ))
                  }
                  onClick={() => change("settings", { mode: m })}
                >
                  {mode === m && <Check />}
                  {m}
                </button>
              ))}
            </section>
          )}
          {tab === "Settings" && state.integrations && (
            <Integrations
              key={state.version}
              options={state.integrations}
              busy={busy}
              gitMode={mode === "git"}
              save={(integrations) => change("integrations", { integrations })}
            />
          )}
        </main>
      </div>
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
