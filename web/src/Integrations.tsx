import { useState } from "react";

type Choice = { git: string; metrics: string; sso: boolean };
export type Options = {
  selected: Choice;
  git: string[];
  metrics: string[];
  providers: string[];
};

export default function Integrations({
  options,
  busy,
  save,
  gitMode,
}: {
  options: Options;
  busy: boolean;
  save: (config: Choice) => void;
  gitMode: boolean;
}) {
  const [config, setConfig] = useState(options.selected);
  const missing = (key: "git" | "metrics") =>
    !!config[key] && !options[key].includes(config[key]);
  const unavailable =
    missing("git") ||
    missing("metrics") ||
    (config.sso && !options.providers.length);
  const dirty = Object.keys(config).some(
    (k) => config[k as keyof Choice] !== options.selected[k as keyof Choice],
  );
  return (
    <form
      className="panel history"
      onSubmit={(event) => {
        event.preventDefault();
        save(config);
      }}
    >
      <h2>Integrations</h2>
      <p>
        Choose profiles provisioned on the server. Credentials stay on the
        server.
      </p>
      {(["git", "metrics"] as const).map((key) => (
        <label key={key}>
          {key === "git" ? "GitHub review profile" : "OpenTelemetry collector"}
          <select
            disabled={busy}
            value={config[key]}
            onChange={(e) => setConfig({ ...config, [key]: e.target.value })}
          >
            <option value="">Off</option>
            {missing(key) && (
              <option disabled value={config[key]}>
                {config[key]} (unavailable)
              </option>
            )}
            {options[key].map((name) => (
              <option key={name}>{name}</option>
            ))}
          </select>
          {!options[key].length && (
            <small>
              Configure{" "}
              {key === "git"
                ? "CMC_GITHUB_REPO and its credentials"
                : "CMC_OTLP_METRICS_URL"}{" "}
              or add profiles to CMC_INTEGRATIONS_FILE.
            </small>
          )}
        </label>
      ))}
      <label>
        Single sign-on
        <select
          value={config.sso ? "on" : "off"}
          disabled={busy}
          onChange={(e) =>
            setConfig({ ...config, sso: e.target.value === "on" })
          }
        >
          <option value="off">Off</option>
          <option value="on" disabled={!options.providers.length}>
            {options.providers.join(" + ").toUpperCase() || "Unavailable"}
          </option>
        </select>
        {!options.providers.length && (
          <small>Provision providers through CMC_SSO_CONFIG.</small>
        )}
      </label>
      {options.selected.sso && !config.sso && (
        <p>
          Confirm that a local owner can sign in before disabling SSO. Existing
          sessions remain valid.
        </p>
      )}
      {gitMode && !config.git ? (
        <p>Switch to dashboard approval before turning GitHub off.</p>
      ) : (
        gitMode &&
        options.selected.git !== config.git && (
          <p>
            Changing GitHub profiles clears the pending candidate. Submit a new
            draft for review.
          </p>
        )
      )}
      <button
        disabled={busy || !dirty || unavailable || (gitMode && !config.git)}
      >
        Save integrations
      </button>
    </form>
  );
}
