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

test("an environment that stops while Data is open updates its connection", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.evaluate(`(async () => {
    const fixtures = await (await fetch("/preview/fixtures/data.json")).json();
    for (const fixture of fixtures) {
      if (fixture.method === "GetDashboard") fixture.result.environments[0].status = "stopped";
      if (fixture.method === "GetDBInfo") fixture.result = { project: "sample-project", engine: "mariadb", running: false };
    }
    window.__govardPreview.reset();
    window.__govardPreview.appendFixtures(fixtures);
    document.getElementById("refresh").click();
  })()`);
  await session.waitFor(
    `document.querySelector('[data-testid="db-info"]').textContent.includes("Start the environment to see its connection")`,
    true,
    { timeoutMs: 10000 },
  );
  const text = await session.evaluate(`document.querySelector('[data-testid="db-info"]').textContent`);
  assert.doesNotMatch(text, /127\.0\.0\.1|sample_db/);
});

test("an import that ends before the start call returns still reports success", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  await session.waitFor(PANEL_SHOWN, true, { timeoutMs: 5000 });
  await session.evaluate(`window.__govardPreview.appendFixtures([
    { service: "DBService", method: "ImportDB", args: ["sample-project", "/tmp/sample.sql.gz"], result: "op-1", delayMs: 1500 },
  ])`);
  await click(session, `document.querySelector('[data-testid="confirm-import"]')`);
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "ImportDB")`,
    true,
  );
  await session.evaluate(
    `window.__govardPreview.pushEvent("db:completed", { opId: "op-1", generation: 1, message: "Import of sample_db finished" })`,
  );
  await session.waitFor(
    `document.body.textContent.includes("Import of sample_db finished")`,
    true,
    { timeoutMs: 8000 },
  );
});

test("query rows become a table and keep empty and long values", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await pickDump(session);
  const long = "x".repeat(600);
  const output = `id\tnote\tvalue\n1\t\t${long}\n2\tb\t\n`;
  await session.evaluate(`window.__govardPreview.appendFixtures([
    { service: "DBService", method: "RunDBQuery", args: ["sample-project", "SELECT 1", false, ""], result: ${JSON.stringify({ output })} },
    { service: "DBService", method: "RunDBQuery", args: ["sample-project", "SELECT 2", false, ""], result: { output: "ERROR 1146: no such table" } },
  ])`);
  const run = async (sql) => {
    await session.evaluate(`(() => {
      const box = document.querySelector('[data-testid="db-query-input"]');
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(box, ${JSON.stringify(sql)});
      box.dispatchEvent(new Event("input", { bubbles: true }));
    })()`);
    await click(session, `document.querySelector('[data-testid="db-run-query"]')`);
  };
  const OUT = `document.querySelector('[data-testid="db-query-output"]')`;

  await run("SELECT 1");
  await session.waitFor(`${OUT}?.querySelector("table") != null`, true, { timeoutMs: 5000 });
  const rows = JSON.parse(
    await session.evaluate(
      `JSON.stringify([...${OUT}.querySelectorAll("tr")].map((r) => [...r.children].map((c) => c.textContent)))`,
    ),
  );
  assert.deepEqual(rows, [["id", "note", "value"], ["1", "", long], ["2", "b", ""]]);
  assert.equal(
    await session.evaluate(`${OUT}.offsetWidth <= document.getElementById("tab-data").clientWidth`),
    true,
  );

  await run("SELECT 2");
  await session.waitFor(`${OUT}.textContent.includes("no such table")`, true, { timeoutMs: 5000 });
  assert.equal(await session.evaluate(`${OUT}.querySelector("table") === null`), true);
});
