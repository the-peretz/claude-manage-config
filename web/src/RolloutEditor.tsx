import { useState } from "react";
import { Plus } from "lucide-react";
import { parseDocument } from "yaml";
import "./rollout.css";

type Props = {
  value: string;
  onChange: (value: string) => void;
  target: string;
  devices: Record<string, unknown>[];
  history: { id: string; target: string }[];
};

type Stage = {
  devices: string[];
  windowSeconds: number;
  minSuccess: number;
  maxFailure?: number;
  automatic?: boolean;
  rollbackAt?: number;
};
type Plan = { stages: Stage[]; recovery?: string };

const defaults: Stage = {
  devices: [],
  windowSeconds: 300,
  minSuccess: 100,
  maxFailure: 0,
  automatic: false,
};

export function parseRolloutJSON(value: string): unknown {
  if (!value.trim()) return undefined;
  const plan = JSON.parse(value);
  // Inspect the source too, since JSON.parse keeps only the last duplicate key.
  const document = parseDocument(value, { uniqueKeys: true });
  if (document.errors.length) {
    throw new Error(
      "Check the rollout JSON for duplicate keys or invalid fields.",
    );
  }
  if (!Array.isArray(plan?.stages) || !plan.stages.length) {
    throw new Error(
      "Provide at least one rollout stage or clear the rollout JSON.",
    );
  }
  return plan;
}

// Only rewrite shapes the controls understand. Keep other input in the textarea.
function readPlan(value: string): Plan | null {
  if (!value.trim()) return { stages: [] };
  try {
    const plan = parseRolloutJSON(value) as Plan;
    if (
      Object.keys(plan).some((key) => !["stages", "recovery"].includes(key)) ||
      (plan.recovery !== undefined && typeof plan.recovery !== "string")
    )
      return null;

    const used = new Set<string>();
    for (const stage of plan.stages) {
      if (
        Object.keys(stage).some(
          (key) => ![...Object.keys(defaults), "rollbackAt"].includes(key),
        ) ||
        !Array.isArray(stage.devices) ||
        !Number.isSafeInteger(stage.windowSeconds) ||
        !Number.isSafeInteger(stage.minSuccess) ||
        (stage.maxFailure !== undefined &&
          !Number.isSafeInteger(stage.maxFailure)) ||
        (stage.rollbackAt !== undefined &&
          !Number.isSafeInteger(stage.rollbackAt)) ||
        (stage.automatic !== undefined && typeof stage.automatic !== "boolean")
      )
        return null;
      for (const id of stage.devices) {
        if (typeof id !== "string" || used.has(id)) return null;
        used.add(id);
      }
    }
    return plan;
  } catch {
    return null;
  }
}

