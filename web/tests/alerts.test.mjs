import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";
test(
  "Routing previews are local and saving is versioned",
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
      let saves = 0;
      await page.route("**/api/notification-routes", (r) => {
        if (r.request().method() === "POST") {
          assert.deepEqual(r.request().postDataJSON(), {
            version: 7,
            routes: [{ profile: "ops", actions: ["paused"] }],
          });
          saves++;
          return r.fulfill({ json: { ...state, version: 8 } });
        }
        return r.fulfill({
          json: {
            version: 7 + saves,
            label: "sample",
            profiles: [{ name: "ops", type: "slack", pending: 0 }],
            actions: ["paused", "failed"],
            routes: [],
          },
        });
      });
      await click("Settings");
      await page.getByLabel("Enable ops").check();
      await page.getByLabel("paused", { exact: true }).check();
      await page
        .getByText(/CMC · Sample · Rollout paused · Event 42/)
        .waitFor();
      assert.equal(saves, 0);
      const saved = page.waitForResponse(
        (r) =>
          r.url().endsWith("/notification-routes") &&
          r.request().method() === "POST",
      );
      await click("Save notification routes");
      await saved;
      assert.equal(saves, 1);
    } finally {
      await browser.close();
    }
  },
);
