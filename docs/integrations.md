# Connected integrations

## GitHub approvals

Set CMC_GITHUB_REPO to owner/repo, CMC_GITHUB_BRANCH to a protected branch (default main), CMC_GITHUB_REVIEWER_ID to the designated reviewer’s numeric GitHub account ID and CMC_GITHUB_TOKEN to a read-only credential with access to repository contents, branch details and pull requests. Use simple branch and workspace names without slashes. Set the workspace approval mode to Git.

1. Submit a draft and inspect the settings, agent files, target and rollout. Copy its 64-character revision ID from the dashboard.
2. Open a pull request that updates `.cmc/WORKSPACE.sha256` in the configured repository to that ID alone with an optional final LF. The identifier commits to the frozen draft. Give the reviewer access to inspect it before approval.
3. Have the designated reviewer approve the latest head commit. Merge to the protected branch. Enter the PR number on the draft and choose **Verify merge**.

Verification queries GitHub directly. The reviewer must differ from the PR author. The verifier checks [reviews](https://docs.github.com/en/rest/pulls/reviews) and the [file contents](https://docs.github.com/en/rest/repos/contents) at both the head and merge commits. It rejects paginated review lists, unavailable evidence and mismatches. The API records the verified PR number. A changed proposal needs a new review. Branch protection is checked at verification time. Configure repository rules that enforce required reviews at merge time.

## Optional OpenTelemetry metrics

Set CMC_OTLP_METRICS_URL to the full trusted OTLP/HTTP metrics URL, including its path. Leave it unset to disable exports. HTTPS is required outside loopback. The exporter sends a delta count of one per selected event using [OTLP JSON](https://opentelemetry.io/docs/specs/otlp/). The event attribute uses a fixed vocabulary covering drafts, approvals, verification, drift, failures, completion and recovery. No prompts, filenames, workspace IDs, usernames, credentials or policy contents are included. A bounded queue drops excess events. Export failures are best effort and do not affect database commits.

See [device management](mdm.md) for deployment and [single sign-on](sso.md) for identity providers.

## Manage integrations from Settings

Workspace owners can select a GitHub review profile, select an OTLP collector and enable or disable the configured SSO providers as a group. Save the integrations before selecting Git approval. Changing GitHub profiles in Git mode clears the pending candidate. Switch to dashboard approval before turning GitHub off. Keep a working local owner account before disabling SSO. Existing sessions remain valid. Metrics already queued may finish sending.

The existing environment settings above create profiles named `default`. SSO uses [CMC_SSO_CONFIG](sso.md). Until an owner saves a selection, those defaults follow server configuration. Saving records all three choices in the database and adds an audit event. Removed profiles become unavailable and do not silently fall back to another destination.

To offer multiple choices, set `CMC_INTEGRATIONS_FILE` to a protected JSON file on the server and restart it. Named profiles start inactive. For example, this file defines two choices across the two services.

```json
{
  "github": {
    "engineering": {
      "repo": "example/policies",
      "branch": "main",
      "reviewer": "123456",
      "tokenEnv": "ENGINEERING_GITHUB_TOKEN"
    }
  },
  "metrics": {
    "operations": "https://collector.example.com/v1/metrics"
  }
}
```

Supply the token through the specified server environment variable. Profile names start with a letter or digit, use ASCII letters, digits, underscores or hyphens and have at most 48 characters. Reserve `default` for environment settings. Use a new name when changing a profile's repository, branch or reviewer so that switching profiles requires fresh review. The browser receives profile names and provider types. URLs and credentials stay on the server. All replicas must use the same configuration.

## Deployment notifications

Available in beta.2. Back up the database and matching keys before upgrading. Stop older replicas and deploy matching server and dashboard versions together. Migration 2 adds delivery storage even when routes are off. Before rollback, disable routes, allow in-flight requests to finish, stop the workers and follow the [rollout rollback procedure](rollouts.md#upgrade-and-rollback). Restoring old queues may repeat external messages.

Restrict outbound traffic to approved receiver hosts with an egress policy. Deny access to metadata endpoints, private services and other destinations. Use direct HTTPS and keep the entire URL secret, including any path or query credentials. Exclude these values from logs, tracing and support bundles.

Merge these synthetic profiles into the operator's `CMC_INTEGRATIONS_FILE` and inject the referenced variables through the server secret manager on every replica.

```json
{
  "notificationLabel": "operations",
  "notifications": {
    "ops": {"type":"slack","urlEnv":"CMC_OPS_SLACK"},
    "support": {"type":"teams","urlEnv":"CMC_SUPPORT_FLOW"},
    "events": {"type":"webhook","urlEnv":"CMC_EVENTS_URL","tokenEnv":"CMC_EVENTS_TOKEN"}
  }
}
```

Choose a stable, non-sensitive label unique among workspaces sharing a receiver. Use 1–48 lowercase ASCII letters, digits or hyphens. Use a new profile name when changing a destination, including when rotating its URL. The database reserves the combination of provider, label and exact URL. Use one profile per binding. Separate databases and URL aliases require operator coordination to prevent duplicate event IDs. Disable the old route before retiring the profile. Keep profile names free of secrets.

- For Slack, create an [incoming webhook](https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks/) for the intended channel.
- For Teams, create a [Workflow](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/add-incoming-webhook) that posts the incoming Adaptive Card to the intended destination. Assign a co-owner to maintain it. The adapter sends no Microsoft identity token. Only use the [Anyone trigger](https://support.microsoft.com/en-us/office/create-incoming-webhooks-with-workflows-for-microsoft-teams-8ae491c7-0394-4861-ba59-055e33f75498) if your tenant and security policy permit it. Otherwise leave this route off.
- For a webhook, accept JSON and deduplicate using the Idempotency-Key header, which matches the eventId. Only generic profiles can send a bearer token. A sample payload is shown below. Treat the eventId as an opaque string. It combines the notification label, the audit sequence and the event time in Unix seconds, so every delivery attempt of one event carries the same value. An older database restored from backup can reuse audit sequences, and the event time keeps the new events distinct from those already received.

```json
{"schema":"cmc.event.v1","eventId":"operations-42-1799136300","action":"paused","at":"2027-01-05T08:05:00Z"}
```

As an owner, open **Settings → Deployment notifications**, enable each destination, choose events and save. The example is local. Only matching future events enter the queue. Removing a route cancels queued deliveries. An in-flight request can still arrive.

Refresh delivery status to check pending counts, last acceptance and failure category. A provider can accept a message without a person reading it. Delivery can repeat after a crash or a lost connection. Transient failures, including refused or reset connections and name resolution errors, use bounded retries within 24 hours. A blocked destination address or a TLS certificate that cannot be verified fails without a retry. Terminal delivery records are retained for seven days. Delivery failures leave the rollout and dashboard bell available.
