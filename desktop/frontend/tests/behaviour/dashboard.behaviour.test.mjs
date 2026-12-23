import test from "node:test";
import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { withPreview } from "./support/preview-session.mjs";

const DASHBOARD_TAB = '[data-action="switch-tab"][data-tab="dashboard"]';
const ENV_CARD = "#envList [data-testid='env-card']";

const callCount = (session, method) =>
  session.evaluate(`window.__govardPreview.getCalls().filter(
    (c) => c.method === ${JSON.stringify(method)},
  ).length`);

// main.js's refreshDashboard also calls the metrics island's registered refresh
// function (SystemService.GetSystemMetrics), so it needs the same counter.
const systemMetricsCalls = (session) =>
  session.evaluate(`window.__govardPreview.getCalls().filter(
    (c) => c.method === "GetSystemMetrics",
  ).length`);

const quiet = (session, ms) => session.evaluate(`new Promise((r) => setTimeout(r, ${ms}))`);

/**
 * Installs the fixture and refreshes the dashboard.
 *
 * The list renders from the store, and the store is filled by the dashboard
 * fetch, so the fixture needs one refresh - which is the app's own control, the
 * same one the actions scenario uses.
 */
async function loadDashboardFixture(session) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(`document.querySelector("${ENV_CARD}") !== null`, true, {
    timeoutMs: 10000,
  });
}

