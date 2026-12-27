# Deliver a release

Run `agent keygen -private signing.key -public signing.pub` outside the source tree. Protect the private key with filesystem permissions. Set `CMC_SIGNING_KEY` to its path on the management server. Distribute the public key independently through a trusted enrollment channel. Use a different signing key for each workspace.

An approval without a rollout creates a record for review and, when a signing key is configured, an offline package. No device receives it automatically. An admin can download signed bytes with authenticated `GET /api/package?id=REVISION`. Keep those bytes unchanged. A server without a signing key rejects device rollouts.

## Download a signed release

On a source build after beta.1, sign in as an admin, open **Releases** and expand a revision under **Release history**. **Download signed package** appears when the server has a signed package for that revision. Keep the bytes unchanged. You can rename the file to `release.json` to follow the [offline installation guide](agent.md). Downloading a package does not advance the rollout.

## Enroll devices

An admin sends `POST /api/enroll` with the current version from `GET /api/version`, a unique device ID and a target. For example, use `{"version":5,"id":"pilot-01","target":"linux"}`. Provision the returned token only to that device. Enrollment increments the version. Repeat for each machine. A device may retrieve only its own current assignment and report against that exact release.

## Define stages

In source builds after beta.1, open **New draft** and choose a target. Leave **Rollout** empty for review without delivery. To plan a pilot followed by a wider release, follow these steps.

1. Choose **Add stage** and select one enrolled pilot device. Search by ID if the list is long. Only non-revoked devices on the selected platform are eligible.
2. Keep the pilot at 300 seconds, 100% minimum success and 0% maximum failure. Leave automatic advancement off to require manual review after the window.
3. Add a second stage and select the remaining devices. Each device can appear in only one stage. Choose automatic advancement only where appropriate. Remove any unavailable selections if you change the target.
4. Optionally choose an approved recovery revision for this target and set a rollback threshold on the relevant stages. Review the [recovery behavior](#recover) before enabling it.
5. Choose **Preview changes**. Verify the stage and device totals before submitting. Approval starts the first stage.

The controls and **Rollout JSON** share the same plan. Use each JSON key only once. Clear the field entirely to remove delivery. To edit manually or use beta.1, paste this object after enrolling both devices. API clients send the same object in `rollout`.

```json
{
  "stages": [
    {"devices":["pilot-01"],"windowSeconds":300,"minSuccess":100,"maxFailure":0},
    {"devices":["team-01"],"windowSeconds":600,"minSuccess":100,"maxFailure":0,"automatic":true}
  ]
}
```

Each stage lists unique devices on the revision target. Devices may appear once per plan. The first stage begins on approval. The window is 1–604800 seconds. All thresholds are integer percentages of assigned devices. Set minimum success between 1 and 100. The maximum failure rate defaults to zero. Reports older than 15 minutes count as unknown, so keep reporting throughout the window. Missing reports never count as successes. Drift and failed installation or restoration count as failures. An automatic gate advances after the window if thresholds pass. A paused stage requires a new observation meeting thresholds and manual advancement. Refresh Release Review before advancing.

The server checks reports immediately and elapsed windows every 15 seconds. Each assignment remains until replaced. Only one rollout advances per workspace. A newly approved revision supersedes the prior progression. Devices outside the new assignment retain their previous package.

## Recover

To preauthorize rollback, add `"recovery":"PRIOR_REVISION_ID"` to the rollout object and `"rollbackAt":20` to a stage. Choose a known-good approved revision on the same target. When failures reach the rollback threshold, the server signs that content under a higher sequence and reassigns all devices exposed to the affected release. Verify recovery in Devices. A missing signing key prevents recovery and pauses the stage.

For a manual rollback, open Release history and select **Use as recovery draft**. Review the rendered result, specify the affected devices again and approve through the current workflow. Re-rendering may produce different results after software upgrades.

An admin can revoke a device credential with `POST /api/revoke-device` and the current `version` and device `id`. The device remains in history. Re-enroll under a new ID and include it in a new plan.
