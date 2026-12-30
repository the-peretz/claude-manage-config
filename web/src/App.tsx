import { ScheduleSummary, nextOpening, type Schedule } from "./ScheduleEditor";
import { Recipients, type FrozenStage } from "./Membership";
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
import RolloutEditor, { parseRolloutJSON } from "./RolloutEditor";
import PolicyEditor from "./PolicyEditor";
import PolicyTransfer from "./PolicyTransfer";
import { exportPolicy } from "./policyFiles";
import Compliance from "./Compliance";
import NotificationRoutes from "./NotificationRoutes";
import Integrations, { type Options } from "./Integrations";
import { Fleet, Telemetry } from "./Fleet";
import {
  Accounts,
  Audit,
  Notifications,
  type Account,
  type AuditEvent,
} from "./Operations";

type Revision = {
  assets?: Record<string, string>;
  mode: string;
  id: string;
  yaml: string;
  target: string;
  rendered: string;
  status: string;
  rollout?: { stages: FrozenStage[]; schedule?: Schedule };
};
export type Preview = {
  revision: Revision;
  signingConfigured: boolean;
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
  audit: AuditEvent[];
  accounts?: Account[];
  currentUser?: string;
  history?: Revision[];
  packageIds?: string[];
  schedulerCheckedAt?: string;
  serverTime?: string;
  progress?: {
    schedule?: Schedule;
    lastEvaluatedAt?: string;
    pendingIndex?: number;
    blockedDevice?: string;
    index: number;
    status: string;
    stages: { devices: string[] }[];
  };
};
const nav = [
  ["Releases", GitPullRequest],
  ["Devices", Monitor],
  ["Telemetry", Activity],
  ["Audit", History],
  ["Reports", ShieldCheck],
  ["Settings", Settings],
] as const;
const example =
  'apiVersion: v1\nname: engineering\ntargets: [linux, macos, windows]\npermissions:\n  ask:\n    - "Bash(*)"\n';
async function api(
  path: string,
  token: string,
  body?: unknown,
  signal?: AbortSignal,
) {
  const res = await fetch("/api/" + path, {
    signal,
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

function files(r?: Revision): Record<string, string> {
  return r ? { "managed-settings.json": r.rendered, ...r.assets } : {};
}

// History is append-ordered, so the last match is the newest for the platform.
function comparisonBase(history: Revision[] = [], target: string) {
  return history.filter((r) => r.target === target).pop();
}

function ComparisonNote({ base }: { base?: Revision }) {
  return (
    <p>
      {base
        ? `Compared with the latest approved ${base.target} release ${base.id.slice(0, 12)}`
        : "First release for this platform"}
    </p>
  );
}

function RevisionDiff({
  base,
  revision,
  pending,
}: {
  base?: Revision;
  revision: Revision;
  pending: boolean;
}) {
  const before = files(pending ? base : undefined);
  const after = files(revision);
  const paths = Object.keys({ ...before, ...after }).sort();
  return (
    <>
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
            {diffLines(before[path] || "", after[path] || "").map((l, i) => (
              <span
                className={l.added ? "added" : l.removed ? "removed" : ""}
                key={i}
              >
                {l.value
                  .replace(/^/gm, l.added ? "+ " : l.removed ? "− " : "  ")
                  .trimEnd() + "\n"}
              </span>
            ))}
          </pre>
        </section>
      ))}
    </>
  );
}

