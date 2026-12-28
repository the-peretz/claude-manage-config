import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";

test(
  "frozen groups require explicit resolution and restrict edits to admins",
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
        version: 4,
        workspace: "demo",
        roles: ["editor"],
        mode: "dashboard",
        history: [],
        audit: [],
        devices: [
          { id: "eng", target: "linux", department: "eng" },
          { id: "pilot-a", target: "linux", department: "finance" },
          { id: "pilot-b", target: "linux", department: "finance" },
        ],
        active: {
          id: "first",
          target: "linux",
          status: "approved",
          mode: "dashboard",
          yaml: "apiVersion: v1\nname: demo\ntargets: [linux]\npermissions: {ask: [Bash]}\n",
          rendered: "{}",
          rollout: {
            stages: [
              {
                devices: ["eng"],
                selector: { kind: "department", name: "eng" },
                windowSeconds: 300,
                minSuccess: 100,
                maxFailure: 0,
              },
              {
                devices: ["pilot-a"],
                selector: { kind: "department", name: "finance" },
                windowSeconds: 300,
                minSuccess: 100,
                maxFailure: 0,
              },
            ],
          },
        },
      };
      await page.route("**/api/state", (r) => r.fulfill({ json: state }));
      await page.route("**/api/login", (r) =>
        r.fulfill({ json: { token: "fixture" } }),
      );
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("editor");
      await page.getByLabel("Password").fill("fixture");
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await click("Sign in");
      await page.getByText("pilot-a", { exact: false }).first().waitFor();
      await click("Devices");
      assert.equal(await page.getByLabel("Select pilot-a").count(), 0);
      await click("Releases");
      await click("New draft");
      await page.getByRole("button", { name: "Remove stage" }).first().click();
      const plan = async () =>
        JSON.parse(
          await page.getByLabel("Rollout JSON (optional)").inputValue(),
        ).stages[0];
      assert.deepEqual((await plan()).devices, ["pilot-a"]);
      await click("Resolve current members · finance");
      assert.equal((await plan()).devices, undefined);
      await page.getByText(/Added: pilot-b/).waitFor();
    } finally {
      await browser.close();
    }
  },
);
