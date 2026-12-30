import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { chromium } from "playwright-core";

test(
  "preview a policy before replacing local edits and downloading source",
  { skip: !process.env.CMC_TEST_URL, timeout: 30000 },
  async () => {
    const browser = await chromium.launch({ channel: "chrome", headless: true });
    try {
      const page = await browser.newPage();
      page.setDefaultTimeout(5000);
      const click = (name) => page.getByRole("button", { name, exact: true }).click();
      await page.goto(process.env.CMC_TEST_URL);
      await page.getByLabel("Username").fill("admin");
      await page.getByLabel("Password").fill(process.env.CMC_PASSWORD);
      await click("Sign in");
      await click("New draft");
      const yaml = page.getByRole("textbox", { name: "Policy YAML", exact: true });
      const rollout = page.getByLabel("Rollout JSON (optional)");
      const edits = "name: unfinished\n# local edits\n";
      const plan = '{"stages": [{"devices": ["pilot"]}]}';
      await yaml.fill(edits);
      await rollout.fill(plan);
      async function unchanged() {
        assert.equal(await yaml.inputValue(), edits);
        assert.equal(await rollout.inputValue(), plan);
      }
      async function checkDownload(expected) {
        const waiting = page.waitForEvent("download");
        await click("Export draft YAML");
        const download = await waiting;
        assert.equal(download.suggestedFilename(), "policy-draft.yaml");
        assert.equal(await readFile(await download.path(), "utf8"), expected);
      }
      await checkDownload(edits);
      const source = await readFile("../examples/managed.yaml", "utf8");
      const choose = (text) => page.getByLabel("Import YAML").setInputFiles({
        name: "managed.yaml", mimeType: "application/yaml", buffer: Buffer.from(text),
      });
      const transfer = page.getByRole("region", { name: "Policy transfer" });
      const replace = "Replace draft and clear rollout";
      const confirm = transfer.getByRole("button", { name: replace });
      await choose(source);
      await click("Preview import");
      await confirm.waitFor();
      await click("Cancel import");
      await unchanged();
      for (const bad of [
        [0xff],
        source + "\n---\n" + source,
        source.replace("[macos, windows, linux]", "[unsupported]"),
        source + "name: duplicate\n",
        source + "other: &a 1\ncopy: *a\n",
      ]) {
        await choose(bad);
        await transfer.getByRole("alert").waitFor();
        await unchanged();
      }
      await choose(source + "#" + '"'.repeat(530000));
      await click("Preview import");
      await transfer.getByText(/request exceeds 1 MiB/).waitFor();
      await unchanged();
      const imported = ("# portable\n" + source)
        .replace("[macos, windows, linux]", "[macos, windows]")
        .replaceAll("\n", "\r\n");
      await page.getByRole("combobox", { name: "Target", exact: true }).selectOption("linux");
      await choose(imported);
      await transfer.getByLabel("Import target").selectOption("windows");
      await page.route("**/api/preview", (route) =>
        route.fulfill({ status: 409, json: { error: "Workspace changed" } }),
        { times: 1 },
      );
      await click("Preview import");
      await transfer.getByText(/Workspace changed/).waitFor();
      await unchanged();
      const preview = page.waitForRequest("**/api/preview");
      await click("Preview import");
      const body = (await preview).postDataJSON();
      assert.deepEqual(body, { version: body.version, target: "windows", yaml: imported });
      await confirm.waitFor();
      await click(replace);
      assert.equal(await rollout.inputValue(), "");
      assert.equal(await yaml.inputValue(), imported.replaceAll("\r\n", "\n"));
      assert.equal(await page.getByRole("combobox", { name: "Target", exact: true }).inputValue(), "windows");
      await checkDownload(imported);
      await choose(source);
      await click("Preview import");
      await confirm.waitFor();
      await page.route("**/api/state", async (route) => {
        const state = await (await route.fetch()).json();
        await route.fulfill({ json: { ...state, version: state.version + 1 } });
      });
      await click("Refresh workspace");
      await confirm.waitFor({ state: "detached" });
      await checkDownload(imported);
    } finally {
      await browser.close();
    }
  },
);