function DraftPreview({
  history,
  preview,
  inventory = [],
}: {
  inventory?: Entry[];
  history?: Revision[];
  preview: Preview;
}) {
  const heading = React.useRef<HTMLHeadingElement>(null);
  React.useEffect(() => {
    heading.current?.focus();
  }, [preview]);
  const { revision, signingConfigured } = preview;
  const base = comparisonBase(history, revision.target);
  const stages = revision.rollout?.stages ?? [];
  const devices = stages.reduce((sum, stage) => sum + stage.devices.length, 0);
  return (
    <section className="code" aria-label="Draft preview">
      <h2 ref={heading} tabIndex={-1}>
        Draft preview
      </h2>
      <code>{revision.id}</code>
      <p>
        {revision.target} · {revision.mode} approval · {devices}{" "}
        {devices === 1 ? "device" : "devices"} · {stages.length}{" "}
        {stages.length === 1 ? "stage" : "stages"} ·{" "}
        {signingConfigured ? "Signing configured" : "Signing not configured"}
      </p>
      {!signingConfigured && stages.length > 0 && (
        <p role="alert">Configure signing before approving this rollout.</p>
      )}
      <ScheduleSummary schedule={revision.rollout?.schedule} />
      <Recipients stages={stages} devices={inventory} />
      <ComparisonNote base={base} />
      <RevisionDiff base={base} revision={revision} pending />
    </section>
  );
}