export default function RolloutEditor({
  value,
  onChange,
  target,
  devices,
  history,
}: Props) {
  const [query, setQuery] = useState("");
  const plan = readPlan(value);
  const stages = plan?.stages ?? [];
  const recovery = plan?.recovery ?? "";
  const revisions = history.filter((revision) => revision.target === target);
  const eligible = new Set(
    devices
      .filter((d) => d.target === target && !d.revoked)
      .map((d) => String(d.id)),
  );
  const assigned = new Set(stages.flatMap((stage) => stage.devices));
  const available = [...eligible]
    .filter(
      (id) =>
        !assigned.has(id) &&
        id.toLowerCase().includes(query.trim().toLowerCase()),
    )
    .sort();

  function save(next: Stage[], revision = recovery) {
    onChange(
      next.length
        ? JSON.stringify(
            { stages: next, recovery: revision || undefined },
            null,
            2,
          )
        : "",
    );
  }

  return (
    <section className="rollout-editor" aria-label="Rollout">
      <h2>Rollout</h2>
      {!plan ? (
        <p role="alert">
          Provide at least one stage with unique keys and devices. Check for
          invalid or unsupported fields, or clear the rollout JSON to start
          over.
        </p>
      ) : (
        <>
          {stages.length === 0 ? (
            <p>Leave the rollout empty to approve without assigning devices.</p>
          ) : (
            <div className="rollout-fields">
              <label>
                Search devices
                <input
                  type="search"
                  placeholder="Filter unassigned devices by ID"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Enter") event.preventDefault();
                  }}
                />
              </label>
              <label>
                Recovery revision (optional)
                <select
                  value={recovery}
                  onChange={(event) => save(stages, event.target.value)}
                >
                  <option value="">None</option>
                  {recovery && !revisions.some((r) => r.id === recovery) && (
                    <option disabled value={recovery}>
                      Unavailable · {recovery}
                    </option>
                  )}
                  {revisions.map(({ id }) => (
                    <option key={id} value={id}>
                      {id}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          )}
          {stages.map((stage, index) => {
            function update(change: Partial<Stage>) {
              save(
                stages.map((item, i) =>
                  i === index ? { ...item, ...change } : item,
                ),
              );
            }
            return (
              <fieldset key={index}>
                <legend>Stage {index + 1}</legend>
                <div className="rollout-devices">
                  <strong>Devices ({stage.devices.length})</strong>
                  {!stage.devices.length && (
                    <p>Select at least one device for this stage.</p>
                  )}
                  {stage.devices.map((id) => (
                    <label className="rollout-check" key={id}>
                      <input
                        type="checkbox"
                        checked
                        onChange={() =>
                          update({
                            devices: stage.devices.filter(
                              (item) => item !== id,
                            ),
                          })
                        }
                      />
                      {id}
                      {!eligible.has(id) && (
                        <span>
                          Unavailable for {target} · uncheck to remove
                        </span>
                      )}
                    </label>
                  ))}
                  {available.map((id) => (
                    <label className="rollout-check" key={id}>
                      <input
                        type="checkbox"
                        checked={false}
                        onChange={() =>
                          update({ devices: [...stage.devices, id] })
                        }
                      />
                      {id}
                    </label>
                  ))}
                  {!available.length && (
                    <p>
                      {eligible.size
                        ? "No other devices match."
                        : `No devices enrolled for ${target}.`}
                    </p>
                  )}
                </div>
                <div className="rollout-fields">
                  <label>
                    Window (seconds)
                    <input
                      type="number"
                      min={1}
                      max={604800}
                      required
                      value={stage.windowSeconds || ""}
                      onChange={(event) =>
                        update({ windowSeconds: Number(event.target.value) })
                      }
                    />
                  </label>
                  <label>
                    Minimum success (%)
                    <input
                      type="number"
                      min={1}
                      max={100}
                      required
                      value={stage.minSuccess || ""}
                      onChange={(event) =>
                        update({ minSuccess: Number(event.target.value) })
                      }
                    />
                  </label>
                  <label>
                    Maximum failure (%)
                    <input
                      type="number"
                      min={0}
                      max={100}
                      placeholder="0"
                      value={stage.maxFailure ?? ""}
                      onChange={(event) =>
                        update({
                          maxFailure: event.target.value
                            ? Number(event.target.value)
                            : undefined,
                        })
                      }
                    />
                  </label>
                  {recovery || stage.rollbackAt ? (
                    <label>
                      Roll back at failure (%)
                      <input
                        type="number"
                        min={0}
                        max={100}
                        placeholder="Off"
                        value={stage.rollbackAt ?? ""}
                        onChange={(event) =>
                          update({
                            rollbackAt: event.target.value
                              ? Number(event.target.value)
                              : undefined,
                          })
                        }
                      />
                    </label>
                  ) : null}
                </div>
                {!recovery && !!stage.rollbackAt && (
                  <p role="alert">
                    Select a recovery revision or clear the rollback threshold.
                  </p>
                )}
                <div className="rollout-actions">
                  <label className="rollout-check">
                    <input
                      type="checkbox"
                      checked={!!stage.automatic}
                      onChange={(event) =>
                        update({ automatic: event.target.checked })
                      }
                    />
                    Advance automatically when thresholds pass
                  </label>
                  <button
                    type="button"
                    className="quiet"
                    onClick={() => save(stages.filter((_, i) => i !== index))}
                  >
                    Remove stage
                  </button>
                </div>
              </fieldset>
            );
          })}
          <button
            className="quiet"
            type="button"
            onClick={() => save([...stages, defaults])}
          >
            <Plus /> Add stage
          </button>
        </>
      )}
      <label>
        Rollout JSON (optional)
        <textarea
          rows={value ? 6 : 3}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      </label>
    </section>
  );
}
