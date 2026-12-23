import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

import {
  localEnvironmentURL,
  normalizeDashboardPayload,
  serviceTargets,
} from "../modules/dashboard.js";
import { frontendPath } from "./support/paths.mjs";

test("normalizeDashboardPayload maps core values", () => {
  const value = normalizeDashboardPayload({
    ActiveEnvironments: 2,
    RunningServices: 9,
    QueuedTasks: 1,
    ActiveSummary: "demo",
    Environments: [{ Name: "demo.test" }],
    Warnings: ["warn"],
  });

  assert.equal(value.active, 2);
  assert.equal(value.services, 9);
  assert.equal(value.queued, 1);
  assert.equal(value.activeSummary, "demo");
  assert.equal(value.environments.length, 1);
  assert.equal(value.warnings.length, 1);
});

test("normalizeDashboardPayload uses safe defaults", () => {
  const value = normalizeDashboardPayload({});
  assert.equal(value.active, 0);
  assert.equal(value.services, 0);
  assert.equal(value.queued, 0);
  assert.deepEqual(value.environments, []);
  assert.deepEqual(value.warnings, []);
});

test("serviceTargets prefers env services over stale serviceTargets payload", () => {
  const value = serviceTargets({
    ServiceTargets: ["web", "php", "db", "redis", "rabbitmq"],
    Services: [
      { Name: "Nginx", Target: "web" },
      { Name: "PHP", Target: "php" },
      { Name: "MariaDB", Target: "db" },
      { Name: "Redis", Target: "redis" },
    ],
  });

  assert.deepEqual(value, ["web", "php", "db", "redis"]);
});

test("serviceTargets infers common targets when target field is missing", () => {
  const value = serviceTargets({
    Services: [{ Name: "Nginx" }, { Name: "PHP" }, { Name: "MariaDB" }],
  });

  assert.deepEqual(value, ["web", "php", "db"]);
});

test("core layout excludes removed heavyweight sections", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  for (const id of [
    "operations",
    "onboardingChecks",
    "workflowSync",
    "activityList",
  ]) {
    assert.equal(
      html.includes(`id="${id}"`),
      false,
      `expected removed section ${id}`,
    );
  }
});

test("quick actions exposes desktop action contracts", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  for (const action of ["open-folder", "open-ide", "open-db-client"]) {
    assert.equal(
      html.includes(`data-action="${action}"`),
      true,
      `missing quick action ${action}`,
    );
  }
  assert.equal(
    html.includes('data-action="open-mail-client"'),
    true,
    "quick action open-mail-client should be present",
  );
});

test("project management workspace keeps core IDs for controllers", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  assert.equal(
    html.includes('id="envList"'),
    true,
    "missing environment list container",
  );
  assert.equal(
    html.includes('id="metricsList"'),
    false,
    "metrics list container should be removed from dashboard tab",
  );
  assert.equal(
    html.includes('id="onboardingModalMount"'),
    true,
    "missing onboarding mount point",
  );
  assert.equal(
    html.includes('data-action="open-onboarding"'),
    true,
    "missing onboarding open action",
  );
  assert.equal(
    html.includes("Edit .env"),
    false,
    "legacy Edit .env action should not be rendered",
  );
});

