import { useState, useEffect } from "react";

type Route = { profile: string; actions: string[] };
type Options = {
  version: number;
  label: string;
  profiles: {
    name: string;
    type: string;
    pending: number;
    lastSuccess?: string;
    lastFailure?: string;
  }[];
  actions: string[];
  routes: Route[];
};

export default function NotificationRoutes({
  version,
  busy,
  request,
  save,
}: {
  version: number;
  busy: boolean;
  request: (path: string) => Promise<Options>;
  save: (routes: Route[]) => void;
}) {
  const [config, setConfig] = useState<Options>();
  const [routes, setRoutes] = useState<Route[]>([]);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    setError("");
    setConfig(undefined);
    request("notification-routes")
      .then((data) => {
        if (!active) return;
        if (data.version !== version)
          throw Error("Workspace changed. Refresh to edit destinations.");
        setRoutes(data.routes ?? []);
        setConfig(data);
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
    };
  }, [request, version, reload]);
  const update = (profile: string, actions?: string[]) =>
    setRoutes((old) => [
      ...old.filter((r) => r.profile !== profile),
      ...(actions ? [{ profile, actions }] : []),
    ]);
  const available = (name: string) =>
    config?.profiles?.some((p) => p.name === name);
  return (
    <section className="panel history">
      <div className="row">
        <h2>Deployment notifications</h2>
        <button
          className="quiet"
          disabled={
            busy ||
            (!!config &&
              JSON.stringify(routes) !== JSON.stringify(config.routes ?? []))
          }
          onClick={() => setReload((v) => v + 1)}
        >
          Refresh delivery status
        </button>
      </div>
      {config &&
        JSON.stringify(routes) !== JSON.stringify(config.routes ?? []) && (
          <button
            className="quiet"
            disabled={busy}
            onClick={() => setRoutes(config.routes ?? [])}
          >
            Discard route edits
          </button>
        )}
      {error ? (
        <p role="alert">{error}</p>
      ) : !config ? (
        <p>Loading destinations…</p>
      ) : (
        <>
          <p>
            Choose future events for each server profile. Saving sends no
            sample. Disabling a route cancels queued deliveries. Requests
            already in flight may arrive.
          </p>
          {!config.profiles?.length && (
            <p>
              Ask the server operator to add destinations in
              CMC_INTEGRATIONS_FILE.
            </p>
          )}
          {routes
            .filter((r) => !available(r.profile))
            .map((r) => (
              <p key={r.profile}>
                {r.profile} is unavailable.{" "}
                <button
                  className="quiet"
                  disabled={busy}
                  onClick={() => update(r.profile)}
                >
                  Remove route
                </button>
              </p>
            ))}
          {config.profiles?.map((p) => {
            const route = routes.find((r) => r.profile === p.name);
            const example = route?.actions[0];
            return (
              <fieldset key={p.name} disabled={busy} className="destination">
                <legend>
                  {p.name} · {p.type}
                </legend>
                <label>
                  <input
                    type="checkbox"
                    checked={!!route}
                    onChange={(e) =>
                      update(p.name, e.target.checked ? [] : undefined)
                    }
                  />
                  Enable {p.name}
                </label>
                <p>
                  Pending {p.pending ?? 0} · Last accepted{" "}
                  {p.lastSuccess || "—"} · Last failure {p.lastFailure || "—"}
                </p>
                {route && (
                  <>
                    <div className="events">
                      {config.actions.map((action) => {
                        const selected = route.actions.includes(action);
                        return (
                          <label key={action}>
                            <input
                              type="checkbox"
                              checked={selected}
                              onChange={() =>
                                update(
                                  p.name,
                                  selected
                                    ? route.actions.filter((a) => a !== action)
                                    : [...route.actions, action],
                                )
                              }
                            />
                            {action}
                          </label>
                        );
                      })}
                    </div>
                    {example ? (
                      <p>
                        Local sample ·{" "}
                        <code>
                          {p.type === "webhook"
                            ? JSON.stringify({
                                schema: "cmc.event.v1",
                                eventId: config.label + "-42-1799136300",
                                action: example,
                                at: "2027-01-05T08:05:00Z",
                              })
                            : [
                                "CMC",
                                config.label.charAt(0).toUpperCase() +
                                  config.label.slice(1),
                                "Rollout " + example.replaceAll("_", " "),
                                "Event 42",
                              ].join(" · ")}
                        </code>
                      </p>
                    ) : (
                      <p>Select at least one event.</p>
                    )}
                  </>
                )}
              </fieldset>
            );
          })}
          <p>
            Acceptance means the provider received a request. Messages can
            arrive more than once.
          </p>
          <button
            disabled={
              busy ||
              JSON.stringify(routes) === JSON.stringify(config.routes ?? []) ||
              routes.some((r) => !r.actions.length || !available(r.profile))
            }
            onClick={() => save(routes)}
          >
            Save notification routes
          </button>
        </>
      )}
    </section>
  );
}