test("the sidebar list, the hero and the dashboard cards render from the fixture", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  const viewport = { width: 1440, height: 900 };
  await session.send("Emulation.setDeviceMetricsOverride", {
    ...viewport,
    deviceScaleFactor: 1,
    mobile: false,
  });

  await loadDashboardFixture(session);

  // The island owns the list now, so nothing in it may carry the attribute
  // main.js's document-wide delegate resolves (D5).
  assert.equal(
    await session.evaluate(`document.querySelectorAll('#envList [data-action]').length`),
    0,
    "a migrated subtree must carry no data-action for main.js's delegate",
  );
  // Both environments reached the list, split by status.
  assert.equal(await session.evaluate(`document.querySelectorAll("#envList [data-testid='env-card']").length`), 2);
  assert.equal(
    await session.evaluate(`document.querySelector("#envList [data-testid='env-card'][data-env='second-project']").textContent.includes("Stopped")`),
    true,
    "the stopped environment keeps its status line",
  );

  // Selecting an environment still reaches the backend the way it did.
  const before = JSON.parse(await session.evaluate(`JSON.stringify(window.__govardPreview.getCalls())`)).length;
  await session.evaluate(`document.querySelector("#envList [data-testid='env-card']").click()`);
  await quiet(session, 800);
  const after = JSON.parse(await session.evaluate(`JSON.stringify(window.__govardPreview.getCalls())`)).length;
  assert.ok(after > before, "selecting an environment must still reach the backend");

  // The dashboard tab is rendered at boot and hidden by the global-services
  // switch, so prove the cards are mounted before asserting their contents.
  await session.evaluate(`document.querySelector('${DASHBOARD_TAB}').click()`);
  await session.waitFor(`document.getElementById("tab-dashboard").classList.contains("active")`, true);
  await session.waitFor(`document.querySelector("#activeServicesList [data-testid='service-card']") !== null`, true);
  // Only the two migrated subtrees are asserted: #tab-dashboard also holds the
  // Quick Actions grid, which belongs to another module and still routes
  // through the delegate, so a tab-wide count cannot be zero yet.
  for (const container of ["#activeServicesList", "#envVarsList"]) {
    assert.equal(
      await session.evaluate(`document.querySelectorAll('${container} [data-action]').length`),
      0,
      `${container} must carry no data-action for main.js's delegate`,
    );
  }
  assert.equal(
    await session.evaluate(`document.querySelectorAll("#activeServicesList [data-testid='service-card']").length`),
    2,
    "both services of the running environment render",
  );

  // The hero reads the same store: title, badge tone and the restart glyph.
  await session.waitFor(`document.getElementById("projectTitle").textContent`, "sample-project.test");
  assert.equal(await session.evaluate(`document.getElementById("projectStatusText").textContent`), "Running");
  assert.equal(
    await session.evaluate(`document.getElementById("projectStatusBadge").classList.contains("hidden")`),
    false,
    "a selected environment shows its status badge",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("heroRestartBtn").textContent.trim()`),
    "restart_altRestart",
  );
  assert.equal(await session.evaluate(`document.getElementById("heroStopBtn").disabled`), false);
  assert.equal(await session.evaluate(`document.getElementById("projectGitBranchText").textContent`), "main");
  assert.equal(await session.evaluate(`document.querySelectorAll("#projectTechnologies span").length > 0`), true);
  // The hero's project link is conditional on the URL the island computes from
  // the selected environment (ProjectHero.tsx). dashboard_core.test.mjs only
  // checks that the source contains the expressions, which an inverted
  // conditional would still satisfy, so assert the rendered state instead:
  // visible, carrying the URL localEnvironmentURL built from the fixture's
  // domain, and pointing at it.
  assert.equal(
    await session.evaluate(`document.getElementById("projectUrl").classList.contains("hidden")`),
    false,
    "the project link is visible when the selected environment has a URL",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("projectUrl").getAttribute("href")`),
    "https://sample-project.test",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("projectUrlText").textContent`),
    "https://sample-project.test",
  );
  assert.equal(
    await session.evaluate(`document.querySelectorAll("#envVarsList [data-testid='env-var-row']").length`),
    3,
    "the environment variables of the selected project render",
  );

  // Switching to the dashboard tab triggers a non-silent refresh, which shows
  // the sidebar's loading frame; wait for the list to come back so the capture
  // is the settled tab and not a skeleton mid-sync.
  await session.waitFor(`document.querySelector("${ENV_CARD}") !== null`, true, {
    timeoutMs: 10000,
  });

  const shot = await session.screenshot({ x: 0, y: 0, ...viewport });
  assert.ok(shot.length > 0, "the scenario captures the rendered dashboard");
  writeFileSync(join(tmpdir(), "dashboard-island.png"), shot);

  assert.deepEqual(session.consoleErrors, []);
});

test("light theme text, the file manager wording and inactive opacity", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await session.send("Emulation.setDeviceMetricsOverride", {
    width: 1200,
    height: 800,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await loadDashboardFixture(session);
  await session.evaluate(`document.querySelector('${DASHBOARD_TAB}').click()`);
  await session.waitFor(`document.getElementById("tab-dashboard").classList.contains("active")`, true);
  await session.evaluate(`document.documentElement.classList.remove("dark")`);
  await quiet(session, 600);

  assert.equal(
    await session.evaluate(`document.getElementById("tab-dashboard").textContent.includes("Show in file manager")`),
    true,
    "the file action uses the file-manager wording",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("tab-dashboard").textContent.includes("Show in Finder")`),
    false,
    "the Finder wording is gone",
  );

  const green = "rgb(4, 120, 87)";
  const colors = await session.evaluate(`JSON.stringify({
    tab: getComputedStyle(document.querySelector('[data-action="switch-tab"].active')).color,
    status: getComputedStyle(document.getElementById("status")).color,
    badge: getComputedStyle(document.getElementById("projectStatusBadge")).color,
  })`);
  const parsed = JSON.parse(colors);
  assert.equal(parsed.tab, green, "the active tab uses the dark green text token in light theme");
  assert.equal(parsed.status, green, "the status line uses the dark green text token in light theme");
  assert.equal(parsed.badge, green, "the status badge uses the dark green text token in light theme");

  await session.evaluate(`document.documentElement.classList.add("dark")`);
  await quiet(session, 600);
  const opacity = await session.evaluate(
    `Number(getComputedStyle(document.querySelector("#envList [data-testid='env-card'][data-env='second-project']")).opacity)`,
  );
  assert.ok(opacity >= 0.75, `inactive environment card stays readable in dark theme, opacity ${opacity}`);

  assert.deepEqual(session.consoleErrors, []);
});

// The logs controller and the footer refresh function are the two imperative
// APIs main.js itself calls from refreshDashboard. An island that unmounts has
// to hand its stub back, or that refresh runs a closure whose island is gone:
// the backend call still leaves the app, the answer just has nowhere to render.
// The interval assertions in the logs and metrics scenarios only cover the
// islands' own timers, not main.js's references to them.
test("a dashboard refresh after the islands unmount reaches their stubs", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await loadDashboardFixture(session);

  await session.evaluate(`window.__govardLogsIsland.unmount()`);
  await session.evaluate(`window.__govardMetricsIsland.unmount()`);
  // Let an in-flight poll land before the baseline is taken.
  await quiet(session, 1500);
  const logsBefore = await callCount(session, "GetLogsForService");
  const metricsBefore = await systemMetricsCalls(session);

  const dashboardsBefore = await callCount(session, "GetDashboard");
  await session.evaluate(`document.getElementById("refresh").click()`);
  // GetDashboard resolves before refreshDashboard calls either registered
  // function, so its arrival is the signal that the refresh is under way. The
  // expression is evaluated page-side on every poll, not interpolated once.
  await session.waitFor(
    `window.__govardPreview.getCalls().filter((c) => c.method === "GetDashboard").length > ${dashboardsBefore}`,
    true,
    { timeoutMs: 10000 },
  );
  await quiet(session, 800);

  assert.equal(
    await callCount(session, "GetLogsForService"),
    logsBefore,
    "refreshDashboard reached the unmounted logs island",
  );
  assert.equal(
    await systemMetricsCalls(session),
    metricsBefore,
    "refreshDashboard reached the unmounted metrics island",
  );

  assert.deepEqual(session.consoleErrors, []);
});