test("sidebar mode switch drives global services panel on the right", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  // The sidebar list moved into an island, so its rows are asserted there; the
  // shell containers it switches between stay in the static markup.
  const island = await readFile(
    frontendPath("islands/EnvironmentList.tsx"),
    "utf8",
  );
  for (const id of [
    "tab-global-services",
    "globalServicesList",
    "sidebarPanel-environments",
  ]) {
    assert.equal(html.includes(`id="${id}"`), true, `missing ${id}`);
  }
  // The log pane's own ids live in its island now, alongside the card list's.
  const logPane = await readFile(
    frontendPath("islands/GlobalLogsPanel.tsx"),
    "utf8",
  );
  assert.equal(
    logPane.includes('id="globalLogOutput"'),
    true,
    "missing globalLogOutput in the log pane island",
  );
  assert.equal(
    html.includes('id="sidebarPanel-global-services"'),
    false,
    "legacy sidebar global services panel should be removed",
  );
  assert.equal(
    island.includes('data-testid="global-services-row"'),
    true,
    "missing global services sidebar row",
  );
  assert.equal(
    island.includes('"Active Environments"'),
    true,
    "missing active environments section",
  );
  assert.equal(
    island.includes('"Inactive Environments"'),
    true,
    "missing inactive environments section",
  );
  assert.equal(
    island.includes("onSwitchSidebarMode"),
    true,
    "missing sidebar mode switch action",
  );
});
test("inactive environments label uses the same primary styling as active environments", async () => {
  // The list is an island now, so the label contract is asserted on its source:
  // both group headers share one tone class, and the inactive group keeps its
  // extra top margin.
  const island = await readFile(
    frontendPath("islands/EnvironmentList.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("text-primary uppercase tracking-[0.12em]"),
    true,
    "group labels should reuse the primary header styling",
  );
  assert.equal(
    island.includes('mt="mt-8"'),
    true,
    "the inactive group should keep its top margin",
  );
  assert.equal(
    island.includes('title="Active Environments"') &&
      island.includes('title="Inactive Environments"'),
    true,
    "both groups should render through the same component",
  );
});
test("footer exposes system metrics refresh control", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  const island = await readFile(
    frontendPath("islands/MetricsFooter.tsx"),
    "utf8",
  );
  assert.equal(
    html.includes('id="metricsIsland"'),
    true,
    "missing metrics island container in footer",
  );
  assert.equal(
    island.includes('data-testid="refresh-metrics"'),
    true,
    "missing refresh-metrics control in the metrics island",
  );
  assert.equal(
    island.includes('id="footerCPU"'),
    true,
    "missing footer CPU metric field",
  );
  assert.equal(
    island.includes('id="footerMemory"'),
    true,
    "missing footer memory metric field",
  );
});

test("logs section exposes filtering and streaming controls", async () => {
  const html = await readFile(
    frontendPath("index.html"),
    "utf8",
  );
  // The tab's markup moved into a React island, so its controls are asserted on
  // the island and by data-testid: the [data-action] routing the global
  // delegate used is gone (spec D5).
  const island = await readFile(
    frontendPath("islands/LogsTab.tsx"),
    "utf8",
  );

  assert.equal(html.includes('id="tab-logs"'), true, "missing logs tab");
  assert.equal(
    html.includes('id="logsIsland"'),
    true,
    "missing logs island container",
  );
  assert.equal(
    island.includes("logServiceSelector"),
    true,
    "missing log service selector",
  );
  assert.equal(
    island.includes('data-testid="refresh-logs"'),
    true,
    "missing refresh logs control",
  );
  assert.equal(
    island.includes('data-testid="download-logs"'),
    true,
    "missing download logs control",
  );
  assert.equal(
    island.includes('data-testid="toggle-live"'),
    true,
    "missing toggle live control",
  );
  assert.equal(
    /data-action\s*=/.test(island),
    false,
    "the migrated subtree must carry no data-action for main.js's delegate",
  );
});

