import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright-core";

// Approves releases on the shared server, so this file sorts after the others.
test(
  "releases are compared with the latest approval for the same platform",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({
      channel: "chrome",
      headless: true,
    });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      // Submitting may replace a candidate left pending on the server.
      page.on("dialog", (dialog) => dialog.accept());
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("admin");
      await page.getByLabel("Password").fill(process.env.CMC_PASSWORD);
      await click("Sign in");

      const policy = (...deny) =>
        "apiVersion: v1\nname: platforms\ntargets: [linux, macos, windows]\npermissions:\n  deny:\n" +
        deny.map((path) => `    - "Read(./${path})"\n`).join("");
      const linux = policy(".env", "secrets/**");
      const macos = policy(".env");
      const first = "First release for this platform";
      const preview = page.getByRole("region", { name: "Draft preview" });
      const changes = page
        .locator("section.panel")
        .filter({ has: page.getByRole("heading", { name: "Policy changes" }) });
      const revision = page.locator("aside > code");

      async function edit(yaml, target) {
        await page
          .getByRole("button", { name: /^(New|Resume) draft$/ })
          .click();
        await page
          .getByRole("textbox", { name: "Policy YAML", exact: true })
          .fill(yaml);
        await page
          .getByRole("combobox", { name: "Target", exact: true })
          .selectOption(target);
      }
      async function submit() {
        await click("Submit draft");
        await changes.waitFor();
      }
      async function approve() {
        await click("Approve release");
        await changes.waitFor({ state: "detached" });
        return revision.innerText();
      }

      // No test approves a Windows release.
      await edit(macos, "windows");
      await click("Preview changes");
      await preview.getByText(first).waitFor();
      await submit();
      await changes.getByText(first).waitFor();

      await edit(linux, "linux");
      await submit();
      const linuxID = await approve();
      await edit(macos, "macos");
      await submit();
      await approve();

      const note = `Compared with the latest approved linux release ${linuxID.slice(0, 12)}`;
      const removed = (area) =>
        area.locator("span.removed").filter({ hasText: "secrets/**" });

      await edit(macos, "linux");
      await click("Preview changes");
      await preview.getByText(note).waitFor();
      await removed(preview).waitFor();

      await page.getByLabel("Import YAML").setInputFiles({
        name: "policy.yaml",
        mimeType: "application/yaml",
        buffer: Buffer.from(macos),
      });
      const transfer = page.getByRole("region", { name: "Policy transfer" });
      await click("Preview import");
      await transfer.getByText(note).waitFor();
      await removed(transfer).waitFor();
      await click("Cancel import");

      await submit();
      await changes.getByText(note).waitFor();
      await removed(changes).waitFor();
      assert.equal(await removed(changes).count(), 1);
    } finally {
      await browser.close();
    }
  },
);
