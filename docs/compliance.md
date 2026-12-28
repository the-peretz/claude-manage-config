# Fleet compliance

In a current source build, sign in with the **admin** role and open **Reports**. Workspace readers can still see device inventory through state. Report queries and the download control require admin access.

Choose a platform, current department, current group or reviewed release cohort. Filters intersect. **Refresh report** captures fresh data. The server supplies the UTC timestamp and review version. Routine device reports may change the evidence without changing the review version.

A cohort includes the devices frozen across all stages of that approved rollout. It can include devices that have yet to receive the release. Membership changes do not alter this list. A missing device uses the reviewed platform. Filtering by current department or group excludes missing records because membership is unknown. A release without frozen recipients has an empty cohort. The report shows current file evidence for those devices. It cannot establish that a client enforces these settings, demonstrate historical uptime or certify compliance.

## Read the counts

The percentage is verified devices divided by assigned, non-revoked devices in scope. For a cohort, only devices currently assigned that revision enter the denominator. One verified device and one drift yield 50.0%. With no eligible assignments the display reads **No assigned devices**.

| Status | Meaning |
| --- | --- |
| verified | A matching observation was verified within the last 15 minutes, inclusive. |
| pending | Evidence is absent, unknown, future-dated or inconclusive. A new assignment starts here. |
| stale | The last observation is more than 15 minutes old. |
| drift | Files differ. The observed ID may belong to an older release. |
| failed | The device reported an application failure. |
| restore_failed | The device reported a failed restoration. |
| revoked | Access was revoked. Excluded from the denominator. |
| unassigned | No release is assigned. Excluded from the denominator. |
| superseded | A reviewed device currently has a different assignment. Excluded even if that assignment predates the selected rollout. |
| missing | A frozen device record is absent. Investigate the exception. It is outside the denominator. |

## Handle downloads

**Download PDF** uses every row of the displayed snapshot, including other pages. Changes made after capture will appear on the next refresh. Changing filters clears the snapshot. A failed refresh disables export. Leave the tab or cancel generation to stop an unfinished download.

The browser creates the file locally and uses its configured download location. The report is unsigned and contains sensitive device identifiers and assignments. Restrict access, store it in approved encrypted storage and delete local and shared copies according to your retention policy. Logout cannot remove downloaded copies. In the PDF, join wrapped identifier lines before decoding. A single backslash followed by `u{hex}` represents a Unicode code point. Doubled backslashes represent a literal backslash.
