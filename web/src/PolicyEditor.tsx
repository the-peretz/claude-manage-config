import { useMemo, useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { isMap, isScalar, isSeq, parseDocument, type Document } from "yaml";
import "./editor.css";

const platforms = ["linux", "macos", "windows"];
const permissions = ["allow", "ask", "deny"] as const;
const templates = [
  {
    title: "Shell approval",
    description: "Ask before Bash commands.",
    yaml: `apiVersion: v1
name: shell-approval
targets: [linux, macos, windows]
permissions:
  ask:
    - "Bash(*)"
`,
  },
  {
    title: "Environment files",
    description: "Deny reads and edits of the project .env file.",
    yaml: `apiVersion: v1
name: environment-files
targets: [linux, macos, windows]
permissions:
  deny:
    - "Read(./.env)"
    - "Edit(./.env)"
`,
  },
  {
    title: "Code review",
    description: "Add a review agent and ask before edits or shell commands.",
    yaml: `apiVersion: v1
name: code-review
targets: [linux, macos, windows]
permissions:
  ask:
    - "Edit(*)"
    - "Bash(*)"
agents:
  - name: review
    description: Review changes for defects
    prompt: Check the diff for defects and describe any missing tests.
`,
  },
];

function strings(doc: Document, ...path: string[]): string[] {
  const list = doc.getIn(path);
  if (list === undefined) return [];
  const message = `Expected a list of strings in ${path.join(".")}.`;
  if (!isSeq(list)) throw Error(message);
  return list.items.map((item) => {
    if (!isScalar(item) || typeof item.value !== "string") throw Error(message);
    return item.value;
  });
}

function readPolicy(yaml: string) {
  try {
    const doc = parseDocument(yaml);
    const error = doc.errors[0] ?? doc.warnings[0];
    if (error) throw error;
    if (!isMap(doc.contents) || doc.get("apiVersion") !== "v1")
      throw Error("Expected a v1 policy.");
    const name = doc.get("name");
    if (typeof name !== "string") throw Error("Expected a policy name.");
    if (!isMap(doc.get("permissions")))
      throw Error("Expected a permissions map.");
    const targets = strings(doc, "targets");
    if (
      targets.some((t) => !platforms.includes(t)) ||
      new Set(targets).size !== targets.length
    )
      throw Error("Use linux, macos or windows only once each in targets.");
    const groups = permissions.map((kind) => ({
      kind,
      rules: strings(doc, "permissions", kind),
    }));
    return { doc, name, targets, groups };
  } catch (error) {
    return {
      error: error instanceof Error ? error.message : "Unable to read YAML.",
    };
  }
}

type Props = {
  yaml: string;
  setYaml: (value: string) => void;
  target: string;
  setTarget: (value: string) => void;
  onTemplate?: () => void;
};

export default function PolicyEditor({
  yaml,
  setYaml,
  target,
  setTarget,
  onTemplate,
}: Props) {
  const policy = useMemo(() => readPolicy(yaml), [yaml]);
  const [editError, setEditError] = useState("");
  const [selection, setSelection] = useState(0);
  const template = templates[selection];

  function update(value: string) {
    setEditError("");
    setYaml(value);
  }

  function applyTemplate() {
    if (
      !window.confirm(
        `Replace the draft policy with “${template.title}” and clear the rollout? This cannot be undone.`,
      )
    )
      return;
    update(template.yaml);
    onTemplate?.();
  }

  function edit(change: (doc: Document) => void) {
    if (!policy.doc) return;
    try {
      // Change individual nodes so unrelated sections and comments survive.
      const next = policy.doc.clone();
      change(next);
      update(next.toString({ lineWidth: 0 }));
    } catch {
      setEditError(
        "Could not apply this edit. Update the policy YAML directly.",
      );
    }
  }

  const rules = policy.groups?.flatMap((group) => group.rules) ?? [];
  const duplicate = new Set(rules).size !== rules.length;
  return (
    <section className="policy-editor" aria-label="Policy editor">
      <div className="policy-toolbar">
        <label>
          Target
          <select value={target} onChange={(e) => setTarget(e.target.value)}>
            {platforms.map((item) => (
              <option key={item}>{item}</option>
            ))}
          </select>
        </label>
        <label>
          Policy template
          <select
            value={selection}
            onChange={(e) => setSelection(Number(e.target.value))}
          >
            {templates.map((item, index) => (
              <option key={item.title} value={index}>
                {item.title}
              </option>
            ))}
          </select>
        </label>
        <button type="button" className="quiet" onClick={applyTemplate}>
          Apply template
        </button>
      </div>
      <p>{template.description}</p>
      <div className="policy-columns">
        <div>
          {policy.doc ? (
            <>
              <label>
                Policy name
                <input
                  value={policy.name}
                  onChange={(e) =>
                    edit((doc) => doc.set("name", e.target.value))
                  }
                />
              </label>
              <fieldset>
                <legend>Supported platforms</legend>
                <div className="policy-platforms">
                  {platforms.map((item) => {
                    const index = policy.targets.indexOf(item);
                    return (
                      <label key={item}>
                        <input
                          type="checkbox"
                          checked={index >= 0}
                          disabled={item === target && index >= 0}
                          onChange={() =>
                            edit((doc) => {
                              if (index >= 0) doc.deleteIn(["targets", index]);
                              else
                                doc.setIn(
                                  ["targets", policy.targets.length],
                                  item,
                                );
                            })
                          }
                        />
                        {item}
                      </label>
                    );
                  })}
                </div>
              </fieldset>
              {!policy.targets.includes(target) && (
                <p role="alert">
                  Include {target} in supported platforms or choose another
                  target.
                </p>
              )}
              <h2>Permissions</h2>
              <p>
                Enter one rule per field, such as <code>Read(./.env)</code>.
              </p>
              {policy.groups.map(({ kind, rules }) => (
                <div key={kind} className="policy-group">
                  <div className="policy-line">
                    <strong>{kind}</strong>
                    <button
                      type="button"
                      className="quiet"
                      aria-label={`Add ${kind} rule`}
                      onClick={() =>
                        edit((doc) =>
                          doc.setIn(["permissions", kind, rules.length], ""),
                        )
                      }
                    >
                      <Plus aria-hidden /> Add rule
                    </button>
                  </div>
                  {rules.map((rule, index) => (
                    <div className="policy-line" key={index}>
                      <input
                        aria-label={`${kind} rule ${index + 1}`}
                        spellCheck={false}
                        value={rule}
                        onChange={(e) =>
                          edit((doc) =>
                            doc.setIn(
                              ["permissions", kind, index],
                              e.target.value,
                            ),
                          )
                        }
                      />
                      <button
                        type="button"
                        className="quiet"
                        aria-label={`Remove ${kind} rule ${index + 1}`}
                        onClick={() =>
                          edit((doc) => {
                            if (rules.length === 1)
                              doc.deleteIn(["permissions", kind]);
                            else doc.deleteIn(["permissions", kind, index]);
                          })
                        }
                      >
                        <Trash2 aria-hidden />
                      </button>
                    </div>
                  ))}
                </div>
              ))}
              {!rules.length ||
              rules.some((rule) => !rule.trim() || rule.trim() !== rule) ? (
                <p role="alert">
                  Provide at least one rule. Remove blanks and surrounding
                  spaces.
                </p>
              ) : (
                duplicate && (
                  <p role="alert">Each permission rule can appear only once.</p>
                )
              )}
            </>
          ) : (
            <p role="alert">Visual editing paused. {policy.error}</p>
          )}
          {editError && <p role="alert">{editError}</p>}
        </div>
        <div>
          <label>
            Policy YAML
            <textarea
              required
              rows={18}
              spellCheck={false}
              value={yaml}
              onChange={(e) => update(e.target.value)}
            />
          </label>
          <p>
            Edit guards, hooks, plugins and agents here. The server validates
            the complete policy on submission.
          </p>
        </div>
      </div>
    </section>
  );
}
