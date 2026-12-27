# Editing a draft policy

In **New draft**, select the release **Target**. The policy can support several platforms, but the release uses one. Include that target under **Supported platforms**. To remove the current target, choose another one first.

Edit the name and add or remove rules in **Allow**, **Ask** and **Deny**. Each rule belongs in one field and must be unique across all three groups. Keep at least one rule. Use **Policy YAML** for guards, hooks, plugin settings and agents. Both views share the same draft. Visual edits preserve unrelated fields and may normalize YAML formatting.

If visual editing pauses, correct the source in **Policy YAML**. The server checks the full [v1 schema](https://github.com/the-peretz/claude-manage-config/blob/main/schemas/policy.json) and additional constraints when you submit the draft.

## Preview before submitting

Available in source builds after beta.1. Choose **Preview changes** in **New draft** to compare the rendered settings and managed agent files with the active release. The comparison includes removed files. With no active release, every file is new. If the active release targets another platform, review that difference as well.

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
