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


test("changing the remote clears the previous remote's state", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openDeploy(session, [
    {
      service: "DeployService",
      method: "ListReleases",
      args: ["sample-project", "staging"],
      result: [
        { Release: "rel-staging-1", Revision: "abc1234", Branch: "main", Status: "live", Live: true },
      ],
    },
    {
      service: "DeployService",
      method: "ListReleases",
      args: ["sample-project", "production"],
      result: [],
    },
  ]);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "staging", {
    timeoutMs: 10000,
  });
  await session.evaluate(`document.querySelector('[data-testid="refresh-deploy"]').click()`);
  await session.waitFor(
    `document.getElementById("tab-deploy").textContent.includes("rel-staging-1")`,
    true,
    { timeoutMs: 10000 },
  );

  await session.evaluate(`(() => {
    const el = document.querySelector('${PICKER}');
    const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
    setter.call(el, "production");
    el.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "production");
  await session.waitFor(
    `!document.getElementById("tab-deploy").textContent.includes("rel-staging-1")`,
    true,
  );
});

test("changing the remote while a load is in flight keeps the deploy tab usable", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openDeploy(session, [
    {
      service: "DeployService",
      method: "DeployPlan",
      args: ["sample-project", "staging"],
      result: { Branch: "staging-branch" },
      delayMs: 800,
    },
    {
      service: "DeployService",
      method: "DeployPlan",
      args: ["sample-project", "production"],
      result: { Branch: "production-branch" },
    },
  ]);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "staging", {
    timeoutMs: 10000,
  });
  await session.evaluate(`document.querySelector('[data-testid="refresh-deploy"]').click()`);
  await session.waitFor(`document.querySelector('[data-testid="refresh-deploy"]').disabled`, true);

  await session.evaluate(`(() => {
    const el = document.querySelector('${PICKER}');
    const setter = Object.getOwnPropertyDescriptor(window.HTMLSelectElement.prototype, "value").set;
    setter.call(el, "production");
    el.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "production");
  await new Promise((resolve) => setTimeout(resolve, 1200));

  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="refresh-deploy"]').disabled`),
    false,
    "Refresh stays usable after the remote changes mid-load",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("tab-deploy").textContent.includes("Loading plan...")`),
    false,
    "the stale load does not leave the panes loading",
  );
});

test("changing the remote clears the previous remote's load error", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openDeploy(
    session,
    ["DeployPlan", "DeployCheck", "DeployStatus", "ListReleases"].map((method) => ({
      service: "DeployService",
      method,
      args: ["sample-project", "staging"],
      error: "connection refused",
    })),
  );
  await session.waitFor(`document.querySelector('${PICKER}').value`, "staging", {
    timeoutMs: 10000,
  });
  await session.evaluate(`document.querySelector('[data-testid="refresh-deploy"]').click()`);
  await session.waitFor(`document.querySelector('[data-testid="deploy-error"]') !== null`, true, {
    timeoutMs: 10000,
  });

  await session.evaluate(`(() => {
    const picker = document.querySelector('${PICKER}');
    picker.value = "production";
    picker.dispatchEvent(new Event("change", { bubbles: true }));
  })()`);
  await session.waitFor(`document.querySelector('${PICKER}').value`, "production");
  assert.equal(
    await session.evaluate(`document.querySelector('[data-testid="deploy-error"]') === null`),
    true,
    "the error belongs to the remote that was left",
  );
});

test("the sandbox profile is a choice and the delete options say what they delete", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await openDeploy(session);
  await session.waitFor(`document.querySelector('[data-testid="sandbox-profile"]') !== null`, true, { timeoutMs: 10000 });
  assert.equal(
    await session.evaluate(
      `JSON.stringify([...document.querySelector('[data-testid="sandbox-profile"]').options].map((o) => o.textContent))`,
    ),
    JSON.stringify(["basic", "php (default)", "full"]),
  );
  const tab = `document.getElementById("tab-deploy").textContent`;
  assert.equal(await session.evaluate(`${tab}.includes("Purge deletes the sandbox images")`), true);
  assert.equal(await session.evaluate(`${tab}.includes("Sandbox database volume deletes the database")`), true);
});
