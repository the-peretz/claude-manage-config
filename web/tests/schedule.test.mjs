import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";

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