test("active services cards expose service actions and always-visible controls", async () => {
  const island = await readFile(
    frontendPath("islands/ActiveServices.tsx"),
    "utf8",
  );

  assert.equal(
    island.includes('data-testid="service-logs"'),
    true,
    "missing service logs control",
  );
  assert.equal(
    island.includes('data-testid="service-terminal"'),
    true,
    "missing service terminal control",
  );
  assert.equal(
    island.includes("group-hover:opacity-100"),
    false,
    "service controls should not depend on hover visibility",
  );
});
test("project hero uses Start action when environment is not running", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes('isStopped ? "env-start" : "env-restart"'),
    true,
    "project hero should switch restart action to env-start when stopped",
  );
  assert.equal(
    island.includes('isStopped ? "play_arrow" : "restart_alt"'),
    true,
    "project hero should use play icon for stopped environments",
  );
  assert.equal(
    island.includes('data-testid="hero-pull"') && island.includes("data-env={project}"),
    true,
    "project hero should bind the pull action to the selected environment",
  );
});
test("project hero exposes pull button contract", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(island.includes('id="heroPullBtn"'), true, "missing hero pull button");
  assert.equal(
    island.includes('onAction("env-pull", project)'),
    true,
    "hero pull button should trigger env-pull action",
  );
  assert.equal(island.includes('id="projectUrl"'), true, "missing project URL link");
  assert.equal(
    island.includes(
      "mb-2 text-emerald-700 dark:text-primary hover:text-emerald-800 dark:hover:text-primary/80 transition-colors text-sm font-bold flex items-center gap-1 leading-none",
    ),
    true,
    "project URL link should keep bottom spacing before technology badges",
  );
});
test("localEnvironmentURL resolves local domain to HTTPS URL", () => {
  const url = localEnvironmentURL({
    Domain: "sample-project.test",
  });
  assert.equal(url, "https://sample-project.test");
});

test("the hero hides the project URL link when the environment has no URL", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("localEnvironmentURL(env)"),
    true,
    "the hero should resolve the local URL from the environment",
  );
  assert.equal(
    island.includes('href={url || "#"}'),
    true,
    "the URL link should fall back to a dead href when the environment has none",
  );
  assert.equal(
    island.includes('${url ? "" : " hidden"}'),
    true,
    "the URL link should only be hidden when there is no URL",
  );
});


test("isStoppedStatus keeps Stop enabled for degraded and syncing", async () => {
  const { isStoppedStatus } = await import(
    "../modules/dashboard.js"
  );
  for (const status of ["stopped", ""]) {
    assert.equal(isStoppedStatus(status), true, `${status || '""'} must offer Start`);
  }
  for (const status of ["running", "warning", "degraded", "syncing"]) {
    assert.equal(
      isStoppedStatus(status),
      false,
      `${status} must keep Stop enabled and offer Restart, not Start`,
    );
  }
});
test("project hero tones match the dashboard palette per status", async () => {
  const { statusTone, dotTone } = await import(
    "../modules/dashboard.js"
  );
  assert.equal(statusTone("running"), "bg-primary/10 border-primary/30 text-primary");
  assert.equal(statusTone("healthy"), "bg-primary/10 border-primary/30 text-primary");
  assert.equal(statusTone("up"), "bg-primary/10 border-primary/30 text-primary");
  assert.equal(statusTone("syncing"), "bg-blue-400/20 border-blue-400/30 text-blue-800 dark:text-blue-400");
  assert.equal(statusTone("starting"), "bg-blue-400/20 border-blue-400/30 text-blue-800 dark:text-blue-400");
  assert.equal(statusTone("restarting"), "bg-blue-400/20 border-blue-400/30 text-blue-800 dark:text-blue-400");
  assert.equal(statusTone("booting"), "bg-blue-400/20 border-blue-400/30 text-blue-800 dark:text-blue-400");
  assert.equal(statusTone("warning"), "bg-amber-500/20 border-amber-500/30 text-amber-800 dark:text-amber-400");
  assert.equal(statusTone("degraded"), "bg-amber-500/20 border-amber-500/30 text-amber-800 dark:text-amber-400");
  assert.equal(dotTone("running").includes("bg-primary"), true);
  assert.equal(dotTone("syncing"), "bg-blue-400");
  assert.equal(dotTone("degraded"), "bg-amber-500");
});
test("project hero pauses environment actions while syncing", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("isSyncing"),
    true,
    "project hero should track the syncing state",
  );
  assert.equal(
    island.includes("Sync in progress"),
    true,
    "project hero should explain why actions are paused during sync",
  );
});

