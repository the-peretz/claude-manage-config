# Enroll and monitor devices

## Provision a device

1. Sign in with the admin role. Open **Devices** and choose **Enroll device**. Enter a unique ID and the native operating system. Revoked IDs remain reserved.
2. Choose **Create token** and save the credential in the device’s secret manager before closing the dialog. The server returns the token once. It remains valid until revoked. Inject it as `CMC_DEVICE_TOKEN` into the agent environment. Keep credentials out of shell history, logs and rollout definitions. Clear the clipboard after copying.
3. Follow the [agent setup guide](agent.md) to install the agent, provision the trusted public key independently and prepare a protected root. Adjust the displayed command for that directory and the HTTPS origin reachable from the device. The command contains no credential.
4. Include the ID in a [rollout](rollouts.md) for the matching platform. An unassigned agent can poll without producing a report. Refresh **Devices** after assignment and expand the assigned and observed IDs to compare releases.

If enrollment is interrupted, refresh before retrying. If the device exists and the token was lost or disclosed, choose **Revoke** and confirm. This blocks further authenticated requests. It leaves installed files and history intact. Use a new ID for replacement enrollment.

## Read the dashboard

**Devices** shows the last workspace snapshot. Filter by status and search by ID. Last report uses the browser’s local time. A newer assignment can leave an earlier observation visible while the agent waits to report. Reports older than 15 minutes are stale. A stale report alone cannot establish whether the machine is offline.

**Telemetry** calculates verification across assigned, non-revoked devices, including missing and stale reports in the denominator. Verification covers the agent’s file observations. It cannot establish whether Claude loaded the files. Platform counts include unassigned devices and exclude revoked ones.

The activity chart groups workspace audit events by UTC date for today and the previous six days. The upper count is the daily total. The green count includes changes in reported status or observed revision. Repeated identical reports update the device timestamp without adding events. The selected action counts below the chart cover the same period. These totals describe workspace and deployment activity. The dashboard has no model token, prompt or billing data.
