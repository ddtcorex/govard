import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { withPreview } from "./support/preview-session.mjs";
import {
  composite,
  contrastRatio,
  parseColor,
} from "../support/contrast.mjs";
import { frontendPath } from "../support/paths.mjs";

const VIEWPORT = { width: 1200, height: 800 };
const MIN_CONTRAST = 4.5;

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
    ready: `document.getElementById("tab-operations").textContent.includes("No running operations")`,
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

async function setTheme(session, theme) {
  const dark = theme === "dark";
  await session.evaluate(`document.documentElement.classList.toggle("dark", ${dark})`);
  // Let the 300ms colour transitions finish before reading computed colours.
  await sleep(500);
}

/**
 * Runs in the page. Converts every computed colour through a 1x1 canvas
 * because this stylesheet computes colours as oklch(...), and returns one
 * entry per visible element that owns a text node.
 */
function scanTextColors(root) {
  const canvas = document.createElement("canvas");
  canvas.width = 1;
  canvas.height = 1;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  const colorCache = new Map();
  const toRgba = (value) => {
    if (colorCache.has(value)) return colorCache.get(value);
    ctx.clearRect(0, 0, 1, 1);
    ctx.fillStyle = "#000000";
    ctx.fillStyle = value;
    ctx.fillRect(0, 0, 1, 1);
    const data = ctx.getImageData(0, 0, 1, 1).data;
    const out = {
      alpha: data[3] / 255,
      text: `rgba(${data[0]}, ${data[1]}, ${data[2]}, ${(data[3] / 255).toFixed(3)})`,
    };
    colorCache.set(value, out);
    return out;
  };
  const styleCache = new Map();
  const styleOf = (el) => {
    if (!styleCache.has(el)) styleCache.set(el, getComputedStyle(el));
    return styleCache.get(el);
  };
  const results = [];
  for (const el of document.querySelectorAll(`${root} *`)) {
    if (el.closest(".material-symbols-outlined")) continue;
    if (el.closest("script, style, noscript, template")) continue;
    if (el.closest(":disabled")) continue;
    // Gradients count as transparent, which only this opaque one breaks.
    if (el.closest("#userAvatar")) continue;
    const style = styleOf(el);
    if (
      style.display === "none" ||
      style.visibility === "hidden" ||
      style.visibility === "collapse"
    ) {
      continue;
    }
    if (el.getClientRects().length === 0) continue;
    let text = "";
    for (const node of el.childNodes) {
      if (node.nodeType === Node.TEXT_NODE) text += node.textContent;
    }
    text = text.replace(/\s+/g, " ").trim();
    if (!text) continue;

    let opacity = 1;
    let cur = el;
    while (cur) {
      const value = Number(styleOf(cur).opacity);
      opacity *= Number.isFinite(value) ? value : 1;
      if (opacity === 0) break;
      cur = cur.parentElement;
    }
    if (opacity === 0) continue;

    const layers = [];
    let hasOpaque = false;
    cur = el;
    while (cur) {
      const curStyle = styleOf(cur);
      const background = toRgba(curStyle.backgroundColor);
      if (background.alpha > 0) {
        layers.push(background.text);
        if (background.alpha >= 1) {
          hasOpaque = true;
          break;
        }
      }
      cur = cur.parentElement;
    }
    if (!hasOpaque) layers.push("rgb(255, 255, 255)");

    results.push({
      text: text.slice(0, 80),
      fg: toRgba(style.color).text,
      layers,
      opacity,
    });
  }
  return results;
}

function measureEntry(entry) {
  const layers = entry.layers;
  let background = parseColor(layers[layers.length - 1]);
  for (let i = layers.length - 2; i >= 0; i -= 1) {
    background = composite(layers[i], background);
  }
  const foreground = parseColor(entry.fg);
  const faded = composite(
    { ...foreground, a: Math.min(1, foreground.a * entry.opacity) },
    background,
  );
  return { ratio: contrastRatio(faded, background), background };
}

