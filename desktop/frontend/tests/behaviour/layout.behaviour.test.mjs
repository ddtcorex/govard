import test from "node:test";
import assert from "node:assert/strict";
import { withPreview } from "./support/preview-session.mjs";

const VIEWPORTS = [
  { width: 1200, height: 800 },
  { width: 1440, height: 900 },
  { width: 1200, height: 640 },
];

const RUNNING_OP = {
  id: "tool:layout-1",
  project: "sample-project",
  kind: "tool",
  args: [],
  startedAt: "2026-01-01T00:00:00Z",
};

const HISTORY_RECORD = {
  id: "tool:history-1",
  project: "sample-project",
  kind: "tool",
  status: "done",
  message: "done",
  startedAt: "2026-01-01T00:00:00Z",
  durationMs: 12,
};

const EXTRA_FIXTURES = [
  {
    service: "OperationService",
    method: "ListOps",
    args: [],
    result: [RUNNING_OP],
  },
  {
    service: "OperationService",
    method: "ListHistory",
    args: [0],
    result: [HISTORY_RECORD],
  },
];

const LAST_ELEMENT = {
  dashboard: `(() => {
    const rows = document.querySelectorAll("#envVarsList [data-testid='env-var-row']");
    return rows.length ? rows[rows.length - 1] : null;
  })()`,
  remotes: `(() => {
    const cards = document.querySelectorAll("#remotesList [data-testid='remote-card']");
    return cards.length ? cards[cards.length - 1].querySelector("[data-testid='open-deploy']") : null;
  })()`,
  logs: `(() => {
    const island = document.getElementById("logsIsland");
    const controls = island
      ? [...island.querySelectorAll("button")].filter((el) => el.getClientRects().length > 0)
      : [];
    return controls.length ? controls[controls.length - 1] : null;
  })()`,
  deploy: `(() => {
    const buttons = [...document.querySelectorAll("#deploy button")].filter((el) => el.getClientRects().length > 0);
    return buttons.length ? buttons[buttons.length - 1] : null;
  })()`,
  operations: `(() => {
    const history = document.querySelector('[aria-label="Operation history"]');
    if (!history) return null;
    const items = history.querySelectorAll("li");
    return items.length ? items[items.length - 1] : history.lastElementChild;
  })()`,
  tools: `document.querySelector("[data-testid='tool-output-pane']")`,
  data: `(() => {
    const candidates = [...document.querySelectorAll("#tab-data [data-testid]")]
      .filter((el) => el.getClientRects().length > 0);
    return candidates.length ? candidates[candidates.length - 1] : null;
  })()`,
  "global-services": `document.querySelector("[data-testid='audit-panel']")`,
};

