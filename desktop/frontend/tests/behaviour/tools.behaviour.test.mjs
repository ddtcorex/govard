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

const byEnv = (name) => `document.querySelector('[data-env="${name}"]')`;
const RUN = `document.querySelector('[data-testid="tool-run"]')`;
const OP = "tool:sample-project";

/** Opens Tools on sample-project with one preset whose start call is slow. */
async function openTools(session, delayMs) {
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(`window.__govardPreview.appendFixtures([
    { service: "ToolService", method: "ListToolPresets", args: ["sample-project"], result: [{ id: "npm-install", label: "npm install" }] },
    { service: "ToolService", method: "ListToolPresets", args: ["second-project"], result: [] },
    { service: "ToolService", method: "RunTool", args: ["sample-project", "npm-install", {}], result: "${OP}", delayMs: ${delayMs} },
  ])`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(`${byEnv("sample-project")} !== null`, true, { timeoutMs: 10000 });
  await session.evaluate(`document.querySelector('[data-action="switch-tab"][data-tab="tools"]').click()`);
  await session.evaluate(`${byEnv("sample-project")}.click()`);
  await session.waitFor(`${RUN}.disabled`, false, { timeoutMs: 10000 });
  await session.evaluate(`${RUN}.click()`);
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "RunTool")`,
    true,
  );
}

const push = (session, name, payload) =>
  session.evaluate(`window.__govardPreview.pushEvent("${name}", ${JSON.stringify(payload)})`);

test("a cancelled run reads as cancelled", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openTools(session, 0);
  await session.waitFor(`${PANE}.includes("npm-install")`, true, { timeoutMs: 5000 });
  await push(session, "tool:failed", { opId: OP, gen: 1, outcome: "cancelled" });
  await session.waitFor(`${PANE}.includes("[CANCELLED] Tool run cancelled")`, true, { timeoutMs: 5000 });
  assert.equal(await session.evaluate(`${PANE}.includes("[FAILED]")`), false);
});

test("a run that ends before the start call returns still reports success", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openTools(session, 1500);
  await push(session, "tool:completed", { opId: OP, gen: 1, outcome: "success" });
  await session.waitFor(`${PANE}.includes("[SUCCESS] Tool run completed")`, true, { timeoutMs: 8000 });
});

test("a held result is not shown after switching project", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openTools(session, 1500);
  await push(session, "tool:completed", { opId: OP, gen: 1, outcome: "success" });
  await session.evaluate(`${byEnv("second-project")}.click()`);
  await new Promise((resolve) => setTimeout(resolve, 2500));
  assert.equal(await session.evaluate(`${PANE}.includes("[SUCCESS]")`), false);
});

test("the recent runs select keeps its label clear of the arrow", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  const padding = await session.evaluate(
    `parseFloat(getComputedStyle(document.querySelector('[data-testid="tool-history"]')).paddingRight)`,
  );
  assert.ok(padding >= 28, `padding-right is ${padding}px`);
});
