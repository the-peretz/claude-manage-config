# Security

## Reporting

Please report suspected vulnerabilities privately to the repository maintainer through the hosting platform's private vulnerability reporting feature when available. If no private channel is listed, request a private contact without disclosing details. Include affected versions, impact and a minimal synthetic reproduction. Never send live passwords, tokens, policies, signing keys or production logs.

## Trust boundaries

- Run one workspace per instance. Restrict the server to a trusted network. Use TLS and rate limits at the reverse proxy. Keep application ports private. Configure request limits, redact tokens and callback queries and restrict access to backups.
- Treat authors of approved hooks, plugins and assistant instructions as privileged. A valid signature establishes origin. Review behavior before approval. Protect signing keys outside the source tree. Use separate keys and workspace identifiers for offline fleets.
- Keep the public key, endpoint binary, managed root, local state and recovery journal under administrator control. A writer with equivalent privileges can change enforcement or local version history. On Windows configure ACLs explicitly.
- Rotate credentials by revoking and reissuing them. For key compromise, halt delivery, replace trusted keys through a separate trusted channel, inspect endpoints and re-establish verified configurations before resuming. Test recovery before rotating keys.
- File replacement is per file. A reader can observe a partial update. Back up original file ownership, permissions, ACLs and extended attributes separately. Preserve state through upgrades.
- Never place secrets in policy YAML, hooks, agent prompts or rollout plans. Workspace roles can read policy history. Keep optional telemetry disabled unless a trusted collector has been configured.
- Back up the database before updates. Validate schema upgrades on a copy. Restore the matching server version and snapshot together if needed. Preserve sequence monotonicity and reconcile device state before resuming rollouts.

This preview has not received an independent production security assessment.
