import { useState } from "react";

type Device = Record<string, unknown>;
export type Selector = { kind: "department" | "group"; name: string };
export function memberships(device: Device) {
  const department = String(device.department || "");
  const groups: string[] = Array.isArray(device.groups) ? device.groups : [];
  return { department, groups };
}
export function selectors(devices: Device[]) {
  const deps = new Set<string>(),
    groups = new Set<string>();
  for (const device of devices) {
    const values = memberships(device);
    if (values.department) deps.add(values.department);
    values.groups.forEach((g) => groups.add(g));
  }
  return { department: [...deps].sort(), group: [...groups].sort() };
}
export function matches(d: Device, sel: Selector) {
  const { department, groups } = memberships(d);
  return sel.kind === "department"
    ? department === sel.name
    : groups.includes(sel.name);
}

export function Membership({
  selected,
  change,
  busy,
  clear,
}: {
  selected: string[];
  change: (path: string, body: Record<string, unknown>) => void;
  busy: boolean;
  clear: () => void;
}) {
  const [dep, setDep] = useState(""),
    [list, setList] = useState("");
  const [editDep, setEditDep] = useState(false),
    [editGroups, setEditGroups] = useState(false);
  const groups = list.trim() ? list.split(",").map((item) => item.trim()) : [];
  const valid = (slug: string) => /^[a-z0-9][a-z0-9-]{0,47}$/.test(slug);
  const invalid =
    (editDep && !!dep && !valid(dep)) ||
    (editGroups &&
      (groups.length > 32 ||
        groups.some((g) => !valid(g)) ||
        new Set(groups).size !== groups.length));
  return (
    <form
      className="membership"
      onSubmit={(e) => {
        e.preventDefault();
        if (!selected.length || invalid || busy || (!editDep && !editGroups))
          return;
        const summary = [
          editDep && "Department → " + (dep || "none"),
          editGroups && "Groups → " + (groups.join(", ") || "none"),
        ]
          .filter(Boolean)
          .join("\n");
        if (
          window.confirm(
            "Replace membership for " +
              selected.length +
              " selected devices?\n" +
              summary,
          )
        )
          change("devices/membership", {
            devices: selected,
            ...(editDep ? { department: dep } : {}),
            ...(editGroups ? { groups } : {}),
          });
      }}
    >
      <div className="row">
        <h3>Edit membership · {selected.length} selected</h3>
        <button type="button" className="quiet" onClick={clear}>
          Clear selection
        </button>
      </div>
      <p>
        Check a field to replace it on every selected device. A blank checked
        field clears that membership.
      </p>
      <div className="membership-fields">
        <div>
          <label>
            <input
              type="checkbox"
              checked={editDep}
              onChange={(e) => setEditDep(e.target.checked)}
            />{" "}
            Replace department
          </label>
          <input
            disabled={!editDep}
            aria-label="New department"
            placeholder="finance"
            value={dep}
            onChange={(e) => setDep(e.target.value)}
          />
        </div>
        <div>
          <label>
            <input
              type="checkbox"
              checked={editGroups}
              onChange={(e) => setEditGroups(e.target.checked)}
            />{" "}
            Replace groups
          </label>
          <input
            disabled={!editGroups}
            aria-label="New groups"
            placeholder="pilot, laptops"
            value={list}
            onChange={(e) => setList(e.target.value)}
          />
        </div>
      </div>
      <p>
        Use lowercase letters, digits and hyphens. Start with a letter or digit.
        Limit each name to 48 characters and each device to 32 distinct groups.
      </p>
      {invalid && (
        <p role="alert">
          Check the selected fields for invalid or duplicate names.
        </p>
      )}
      <button disabled={busy || invalid || (!editDep && !editGroups)}>
        Apply membership
      </button>
    </form>
  );
}

export type FrozenStage = { devices: string[]; selector?: Selector };
export function Recipients({
  stages,
  activeId,
  devices,
}: {
  activeId?: string;
  stages: FrozenStage[];
  devices: Device[];
}) {
  const inventory = new Map(devices.map((d) => [String(d.id), d]));
  return (
    <div className="recipients">
      {stages.map((stage, i) => (
        <details key={i} open>
          <summary>
            Stage {i + 1} ·{" "}
            {stage.selector
              ? stage.selector.kind + " " + stage.selector.name
              : "Individual devices"}{" "}
            · {stage.devices.length} recipients
          </summary>
          <div className="rollout-devices">
            {stage.devices.map((id) => {
              const d = inventory.get(id);
              return (
                <div key={id}>
                  <b>{id}</b>{" "}
                  {!d || d.revoked ? (
                    "· unavailable"
                  ) : activeId ? (
                    d.assigned === activeId ? (
                      "· assigned this release"
                    ) : d.assigned ? (
                      <span>
                        · currently assigned <code>{String(d.assigned)}</code>
                      </span>
                    ) : (
                      "· unassigned"
                    )
                  ) : d.assigned ? (
                    <>
                      · replaces the full policy from{" "}
                      <code>{String(d.assigned)}</code>
                    </>
                  ) : (
                    "· first assignment"
                  )}
                </div>
              );
            })}
          </div>
        </details>
      ))}
    </div>
  );
}
