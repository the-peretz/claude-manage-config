import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Preview } from "./App";
import {
  exportPolicy,
  parsePolicy,
  previewBody,
  readPolicyFile,
} from "./policyFiles";

type Candidate = {
  name: string;
  text: string;
  targets: string[];
  sections: string[];
};

type Props = {
  yaml: string;
  currentTarget: string;
  version: number;
  busy: boolean;
  request: (path: string, body: unknown) => Promise<Preview>;
  renderPreview: (preview: Preview) => ReactNode;
  replace: (text: string, target: string) => void;
};

export default function PolicyTransfer({
  yaml,
  currentTarget,
  version,
  busy,
  request,
  renderPreview,
  replace,
}: Props) {
  const [candidate, setCandidate] = useState<Candidate>();
  const [target, setTarget] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const generation = useRef(0);
  // The parent remounts this panel on workspace version or draft target changes.
  useLayoutEffect(() => () => {
    generation.current++;
  }, []);

  function invalidate() {
    generation.current++;
    setPreview(undefined);
    setPending(false);
    setError("");
  }

  function cancel() {
    invalidate();
    setCandidate(undefined);
    setTarget("");
  }

  async function select(files: File[]) {
    cancel();
    const id = generation.current;
    setPending(true);
    try {
      if (files.length !== 1) throw Error("Choose one YAML file.");
      const file = files[0];
      const text = await readPolicyFile(file);
      if (id !== generation.current) return;
      const { doc, targets } = parsePolicy(text);
      if (!targets.length) throw Error("Include at least one supported target.");
      const sections = ["hooks", "knownPlugins", "enabledPlugins", "agents"]
        .filter((key) => doc.has(key));
      setCandidate({ name: file.name, text, targets, sections });
      setTarget(targets.includes(currentTarget) ? currentTarget : "");
    } catch (e) {
      if (id === generation.current)
        setError(e instanceof Error ? e.message : "Cannot read policy file.");
    } finally {
      if (id === generation.current) setPending(false);
    }
  }

  async function previewImport(text: string) {
    invalidate();
    const id = generation.current;
    setPending(true);
    try {
      const result = await request("preview", previewBody(version, target, text));
      if (id === generation.current) setPreview(result);
    } catch (e) {
      if (id === generation.current)
        setError(e instanceof Error ? e.message : "Preview failed. Try again.");
    } finally {
      if (id === generation.current) setPending(false);
    }
  }

  return (
    <section className="panel history" aria-label="Policy transfer">
      <div className="row">
        <h2>Policy transfer</h2>
        <button className="quiet" onClick={() => exportPolicy(yaml)}>
          Export draft YAML
        </button>
      </div>
      <p>
        YAML can contain sensitive values. Preview sends the entire file to
        this workspace server for validation.
      </p>
      <label>
        Import YAML
        <input
          type="file"
          accept=".yaml,.yml"
          onChange={(event) => {
            const files = Array.from(event.currentTarget.files ?? []);
            event.currentTarget.value = "";
            void select(files);
          }}
        />
      </label>
      {error && <p role="alert">{error}</p>}
      {candidate && (
        <>
          <p>
            <code>{candidate.name}</code>
            {candidate.sections.length > 0 &&
              " · Review " + candidate.sections.join(", ")}
          </p>
          <details>
            <summary>Imported source</summary>
            <pre>{candidate.text}</pre>
          </details>
          <label>
            Import target
            <select
              value={target}
              onChange={(event) => {
                invalidate();
                setTarget(event.target.value);
              }}
            >
              <option disabled value="">Choose a target</option>
              {candidate.targets.map((item) => <option key={item}>{item}</option>)}
            </select>
          </label>
        </>
      )}
      {preview && renderPreview(preview)}
      {(candidate || pending || error) && (
        <div className="row">
          <button className="quiet" onClick={cancel}>Cancel import</button>
          {candidate && (preview ? (
            <button
              disabled={busy}
              onClick={() => {
                replace(candidate.text, target);
                cancel();
              }}
            >
              Replace draft and clear rollout
            </button>
          ) : (
            <button
              disabled={!target || pending || busy}
              onClick={() => void previewImport(candidate.text)}
            >
              Preview import
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