test("classifyEnvironmentStatus labels a syncing environment as syncing", async () => {
  const { classifyEnvironmentStatus } = await import(
    "../modules/dashboard.js"
  );
  assert.equal(
    classifyEnvironmentStatus({ Status: "syncing" }).detailText,
    "Syncing...",
  );
  assert.equal(
    classifyEnvironmentStatus({ Status: "syncing" }).active,
    true,
  );
});

test("refreshDashboard never falls back to fake projects", async () => {
  const main = await readFile(
    frontendPath("main.js"),
    "utf8",
  );
  assert.equal(
    main.includes("safeDashboard"),
    false,
    "the fake safeDashboard fallback must be deleted: a failed render must never show actionable fake projects",
  );
  for (const fake of ["Project Alpha", "Project Beta", "Project Gamma"]) {
    assert.equal(
      main.includes(fake),
      false,
      `fake project ${fake} must not ship in the dashboard path`,
    );
  }
});

test("refreshDashboard records a bridge failure as dashboard state", async () => {
  // The orchestration lives in modules/dashboard-refresh.js; the runtime
  // proof is dashboard_refresh_core.test.mjs. This pins the shape.
  const module = await readFile(
    frontendPath("modules/dashboard-refresh.js"),
    "utf8",
  );
  assert.equal(
    module.includes("dashboardError"),
    true,
    "a failed dashboard fetch must publish dashboardError to the store for the offline state",
  );
});

test("refreshDashboard refreshes panels concurrently and survives one panel failing", async () => {
  // The orchestration lives in modules/dashboard-refresh.js (main.js only
  // wires it); the runtime proof is dashboard_refresh_core.test.mjs, which
  // drives it with deferred promises. This pins the shape where it lives.
  const module = await readFile(
    frontendPath("modules/dashboard-refresh.js"),
    "utf8",
  );
  assert.equal(
    module.includes("Promise.allSettled"),
    true,
    "panel refreshes must go through Promise.allSettled so one failing panel leaves the others rendered",
  );
  for (const panel of [
    "refreshMetrics",
    "refreshRemotes",
    "refreshGlobalServices",
    "refreshLogs",
    "loadFooterVersion",
  ]) {
    assert.equal(
      module.includes(panel),
      true,
      `expected concurrent panel refresh to include ${panel}`,
    );
  }
  const main = await readFile(
    frontendPath("main.js"),
    "utf8",
  );
  assert.equal(
    main.includes("createDashboardRefresher"),
    true,
    "main.js must wire the shared refresh orchestration",
  );
});

test("store declares dashboard honesty fields", async () => {
  const source = await readFile(
    frontendPath("state/store.js"),
    "utf8",
  );
  assert.equal(
    source.includes("dashboardError"),
    true,
    "store must declare dashboardError for the offline state",
  );
  assert.equal(
    source.includes("lastRefreshed"),
    true,
    "store must declare lastRefreshed for the footer timestamp",
  );
  const { getState } = await import("../state/store.js");
  assert.ok("dashboardError" in getState(), "dashboardError missing at runtime");
  assert.ok("lastRefreshed" in getState(), "lastRefreshed missing at runtime");
});

test("project hero renders an offline state with its own Retry control", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("dashboardError"),
    true,
    "the hero must read the dashboard error for its offline state",
  );
  assert.equal(
    island.includes('data-testid="dashboard-retry"'),
    true,
    "the offline state needs its own Retry control",
  );
  assert.equal(
    island.includes("onRetry"),
    true,
    "the hero must take an onRetry callback wired to refreshDashboard",
  );
});

test("project hero empty state invites onboarding", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("onOpenOnboarding"),
    true,
    "the empty state must offer a CTA into onboarding",
  );
  const main = await readFile(
    frontendPath("main.js"),
    "utf8",
  );
  assert.equal(
    main.includes("onRetry") && main.includes("onOpenOnboarding"),
    true,
    "main.js must wire the hero Retry and onboarding CTA",
  );
});

