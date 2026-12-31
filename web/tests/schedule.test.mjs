import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";
import ts from "typescript";

// Load the TSX module without starting a browser or dev server.
const source = readFileSync(new URL("../src/ScheduleEditor.tsx", import.meta.url), "utf8");
const { outputText } = ts.transpileModule(source, {
  fileName: "ScheduleEditor.tsx",
  compilerOptions: { module: ts.ModuleKind.ESNext, jsx: ts.JsxEmit.React },
});
const { editableSchedule } = await import(
  `data:text/javascript,${encodeURIComponent(outputText)}`
);

test("invalid notBefore dates stay in raw JSON", () => {
  assert.equal(editableSchedule({ notBefore: "2025-02-29T12:00:00Z" }), false);
});

test("invalid window boundaries stay in raw JSON", () => {
  const start = "2024-02-28T12:00:00Z";
  const end = "2024-03-02T12:00:00Z";
  assert.equal(
    editableSchedule({ windows: [{ start: "2024-02-30T00:30:00+02:00", end }] }),
    false,
  );
  assert.equal(
    editableSchedule({ windows: [{ start, end: "2024-02-29T24:00:00Z" }] }),
    false,
  );
});

test("leap days and offsets crossing UTC midnight remain editable", () => {
  assert.equal(
    editableSchedule({
      notBefore: "2024-02-29T00:00:00Z",
      windows: [
        { start: "2024-03-01T00:30:00+02:00", end: "2024-02-29T23:30:00-02:00" },
      ],
    }),
    true,
  );
});

test(
  "schedule survives stage edits and a waiting first assignment can be cancelled",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({
      channel: "chrome",
      headless: true,
    });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      const stages = [
        { devices: ["pilot"], windowSeconds: 300, minSuccess: 100 },
      ];
      const schedule = { notBefore: "2030-01-05T08:00:00Z" };
      const state = {
        roles: ["editor", "approver"],
        workspace: "sample",
        mode: "dashboard",
        audit: [],
        version: 10,
        serverTime: "2030-01-01T00:00:00Z",
        devices: [{ id: "pilot", target: "linux" }],
        active: {
          id: "rev",
          target: "linux",
          mode: "dashboard",
          status: "approved",
          rollout: { schedule, stages },
          rendered: "{}",
        },
        progress: { status: "scheduled", index: -1, schedule, stages },
      };
      await page.route("**/api/login", (r) =>
        r.fulfill({ json: { token: "sample" } }),
      );
      await page.route("**/api/state", (r) => r.fulfill({ json: state }));
      await page.route("**/api/schedule/cancel", (r) => {
        assert.deepEqual(r.request().postDataJSON(), {
          id: "rev",
          version: 10,
        });
        return r.fulfill({
          json: {
            ...state,
            version: 11,
            progress: { ...state.progress, status: "cancelled" },
          },
        });
      });
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("reviewer");
      await page.getByLabel("Password").fill("sample");
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await click("Sign in");
      await page.getByText(/Approved, waiting for assignment/).waitFor();
      await click("New draft");
      await click("Add maintenance window");
      await click("Add stage");
      const updated = JSON.parse(
        await page.getByLabel("Rollout JSON (optional)").inputValue(),
      );
      assert.equal(updated.schedule.notBefore, schedule.notBefore);
      assert.equal(updated.schedule.windows.length, 1);
      await click("Discard local edits");
      page.once("dialog", (d) => d.accept());
      await click("Cancel schedule");
      await page.getByRole("heading", { name: /cancelled/ }).waitFor();
    } finally {
      await browser.close();
    }
  },
);
