import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const TAB_IDS = ["remotes", "logs", "deploy", "operations", "tools", "data"];

const setViewport = (session, width, height) =>
  session.send("Emulation.setDeviceMetricsOverride", {
    width,
    height,
    deviceScaleFactor: 1,
    mobile: false,
  });

async function bootWithDashboard(session) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
}

const visible = (selector) =>
  `(() => {
    const el = document.querySelector(${JSON.stringify(selector)});
    return Boolean(el) && el.getClientRects().length > 0;
  })()`;

const glyphWidth = `document.querySelector('[data-testid="hero-glyph"]').getBoundingClientRect().width`;
const tabTop = (id) =>
  `document.getElementById(${JSON.stringify(`tab-${id}`)}).getBoundingClientRect().top`;

async function assertCardElements(session, label) {
  for (const id of ["projectTitle", "projectStatusBadge", "projectUrl", "projectGitBranchBadge"]) {
    assert.equal(
      await session.evaluate(visible(`#${id}`)),
      true,
      `${label}: #${id} is visible`,
    );
  }
}

test("the dashboard card is full size and content starts at or above 220 px", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await setViewport(session, 1200, 800);
  await bootWithDashboard(session);
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(
    `document.getElementById("tab-dashboard").classList.contains("active")`,
    true,
  );
  await session.waitFor(visible("#projectTitle"), true);

  assert.equal(await session.evaluate(glyphWidth), 80, "Dashboard glyph is 80 px");
  assert.ok(
    (await session.evaluate(tabTop("dashboard"))) <= 220,
    `Dashboard content starts at or above 220 px (saw ${await session.evaluate(tabTop("dashboard"))})`,
  );
  assert.equal(
    await session.evaluate(visible("#projectTechnologies")),
    true,
    "Dashboard shows the technologies",
  );
  await assertCardElements(session, "Dashboard");
});

test("every other tab uses the compact card and content starts at or above 155 px", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await setViewport(session, 1200, 800);
  await bootWithDashboard(session);
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(visible("#projectGitBranchBadge"), true);

  for (const id of TAB_IDS) {
    await session.evaluate(
      `document.querySelector('[data-action="switch-tab"][data-tab=${JSON.stringify(id)}]').click()`,
    );
    await session.waitFor(
      `document.getElementById(${JSON.stringify(`tab-${id}`)}).classList.contains("active")`,
      true,
    );
    assert.equal(await session.evaluate(glyphWidth), 40, `${id}: compact glyph is 40 px`);
    const technologies = await session.evaluate(
      `(() => {
        const el = document.getElementById("projectTechnologies");
        return !el || el.getClientRects().length === 0;
      })()`,
    );
    assert.equal(technologies, true, `${id}: technologies are hidden in the compact card`);
    await assertCardElements(session, id);
    const top = await session.evaluate(tabTop(id));
    assert.ok(top <= 155, `${id}: content starts at or above 155 px (saw ${top})`);
  }
});

test("the card follows the store when the tab switches through its link", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await setViewport(session, 1200, 800);
  await bootWithDashboard(session);
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(visible("#projectTitle"), true);
  assert.equal(await session.evaluate(glyphWidth), 80);

  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="remotes"]').click()`,
  );
  await session.waitFor(glyphWidth, 40);

  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(glyphWidth, 80);
});
