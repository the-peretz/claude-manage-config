import { useEffect, useRef, useState } from "react";
import { Bell } from "lucide-react";
import "./operations.css";

export type Account = { username: string; roles: string[] };
export type AuditEvent = {
  at: string;
  action: string;
  actor: string;
  id?: string;
};

type AccountProps = {
  accounts: Account[];
  currentUser: string;
  busy: boolean;
  change: (path: string, body: Record<string, unknown>) => void;
};

const availableRoles = ["owner", "admin", "editor", "approver", "viewer"];

function RoleForm({
  account,
  busy,
  change,
}: Pick<AccountProps, "busy" | "change"> & { account?: Account }) {
  const [roles, setRoles] = useState(account?.roles ?? []);
  const unchanged =
    account &&
    roles.length === account.roles.length &&
    roles.every((role) => account.roles.includes(role));
  const action = !account
    ? "Create account"
    : account.roles.length
      ? "Save roles"
      : "Restore account";

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        const form = event.currentTarget;
        const name =
          account?.username ??
          (
            form.elements.namedItem("username") as HTMLInputElement
          ).value.trim();
        const password = form.elements.namedItem(
          "password",
        ) as HTMLInputElement | null;
        const secret = password?.value;
        if (password) password.value = "";
        const warning = account
          ? " Changing access signs this user out of existing sessions."
          : "";
        if (
          !window.confirm(
            `${action} for ${name} with roles ${roles.join(", ")}?${warning}`,
          )
        )
          return;
        if (account) change("accounts/roles", { username: name, roles });
        else change("accounts", { username: name, password: secret, roles });
      }}
    >
      {!account && (
        <div className="account-fields">
          <label>
            Username
            <input name="username" autoComplete="off" required />
          </label>
          <label>
            Password
            <input
              name="password"
              type="password"
              autoComplete="new-password"
              required
            />
          </label>
        </div>
      )}
      <fieldset disabled={busy}>
        <legend>Roles for {account?.username ?? "new account"}</legend>
        {availableRoles.map((role) => (
          <label key={role}>
            <input
              type="checkbox"
              checked={roles.includes(role)}
              onChange={(event) =>
                setRoles(
                  event.target.checked
                    ? [...roles, role]
                    : roles.filter((item) => item !== role),
                )
              }
            />
            {role}
          </label>
        ))}
      </fieldset>
      <div className="actions">
        <button disabled={busy || !roles.length || unchanged}>{action}</button>
        {account && account.roles.length > 0 && (
          <button
            type="button"
            className="quiet"
            disabled={busy}
            onClick={() => {
              if (
                window.confirm(
                  `Disable ${account.username}? Changing access signs this user out of existing sessions.`,
                )
              )
                change("accounts/roles", {
                  username: account.username,
                  roles: [],
                });
            }}
          >
            Disable account
          </button>
        )}
      </div>
    </form>
  );
}

export function Accounts({ accounts, currentUser, ...props }: AccountProps) {
  return (
    <section className="panel accounts">
      <h2>Local accounts</h2>
      <p>Select at least one role to create or restore an account.</p>
      <ul>
        <li>
          <strong>Owner</strong> manages accounts, integrations and approval
          settings, and sees full audit details.
        </li>
        <li>
          <strong>Admin</strong> manages devices, downloads packages and drafts
          releases.
        </li>
        <li>
          <strong>Editor</strong> previews and drafts releases.
        </li>
        <li>
          <strong>Approver</strong> approves releases and advances rollouts.
        </li>
        <li>
          <strong>Viewer</strong> has read-only dashboard access.
        </li>
      </ul>
      <RoleForm {...props} />
      {accounts.map((account) => {
        const summary = (
          <>
            <strong>{account.username}</strong> ·{" "}
            {account.roles.join(", ") || "Disabled"}
          </>
        );
        return account.username === currentUser ? (
          <p key={account.username}>{summary} (you)</p>
        ) : (
          <details key={account.username}>
            <summary>
              {summary} ·{" "}
              {account.roles.length ? "Edit roles" : "Restore account"}
            </summary>
            <RoleForm account={account} {...props} />
          </details>
        );
      })}
    </section>
  );
}

const pageSize = 25;

