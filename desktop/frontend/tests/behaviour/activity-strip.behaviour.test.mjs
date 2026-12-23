import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const SYNC_ID = "sync:sample-project:1";

const opsFixture = (ops) => ({
  service: "OperationService",
  method: "ListOps",
  args: [],
  result: ops,
});

const TWO_OPS = [
  {
    id: "tool:1",
    project: "sample-project",
    kind: "tool",
    args: ["artisan"],
    startedAt: "2026-01-01T00:00:00Z",
  },
  {
    id: SYNC_ID,
    project: "sample-project",
    kind: "sync",
    args: ["staging", "db"],
    startedAt: "2026-01-01T00:05:00Z",
  },
];

const visible = (selector) =>
  `(() => {
    const el = document.querySelector(${JSON.stringify(selector)});
    return Boolean(el) && el.getClientRects().length > 0 && getComputedStyle(el).display !== "none";
  })()`;

const callCount = (session, method) =>
  session.evaluate(`window.__govardPreview.getCalls().filter(
    (c) => c.method === ${JSON.stringify(method)},
  ).length`);

async function installAndPublish(session, ops, extraFixtures = []) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([opsFixture(ops), ...extraFixtures])})`,
  );
  await session.evaluate(
    `window.__govardPreview.pushEvent("operations:changed", { running: ${ops.length} })`,
  );
}

test("the bar shows the newest operation and the total, and the tab carries the count", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await installAndPublish(session, TWO_OPS);
  await session.waitFor(
    `document.querySelector('[data-testid="activity-operation"]')?.textContent`,
    "Pull database from staging",
  );
  // The boot lands on global services, which hides the primary tab strip; open
  // a primary tab so the tab link and its count are on screen.
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(
    `document.getElementById("tab-dashboard").classList.contains("active")`,
    true,
  );

  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="activity-project"]').textContent`),
    "sample-project",
  );
  assert.match(
    await session.evaluate(`document.querySelector('[data-testid="activity-elapsed"]').textContent`),
    /^\d+:\d\d$/,
  );
  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="operations-count"]').textContent`),
    "2",
  );
  assert.equal(await session.evaluate(visible('[data-testid="operations-count"]')), true);
  assert.equal(
    await session.evaluate(`getComputedStyle(document.getElementById("status")).display`),
    "none",
    "the status text yields to the running work",
  );
});

test("the bar stays on events and the timer only moves the clock", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await installAndPublish(session, TWO_OPS);
  await session.waitFor(
    `document.querySelector('[data-testid="activity-operation"]')?.textContent`,
    "Pull database from staging",
  );

  const before = await callCount(session, "ListOps");
  const elapsedBefore = await session.evaluate(
    `document.querySelector('[data-testid="activity-elapsed"]').textContent`,
  );
  await session.evaluate(`new Promise((resolve) => setTimeout(resolve, 2200))`);
  assert.equal(
    await callCount(session, "ListOps"),
    before,
    "the timer never calls ListOps",
  );
  const elapsedAfter = await session.evaluate(
    `document.querySelector('[data-testid="activity-elapsed"]').textContent`,
  );
  assert.notEqual(elapsedAfter, elapsedBefore, "the clock advances without a fetch");

  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([
      opsFixture([
        { id: "one:1", project: "sample-project", kind: "db-dump", args: [], startedAt: "2026-01-01T00:00:00Z" },
      ]),
    ])})`,
  );
  await session.evaluate(`window.__govardPreview.pushEvent("operations:changed", { running: 1 })`);
  await session.waitFor(
    `document.querySelector('[data-testid="activity-operation"]')?.textContent`,
    "Dump database",
  );
  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="operations-count"]').textContent`),
    "1",
  );
});

test("a sync started from Remotes stays visible on every tab and Cancel stops the shown operation", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("remotes")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="remotes"]').click()`,
  );
  await session.waitFor(
    `document.querySelector("#remotesList [data-testid='remote-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );

  const runningSync = [
    {
      id: SYNC_ID,
      project: "sample-project",
      kind: "sync",
      args: ["staging", "db"],
      startedAt: new Date().toISOString(),
    },
  ];
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([opsFixture(runningSync)])})`,
  );
  await session.evaluate(`window.__govardPreview.pushEvent("operations:changed", { running: 1 })`);
  await session.waitFor(
    `document.querySelector('[data-testid="activity-operation"]')?.textContent`,
    "Pull database from staging",
  );

  for (const tab of ["dashboard", "logs", "deploy", "operations", "tools", "data"]) {
    await session.evaluate(
      `document.querySelector('[data-action="switch-tab"][data-tab=${JSON.stringify(tab)}]').click()`,
    );
    await session.waitFor(
      `document.getElementById(${JSON.stringify(`tab-${tab}`)}).classList.contains("active")`,
      true,
    );
    assert.equal(await session.evaluate(visible('[data-testid="activity-operation"]')), true, `${tab}: bar name visible`);
    assert.equal(await session.evaluate(visible('[data-testid="activity-cancel"]')), true, `${tab}: bar cancel visible`);
  }

  await session.evaluate(`document.querySelector('[data-testid="activity-cancel"]').click()`);
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "CancelOp").length === 1`,
    true,
  );
  const cancels = JSON.parse(
    await session.evaluate(`JSON.stringify(window.__govardPreview.getCalls().filter((c) => c.method === "CancelOp"))`),
  );
  assert.deepEqual(cancels[0].args, [SYNC_ID]);
});

test("selecting the name opens Operations", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await installAndPublish(session, TWO_OPS);
  await session.waitFor(
    `document.querySelector('[data-testid="activity-operation"]') !== null`,
    true,
  );
  await session.evaluate(`document.querySelector('[data-testid="activity-operation"]').click()`);
  await session.waitFor(
    `document.getElementById("tab-operations").classList.contains("active")`,
    true,
  );
});

test("with nothing running the status text is shown", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await installAndPublish(session, []);
  await session.evaluate(`new Promise((resolve) => setTimeout(resolve, 200))`);

  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="activity-operation"]') === null`),
    true,
    "no operation is shown",
  );
  assert.equal(
    await session.evaluate(`getComputedStyle(document.getElementById("status")).display !== "none"`),
    true,
    "the status text is visible",
  );
  assert.equal(
    await session.evaluate(`getComputedStyle(document.querySelector('[data-testid="operations-count"]')).display`),
    "none",
    "the tab count is hidden at zero",
  );
});
