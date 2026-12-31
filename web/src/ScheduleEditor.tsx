type Range = { start: string; end: string };
export type Schedule = { notBefore?: string; windows?: Range[] };
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 19) + "Z";
function validDate(value: unknown) {
  if (
    typeof value !== "string" ||
    !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d)$/.test(value) ||
    !Number.isFinite(Date.parse(value))
  )
    return false;
  // Catch calendar rollover without shifting the supplied date by its offset.
  const wall = value.slice(0, 19);
  const ms = Date.parse(wall + "Z");
  return Number.isFinite(ms) && iso(ms) === wall + "Z";
}
export function editableSchedule(s: Schedule) {
  return (
    !!s &&
    typeof s === "object" &&
    !Array.isArray(s) &&
    (s.notBefore !== undefined || s.windows !== undefined) &&
    Object.keys(s).every((k) => ["windows", "notBefore"].includes(k)) &&
    (s.notBefore === undefined || validDate(s.notBefore)) &&
    (s.windows === undefined ||
      (Array.isArray(s.windows) &&
        s.windows.length > 0 &&
        s.windows.every(
          (w) =>
            w &&
            Object.keys(w).length === 2 &&
            validDate(w.start) &&
            validDate(w.end),
        )))
  );
}
function Clock({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <label>
      {label} (UTC)
      <input
        type="datetime-local"
        step={1}
        required
        value={iso(Date.parse(value)).slice(0, 19)}
        onChange={(e) => {
          const v = e.target.value;
          if (v && Number.isFinite(Date.parse(v + "Z")))
            onChange(iso(Date.parse(v + "Z")));
        }}
      />
      <span>Local · {new Date(value).toLocaleString()}</span>
    </label>
  );
}
export function ScheduleEditor({
  schedule,
  onChange,
}: {
  schedule?: Schedule;
  onChange: (s?: Schedule) => void;
}) {
  const windows = schedule?.windows ?? [];
  const start = schedule?.notBefore;
  const next = () => iso(Math.ceil(Date.now() / 60000) * 60000 + 3600000);
  function save(notBefore: string | undefined, ranges: Range[]) {
    onChange(
      notBefore || ranges.length
        ? { notBefore, windows: ranges.length ? ranges : undefined }
        : undefined,
    );
  }
  function adjust(i: number, patch: Partial<Range>) {
    save(
      start,
      windows.map((w, j) => (j === i ? { ...w, ...patch } : w)),
    );
  }
  return (
    <fieldset>
      <legend>Assignment schedule</legend>
      <p>
        Windows limit new assignments. Offline devices can install later.
        Emergency recovery can run outside these windows.
      </p>
      {start && (
        <Clock
          label="Earliest start"
          value={start}
          onChange={(v) => save(v, windows)}
        />
      )}
      <div className="rollout-actions">
        <button
          type="button"
          className="quiet"
          onClick={() => save(start ? undefined : next(), windows)}
        >
          {start ? "Remove earliest start" : "Set earliest start"}
        </button>
        <button
          type="button"
          className="quiet"
          disabled={windows.length >= 32}
          onClick={() => {
            const when = Math.max(
              Date.parse(next()),
              start ? Date.parse(start) : 0,
              windows.length ? Date.parse(windows[windows.length - 1].end) : 0,
            );
            save(start, [
              ...windows,
              { start: iso(when), end: iso(when + 3600000) },
            ]);
          }}
        >
          Add maintenance window
        </button>
      </div>
      {windows.map((w, i) => (
        <div key={i}>
          <div className="rollout-fields">
            <Clock
              label={"Window " + (i + 1) + " opens"}
              value={w.start}
              onChange={(v) => adjust(i, { start: v })}
            />
            <Clock
              label={"Window " + (i + 1) + " closes"}
              value={w.end}
              onChange={(v) => adjust(i, { end: v })}
            />
            <button
              type="button"
              className="quiet"
              onClick={() =>
                save(
                  start,
                  windows.filter((_, j) => j !== i),
                )
              }
            >
              Remove window {i + 1}
            </button>
          </div>
          {Date.parse(w.end) - Date.parse(w.start) < 60000 && (
            <p role="alert">Allow at least one minute.</p>
          )}
          {i > 0 && Date.parse(w.start) < Date.parse(windows[i - 1].end) && (
            <p role="alert">Windows must be ordered and cannot overlap.</p>
          )}
          {start && Date.parse(w.end) <= Date.parse(start) && (
            <p role="alert">
              Window closes before the earliest permitted assignment.
            </p>
          )}
        </div>
      ))}
      {!schedule && (
        <p>Without a schedule, approval starts the first stage immediately.</p>
      )}
    </fieldset>
  );
}

export function nextOpening(s: Schedule, now: number) {
  const first = Math.max(now, s.notBefore ? Date.parse(s.notBefore) : now);
  if (!s.windows?.length) return first;
  for (const w of s.windows)
    if (Date.parse(w.end) > first) return Math.max(first, Date.parse(w.start));
  return Infinity;
}
export function ScheduleSummary({
  schedule,
  at,
  terminal = false,
}: {
  schedule?: Schedule;
  at?: string;
  terminal?: boolean;
}) {
  if (!schedule) return null;
  const now = at ? Date.parse(at) : Date.now();
  const opening = nextOpening(schedule, now);
  return (
    <section aria-label="Assignment schedule">
      <h3>Assignment schedule · UTC</h3>
      {schedule.notBefore && <p>Earliest start · {schedule.notBefore}</p>}
      {schedule.windows?.map((w) => (
        <p key={w.start}>
          {w.start} – {w.end}
        </p>
      ))}
      {!terminal && (
        <b>
          {!Number.isFinite(opening)
            ? "No remaining windows"
            : opening === now
              ? "Assignment window open"
              : "Next opening · " + iso(opening)}
        </b>
      )}
      <p>
        Offline devices can install later. Emergency recovery is independent of
        windows.
      </p>
    </section>
  );
}