export function Audit({ events }: { events: AuditEvent[] }) {
  const [query, setQuery] = useState("");
  const [action, setAction] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [page, setPage] = useState(1);
  const search = query.trim().toLowerCase();
  const actions = Array.from(
    new Set(events.map((event) => event.action)),
  ).sort();
  const matches = events
    .filter((event) => {
      const day = event.at.slice(0, 10);
      return (
        (!action || event.action === action) &&
        (!from || day >= from) &&
        (!to || day <= to) &&
        [event.at, event.action, event.actor, event.id].some((value) =>
          value?.toLowerCase().includes(search),
        )
      );
    })
    .reverse();
  const pages = Math.max(1, Math.ceil(matches.length / pageSize));
  const current = Math.min(page, pages);
  const start = (current - 1) * pageSize;
  return (
    <section className="panel">
      <div className="audit-filters" onChange={() => setPage(1)}>
        <label>
          Search audit
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </label>
        <label>
          Action
          <select value={action} onChange={(e) => setAction(e.target.value)}>
            <option value="">All actions</option>
            {actions.map((value) => (
              <option key={value}>{value}</option>
            ))}
          </select>
        </label>
        <label>
          From (UTC)
          <input
            type="date"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
        </label>
        <label>
          To (UTC)
          <input
            type="date"
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
        </label>
        <button
          className="quiet"
          onClick={() => {
            setQuery("");
            setAction("");
            setFrom("");
            setTo("");
            setPage(1);
          }}
        >
          Clear filters
        </button>
      </div>
      {from && to && from > to && (
        <p role="alert">Choose an end date on or after the start date.</p>
      )}
      <p role="status">
        {matches.length} of {events.length} events · Page {current} of {pages}
      </p>
      {matches.length ? (
        <div className="scroll">
          <table aria-label="Audit events, newest first">
            <thead>
              <tr>
                <th>Time</th>
                <th>Action</th>
                <th>Actor</th>
                <th>ID</th>
              </tr>
            </thead>
            <tbody>
              {matches.slice(start, start + pageSize).map((event, index) => (
                <tr key={index}>
                  <td>{event.at}</td>
                  <td>{event.action}</td>
                  <td>{event.actor}</td>
                  <td>{event.id || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p>{events.length ? "No matching events." : "No records yet."}</p>
      )}
      <div className="actions audit-pages">
        <button disabled={current === 1} onClick={() => setPage(current - 1)}>
          Previous
        </button>
        <button
          disabled={current === pages}
          onClick={() => setPage(current + 1)}
        >
          Next
        </button>
      </div>
    </section>
  );
}

type Feed = { total: number; events: (AuditEvent & { sequence: number })[] };

export function Notifications({
  token,
  initialRead,
}: {
  token: string;
  initialRead: number;
}) {
  const [open, setOpen] = useState(false);
  const [feed, setFeed] = useState<Feed>();
  const [read, setRead] = useState(initialRead);
  const [failed, setFailed] = useState(false);
  const bell = useRef<HTMLButtonElement>(null);
  const refresh = useRef(() => {});
  const unread =
    feed?.events.filter((event) => event.sequence > read).length ?? 0;

  useEffect(() => {
    let request: AbortController | undefined;
    let timer: number | undefined;

    async function load() {
      if (document.hidden) return;
      request?.abort();
      request = new AbortController();
      const { signal } = request;
      try {
        const response = await fetch("/api/notifications", {
          headers: { Authorization: "Bearer " + token },
          signal,
          cache: "no-store",
          redirect: "error",
        });
        if (!response.ok) throw Error();
        const data: Feed = await response.json();
        if (!Array.isArray(data.events) || !Number.isInteger(data.total))
          throw Error();
        if (!signal.aborted) {
          setFeed(data);
          setFailed(false);
        }
      } catch {
        if (!signal.aborted) setFailed(true);
      }
    }

    function stop() {
      window.clearInterval(timer);
      request?.abort();
    }

    function visibilityChanged() {
      stop();
      if (document.hidden) return;
      void load();
      timer = window.setInterval(load, 60000);
    }

    refresh.current = load;
    visibilityChanged();
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      document.removeEventListener("visibilitychange", visibilityChanged);
      stop();
    };
  }, [token]);

  return (
    <div
      className="notifications"
      onKeyDown={(event) => {
        if (event.key === "Escape" && open) {
          setOpen(false);
          bell.current?.focus();
        }
      }}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
      }}
    >
      <button
        ref={bell}
        aria-label={`Deployment notifications, ${unread} unread${failed ? ", refresh failed" : ""}`}
        aria-expanded={open}
        onClick={() => {
          if (!open) refresh.current();
          setOpen(!open);
        }}
      >
        <Bell aria-hidden="true" />
        {unread > 0 && <span className="chip">{unread}</span>}
        {failed && <strong>!</strong>}
      </button>
      {open && (
        <section
          className="panel notification-feed"
          aria-label="Deployment notifications"
          tabIndex={0}
        >
          <div className="row">
            <h2>Recent deployments</h2>
            <button
              className="quiet"
              disabled={!unread}
              onClick={() => feed && setRead(feed.total)}
            >
              Mark all as read
            </button>
          </div>
          {failed && (
            <div role="alert">
              Couldn’t refresh deployment notifications.
              <button className="quiet" onClick={() => refresh.current()}>
                Retry
              </button>
            </div>
          )}
          {!feed && !failed && <p role="status">Loading notifications…</p>}
          {feed?.events.length === 0 && <p>No deployment events yet.</p>}
          {feed?.events.map((event) => (
            <div className="deployment-event" key={event.sequence}>
              {event.sequence > read && <span className="chip">Unread</span>}
              <strong>{event.action}</strong> {event.id}
              <p>
                {event.actor} ·{" "}
                <time dateTime={event.at}>
                  {new Date(event.at).toLocaleString()}
                </time>
              </p>
            </div>
          ))}
        </section>
      )}
    </div>
  );
}
