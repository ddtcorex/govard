import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const PICKER = "[data-testid=\"deploy-remote-picker\"]";
const OPTIONS = `[...document.querySelectorAll('${PICKER} option')].map((o) => o.value).join(",")`;

/** Installs the fixture, lets the dashboard select a project, opens Deploy. */
async function openDeploy(session, extraFixtures = []) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("deploy")`);
  await session.evaluate(`window.__govardPreview.appendFixtures(${JSON.stringify(extraFixtures)})`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(`document.querySelector('[data-action="switch-tab"][data-tab="deploy"]').click()`);
  await session.waitFor(`document.getElementById("tab-deploy").classList.contains("active")`, true);
}

test("the deploy picker fills once a project is selected", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openDeploy(session);
  await session.waitFor(OPTIONS, ",staging,production,legacy", { timeoutMs: 10000 });
});

test("switching project clears the previous project's deploy state", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  // The second project's remotes never arrive within the test.
  await openDeploy(session, [
    {
      service: "RemoteService",
      method: "GetRemotes",
      args: ["other-project"],
      result: { project: "other-project", remotes: [] },
      delayMs: 60000,
    },
  ]);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "staging", { timeoutMs: 10000 });

  await session.evaluate(
    `document.querySelector("#envList [data-testid='env-select'][data-env='other-project']").click()`,
  );
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "GetRemotes" && c.args[0] === "other-project")`,
    true,
    { timeoutMs: 10000 },
  );
  assert.equal(await session.evaluate(`document.querySelector('${PICKER}').value`), "");
  assert.equal(await session.evaluate(OPTIONS), "");
});
