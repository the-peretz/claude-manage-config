# Editing a draft policy

In **New draft**, select the release **Target**. The policy can support several platforms, but the release uses one. Include that target under **Supported platforms**. To remove the current target, choose another one first.

Edit the name and add or remove rules in **Allow**, **Ask** and **Deny**. Each rule belongs in one field and must be unique across all three groups. Keep at least one rule. Use **Policy YAML** for guards, hooks, plugin settings and agents. Both views share the same draft. Visual edits preserve unrelated fields and may normalize YAML formatting.

If visual editing pauses, correct the source in **Policy YAML**. The server checks the full [v1 schema](https://github.com/the-peretz/claude-manage-config/blob/main/schemas/policy.json) and additional constraints when you submit the draft.

## Templates

Selecting a template displays its description. **Apply template** asks for confirmation before replacing the entire policy and clearing the rollout. The release target stays selected. All templates declare Linux, macOS and Windows.

| Template          | Included settings                                                                                            |
| ----------------- | ------------------------------------------------------------------------------------------------------------ |
| Shell approval    | Ask before Bash commands.                                                                                    |
| Environment files | Deny direct Read and Edit operations on `./.env`. These rules alone do not prevent shell access to the file. |
| Code review       | Add a review agent and ask before edits and Bash commands.                                                   |

Review the YAML and configure any rollout before submitting. Applying a template does not submit the draft.
