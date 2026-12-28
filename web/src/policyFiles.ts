import { isMap, isScalar, isSeq, parseDocument, visit, type Document } from "yaml";

export const platforms = ["linux", "macos", "windows"];
const limit = 1048576;

export function strings(doc: Document, ...path: string[]): string[] {
  const list = doc.getIn(path);
  if (list === undefined) return [];
  const message = `Expected a list of strings in ${path.join(".")}.`;
  if (!isSeq(list)) throw Error(message);
  return list.items.map((item) => {
    if (!isScalar(item) || typeof item.value !== "string") throw Error(message);
    return item.value;
  });
}

export function parsePolicy(yaml: string) {
  const doc = parseDocument(yaml, { uniqueKeys: true });
  const error = doc.errors[0] ?? doc.warnings[0];
  if (error) throw error;
  visit(doc, {
    Alias() {
      throw Error("Remove YAML aliases from the policy.");
    },
  });
  if (!isMap(doc.contents) || doc.get("apiVersion") !== "v1")
    throw Error("Expected a v1 policy.");
  const targets = strings(doc, "targets");
  if (
    targets.some((t) => !platforms.includes(t)) ||
    new Set(targets).size !== targets.length
  )
    throw Error("Use linux, macos or windows only once each in targets.");
  return { doc, targets };
}

export async function readPolicyFile(file: File) {
  if (!/\.ya?ml$/i.test(file.name) || !file.size || file.size > limit)
    throw Error("Choose one nonempty YAML file up to 1 MiB.");
  const text = new TextDecoder("utf-8", { fatal: true }).decode(
    await file.arrayBuffer(),
  );
  if (!text.trim() || text.includes("\u0000")) throw Error("Use UTF-8 policy text.");
  return text;
}

export function previewBody(version: number, target: string, text: string) {
  const body = { version, target, yaml: text };
  if (new TextEncoder().encode(JSON.stringify(body)).length > limit)
    throw Error("The preview request exceeds 1 MiB. Choose a smaller policy.");
  return body;
}

export function exportPolicy(
  yaml: string,
  revision?: { id: string; target: string },
) {
  const filename =
    revision &&
    platforms.includes(revision.target) &&
    /^[a-f0-9]{12}/i.test(revision.id)
      ? `policy-${revision.target}-${revision.id.slice(0, 12)}.yaml`
      : "policy-draft.yaml";
  const blob = new Blob([yaml], { type: "application/yaml;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  try {
    const link = document.createElement("a");
    link.href = url;
    link.download = filename;
    link.click();
  } finally {
    setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}
