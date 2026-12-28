import { PDFDocument, StandardFonts, rgb, type PDFPage } from "pdf-lib";
import { counts, criteria, rate, limitations, type Snapshot } from "./evidence";

// Escape backslashes as well so that literal escape sequences round-trip.
const ascii = (value: string) =>
  Array.from(value, (c) =>
    c === "\\"
      ? "\\\\"
      : /^[ -~]$/.test(c)
        ? c
        : "\\u{" + c.codePointAt(0)!.toString(16) + "}",
  ).join("");
function wrap(value: string, length: number) {
  const s = ascii(value || "-");
  const lines: string[] = [];
  for (let i = 0; i < s.length; i += length) lines.push(s.slice(i, i + length));
  return lines;
}

async function render(snapshot: Snapshot) {
  const doc = await PDFDocument.create();
  doc.setTitle("Fleet compliance");
  const mono = await doc.embedFont(StandardFonts.Courier);
  const bold = await doc.embedFont(StandardFonts.HelveticaBold);
  const ink = rgb(0.09, 0.18, 0.26),
    green = rgb(0.02, 0.4, 0.33),
    pale = rgb(0.93, 0.96, 0.97);
  let page: PDFPage,
    y = 0;
  const write = (text: string, x: number, size = 8, heading = false) =>
    page.drawText(text, {
      x,
      y,
      size,
      font: heading ? bold : mono,
      color: heading ? green : ink,
    });
  function start() {
    page = doc.addPage([960, 640]);
    y = 602;
    write("Fleet compliance", 30, 17, true);
    write(ascii(snapshot.asOf), 740, 9);
    y -= 22;
  }
  function paragraph(value: string) {
    for (const line of wrap(value, 178)) {
      if (y < 52) start();
      write(line, 30);
      y -= 11;
    }
    y -= 4;
  }
  start();
  paragraph(
    "Workspace " + snapshot.workspace + " | Review version " + snapshot.version,
  );
  paragraph(criteria(snapshot));
  paragraph(
    rate(snapshot) +
      " | " +
      snapshot.rows.length +
      " devices | " +
      counts(snapshot),
  );
  paragraph(
    "Freshness " + snapshot.freshnessSeconds + " seconds. " + limitations,
  );
  paragraph(
    "Sensitive, unsigned. Non-ASCII and controls use a backslash followed by u{hex}. Literal backslashes are doubled.",
  );
  const columns = [
    "Device",
    "Platform",
    "Department / groups",
    "Assigned",
    "Observed",
    "Report (UTC)",
    "Status",
  ];
  const widths = [120, 58, 225, 150, 150, 115, 82];
  function cells(values: string[], heading = false) {
    let x = 34;
    values.forEach((v, i) => {
      if (v) write(v, x, heading ? 9 : 8, heading);
      x += widths[i];
    });
    y -= 10;
  }
  function header() {
    page.drawRectangle({
      x: 30,
      y: y - 6,
      width: 900,
      height: 20,
      color: pale,
    });
    cells(columns, true);
    y -= 13;
  }
  if (y < 95) start();
  header();
  for (const r of snapshot.rows) {
    const values = [
      r.id,
      r.platform,
      (r.department || "-") + " / " + (r.groups ?? []).join(", "),
      r.assigned,
      r.observed,
      r.at,
      r.status,
    ];
    const lines = values.map((v, i) =>
      wrap(v ?? "", Math.floor((widths[i] - 9) / 4.8)),
    );
    const height = Math.max(...lines.map((c) => c.length));
    if (y - height * 10 < 38) {
      start();
      header();
    }
    for (let i = 0; i < height; i++) cells(lines.map((c) => c[i] ?? ""));
    page!.drawLine({
      start: { x: 30, y: y + 3 },
      end: { x: 930, y: y + 3 },
      color: pale,
    });
    y -= 7;
  }
  const pages = doc.getPages();
  pages.forEach((p, i) => {
    page = p;
    y = 18;
    write("Sensitive  /  Point-in-time evidence", 30);
    write("Page " + (i + 1) + " of " + pages.length, 815);
  });
  return doc.save();
}

self.onmessage = async ({ data }: { data: Snapshot }) => {
  try {
    const bytes = await render(data);
    self.postMessage(bytes, { transfer: [bytes.buffer] });
  } catch {
    self.postMessage(null);
  }
};
