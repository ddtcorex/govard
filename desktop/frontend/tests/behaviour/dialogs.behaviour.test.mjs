import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const MORE = '[data-testid="hero-more"]';
const DELETE_ITEM = '[role="menu"] [data-testid="hero-delete"]';
const CONFIRM_MODAL = "#confirmModal";

const pressKey = async (session, key, code, virtualKeyCode, text) => {
  await session.send("Input.dispatchKeyEvent", {
    type: "keyDown",
    key,
    code,
    windowsVirtualKeyCode: virtualKeyCode,
    nativeVirtualKeyCode: virtualKeyCode,
    ...(text ? { text } : {}),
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
const tabKey = (session) => pressKey(session, "Tab", "Tab", 9);
const enterKey = (session) => pressKey(session, "Enter", "Enter", 13, "\r");

async function bootDashboard(session) {
  await session.send("Emulation.setDeviceMetricsOverride", {
    width: 1200,
    height: 800,
    deviceScaleFactor: 1,
    mobile: false,
  });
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
}

async function openDeleteDialog(session) {
  await session.evaluate(`document.querySelector(${JSON.stringify(MORE)}).click()`);
  await session.waitFor(`document.querySelector(${JSON.stringify(DELETE_ITEM)}) !== null`, true);
  await session.evaluate(`document.querySelector(${JSON.stringify(DELETE_ITEM)}).click()`);
  await session.waitFor(
    `!document.getElementById("confirmModal").classList.contains("opacity-0")`,
    true,
  );
}

const deleteCalls = (session) =>
  session.evaluate(`JSON.stringify(window.__govardPreview.getCalls().filter(
    (c) => c.method === "DeleteProject",
  ))`);

test("the delete dialog names the project and is the danger confirm", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);
  await openDeleteDialog(session);

  const dialog = await session.evaluate(`(() => {
    const modal = document.getElementById("confirmModal");
    const confirm = document.getElementById("confirmConfirmBtn");
    return {
      title: document.getElementById("confirmTitle").textContent,
      message: document.getElementById("confirmMessage").textContent,
      confirmText: confirm.textContent.trim(),
      confirmClass: confirm.className,
      danger: confirm.classList.contains("is-danger"),
      inert: modal.inert,
    };
  })()`);
  assert.equal(dialog.title, "Delete project");
  assert.ok(dialog.message.includes("sample-project"), "the dialog names the project");
  assert.equal(dialog.confirmText, "Delete project and data");
  assert.equal(dialog.danger, true, "the confirm button carries the danger variant");
  assert.equal(dialog.inert, false, "the open dialog is not inert");

  await session.evaluate(`document.getElementById("confirmCancelBtn").click()`);
  await session.waitFor(
    `document.getElementById("confirmModal").classList.contains("opacity-0")`,
    true,
  );
  assert.equal((JSON.parse(await deleteCalls(session))).length, 0, "Cancel deletes nothing");

  await openDeleteDialog(session);
  await session.evaluate(`document.getElementById("confirmConfirmBtn").click()`);
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "DeleteProject").length === 1`,
    true,
  );
  const calls = JSON.parse(await deleteCalls(session));
  assert.equal(calls.length, 1, "Confirm deletes exactly once");
  assert.deepEqual(calls[0].args, ["sample-project"]);

  assert.deepEqual(session.consoleErrors, []);
});

test("the delete dialog works by keyboard alone", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);
  await openDeleteDialog(session);

  await escapeKey(session);
  await session.waitFor(
    `document.getElementById("confirmModal").classList.contains("opacity-0")`,
    true,
  );
  assert.equal((JSON.parse(await deleteCalls(session))).length, 0, "Escape deletes nothing");

  await openDeleteDialog(session);
  let focusedConfirm = false;
  for (let i = 0; i < 6 && !focusedConfirm; i += 1) {
    await tabKey(session);
    const state = await session.evaluate(`(() => {
      const modal = document.getElementById("confirmModal");
      return {
        inside: modal.contains(document.activeElement),
        id: document.activeElement ? document.activeElement.id : "",
      };
    })()`);
    assert.equal(state.inside, true, "Tab keeps focus inside the open dialog");
    focusedConfirm = state.id === "confirmConfirmBtn";
  }
  assert.equal(focusedConfirm, true, "Tab reaches the confirm button");

  await enterKey(session);
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "DeleteProject").length === 1`,
    true,
  );
  const calls = JSON.parse(await deleteCalls(session));
  assert.equal(calls.length, 1, "Enter on the confirm button deletes exactly once");
  assert.deepEqual(calls[0].args, ["sample-project"]);

  assert.deepEqual(session.consoleErrors, []);
});

test("focus never enters the closed confirm dialog", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await bootDashboard(session);
  assert.equal(
    await session.evaluate(`document.getElementById("confirmModal").inert`),
    true,
    "the closed confirm dialog is inert",
  );

  await session.evaluate(`document.activeElement && document.activeElement.blur()`);
  for (let i = 0; i < 20; i += 1) {
    await tabKey(session);
    const inside = await session.evaluate(
      `document.getElementById("confirmModal").contains(document.activeElement)`,
    );
    assert.equal(inside, false, `Tab ${i + 1} must not land inside the closed confirm dialog`);
  }

  await openDeleteDialog(session);
  const focus = await session.evaluate(`(() => ({
    inside: document.getElementById("confirmModal").contains(document.activeElement),
    id: document.activeElement ? document.activeElement.id : "",
  }))()`);
  assert.equal(focus.inside, true, "opening the dialog moves focus inside it");
  assert.equal(focus.id, "confirmCancelBtn");

  assert.deepEqual(session.consoleErrors, []);
});
