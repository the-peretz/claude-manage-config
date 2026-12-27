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

## Upgrade and release checks

Run `python3 tests/upgrade.py` from a full Git clone. It builds the prior development snapshot and current source, signs a release, backs up SQLite and the signing key, upgrades, then restores the snapshot into a separate directory. Recovery is tested on both updated and pre-upgrade device roots. Keep delivery disconnected during restoration until the recovery sequence exceeds every version previously distributed.

Run `python3 scripts/package.py` from a clean checkout to rebuild the dashboard and produce the host ZIP in `dist/`. Pass one or more target pairs such as `linux-amd64 windows-amd64 darwin-arm64` to cross-build. The script verifies the archive with `tests/release.py`, includes dependency notices and writes a SHA-256 sidecar. The checksum detects corruption but does not authenticate a download. Review notices and sign distribution artifacts independently before publication.

## Optional local integration checks

After creating a host archive on Linux or macOS, run these checks from the repository root. They require Docker and unzip.

- `python3 tests/client.py` uses npm to obtain the pinned Linux Claude Code executable. Pull `golang:1.27.5` beforehand. The test starts the executable in a disposable container without networking and compares the agent list with and without the example agent. It sends no model prompt.
- `python3 tests/collector.py` launches the packaged server with a temporary database and an OpenTelemetry Collector bound to a random loopback port. It verifies the selected event counters and checks for sample secret and policy strings in the collected output.

## Prepare a GitHub release

A push of a version tag beginning with `v` runs the native CI matrix. If all three operating systems pass, the workflow builds and verifies six archives, checks their SHA-256 sidecars and creates a draft GitHub release. Maintainers should review the release notes, license notices, verification evidence and signing requirements before publishing. A push to main does not publish a release.
