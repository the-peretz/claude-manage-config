# Preview a local policy

Use Go 1.23 or newer from the repository root. The first build may download Go modules. The built CLI reads local files offline and never installs settings.

```sh
go build -o cmc ./cmd/cli
./cmc validate examples/policy.yaml
./cmc render examples/policy.yaml --target linux
```

On Windows, build with `go build -o cmc.exe ./cmd/cli` and run `.\cmc.exe`. Validation succeeds silently. Rendering the [example](../examples/policy.yaml) produces the same settings for `linux`, `macos` and `windows` because the example includes all three targets and uses portable rules.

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

The [schema](../schemas/policy.json) describes the v1 fields. Use a single YAML document with unique keys and no aliases. Quote rules to preserve string types. The CLI also checks for identical rules across lists and requires the requested target in each input. Distinct rules retain their order. A successful preview makes no claim about semantic overlaps or host enforcement.
