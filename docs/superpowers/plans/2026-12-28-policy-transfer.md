# Policy import and export implementation plan

> **For agentic workers:** Use @superpowers:subagent-driven-development or @superpowers:executing-plans. Track each step with the checkboxes below.

**Goal:** Import one portable v1 YAML document and export local drafts or approved revisions.

**Architecture:** Use browser file APIs and the existing POST /api/preview. Keep imported text separate until confirmation and use the normal review and approval path.

**Tech stack:** React, TypeScript, yaml, browser Blob and TextDecoder APIs.

---

### Task 1 — Read a file safely

Create `web/src/policyTransfer.ts` and `web/tests/policy-transfer.test.mjs`. Modify `web/src/PolicyEditor.tsx` to share the platform list and YAML parsing helper where appropriate.

- [ ] Add a disposable browser case using `examples/managed.yaml`. Start with an unsaved draft and a rollout. Cancel the import and assert both values are byte-for-byte unchanged.
- [ ] Offer a single file picker accepting .yaml and .yml. Reject additional files, empty files and files larger than 1 MiB before reading. Never fetch a URL or execute hooks. Use the following read boundary.

```ts
export async function readPolicyFile(file: File) {
  if (!/\.ya?ml$/i.test(file.name) || !file.size || file.size > 1048576)
    throw new Error("Choose one nonempty YAML file up to 1 MiB.");
  const text = new TextDecoder("utf-8", { fatal: true }).decode(await file.arrayBuffer());
  if (!text.trim() || text.includes("\u0000")) throw new Error("Use UTF-8 policy text.");
  return text;
}
```

- [ ] Keep the decoded string unchanged, including comments and line endings. Inspect a single document with the existing YAML library, disallow aliases and duplicate keys and extract only the supported targets. Present parsing errors beside the picker. Server validation stays authoritative.
- [ ] Use the current platform if supported. Otherwise require an explicit supported choice. Show the filename, target and any hooks, plugins or managed agent sections for review. Treat file contents as plain text.

### Task 2 — Preview, then replace

Create `web/src/PolicyTransfer.tsx`. Modify `web/src/App.tsx` at New draft and Release history. Keep the file picker outside any nested form.

- [ ] Provide Import YAML only to editors and admins. Keep candidate text in component memory. Warn that preview sends the file to this workspace server. Require explicit preview before replacement.
- [ ] Build `const body = {version, target, yaml: text}`. Check `new TextEncoder().encode(JSON.stringify(body)).length <= 1048576` before requesting preview, since JSON escaping adds bytes. Omit rollout, signatures, status and identities.
- [ ] Display the existing DraftPreview against the active release. Abort or ignore late responses after a different selection, target, workspace version, logout or dismissal. On 400, 409 or a network error preserve the draft and offer a retry.
- [ ] Confirm “Replace draft and clear rollout”. Apply YAML and target together and set rollout to an empty string. Clear the staged file, previous preview and picker. Selecting the same file again must work. Do not submit or approve on import.

### Task 3 — Export and handoff

Modify `web/src/App.tsx`, `web/src/policyTransfer.ts`, `docs/editor.md` and `README.md`.

- [ ] Export the local editor text as `policy-draft.yaml` and approved history source as `policy-<target>-<first 12 ID characters>.yaml`. Limit the buttons to editors and admins as an interface convention. All authenticated roles already see policy source through state. Never imply download controls limit copying.
- [ ] Use `new Blob([yaml], {type:"application/yaml;charset=utf-8"})`, an object URL and an anchor with a controlled filename. Revoke the URL after initiating download. Exclude rollout JSON, service credentials, packages and history. Warn that user-authored YAML can contain sensitive values.
- [ ] Add cases for invalid UTF-8, two documents, unsupported target, duplicate keys, a large escaped request, rejection after version change and export of comments. Compare the downloaded source to the editor string. A draft export can contain unfinished YAML.
- [ ] Follow the [verification policy](2026-12-28-platform-roadmap.md#verification-policy). When enabled, run `python3 tests/browser.py`. Expect cancellation and errors to preserve edits, and a successful import to stay local until submission.
- [ ] Document the distinction between source export and signed installation. Commit the named files with `git commit -m "Import and export policy source through draft preview"`.
