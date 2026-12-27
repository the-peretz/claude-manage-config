# Connected integrations

## GitHub approvals

Set CMC_GITHUB_REPO to owner/repo, CMC_GITHUB_BRANCH to a protected branch (default main), CMC_GITHUB_REVIEWER_ID to the designated reviewer’s numeric GitHub account ID and CMC_GITHUB_TOKEN to a read-only credential with access to repository contents, branch details and pull requests. Use simple branch and workspace names without slashes. Set the workspace approval mode to Git.

1. Submit a draft and inspect the settings, agent files, target and rollout. Copy its 64-character revision ID from the dashboard.
2. Open a pull request that updates `.cmc/WORKSPACE.sha256` in the configured repository to that ID alone with an optional final LF. The identifier commits to the frozen draft. Give the reviewer access to inspect it before approval.
3. Have the designated reviewer approve the latest head commit. Merge to the protected branch. Enter the PR number on the draft and choose **Verify merge**.

Verification queries GitHub directly. The reviewer must differ from the PR author. The verifier checks [reviews](https://docs.github.com/en/rest/pulls/reviews) and the [file contents](https://docs.github.com/en/rest/repos/contents) at both the head and merge commits. It rejects paginated review lists, unavailable evidence and mismatches. The API records the verified PR number. A changed proposal needs a new review. Branch protection is checked at verification time. Configure repository rules that enforce required reviews at merge time.

## Optional OpenTelemetry metrics

Set CMC_OTLP_METRICS_URL to the full trusted OTLP/HTTP metrics URL, including its path. Leave it unset to disable exports. HTTPS is required outside loopback. The exporter sends a delta count of one per selected event using [OTLP JSON](https://opentelemetry.io/docs/specs/otlp/). The event attribute uses a fixed vocabulary covering drafts, approvals, verification, drift, failures, completion and recovery. No prompts, filenames, workspace IDs, usernames, credentials or policy contents are included. A bounded queue drops excess events. Export failures are best effort and do not affect database commits.

See [device management](../deploy/mdm/README.md) for deployment and [single sign-on](sso.md) for identity providers.
