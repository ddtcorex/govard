import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const PANEL = "[data-testid=\"import-confirm-panel\"]";
const PANEL_SHOWN = `document.querySelector('${PANEL}') !== null`;

/** Installs the fixture, opens Data and picks a dump to import. */
async function pickDump(session) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("data")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(`document.querySelector('[data-action="switch-tab"][data-tab="data"]').click()`);
  await session.waitFor(
    `document.getElementById("tab-data").textContent.includes("sample_db")`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(`document.querySelector('[data-testid="db-import-button"]').click()`);
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "PickImportSource")`,
    true,
    { timeoutMs: 10000 },
  );
}

const importCalls = async (session) =>
  JSON.parse(
    await session.evaluate(
      `JSON.stringify(window.__govardPreview.getCalls().filter((c) => c.method === "ImportDB"))`,
    ),
  );

const click = (session, expression) => session.evaluate(`${expression}.click()`);

test("choosing a file does not start the import", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.waitFor(PANEL_SHOWN, true, { timeoutMs: 5000 });
  const text = await session.evaluate(`document.querySelector('${PANEL}').textContent`);
  assert.match(text, /sample_db/);
  assert.match(text, /\/tmp\/sample\.sql\.gz/);
  assert.equal((await importCalls(session)).length, 0);
});

test("cancel leaves the database alone", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.waitFor(PANEL_SHOWN, true, { timeoutMs: 5000 });
  await click(
    session,
    `[...document.querySelectorAll('${PANEL} button')].find((b) => b.textContent.trim() === "Cancel")`,
  );
  await session.waitFor(PANEL_SHOWN, false);
  assert.equal((await importCalls(session)).length, 0);
});

test("confirm imports the chosen file into the project that was asked about", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.waitFor(PANEL_SHOWN, true, { timeoutMs: 5000 });
  await click(session, `document.querySelector('[data-testid="confirm-import"]')`);
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "ImportDB")`,
    true,
  );
  await session.waitFor(PANEL_SHOWN, false);
  const calls = await importCalls(session);
  assert.equal(calls.length, 1);
  assert.deepEqual(calls[0].args, ["sample-project", "/tmp/sample.sql.gz"]);
});

test("switching project drops the pending import", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.waitFor(PANEL_SHOWN, true, { timeoutMs: 5000 });
  await click(
    session,
    `document.querySelector("#envList [data-testid='env-select'][data-env='other-project']")`,
  );
  await session.waitFor(PANEL_SHOWN, false, { timeoutMs: 10000 });
  // Coming back must not revive it.
  await click(
    session,
    `document.querySelector("#envList [data-testid='env-select'][data-env='sample-project']")`,
  );
  await session.waitFor(
    `document.querySelector("#envList [data-env='sample-project']").className.includes("active-env")`,
    true,
    { timeoutMs: 10000 },
  );
  assert.equal(await session.evaluate(PANEL_SHOWN), false);
  assert.equal((await importCalls(session)).length, 0);
});

test("switching project drops a pending overwrite", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  const shown = `document.querySelector('[data-testid="confirm-overwrite"]') !== null`;
  await pickDump(session);
  await session.evaluate(
    `window.__govardPreview.appendFixtures([{ service: "DBService", method: "PickDumpDestination", args: ["sample-project"], result: { path: "/tmp/sample-project.sql.gz", exists: true } }])`,
  );
  await click(session, `[...document.querySelectorAll("#tab-data button")].find((b) => b.textContent.trim() === "Dump database...")`);
  await session.waitFor(shown, true, { timeoutMs: 5000 });
  await click(
    session,
    `document.querySelector("#envList [data-testid='env-select'][data-env='other-project']")`,
  );
  await session.waitFor(shown, false, { timeoutMs: 5000 });
  assert.equal(
    await session.evaluate(`window.__govardPreview.getCalls().filter((c) => c.method === "DumpDB").length`),
    0,
  );
});
