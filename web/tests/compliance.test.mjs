import { PDFDocument, PDFRawStream, decodePDFRawStream } from "pdf-lib";
import { readFile } from "node:fs/promises";
import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";
test(
  "PDF contains all rows from the displayed snapshot",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({
      channel: "chrome",
      headless: true,
    });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      const state = {
        workspace: "sample",
        mode: "dashboard",
        version: 7,
        audit: [],
        devices: [],
        roles: ["owner", "admin"],
      };
      await page.route("**/api/login", (r) =>
        r.fulfill({ json: { token: "sample" } }),
      );
      await page.route("**/api/state", (r) => r.fulfill({ json: state }));
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("owner");
      await page.getByLabel("Password").fill("sample");
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await click("Sign in");
      const asOf = "2027-01-05T08:05:00Z";
      let current = asOf,
        fail = false;
      await page.route("**/api/reports/compliance**", (r) => {
        if (fail)
          return r.fulfill({ status: 503, json: { error: "Unavailable" } });
        return r.fulfill({
          json: {
            workspace: "long-".repeat(70),
            asOf: current,
            version: 7,
            filters: Object.fromEntries(
              new URL(r.request().url()).searchParams,
            ),
            freshnessSeconds: 900,
            assigned: 50,
            verified: 25,
            counts: { verified: 25, drift: 25 },
            rows: Array.from({ length: 50 }, (_, i) => ({
              id: "endpoint-" + String(i).padStart(2, "0"),
              platform: "linux",
              status: i % 2 ? "verified" : "drift",
              assigned: "a".repeat(64),
              observed: (i % 2 ? "a" : "b").repeat(64),
              at: asOf,
            })),
          },
        });
      });
      await click("Reports");
      await page
        .getByRole("combobox", { name: "Platform", exact: true })
        .selectOption("linux");
      await page.getByText(/Platform linux/).waitFor();
      await page.getByText(new RegExp(asOf)).first().waitFor();
      current = "2027-01-06T00:00:00Z";
      const ready = page.waitForEvent("download");
      await click("Download PDF");
      const pdf = await PDFDocument.load(
        await readFile(await (await ready).path()),
      );
      assert.ok(pdf.getPageCount() > 1);
      const text = pdf.context
        .enumerateIndirectObjects()
        .flatMap(([, obj]) =>
          obj instanceof PDFRawStream
            ? [
                ...Buffer.from(decodePDFRawStream(obj).decode())
                  .toString()
                  .matchAll(/<([0-9A-F]+)> Tj/gi),
              ].map((m) => Buffer.from(m[1], "hex").toString("ascii"))
            : [],
        )
        .join("\n");
      for (const word of [
        asOf,
        "Platform linux",
        "50.0% verified (25/50)",
        "endpoint-49",
      ])
        assert.ok(text.includes(word), word);
      assert.ok(!text.includes(current));
      fail = true;
      await click("Refresh report");
      await page.getByText(/Could not load evidence/).waitFor();
      assert.ok(
        await page.getByRole("button", { name: "Download PDF" }).isDisabled(),
      );
    } finally {
      await browser.close();
    }
  },
);