test("environment list renders offline and empty states with Retry and onboarding CTA", async () => {
  const island = await readFile(
    frontendPath("islands/EnvironmentList.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("dashboardError"),
    true,
    "the list must read the dashboard error for its offline state",
  );
  assert.equal(
    island.includes('data-testid="env-list-retry"'),
    true,
    "the list offline state needs its own Retry control",
  );
  assert.equal(
    island.includes("onOpenOnboarding"),
    true,
    "the list empty state must offer a CTA into onboarding",
  );
});

test("footer shows the last dashboard refresh time", async () => {
  const island = await readFile(
    frontendPath("islands/MetricsFooter.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("lastRefreshed"),
    true,
    "the footer island must render the lastRefreshed timestamp",
  );
  assert.equal(
    island.includes('data-testid="last-refreshed"'),
    true,
    "the refresh timestamp needs a stable test hook",
  );
});
test("classifyEnvironmentStatus marks a partial environment as degraded", async () => {
  const { classifyEnvironmentStatus } = await import(
    "../modules/dashboard.js"
  );
  const meta = classifyEnvironmentStatus({ Status: "degraded" });
  assert.equal(meta.active, true);
  assert.equal(meta.detailText, "Degraded");
});

test("env var masking hides secret values and URL passwords", async () => {
  const { isSecretEnvKey, maskEnvVarValue } = await import(
    "../modules/dashboard.js"
  );
  assert.equal(typeof isSecretEnvKey, "function", "isSecretEnvKey must be exported");
  assert.equal(typeof maskEnvVarValue, "function", "maskEnvVarValue must be exported");
  for (const key of ["APP_KEY", "DB_PASSWORD", "API_TOKEN", "CLIENT_SECRET"]) {
    assert.equal(isSecretEnvKey(key), true, `${key} is a secret key`);
  }
  for (const key of ["APP_ENV", "DB_HOST"]) {
    assert.equal(isSecretEnvKey(key), false, `${key} is not a secret key`);
  }
  assert.equal(
    maskEnvVarValue("DATABASE_URL", "mysql://app:pw@db:3306/app"),
    "mysql://app:****@db:3306/app",
  );
  assert.equal(
    maskEnvVarValue("REDIS_URLS", "redis://:pw1@a:6379,redis://:pw2@b:6379"),
    "redis://:****@a:6379,redis://:****@b:6379",
    "every URL in a list is masked",
  );
  assert.equal(maskEnvVarValue("APP_KEY", ""), "", "an empty secret stays empty");
  assert.equal(maskEnvVarValue("APP_KEY", "abc"), "\u2022".repeat(8));
  assert.equal(maskEnvVarValue("APP_ENV", "local"), "local");
});

test("store declares project-scoped busy env state", async () => {
  const { getState } = await import("../state/store.js");
  assert.ok("busyEnvs" in getState(), "busyEnvs missing at runtime");
});

test("env lock surfaces into the store for visible busy states", async () => {
  const ops = await import("../modules/operations.js");
  const { getState } = await import("../state/store.js");
  const token = ops.beginOperation("env:busy-probe", "env-start");
  try {
    assert.ok(token, "expected the env lock to be acquired");
    assert.equal(
      getState().busyEnvs?.["busy-probe"],
      "env-start",
      "holding env:busy-probe must publish busyEnvs[busy-probe] for the hero and sidebar",
    );
  } finally {
    ops.endOperation(token);
  }
  assert.equal(
    getState().busyEnvs?.["busy-probe"],
    undefined,
    "releasing the env lock must clear busyEnvs[busy-probe]",
  );
});

test("envActionProgressLabel maps each running env action", async () => {
  const { envActionProgressLabel } = await import("../modules/operations.js");
  const cases = [
    ["env-start", "Starting..."],
    ["env-restart", "Restarting..."],
    ["env-stop", "Stopping..."],
    ["env-pull", "Pulling images..."],
    ["env-delete", "Deleting..."],
    ["", ""],
    ["env:unknown", ""],
    ["other", ""],
  ];
  for (const [input, expected] of cases) {
    assert.equal(
      envActionProgressLabel(input),
      expected,
      `envActionProgressLabel(${JSON.stringify(input)})`,
    );
  }
});

test("project hero scopes progress to the action that started it", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("envActionProgressLabel"),
    true,
    "the hero uses the shared progress labels",
  );
  for (const label of ["env-restart", "env-start", "env-stop", "env-pull", "env-delete"]) {
    assert.equal(
      island.includes(`busyLabel === "${label}"`),
      true,
      `the hero must gate progress on busyLabel === "${label}"`,
    );
  }
  assert.equal(
    island.includes("${restartLabel}..."),
    false,
    "the old always-spinning restart label is gone",
  );
  const moreStart = island.indexOf('data-testid="hero-more"');
  assert.ok(moreStart > 0, "the hero renders the more menu button");
  const moreButton = island.slice(
    island.lastIndexOf("<button", moreStart),
    island.indexOf("</button>", moreStart),
  );
  assert.equal(
    moreButton.includes("aria-disabled"),
    true,
    "the more menu button uses aria-disabled while locked",
  );
  assert.equal(
    /\sdisabled=/.test(moreButton),
    false,
    "the more menu button is never actually disabled, so it can keep focus",
  );
});

