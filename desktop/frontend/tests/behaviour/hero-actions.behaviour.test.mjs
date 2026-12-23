import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const MORE = '[data-testid="hero-more"]';
const MENU = '[role="menu"]';

const setViewport = (session, width, height) =>
  session.send("Emulation.setDeviceMetricsOverride", {
    width,
    height,
    deviceScaleFactor: 1,
    mobile: false,
  });

const pressKey = async (session, key, code, virtualKeyCode) => {
  await session.send("Input.dispatchKeyEvent", {
    type: "keyDown",
    key,
    code,
    windowsVirtualKeyCode: virtualKeyCode,
    nativeVirtualKeyCode: virtualKeyCode,
  });
  await session.send("Input.dispatchKeyEvent", {
    type: "keyUp",
    key,
    code,
    windowsVirtualKeyCode: virtualKeyCode,
    nativeVirtualKeyCode: virtualKeyCode,
  });
};

const escapeKey = (session) => pressKey(session, "Escape", "Escape", 27);
const arrowKey = (session, key, virtualKeyCode) =>
  pressKey(session, key, key, virtualKeyCode);

async function bootDashboard(session) {
  await setViewport(session, 1200, 800);
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(`document.getElementById("projectTitle").textContent`, "sample-project.test");
  await session.waitFor(
    `document.querySelector(${JSON.stringify(MORE)}) !== null`,
    true,
  );
  // The tab switch refreshes the dashboard non-silently, which shows the
  // sidebar's loading frame for a moment; wait for the cards to come back.
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
}

const callsNamed = (session, method) =>
  session.evaluate(`JSON.stringify(window.__govardPreview.getCalls().filter(
    (c) => c.method === ${JSON.stringify(method)},
  ))`);

test("Stop is neutral and hidden when stopped", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);

  const running = await session.evaluate(`(() => {
    const button = document.querySelector('[data-testid="hero-stop"]');
    return {
      text: button ? button.textContent : "",
      red: button ? button.className.includes("bg-red-600") : false,
      disabled: button ? button.disabled : true,
    };
  })()`);
  assert.ok(running.text.includes("Stop"), "the running project shows a Stop label");
  assert.equal(running.red, false, "Stop is no longer the red danger button");
  assert.equal(running.disabled, false, "Stop is enabled for a running project");

  await session.waitFor(
    `document.querySelector('#envList [data-testid="env-card"][data-env="second-project"]') !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(
    `document.querySelector('#envList [data-testid="env-card"][data-env="second-project"]').click()`,
  );
  await session.waitFor(`document.getElementById("projectTitle").textContent`, "second-project.test");
  await session.waitFor(
    `(() => {
      const button = document.querySelector('[data-testid="hero-stop"]');
      return !button || button.getClientRects().length === 0;
    })()`,
    true,
  );
});

test("the more menu closes on Escape, on an outside click and after a choice and returns focus", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);

  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);

  const order = await session.evaluate(`[...document.querySelectorAll(
    '[role="menu"] [data-testid]',
  )].map((el) => el.dataset.testid)`);
  assert.deepEqual(order, ["hero-pull", "hero-xdebug", "hero-menu-separator", "hero-delete"]);

  await escapeKey(session);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) === null`, true);
  assert.equal(
    await session.evaluate(
      `document.activeElement === document.querySelector(${JSON.stringify(MORE)})`,
    ),
    true,
    "Escape returns focus to the menu button",
  );

  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);
  await session.evaluate(`document.getElementById("projectTitle").click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) === null`, true);

  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);
  const before = JSON.parse(await callsNamed(session, "PullEnvironment")).length;
  await session.evaluate(
    `document.querySelector('[role="menu"] [data-testid="hero-pull"]').click()`,
  );
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) === null`, true);
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "PullEnvironment").length === ${before + 1}`,
    true,
  );
  assert.equal(
    await session.evaluate(
      `document.activeElement === document.querySelector(${JSON.stringify(MORE)})`,
    ),
    true,
    "a choice returns focus to the menu button",
  );
  const pulls = JSON.parse(await callsNamed(session, "PullEnvironment"));
  assert.equal(pulls.length, before + 1, "one click pulls once");
  assert.deepEqual(pulls[pulls.length - 1].args, ["sample-project"]);

  await session.waitFor(
    `document.querySelector(${JSON.stringify(MORE)}).getAttribute("aria-disabled") !== "true"`,
    true,
  );
  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);
  await session.evaluate(
    `document.querySelector('[role="menu"] [data-testid="hero-delete"]').click()`,
  );
  await session.waitFor(
    `!document.getElementById("confirmModal").classList.contains("opacity-0")`,
    true,
  );
});