test("a service card's logs button opens that service's logs", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await loadDashboardFixture(session);

  const before = await callCount(session, "GetLogsForService");
  // The second card is php (nginx first), whose inferred target is "php".
  await session.evaluate(`document.querySelectorAll("#activeServicesList [data-testid='service-logs']")[1].click()`);
  await session.waitFor(`document.getElementById("tab-logs").classList.contains("active")`, true);
  await session.waitFor(
    `window.__govardPreview.getCalls().some((c) => c.method === "GetLogsForService")`,
    true,
  );
  const args = JSON.parse(
    await session.evaluate(`JSON.stringify(window.__govardPreview.getCalls()
      .filter((c) => c.method === "GetLogsForService")
      .map((c) => c.args))`),
  );
  assert.ok(args.length > before, "the card must load the service's logs");
  assert.deepEqual(args.at(-1).slice(0, 2), ["sample-project", "php"]);

  assert.deepEqual(session.consoleErrors, []);
});

test("secret env vars are masked and still copy their real value", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await loadDashboardFixture(session);
  await session.waitFor(
    `document.querySelectorAll("#envVarsList [data-testid='env-var-row']").length`,
    3,
    { timeoutMs: 10000 },
  );
  await session.evaluate(`document.querySelector('${DASHBOARD_TAB}').click()`);
  await session.waitFor(`document.getElementById("tab-dashboard").classList.contains("active")`, true);

  const keyRow = `[...document.querySelectorAll("#envVarsList [data-testid='env-var-row']")]
    .find((row) => row.textContent.includes("APP_KEY"))`;
  assert.equal(
    await session.evaluate(`(${keyRow}).textContent.includes(${JSON.stringify("\u2022".repeat(8))})`),
    true,
    "a secret env var shows eight bullets",
  );
  assert.equal(
    await session.evaluate(`document.getElementById("envVarsList").outerHTML.includes("base64-secret-value")`),
    false,
    "the real secret must never reach the DOM",
  );
  assert.equal(
    await session.evaluate(`document.querySelectorAll("#tab-dashboard [data-action='open-folder'], #tab-dashboard [data-action='open-ide'], #tab-dashboard [data-action='open-db-client'], #tab-dashboard [data-action='open-mail-client']").length`),
    4,
    "quick actions keep their four buttons",
  );

  await session.evaluate(`(() => {
    window.__copied = [];
    navigator.clipboard.writeText = (text) => {
      window.__copied.push(text);
      return Promise.resolve();
    };
  })()`);
  await session.evaluate(`(${keyRow}).click()`);
  await session.waitFor(
    `window.__copied && window.__copied.length === 1`,
    true,
  );
  assert.deepEqual(
    JSON.parse(await session.evaluate(`JSON.stringify(window.__copied)`)),
    ["base64-secret-value"],
    "clicking the row copies the real value",
  );
  assert.deepEqual(session.consoleErrors, []);
});

// Measured 2026-09-28 on a production build in WebKitGTK: main.js published the
// dashboard (and asked the list to leave its loading frame) at ~540 ms, while
// the island's registering effect ran at ~640 ms. The request landed on the
// no-op placeholder and the sidebar kept its skeleton after every boot. The
// debug build hides it because its logging slows the IPC round trip past
// React's commit, so this scenario forces the same order instead of racing it:
// the dashboard is published first, and only then does a list island mount.
test("a list island mounted after the dashboard was published shows the environments", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await loadDashboardFixture(session);

  await session.evaluate(`import("/preview/late-env-list-mount.js").then((m) => {
    window.__lateEnvList = m.mountLateEnvList("lateEnvList");
  })`);

  await session.waitFor(
    `document.querySelectorAll("#lateEnvList [data-testid='env-card']").length`,
    2,
    { timeoutMs: 5000 },
  );
  assert.equal(
    await session.evaluate(`document.querySelectorAll("#lateEnvList .skeleton").length`),
    0,
    "a list that mounts after the data arrived must not wait for a hide it already missed",
  );

  assert.deepEqual(session.consoleErrors, []);
});
