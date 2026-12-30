# Preview a local policy

Use Go 1.27.5 or newer from the repository root. The first build may download Go modules. The built CLI reads local files offline and never installs settings.

```sh
go build -o cmc ./cmd/cli
./cmc validate examples/policy.yaml
./cmc render examples/policy.yaml --target linux
```

On Windows, build with `go build -o cmc.exe ./cmd/cli` and run `.\cmc.exe`. Validation succeeds silently. Rendering the [example](https://github.com/the-peretz/claude-manage-config/blob/main/examples/policy.yaml) produces the same settings for `linux`, `macos` and `windows` because the example includes all three targets and uses portable rules.

```json
{
  "permissions": {
    "ask": [
      "Bash(*)"
    ],
    "deny": [
      "Read(./.env)"
    ]
  }
}
```

Save a copy of the example as `candidate.yaml`. Change the deny rule to `"Read(./.env.local)"` and compare the two previews.

```sh
./cmc diff examples/policy.yaml candidate.yaml --target linux
```

A successful comparison exits 0 and prints a unified diff only when settings differ. Usage and validation errors exit 2. File and internal failures exit 1. Diagnostics go to stderr.

The [schema](https://github.com/the-peretz/claude-manage-config/blob/main/schemas/policy.json) describes the v1 fields. Use a single YAML document with unique keys and no aliases. Quote rules to preserve string types. The CLI also checks for identical rules across lists and requires the requested target in each input. Distinct rules retain their order. A successful preview makes no claim about semantic overlaps or host enforcement.

## Work with connected and offline releases

Use `cmc submit examples/policy.yaml --target linux` with the [management API](api.md). To inspect changes to settings and agent files together, use `cmc diff examples/policy.yaml examples/managed.yaml --target linux`. The render command prints only the settings document.

For a separate offline fleet, generate an independent signing key following the [agent guide](agent.md). Track the highest sequence you have used and increment it for each release. Never reuse a connected workspace key for offline signing.

```sh
cmc package examples/managed.yaml --target linux --workspace isolated --sequence 1 --key /secure/offline.key --out release.json
```

Use `--out` instead of shell redirection, which in Windows PowerShell 5.1 stores the text as UTF-16 and makes the agent reject the package. The file is created for your account only on macOS and Linux. The output contains executable policy content. Review all changes before signing. Store it outside public source control.