test("project hero disables actions with a spinner while its env is busy", async () => {
  const island = await readFile(
    frontendPath("islands/ProjectHero.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("busyEnvs"),
    true,
    "the hero must read the project-scoped busy state from the store",
  );
  assert.equal(
    island.includes("isEnvBusy"),
    true,
    "the hero must derive a per-project busy flag",
  );
  assert.equal(
    island.includes("animate-spin"),
    true,
    "the busy hero must show a spinner, not just a dimmed button",
  );
});

test("sidebar row disables with a spinner while its env is busy", async () => {
  const island = await readFile(
    frontendPath("islands/EnvironmentList.tsx"),
    "utf8",
  );
  assert.equal(
    island.includes("busyEnvs"),
    true,
    "the sidebar must read the project-scoped busy state from the store",
  );
  assert.equal(
    island.includes("animate-spin"),
    true,
    "the busy sidebar row must show a spinner",
  );
  assert.equal(
    island.includes("disabled"),
    true,
    "the busy sidebar row must be visibly disabled so double-click is impossible",
  );
});

test("statusGroup is the single source behind every tone helper", async () => {
  const { statusGroup } = await import(
    "../modules/dashboard.js"
  );
  assert.equal(typeof statusGroup, "function", "statusGroup must be exported");
  const cases = [
    ["running", "healthy"],
    ["healthy", "healthy"],
    ["up", "healthy"],
    ["syncing", "transition"],
    ["starting", "transition"],
    ["restarting", "transition"],
    ["booting", "transition"],
    ["warning", "warn"],
    ["degraded", "warn"],
    ["stopped", "stopped"],
    ["", "stopped"],
    ["bogus", "stopped"],
  ];
  for (const [status, want] of cases) {
    assert.equal(statusGroup(status), want, `statusGroup(${JSON.stringify(status)})`);
  }
});

test("tone helpers normalize mixed-case statuses", async () => {
  const { statusTone, dotTone, statusGroup } = await import(
    "../modules/dashboard.js"
  );
  assert.equal(statusGroup("Warning"), "warn");
  assert.equal(
    statusTone("Running"),
    "bg-primary/10 border-primary/30 text-primary",
    "hero badge must not go gray on a cased status",
  );
  assert.equal(
    statusTone("SYNCING"),
    "bg-blue-400/20 border-blue-400/30 text-blue-800 dark:text-blue-400",
  );
  assert.ok(
    dotTone("Degraded").includes("bg-amber-500"),
    "dot must not go gray on a cased status",
  );
});