async function showTab(session, tab, overrides = null) {
  await session.evaluate(`window.__govardPreview.reset()`);
  await session.evaluate(`window.__govardPreview.installFixtures(${JSON.stringify(tab.fixture)})`);
  if (overrides) {
    // Lookup takes the first entry of a route, so the overrides go in front.
    await session.evaluate(`fetch("/preview/fixtures/${tab.fixture}.json").then((r) => r.json()).then((list) => {
      window.__govardPreview.reset();
      window.__govardPreview.appendFixtures([...${JSON.stringify(overrides)}, ...list]);
    })`);
  }
  await session.evaluate(`document.getElementById("refresh").click()`);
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
}

async function lowContrast(session, label, root = "body") {
  const failures = [];
  for (const theme of ["light", "dark"]) {
    await setTheme(session, theme);
    const entries = await session.evaluate(`(${scanTextColors.toString()})(${JSON.stringify(root)})`);
    for (const entry of entries) {
      const { ratio, background } = measureEntry(entry);
      if (ratio < MIN_CONTRAST) {
        failures.push(
          `${label} ${theme}: "${entry.text}" ${entry.fg} on rgb(${Math.round(background.r)}, ${Math.round(background.g)}, ${Math.round(background.b)}) = ${ratio.toFixed(2)}:1`,
        );
      }
    }
  }
  return failures;
}

test("every visible text meets 4.5:1 on every tab in both themes", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await session.send("Emulation.setDeviceMetricsOverride", {
    ...VIEWPORT,
    deviceScaleFactor: 1,
    mobile: false,
  });

  const failures = [];
  for (const tab of TABS) {
    await showTab(session, tab);
    failures.push(...(await lowContrast(session, tab.id)));
  }
  await setTheme(session, "light");

  assert.equal(
    failures.length,
    0,
    `text below ${MIN_CONTRAST}:1:\n${failures.join("\n")}`,
  );
  assert.deepEqual(session.consoleErrors, []);
});

test("transitional, degraded and failed states stay readable in both themes", async (t) => {
  const session = await withPreview(t);
  if (!session) return;
  await session.send("Emulation.setDeviceMetricsOverride", {
    ...VIEWPORT,
    deviceScaleFactor: 1,
    mobile: false,
  });

  const failures = [];
  const dashboardTab = TABS.find((tab) => tab.id === "dashboard");
  const [dashboard] = JSON.parse(await readFile(frontendPath("preview/fixtures/dashboard.json"), "utf8"));
  for (const status of ["starting", "degraded"]) {
    const [first, ...rest] = dashboard.result.environments;
    await showTab(session, dashboardTab, [
      {
        ...dashboard,
        result: {
          ...dashboard.result,
          environments: [
            { ...first, status, services: first.services.map((s) => ({ ...s, status: "stopped" })) },
            ...rest,
          ],
        },
      },
    ]);
    await session.waitFor(
      `document.getElementById("projectStatusBadge").textContent.toLowerCase().includes("${status}")`,
      true,
      { timeoutMs: 10000 },
    );
    failures.push(...(await lowContrast(session, status)));
  }

  await showTab(
    session,
    {
      id: "global-services",
      fixture: "global-services",
      ready: `document.getElementById("globalServicesList").textContent.includes("Failed to load global services")`,
    },
    [{ service: "GlobalServiceService", method: "GetGlobalServices", args: [], error: "docker is down" }],
  );
  failures.push(...(await lowContrast(session, "global-services error")));

  await session.evaluate(`document.querySelector('[data-action="open-settings"]').click()`);
  await session.waitFor(
    `[...document.querySelectorAll("button")].some((b) => /reset/i.test(b.textContent) && b.getBoundingClientRect().right <= innerWidth)`,
    true,
  );
  failures.push(...(await lowContrast(session, "settings", "#settingsDrawer")));
  await setTheme(session, "light");

  assert.equal(failures.length, 0, `text below ${MIN_CONTRAST}:1:\n${failures.join("\n")}`);
});