test("only the control that started a restart shows progress", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([
      {
        service: "EnvironmentService",
        method: "RestartEnvironment",
        args: ["sample-project"],
        result: "Restarted sample-project",
        delayMs: 4000,
      },
    ])})`,
  );

  await session.evaluate(`document.getElementById("heroRestartBtn").click()`);
  await session.waitFor(
    `document.getElementById("heroRestartBtn").textContent.includes("Restarting...")`,
    true,
  );

  assert.equal(
    await session.evaluate(`document.querySelectorAll("#projectHero .animate-spin").length`),
    1,
    "exactly one spinner is shown",
  );
  assert.equal(
    await session.evaluate(`document.querySelector("#projectHero .animate-spin").closest('[data-testid="hero-restart"]') !== null`),
    true,
    "the spinner is on the button that started the action",
  );
  const stop = await session.evaluate(`(() => {
    const button = document.getElementById("heroStopBtn");
    return { disabled: button.disabled, text: button.textContent };
  })()`);
  assert.equal(stop.disabled, true, "Stop is disabled while Restart runs");
  assert.ok(stop.text.includes("Stop"), "Stop keeps its normal label");
  assert.equal(
    await session.evaluate(`document.querySelectorAll("#envList [data-testid='env-card']").length`),
    2,
    "the sidebar keeps its environment cards while the action runs",
  );
});

test("only the control that started a pull shows progress", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify([
      {
        service: "EnvironmentService",
        method: "PullEnvironment",
        args: ["sample-project"],
        result: "Pulled sample-project",
        delayMs: 4000,
      },
    ])})`,
  );

  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);
  await session.evaluate(
    `document.querySelector('[role="menu"] [data-testid="hero-pull"]').click()`,
  );
  await session.waitFor(
    `document.querySelector(${JSON.stringify(MORE)}).textContent.includes("Pulling images...")`,
    true,
  );

  assert.equal(
    await session.evaluate(`document.querySelectorAll("#projectHero .animate-spin").length`),
    1,
    "exactly one spinner is shown",
  );
  assert.equal(
    await session.evaluate(
      `document.querySelector(${JSON.stringify(MORE)}).querySelector(".animate-spin") !== null`,
    ),
    true,
    "the spinner is in the more menu button",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("heroRestartBtn").textContent.includes("Restart") && !document.getElementById("heroRestartBtn").textContent.includes("Restarting")`),
    true,
    "Restart keeps its normal label",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("heroRestartBtn").disabled`),
    true,
    "Restart is disabled while Pull runs",
  );
  assert.equal(
    await session.evaluate(
      `(() => {
        const card = document.querySelector('[data-env="sample-project"]').closest("[data-testid='env-card']");
        const titles = [document.getElementById("heroRestartBtn"), card, ...card.querySelectorAll("[title]")].map((el) => el.title);
        return card.textContent.includes("Pulling images...") && ![card.textContent, ...titles].join().includes("env-pull");
      })()`,
    ),
    true,
    "the sidebar and the tooltips name the action, never its id",
  );
});

test("the open menu is not covered", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);

  for (const tab of ["dashboard", "remotes"]) {
    await session.evaluate(
      `document.querySelector('[data-action="switch-tab"][data-tab=${JSON.stringify(tab)}]').click()`,
    );
    await session.waitFor(
      `document.getElementById(${JSON.stringify(`tab-${tab}`)}).classList.contains("active")`,
      true,
    );
    await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
    await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) !== null`, true);

    for (const testId of ["hero-pull", "hero-delete"]) {
      const hit = await session.evaluate(`(() => {
        const el = document.querySelector('[role="menu"] [data-testid="${testId}"]');
        const rect = el.getBoundingClientRect();
        const top = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
        return top === el || el.contains(top);
      })()`);
      assert.equal(hit, true, `${tab}: ${testId} is the topmost element at its centre`);
    }

    assert.equal(
      await session.evaluate(`document.activeElement?.dataset?.testid`),
      "hero-pull",
      `${tab}: opening the menu focuses the first item`,
    );
    await arrowKey(session, "ArrowDown", 40);
    await session.waitFor(`document.activeElement?.dataset?.testid`, "hero-xdebug");
    await arrowKey(session, "ArrowUp", 38);
    await session.waitFor(`document.activeElement?.dataset?.testid`, "hero-pull");

    await escapeKey(session);
    await session.waitFor(`document.querySelector(${JSON.stringify(MENU)}) === null`, true);
  }
});

const XDEBUG = `document.querySelector('[data-testid="hero-xdebug"]')`;

test("the project menu turns Xdebug on and off and shows the restart state", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await bootDashboard(session);

  const show = async (xdebug, status, delayMs = 0) => {
    await session.evaluate(`window.__govardPreview.reset()`);
    await session.evaluate(`window.__govardPreview.appendFixtures([
      { service: "EnvironmentService", method: "GetDashboard", args: [], result: { environments: [{ project: "sample-project", name: "sample-project", domain: "sample-project.test", framework: "Laravel", services: [], status: "${status}", xdebug: ${xdebug} }] } },
      { service: "EnvironmentService", method: "QuickActionForProject", args: ["toggle-xdebug", "sample-project"], result: "Xdebug enabled", delayMs: ${delayMs} },
    ])`);
    await session.evaluate(`document.getElementById("refresh").click()`);
  };
  const openMenu = async () => {
    await session.waitFor(`document.querySelector('${MORE}')?.getAttribute("aria-disabled") !== "true"`, true, { timeoutMs: 5000 });
    await session.evaluate(`if (!${XDEBUG}) document.querySelector('${MORE}').click()`);
  };
  const label = `${XDEBUG}?.textContent.replace("bug_report", "").trim()`;

  await show(true, "stopped");
  await openMenu();
  await session.waitFor(label, "Turn Xdebug off", { timeoutMs: 5000 });
  assert.equal(await session.evaluate(`${XDEBUG}.disabled`), true);

  await show(false, "running", 1500);
  await openMenu();
  await session.waitFor(`${XDEBUG}?.disabled === false`, true, { timeoutMs: 5000 });
  assert.equal(await session.evaluate(label), "Turn Xdebug on");
  await session.evaluate(`${XDEBUG}.click()`);
  await session.waitFor(`document.querySelector('${MORE}').getAttribute("aria-disabled")`, "true", { timeoutMs: 3000 });
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "QuickActionForProject").length`,
    1,
    { timeoutMs: 5000 },
  );
});

test("the signed-in name is not a button", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  assert.equal(await session.evaluate(`document.getElementById("userName").closest("button") === null`), true);
});
