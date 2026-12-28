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
      const response = await page.goto(process.env.CMC_TEST_URL);
      assert.match(response.headers()["content-security-policy"] || "", /frame-ancestors 'none'/);
      assert.equal(response.headers()["referrer-policy"], "no-referrer");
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
      await page.getByRole("button", { name: "Releases", exact: true }).click();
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
      if (process.env.UPDATE_REVIEW_SCREENSHOT === "1") {
        await page.screenshot({ path: "../docs/release-review.png", fullPage: true });
      }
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

test(
  "single-use SSO callback and provider links",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({
      channel: "chrome",
      headless: true,
    });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      let exchanges = 0;
      await page.route("**/api/sso/providers", (r) =>
        r.fulfill({ json: { providers: ["oidc", "saml"] } }),
      );
      await page.route("**/api/sso/exchange", (r) => {
        exchanges++;
        return r.fulfill({ json: { token: "synthetic-sso" } });
      });
      await page.route("**/api/state", (r) => {
        assert.equal(
          r.request().headers().authorization,
          "Bearer synthetic-sso",
        );
        return r.fulfill({
          json: {
            workspace: "Example",
            mode: "dashboard",
            version: 2,
            devices: [],
            roles: ["viewer"],
            audit: [],
          },
        });
      });
      await page.goto(process.env.CMC_TEST_URL);
      for (const name of ["oidc", "saml"]) {
        const link = page.getByRole("link", {
          name: "Sign in with " + name.toUpperCase(),
        });
        assert.equal(
          await link.getAttribute("href"),
          "/api/sso/start?provider=" + name,
        );
      }
      await page.goto("about:blank");
      await page.goto(process.env.CMC_TEST_URL + "/#sso");
      await page.getByText("No releases yet").waitFor();
      assert.equal(new URL(page.url()).hash, "");
      assert.equal(exchanges, 1);
    } finally {
      await browser.close();
    }
  },
);
