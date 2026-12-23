import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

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

test("the app controls live in the sidebar foot", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await setViewport(session, 1200, 800);
  await bootWithDashboard(session);

  assert.equal(
    await session.evaluate(`document.querySelector("main > header") === null`),
    true,
    "the top bar is gone; main has no header child",
  );
  for (const id of ["hardReset", "openSettings", "userAvatar", "userName"]) {
    assert.equal(
      await session.evaluate(
        `document.getElementById(${JSON.stringify(id)})?.closest('[data-testid="sidebar-footer"]') !== null`,
      ),
      true,
      `#${id} lives inside the sidebar footer`,
    );
  }
  assert.equal(
    await session.evaluate(`document.getElementById("refresh") !== null`),
    true,
    "#refresh still exists",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("userName").getBoundingClientRect().width > 0`),
    true,
    "the user name is visible at 1200 px",
  );
  assert.equal(
    await session.evaluate(
      `document.querySelector('[data-testid="sidebar-footer"] [data-action="switch-tab"]') === null`,
    ),
    true,
    "the sidebar foot carries no tab link",
  );
});

test("tab links keep the compact padding after switching", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await setViewport(session, 1200, 800);
  await bootWithDashboard(session);
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="remotes"]').click()`,
  );

  const result = await session.evaluate(`(() => {
    const links = [...document.querySelectorAll('[data-action="switch-tab"]')].filter(
      (el) => el.getClientRects().length > 0,
    );
    return {
      count: links.length,
      compact: links.every((el) => el.className.includes("py-3") && !el.className.includes("py-4")),
      active: links.filter((el) => el.classList.contains("active")).map((el) => el.dataset.tab),
    };
  })()`);
  assert.ok(result.count > 0, "the tab links are visible");
  assert.equal(result.compact, true, "every visible tab link keeps py-3 after switching");
  assert.deepEqual(result.active, ["remotes"], "the clicked link keeps active");
});