const TABS = [
  {
    id: "dashboard",
    fixture: "dashboard",
    ready: `document.querySelector("#envVarsList [data-testid='env-var-row']") !== null`,
  },
  {
    id: "remotes",
    fixture: "remotes",
    ready: `document.querySelector("#remotesList [data-testid='remote-card']") !== null`,
  },
  {
    id: "logs",
    fixture: "logs",
    ready: `document.getElementById("logOutput") !== null && document.getElementById("logOutput").textContent.trim() !== ""`,
  },
  {
    id: "deploy",
    fixture: "deploy",
    ready: `(() => {
      const picker = document.querySelector("[data-testid='deploy-remote-picker']");
      return picker !== null && picker.options.length > 0;
    })()`,
  },
  {
    id: "operations",
    fixture: "dashboard",
    ready: `document.getElementById("tab-operations").textContent.includes("tool:history-1")`,
  },
  {
    id: "tools",
    fixture: "dashboard",
    ready: `document.querySelector("[data-testid='tool-palette']") !== null`,
  },
  {
    id: "data",
    fixture: "data",
    ready: `document.querySelector("[data-testid='db-info']") !== null`,
  },
  {
    id: "global-services",
    fixture: "global-services",
    ready: `document.querySelector("#globalServicesList [data-testid='global-service-card']") !== null`,
  },
];

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function showTab(session, tab) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures(${JSON.stringify(tab.fixture)})`);
  await session.evaluate(
    `window.__govardPreview.appendFixtures(${JSON.stringify(EXTRA_FIXTURES)})`,
  );
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.evaluate(
    `window.__govardPreview.pushEvent("operations:changed", { running: 1 })`,
  );
  if (tab.id === "global-services") {
    await session.waitFor(
      `document.querySelector("[data-testid='global-services-row']") !== null`,
      true,
      { timeoutMs: 10000 },
    );
    await session.evaluate(`document.querySelector("[data-testid='global-services-row']").click()`);
  } else {
    await session.waitFor(
      `document.querySelector('[data-action="switch-tab"][data-tab="${tab.id}"]') !== null`,
      true,
      { timeoutMs: 10000 },
    );
    await session.evaluate(
      `document.querySelector('[data-action="switch-tab"][data-tab="${tab.id}"]').click()`,
    );
  }
  await session.waitFor(
    `document.getElementById("tab-${tab.id}").classList.contains("active")`,
    true,
    { timeoutMs: 10000 },
  );
  await session.waitFor(tab.ready, true, { timeoutMs: 15000 });
  await session.waitFor(
    `document.querySelector('[data-testid="operations-count"]').textContent`,
    "1",
    { timeoutMs: 5000 },
  );
  await session.evaluate(`document.getElementById("unifiedScrollContainer").scrollTop = 0`);
  await sleep(100);
}

const CONTAINER_CHECKS = [
  "#projectHero",
  "#tabsHeader",
  "#remotes",
  "#globalHealthIsland",
];

function checkWrapping() {
  const containers = ["#projectHero", "#tabsHeader", "#remotes", "#globalHealthIsland"];
  const failures = [];
  for (const selector of containers) {
    const container = document.querySelector(selector);
    if (!container) continue;
    const buttons = [...container.querySelectorAll("button, a[data-action='switch-tab']")]
      .filter((el) => el.getClientRects().length > 0);
    for (const button of buttons) {
      const walker = document.createTreeWalker(button, NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const text = node.textContent.replace(/\s+/g, " ").trim();
        if (!text) continue;
        const range = document.createRange();
        range.selectNodeContents(node);
        const tops = new Set(
          [...range.getClientRects()].map((rect) => Math.round(rect.top)),
        );
        if (tops.size > 1) {
          failures.push(`${selector}: wrapped label "${text}"`);
        }
      }
    }
  }
  return failures;
}

function checkOverlap() {
  const containers = ["#projectHero", "#tabsHeader", "#remotes", "#globalHealthIsland"];
  const failures = [];
  for (const selector of containers) {
    const container = document.querySelector(selector);
    if (!container) continue;
    const buttons = [...container.querySelectorAll("button, a[data-action='switch-tab']")]
      .filter((el) => el.getClientRects().length > 0)
      .map((el) => ({ el, rect: el.getBoundingClientRect() }));
    for (let i = 0; i < buttons.length; i += 1) {
      for (let j = i + 1; j < buttons.length; j += 1) {
        const a = buttons[i].rect;
        const b = buttons[j].rect;
        const intersects =
          a.left < b.right - 1 &&
          b.left < a.right - 1 &&
          a.top < b.bottom - 1 &&
          b.top < a.bottom - 1;
        if (intersects) {
          const label = (el) =>
            (el.textContent || el.getAttribute("aria-label") || el.dataset.testid || "").trim().slice(0, 30);
          failures.push(
            `${selector}: "${label(buttons[i].el)}" overlaps "${label(buttons[j].el)}"`,
          );
        }
      }
    }
  }
  return failures;
}

test("every tab fits without overflow, wrapped labels or overlapping controls", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  const failures = [];
  for (const viewport of VIEWPORTS) {
    await session.send("Emulation.setDeviceMetricsOverride", {
      ...viewport,
      deviceScaleFactor: 1,
      mobile: false,
    });
    for (const tab of TABS) {
      await showTab(session, tab);
      const label = `${tab.id}@${viewport.width}x${viewport.height}`;

      const overflow = await session.evaluate(`(() => {
        const c = document.getElementById("unifiedScrollContainer");
        return {
          doc: document.documentElement.scrollWidth > window.innerWidth,
          container: c.scrollWidth > c.clientWidth,
          docWidth: document.documentElement.scrollWidth,
          containerWidth: c.scrollWidth,
        };
      })()`);
      if (overflow.doc) {
        failures.push(`${label}: document horizontally overflows (${overflow.docWidth} > ${viewport.width})`);
      }
      if (overflow.container) {
        failures.push(`${label}: scroll container horizontally overflows (${overflow.containerWidth})`);
      }

      for (const failure of await session.evaluate(`(${checkWrapping.toString()})()`)) {
        failures.push(`${label}: ${failure}`);
      }
      for (const failure of await session.evaluate(`(${checkOverlap.toString()})()`)) {
        failures.push(`${label}: ${failure}`);
      }

      await session.evaluate(`(() => {
        const c = document.getElementById("unifiedScrollContainer");
        c.scrollTo({ top: c.scrollHeight, behavior: "instant" });
      })()`);
      await sleep(120);
      const reach = await session.evaluate(`(() => {
        const c = document.getElementById("unifiedScrollContainer");
        const el = ${LAST_ELEMENT[tab.id]};
        if (!el) return { found: false };
        const cr = c.getBoundingClientRect();
        const er = el.getBoundingClientRect();
        return {
          found: true,
          inside:
            er.top >= cr.top - 1 &&
            er.bottom <= cr.bottom + 1 &&
            er.left >= cr.left - 1 &&
            er.right <= cr.right + 1,
          top: er.top,
          bottom: er.bottom,
          containerTop: cr.top,
          containerBottom: cr.bottom,
        };
      })()`);
      if (!reach.found) {
        failures.push(`${label}: representative last element not found`);
      } else if (!reach.inside) {
        failures.push(
          `${label}: last element is clipped (${reach.top}-${reach.bottom} vs ${reach.containerTop}-${reach.containerBottom})`,
        );
      }
    }
  }

  assert.equal(failures.length, 0, `layout failures:\n${failures.join("\n")}`);
  assert.deepEqual(session.consoleErrors, []);
});

test("the hero title truncates and its buttons stay whole with a long project name", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  await session.send("Emulation.setDeviceMetricsOverride", {
    width: 1200,
    height: 640,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures("dashboard-long-name")`);
  await session.evaluate(`document.getElementById("refresh").click()`);
  await session.waitFor(
    `document.querySelector("#envList [data-testid='env-card']") !== null`,
    true,
    { timeoutMs: 10000 },
  );
  await session.evaluate(
    `document.querySelector('[data-action="switch-tab"][data-tab="dashboard"]').click()`,
  );
  await session.waitFor(`document.getElementById("tab-dashboard").classList.contains("active")`, true);
  await session.waitFor(
    `document.getElementById("projectTitle").textContent.startsWith("sample-project-with-a-very-long-name")`,
    true,
    { timeoutMs: 10000 },
  );
  await sleep(100);

  const title = await session.evaluate(`(() => {
    const el = document.getElementById("projectTitle");
    const style = getComputedStyle(el);
    return {
      truncates: el.scrollWidth > el.clientWidth && style.textOverflow === "ellipsis",
      title: el.title,
      overflow: el.scrollWidth > window.innerWidth,
    };
  })()`);
  assert.equal(title.truncates, true, "the hero title truncates instead of pushing the buttons");
  assert.ok(title.title.startsWith("sample-project-with-a-very-long-name"), "the tooltip keeps the full title");

  const wrapping = await session.evaluate(`(${checkWrapping.toString()})()`);
  assert.deepEqual(wrapping, [], "no hero button label wraps");
  const overlap = await session.evaluate(`(${checkOverlap.toString()})()`);
  assert.deepEqual(overlap, [], "no hero controls overlap");
  assert.equal(
    await session.evaluate(`document.documentElement.scrollWidth <= window.innerWidth`),
    true,
    "the long name causes no horizontal overflow",
  );
  assert.deepEqual(session.consoleErrors, []);
});

test("a toast leaves the sidebar controls clickable", async (t) => {
  const session = await withPreview(t);
  if (!session) return;

  for (const viewport of VIEWPORTS) {
    await session.send("Emulation.setDeviceMetricsOverride", {
      ...viewport,
      deviceScaleFactor: 1,
      mobile: false,
    });
    const covered = await session.evaluate(`(() => {
      const sidebar = document.querySelector("aside").getBoundingClientRect();
      const toasts = document.getElementById("toastContainer").getBoundingClientRect();
      return toasts.left < sidebar.right || toasts.right > window.innerWidth;
    })()`);
    assert.equal(covered, false, `toasts stay beside the sidebar at ${viewport.width}x${viewport.height}`);
  }
});

test("the tab strip border follows the theme", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await session.evaluate(`document.documentElement.classList.remove("dark")`);
  await showTab(session, TABS[0]);
  const [strip, token] = await session.evaluate(`(() => {
    const probe = document.body.appendChild(document.createElement("i"));
    probe.style.color = "var(--border-primary)";
    const token = getComputedStyle(probe).color;
    probe.remove();
    return [getComputedStyle(document.getElementById("tabsHeader")).borderBottomColor, token];
  })()`);
  assert.equal(strip, token);
});
