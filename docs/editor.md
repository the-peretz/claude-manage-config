# Editing a draft policy

In **New draft**, select the release **Target**. The policy can support several platforms, but the release uses one. Include that target under **Supported platforms**. To remove the current target, choose another one first.

Edit the name and add or remove rules in **Allow**, **Ask** and **Deny**. Each rule belongs in one field and must be unique across all three groups. Keep at least one rule. Use **Policy YAML** for guards, hooks, plugin settings and agents. Both views share the same draft. Visual edits preserve unrelated fields and may normalize YAML formatting.

If visual editing pauses, correct the source in **Policy YAML**. The server checks the full [v1 schema](https://github.com/the-peretz/claude-manage-config/blob/main/schemas/policy.json) and additional constraints when you submit the draft.

## Preview before submitting

Available in beta.2. Choose **Preview changes** in **New draft** to compare the rendered settings and managed agent files with the latest approved release for the selected target. Releases for other platforms are ignored, even if one of them is the active release. The comparison includes removed files. The preview names the release used as the base. With no approved release for the target, it says **First release for this platform** and every file is new. The approval page for a pending draft uses the same base.

The base is the newest entry for that platform in **Release history**, including recovery releases. A release with a staged, cancelled or expired rollout may not have reached every device, so check **Devices** for what each one runs.

The server validates the policy and [rollout](rollouts.md#define-stages) using the same rules as submission. Check how many devices would receive the release and whether signing is configured. A server needs a signing key to approve device delivery. Preview sends the draft to the server without saving a revision, replacing the pending review, signing files or assigning devices.

Run preview again after editing. If the workspace version has changed, refresh and review the latest state first. **Submit draft** is a separate action. The dashboard asks for confirmation when submitting would replace the pending candidate. Approval remains a separate decision.

## Templates

Selecting a template displays its description. **Apply template** asks for confirmation before replacing the entire policy and clearing the rollout. The release target stays selected. All templates declare Linux, macOS and Windows.

| Template          | Included settings                                                                                            |
| ----------------- | ------------------------------------------------------------------------------------------------------------ |
| Shell approval    | Ask before Bash commands.                                                                                    |
| Environment files | Deny direct Read and Edit operations on `./.env`. These rules alone do not prevent shell access to the file. |
| Code review       | Add a review agent and ask before edits and Bash commands.                                                   |

Review the YAML and configure any rollout before submitting. Applying a template does not submit the draft.

## Transfer policy source

In beta.2, editors and admins can choose **Import YAML** under **New draft**. Select one nonempty UTF-8 `.yaml` or `.yml` file containing a single v1 document without aliases or duplicate keys. Both the file and the JSON preview request must fit within 1 MiB. Escaping quotes and line breaks can make the request larger than the file.

Review the imported source, especially hooks, plugins and managed agents. The dashboard keeps the current target if supported. Otherwise choose a listed platform. **Preview import** sends the whole file to this workspace server for validation and comparison with the latest approved release for the selected target. Import never runs hooks. If the workspace changes, refresh, select the file again and preview it against the latest approved release for that target.

**Cancel import** leaves local edits and rollout untouched. **Replace draft and clear rollout** copies the source and selected target into the local draft. Set up any rollout again before submitting for normal review and approval.

**Export draft YAML** downloads the current source as `policy-draft.yaml`, even with unfinished edits. Under **Release history**, **Export approved YAML** includes the target and the first 12 revision ID characters in the filename. Both downloads contain only source YAML. They exclude rollout data, service credentials stored separately, release history and signatures. Inspect user-authored YAML for sensitive values before sharing. All authenticated roles already receive policy source, so hiding download controls cannot prevent copying.

Use a signed package for installation. Exported YAML carries no approval or installation authority.
