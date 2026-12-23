import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const OPERATIONS_TAB = '[data-action="switch-tab"][data-tab="operations"]';
const ROOT = "#tab-operations";

const fixture = (method, result) => ({
  service: "OperationService",
  method,
  args: method === "ListHistory" ? [0] : [],
  result,
});

async function openOperations(session, fixtures) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.appendFixtures(${JSON.stringify(fixtures)})`);
  await session.evaluate(`document.querySelector('${OPERATIONS_TAB}').click()`);
  await session.waitFor(
    `document.getElementById("tab-operations").classList.contains("active")`,
    true,
  );
}

const textContains = (text) =>
  `document.querySelector("${ROOT}").textContent.includes(${JSON.stringify(text)})`;

test("an operation that starts appears without leaving the tab", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await openOperations(session, []);
  await session.waitFor(textContains("No running operations."), true);

  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([
      fixture("ListOps", [{ ID: "sync:sample-project:1", Project: "sample-project", Kind: "sync" }]),
    ])})`,
  );
  await session.evaluate(`window.__govardPreview.pushEvent("operations:changed", { running: 1 })`);

  await session.waitFor(`document.querySelector('${ROOT} [title="sync:sample-project:1"]') !== null`, true);
});

test("a failed operation without a replay path has no Retry button", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await openOperations(session, [
    fixture("ListHistory", [
      { id: "tool:no-replay", kind: "tool", status: "failed" },
      { id: "sync:replayable", kind: "sync", status: "failed", retryable: true },
    ]),
  ]);
  await session.evaluate(`window.__govardPreview.pushEvent("operations:changed", { running: 0 })`);
  await session.waitFor(`document.querySelector('${ROOT} [title="tool:no-replay"]') !== null`, true);

  const labels = await session.evaluate(
    `[...document.querySelectorAll("${ROOT} [data-testid='operation-retry']")].map((b) => b.getAttribute("aria-label"))`,
  );
  assert.deepEqual(labels, ["Retry sync:replayable"]);
});

test("an operation reads by name and project, with the id in the tooltip", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  const startedAt = "2026-10-15T08:30:00Z";
  await openOperations(session, [
    fixture("ListHistory", [
      { id: "db-dump:shop:1", project: "shop", kind: "db-dump", status: "succeeded", started_at: startedAt },
    ]),
  ]);
  await session.waitFor(textContains("Dump database"), true, { timeoutMs: 5000 });
  const when = await session.evaluate(`new Date("${startedAt}").toLocaleString()`);
  assert.equal(await session.evaluate(textContains(`shop · ${when}`)), true);
  assert.equal(await session.evaluate(textContains("db-dump:shop:1")), false);
  assert.equal(
    await session.evaluate(`document.querySelector('${ROOT} [title="db-dump:shop:1"]') !== null`),
    true,
  );
});
