# Managed capabilities

Start with [the extended policy](https://github.com/the-peretz/claude-manage-config/blob/main/examples/managed.yaml). Review the source and each target's output. For example, Windows omits the demo guard while Linux includes it. The first two previews show settings only. The diff also shows the new review agent.

```sh
cmc validate examples/managed.yaml
cmc render examples/managed.yaml --target linux
cmc render examples/managed.yaml --target windows
cmc diff examples/policy.yaml examples/managed.yaml --target macos
```

## Compatibility

Each Claude Code column describes what cmc renders for that target. Claude Code 2.1.358 on Linux arm64 discovered a uniquely named managed agent in a network-disabled container. An empty-directory control did not list it. Other client loading and enforcement checks remain open. Cowork has no renderer in v1. A Cowork target or a client selector fails validation.

| Capability | Claude Code macOS | Claude Code Linux | Claude Code Windows | Cowork |
| --- | --- | --- | --- | --- |
| Permissions and guards | JSON | JSON | JSON | Unsupported |
| Tool hooks | Command | Command | Command, check shell availability | Unsupported |
| Plugin switches | JSON | JSON | JSON | Unsupported |
| Subagents | Markdown | Markdown | Markdown | Unsupported |

The [installer](agent.md) writes files relative to one protected root. Place the [settings file](https://code.claude.com/docs/en/settings) at the root of the managed directory. Claude Code discovers [managed subagents](https://code.claude.com/docs/en/sub-agents) under `.claude/agents/` inside the same managed directory. Check the effective settings and agent list in a disposable client before rollout. File verification alone proves only which bytes reached the root.

## Review rules

The four fields in the [basic policy](https://github.com/the-peretz/claude-manage-config/blob/main/examples/policy.yaml) remain required. Optional sections must be nonempty. The [schema](https://github.com/the-peretz/claude-manage-config/blob/main/schemas/policy.json) checks their shape. Run cmc validation for duplicate keys, collisions, plugin membership and target checks.

- Each `guards` item appends its `deny` rule to the baseline denials in declaration order. Optional `exceptTargets` omits only that rule for a unique subset of declared platforms. At least one platform must retain the guard. Exceptions confer no explicit allow. Identical rules across guards and permissions fail validation. Review [permission patterns](https://code.claude.com/docs/en/permissions) for semantic overlaps.
- Each `hooks` item specifies an `event` of `PreToolUse` or `PostToolUse` and a shell `command` for all tools. Treat commands as executable code. cmc neither runs them nor checks their portability. Check shell dependencies on every target. In a disposable Claude Code session, exercise a harmless tool with a pre-hook that exits 2 and verify the call is blocked. Repeat with exit 1 and empty output, which normally permits the call. A post-hook cannot undo a completed action. See [hook exit codes and Windows behavior](https://code.claude.com/docs/en/hooks).
- List reviewed plugin IDs in `knownPlugins` and set boolean switches in `enabledPlugins`. Both sections are required together. Use `name@marketplace` with lowercase slugs on both sides. Only switches enter the settings. The list is part of the submitted policy, so review changes to the list itself. cmc checks membership offline. It cannot establish whether a [plugin](https://code.claude.com/docs/en/plugins/install) exists, is trusted, or is installed.
- You may declare up to 255 agents per policy. Each `agents` item supplies a unique `name`, a `description` and a Markdown `prompt`. cmc generates YAML front matter and writes the prompt with one trailing newline at `.claude/agents/<name>.md`. Slugs use 1–63 lowercase ASCII letters, digits or internal hyphens. Reserved Windows device names are rejected on every target. File paths and arbitrary front matter are unsupported.

Keep secrets out of commands, descriptions and prompts. These fields appear in review and release artifacts.
