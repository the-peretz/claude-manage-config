import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";

test(
  "submit, compare and approve a draft",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({
      channel: "chrome",
      headless: true,
    });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("admin");
      await page.getByLabel("Password").fill(process.env.CMC_PASSWORD);
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      await page.getByText("New draft", { exact: true }).click();
      await page
        .getByLabel("Policy YAML")
        .fill(
          "name: demo\napiVersion: v1\ntargets: [linux]\npermissions: {ask: [Bash]}\nagents: [{name: review, description: Check, prompt: Review changes}]",
        );
      await page.getByRole("button", { name: "Refresh workspace" }).click();
      await page.getByText("Resume draft", { exact: true }).click();
      assert.match(
        await page.getByLabel("Policy YAML").inputValue(),
        /name: demo/,
      );
      await page.getByText("Submit draft", { exact: true }).click();
      await page.locator("pre").getByText(/Bash/).first().waitFor();
      await page
        .getByRole("heading", { name: /review\.md/ })
        .first()
        .waitFor();
      await page.getByRole("button", { name: "Approve release" }).click();
      await page.getByText("Active release", { exact: true }).first().waitFor();
      await page.setViewportSize({ width: 375, height: 760 });
      assert.ok(await page.evaluate(() => document.body.scrollWidth <= 375));
      await page.getByText("Sign out", { exact: true }).click();
      await page.getByLabel("Username").waitFor();
    } finally {
      await browser.close();
    }
  },
);
