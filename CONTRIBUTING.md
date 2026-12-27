# Contributing

Use a branch and include a focused test with each change. Describe the user-visible behavior, compatibility implications and checks you ran. Use synthetic fixtures and public identifiers. Keep private configuration, credentials, real audit events and local build output out of commits.

## Local checks

Install Go 1.27.5, Node.js 22.12 or newer, npm and Python 3. Run from the repository root. On Windows use python in place of python3.

```sh
go test -p 1 -timeout 90s ./...
go vet ./...
python3 scripts/build.py
python3 tests/delivery.py
python3 tests/mdm.py
python3 tests/browser.py
```

The browser smoke test requires Google Chrome. The scripts create temporary configuration roots and disposable loopback servers. Do not point test credentials or databases at production. For the optional PostgreSQL test use a dedicated disposable database as described in the [server guide](docs/server.md).

Use `sh tests/offline.sh` with Docker and a locally available alpine:3 image on a Unix host. It builds the CLI for Linux and compares each platform preview in a read-only, network-disabled container.

## Review checklist

- Format Go with gofmt and web files with Prettier.
- Exercise every changed authorization path with allowed and denied identities.
- Check older policies still render the same bytes. Include schema and YAML fixtures together.
- Test upgrades in a temporary workspace, including interrupted delivery and recovery.
- Record client and platform versions when claiming compatibility. Distinguish a cross-build from a native runtime test.
- Review dependency licenses before adding modules. See [security reporting](SECURITY.md) for sensitive issues.