async function downloadPackage(id: string, token: string) {
  const response = await fetch("/api/package?id=" + encodeURIComponent(id), {
    headers: { Authorization: "Bearer " + token },
    redirect: "error",
  });
  if (!response.ok)
    throw Error("Cannot download signed package. Refresh and try again.");
  const url = URL.createObjectURL(await response.blob());
  try {
    const link = document.createElement("a");
    link.href = url;
    link.download = id + ".json";
    link.click();
  } finally {
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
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
  const [frozen, setFrozen] = useState<FrozenStage[]>();
  const [rollout, setRollout] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const previewGeneration = React.useRef(0);
  React.useLayoutEffect(() => {
    // Ignore late responses even if the user edits and then undoes a change.
    previewGeneration.current++;
    setPreview(undefined);
  }, [yaml, target, rollout, state?.version, editing, token]);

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
    (path: string, body?: unknown, signal?: AbortSignal) =>
      api(path, token, body, signal),
    [token],
  );
  const refresh = React.useCallback(async () => {
    const next = await request("state");
    setState((old) => (old && next.version >= old.version ? next : old));
  }, [request]);
  const alertRef = React.useRef<HTMLDivElement>(null);
  React.useEffect(() => {
    if (tab === "New draft" && error) alertRef.current?.focus();
  }, [error, tab]);
  const alert = error && (
    <div role="alert" tabIndex={-1} ref={alertRef}>
      {error}
    </div>
  );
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
  const canEdit = roles.includes("editor") || roles.includes("admin");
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
  const base = current && comparisonBase(state.history, current.target);
  const progress = state.progress;
  const terminal =
    !!progress &&
    ["expired", "cancelled", "rolled back", "complete"].includes(
      progress.status,
    );
  const replaceId =
    progress && !terminal && (progress.schedule || candidate?.rollout?.schedule)
      ? active?.id
      : undefined;
  const moreStages = !!progress && progress.index + 1 < progress.stages.length;
  const now = state.serverTime ? Date.parse(state.serverTime) : Date.now();
  const outside =
    !!progress?.schedule &&
    moreStages &&
    nextOpening(progress.schedule, now) > now;
  const stageDevices =
    state.progress?.stages[state.progress.index]?.devices || [];
  const assigned = state.devices.filter((d) =>
    stageDevices.includes(String(d.id)),
  );
  function draftBody() {
    return {
      yaml,
      target,
      version: state?.version,
      rollout: rollout.trim() ? parseRolloutJSON(rollout) : undefined,
    };
  }
  async function previewDraft() {
    const generation = previewGeneration.current;
    setPreview(undefined);
    try {
      const result = await request("preview", draftBody());
      if (generation === previewGeneration.current) setPreview(result);
    } catch (error) {
      if (generation === previewGeneration.current) throw error;
    }
  }
  return (
    <>
      <header>
        {brand}
        <span>{state.workspace}</span>
        <Notifications token={token} initialRead={state.audit?.length ?? 0} />
        <button
          onClick={() => {
            void api("logout", token, {}).catch(() =>
              setError(
                "Session closed locally. Server sign-out was not confirmed.",
              ),
            );
            setToken("");
            setEditing(false);
            setFrozen(undefined);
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
          {nav
            .filter(([name]) => name !== "Reports" || roles.includes("admin"))
            .map(([name, Icon]) => (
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
              {canEdit && tab === "Releases" && (
                <button
                  onClick={() => {
                    if (!editing) {
                      setEditing(true);
                      setYaml(current?.yaml || example);
                      setTarget(current?.target || "linux");
                      setFrozen(current?.rollout?.stages);
                      setRollout(
                        current?.rollout
                          ? JSON.stringify(
                              {
                                ...current.rollout,
                                stages: current.rollout.stages.map(
                                  ({ selector, ...stage }) => stage,
                                ),
                              },
                              null,
                              2,
                            )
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
          {tab === "New draft" && canEdit && (
            <PolicyTransfer
              key={`${state.version}-${target}`}
              yaml={yaml}
              currentTarget={target}
              version={state.version}
              busy={busy}
              request={request}
              renderPreview={(result) => (
                <DraftPreview history={state.history} preview={result} />
              )}
              replace={(text, platform) => {
                setYaml(text);
                setTarget(platform);
                setRollout("");
                setFrozen(undefined);
                setPreview(undefined);
                setError("");
              }}
            />
          )}
          {tab === "New draft" && (
            <form
              className="panel"
              onKeyDown={(event) => {
                if (
                  event.key === "Enter" &&
                  event.target instanceof HTMLInputElement
                )
                  event.preventDefault();
              }}
              onSubmit={(e) => {
                e.preventDefault();
                if (
                  pending &&
                  !window.confirm(
                    "Replace the pending draft with these changes?",
                  )
                )
                  return;
                setPreview(undefined);
                void perform(async () => {
                  const next = await api("drafts", token, draftBody());
                  setEditing(false);
                  setFrozen(undefined);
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
                  setFrozen(undefined);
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
                onTemplate={() => {
                  setRollout("");
                  setFrozen(undefined);
                }}
              />
              <RolloutEditor
                value={rollout}
                onChange={setRollout}
                target={target}
                devices={state.devices}
                frozen={frozen}
                setFrozen={setFrozen}
                history={state.history ?? []}
              />
              <div className="row">
                <button
                  type="button"
                  className="quiet"
                  disabled={busy}
                  onClick={() => void perform(previewDraft)}
                >
                  Preview changes
                </button>
                <button disabled={busy}>
                  Submit draft <ArrowRight />
                </button>
              </div>
              {preview && (
                <DraftPreview
                  history={state.history}
                  preview={preview}
                  inventory={state.devices}
                />
              )}
            </form>
          )}
          {tab === "Releases" &&
            (current ? (
              <div className="grid">
                <section className="panel code">
                  <div className="row">
                    <h2>
                      {pending
                        ? "Policy changes"
                        : progress && progress.index < 0
                          ? "Approved release"
                          : "Active release"}
                    </h2>
                    <span className="chip">{current.target}</span>
                  </div>
                  {pending && <ComparisonNote base={base} />}
                  <RevisionDiff
                    base={pending ? base : active}
                    revision={current}
                    pending={!!pending}
                  />
                  <details>
                    <summary>Source YAML</summary>
                    <pre>{current.yaml}</pre>
                  </details>
                  {current.rollout != null && (
                    <details open>
                      <summary>
                        Rollout ·{" "}
                        {current.rollout.stages.reduce(
                          (total, s) => total + s.devices.length,
                          0,
                        )}{" "}
                        recipients
                      </summary>
                      <ScheduleSummary
                        schedule={current.rollout.schedule}
                        at={state.serverTime}
                        terminal={!pending && terminal}
                      />
                      <Recipients
                        activeId={pending ? undefined : current.id}
                        stages={current.rollout.stages}
                        devices={state.devices}
                      />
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
                        if (
                          replaceId &&
                          !window.confirm(
                            "Replace the in-progress rollout " +
                              replaceId +
                              "? Future assignments from it will stop.",
                          )
                        )
                          return;
                        change("approve", {
                          replaceActiveId: replaceId,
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
                {state.progress.index < 0
                  ? state.progress.status === "scheduled"
                    ? "Approved, waiting for assignment"
                    : "No stage assigned"
                  : "Stage " +
                    (state.progress.index + 1) +
                    " of " +
                    state.progress.stages.length}{" "}
                · {state.progress.status}
              </h2>
              <code>{active.id}</code>
              {progress?.schedule && (
                <>
                  <ScheduleSummary
                    schedule={progress.schedule}
                    at={state.serverTime}
                    terminal={terminal || !moreStages}
                  />
                  {progress.pendingIndex != null && !terminal && (
                    <p>Waiting to assign stage {progress.pendingIndex + 1}</p>
                  )}
                  <p>
                    Last scheduler check on this server ·{" "}
                    {state.schedulerCheckedAt ?? "Awaiting check"}
                    <br />
                    Last committed decision ·{" "}
                    {progress.lastEvaluatedAt ?? "Unknown"}
                    <br />
                    Server snapshot · {state.serverTime}. The server checks
                    every 15 seconds. Refresh before advancing.
                  </p>
                  {!terminal && moreStages && roles.includes("approver") && (
                    <button
                      className="quiet"
                      disabled={busy}
                      onClick={() => {
                        if (
                          window.confirm(
                            "Cancel future assignments? Existing assignments and recovery monitoring remain in effect.",
                          )
                        )
                          change("schedule/cancel", { id: active.id });
                      }}
                    >
                      Cancel schedule
                    </button>
                  )}
                </>
              )}
              {state.progress.blockedDevice && (
                <p role="alert">
                  Device {state.progress.blockedDevice} is unavailable. Submit a
                  new rollout for review.
                </p>
              )}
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
                    disabled={busy || outside}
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
                    {roles.includes("admin") &&
                      state.packageIds?.includes(r.id) && (
                        <button
                          className="quiet"
                          disabled={busy}
                          onClick={() =>
                            void perform(() => downloadPackage(r.id, token))
                          }
                        >
                          Download signed package
                        </button>
                      )}
                    {canEdit && r.status === "approved" && (
                      <>
                        <p>Policy YAML can contain sensitive values.</p>
                        <button
                          className="quiet"
                          onClick={() => exportPolicy(r.yaml, r)}
                        >
                          Export approved YAML
                        </button>
                      </>
                    )}
                    {canEdit && (
                      <button
                        disabled={editing || busy}
                        onClick={() => {
                          setEditing(true);
                          setYaml(r.yaml);
                          setTarget(r.target);
                          setRollout("");
                          setFrozen(undefined);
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
          {tab === "Devices" && (
            <Fleet {...shared} busy={busy} change={change} />
          )}
          {tab === "Reports" && roles.includes("admin") && (
            <Compliance
              request={request}
              devices={state.devices}
              revisions={(state.history ?? [])
                .filter((r) => r.status === "approved")
                .map((r) => r.id)
                .reverse()}
            />
          )}
          {tab === "Telemetry" && <Telemetry {...shared} />}
          {tab === "Audit" && <Audit events={shared.audit} />}
          {tab === "Settings" &&
            roles.includes("owner") &&
            state.accounts &&
            state.currentUser && (
              <Accounts
                key={state.version}
                accounts={state.accounts}
                currentUser={state.currentUser}
                busy={busy}
                change={change}
              />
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
          {tab === "Settings" && roles.includes("owner") && (
            <NotificationRoutes
              key={"routes-" + state.version}
              version={state.version}
              request={request}
              busy={busy}
              save={(routes) => change("notification-routes", { routes })}
            />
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
