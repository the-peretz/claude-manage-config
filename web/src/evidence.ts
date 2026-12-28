export type Filters = {
  platform?: string;
  department?: string;
  group?: string;
  revision?: string;
};
export type Snapshot = {
  workspace: string;
  asOf: string;
  version: number;
  filters: Filters;
  freshnessSeconds: number;
  verified: number;
  assigned: number;
  counts: Record<string, number>;
  rows: {
    id: string;
    platform?: string;
    department?: string;
    groups?: string[];
    assigned?: string;
    observed?: string;
    at?: string;
    status: string;
  }[];
};

export const limitations =
  "Installed file evidence at capture time only. This cannot establish client enforcement, historical uptime or regulatory certification.";
export const rate = (s: Snapshot) =>
  s.assigned
    ? ((100 * s.verified) / s.assigned).toFixed(1) +
      "% verified (" +
      s.verified +
      "/" +
      s.assigned +
      ")"
    : "No assigned devices";
export const criteria = ({ filters: f }: Snapshot) =>
  [
    f.revision
      ? "Current evidence for reviewed cohort " + f.revision
      : "Current fleet",
    f.platform && "Platform " + f.platform,
    f.department && "Current department " + f.department,
    f.group && "Current group " + f.group,
  ]
    .filter(Boolean)
    .join(" | ");
export const statuses = [
  "verified",
  "pending",
  "stale",
  "drift",
  "failed",
  "restore_failed",
  "superseded",
  "missing",
  "revoked",
  "unassigned",
];
export const counts = (s: Snapshot) =>
  statuses.map((k) => k + " " + (s.counts[k] ?? 0)).join(" | ");
