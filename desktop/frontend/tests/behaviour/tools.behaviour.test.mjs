import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const PANE = `document.querySelector('[data-testid="tool-output-pane"]').textContent`;

test("switching project clears the previous project's tool error", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(`window.__govardPreview.appendFixtures([
    { service: "ToolService", method: "ListToolPresets", args: ["second-project"], result: [] },
    { service: "ToolService", method: "ListToolPresets", args: ["sample-project"], error: "load project config" },
  ])`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(`document.querySelector('[data-env="sample-project"]') !== null`, true, {
    timeoutMs: 10000,
  });
  await session.evaluate(`document.querySelector('[data-action="switch-tab"][data-tab="tools"]').click()`);
  await session.evaluate(`document.querySelector('[data-env="sample-project"]').click()`);
  await session.waitFor(`${PANE}.includes("load project config")`, true, { timeoutMs: 10000 });

  await session.evaluate(`document.querySelector('[data-env="second-project"]').click()`);
  await session.waitFor(`${PANE}.includes("load project config")`, false, { timeoutMs: 5000 });
});
