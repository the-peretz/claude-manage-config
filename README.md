# Claude Manage Config

[![CI](https://github.com/the-peretz/claude-manage-config/actions/workflows/ci.yml/badge.svg)](https://github.com/the-peretz/claude-manage-config/actions/workflows/ci.yml) · [Quick start](docs/quick-start.md) · [Deployment guide](docs/rollouts.md) · [Report a vulnerability](https://github.com/the-peretz/claude-manage-config/security/advisories/new)

Review Claude Code policy changes before distributing them to macOS, Windows and Linux. Preview a YAML policy offline, or run a self-hosted dashboard with approvals, signed packages and staged delivery.

**[v0.1.0-beta.1 downloads and release notes](docs/beta.md)**. Test on disposable machines before deployment. See [verification results](docs/verification.md) and the [capability matrix](docs/capabilities.md) for the boundaries of current support. This independent project is licensed under [Apache 2.0](LICENSE).

[![15-second demo showing a policy rule, approval review and a device reporting drift in a sample workspace](.github/assets/demo.gif)](https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/claude-manage-config-demo.mp4)

[Download the 15-second demo (1080p MP4)](https://github.com/the-peretz/claude-manage-config/releases/download/v0.1.0-beta.1/claude-manage-config-demo.mp4) · [View a release review screenshot](docs/release-review.png) · [Operator guides](https://the-peretz.github.io/claude-manage-config/)

**Available on main since beta.1** — [Preview a draft](docs/editor.md#preview-before-submitting) against the active release, [build rollout stages](docs/rollouts.md#define-stages) from enrolled devices and download signed packages from release history. Build the dashboard and server together from source to use these features. The beta.1 downloads predate them.

Source builds also support [policy import and export](docs/editor.md), [department and group targeting](docs/rollouts.md#target-a-department-or-group), [scheduled assignments](docs/rollouts.md#schedule-new-assignments), [Slack, Teams and webhooks](docs/integrations.md#deployment-notifications) and [fleet compliance PDFs](docs/compliance.md). Back up the database and keys and [review the upgrade instructions](docs/rollouts.md#upgrade-and-rollback) before starting the updated server. Startup migrates the database.

## Get the source

```sh
git clone https://github.com/the-peretz/claude-manage-config.git
cd claude-manage-config
```

## Run a local ZIP

Extract the archive into a new directory. From its root run `./bin/cmc validate examples/managed.yaml`. Set the initial password as shown below and run `./bin/cmc-server` to use the bundled dashboard. On Windows use the corresponding .exe files. For a source checkout, use the following instructions.

## Preview a policy

With Go 1.27.5 or a compatible patched toolchain, run these commands from the repository root.

```sh
go run ./cmd/cli validate examples/policy.yaml
go run ./cmd/cli render examples/managed.yaml --target linux
go run ./cmd/cli diff examples/policy.yaml examples/managed.yaml --target macos
```

The CLI checks the YAML structure and renders settings locally. The diff includes managed agent files. These commands leave machine settings unchanged. The first build downloads dependencies. For an offline binary and package signing, follow the [CLI guide](docs/quick-start.md).

## Run the dashboard

Set `CMC_PASSWORD` in your shell through a secret manager or a hidden prompt. For example, in Bash enter a unique bootstrap password of at most 72 bytes.

```bash
read -rsp 'Initial admin password ' CMC_PASSWORD
export CMC_PASSWORD
docker compose up --build
```

Open [the local dashboard](http://127.0.0.1:8080) and sign in as `admin`. Select **New draft**, choose a target, and submit the sample policy. Review each file before approving. Approving this sample without a rollout leaves devices unchanged. Configure a signing key and [rollout](docs/rollouts.md) for delivery.

Compose persists SQLite in a named volume. Stop the foreground process with Ctrl+C. Use `docker compose down` to remove the containers while retaining data. Run `unset CMC_PASSWORD` after provisioning and start again with `docker compose up --force-recreate` to remove the bootstrap secret from the container environment. Subsequent starts reuse the existing account. Changing the bootstrap password does not reset it.

For a native build, install Python 3, Node.js 22.12+ with npm, and Go. Run `python3 scripts/build.py` and then `./bin/cmc-server` from the repository root with the bootstrap password set. This builds `bin/cmc`, `bin/cmc-server`, `bin/agent` and `web/dist`. Windows executables have the .exe suffix.

## Choose a workflow

| Task | Guide |
| --- | --- |
| Install the CLI, dashboard and device agent | [Installation](docs/installation.md) |
| Start from a template or edit permissions and YAML side by side | [Policy editor](docs/editor.md) |
| Preview imported YAML or export draft and approved policy source | [Policy transfer](docs/editor.md#transfer-policy-source) |
| Review device status across the fleet | [Fleet](docs/fleet.md) |
| Manage user roles and disable or restore access on main | [Workspace access](docs/server.md#manage-workspace-access) |
| Search audit events and track deployment notifications on main | [Activity and alerts](docs/server.md#audit-and-notifications) |
| Configure local accounts, SQLite or PostgreSQL | [Server](docs/server.md) |
| Submit changes from the CLI or API | [Connected workflow](docs/api.md) |
| Review supported hooks, guard exceptions, plugins and Claude agents | [Capabilities](docs/capabilities.md) |
| Configure OIDC or SAML | [Single sign-on](docs/sso.md) |
| Choose preconfigured GitHub and OTLP profiles or toggle SSO | [Integrations](docs/integrations.md) |
| Enroll device agents and recover releases | [Rollouts](docs/rollouts.md) |
| Install, verify or remove signed files | [Endpoint guide](docs/agent.md) |
| Deliver through an existing device manager | [MDM wrappers](deploy/mdm/README.md) |

One server instance serves one workspace. The dashboard and CLI use the same Go renderer. The server stores revision snapshots and audit events, verifies the configured approval path, and signs packages when a key is provided. The endpoint checks package scope and signature before installation. Its file reports confirm installed bytes. They cannot prove which settings a Claude client enforces.

Read [SECURITY.md](SECURITY.md) before exposing the service beyond loopback. For development and testing, see [CONTRIBUTING.md](CONTRIBUTING.md).
