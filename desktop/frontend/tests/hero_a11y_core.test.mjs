import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { frontendPath } from "./support/paths.mjs";

// Icon-only buttons carry no text for a screen reader to announce: each one
// needs an explicit accessible name. A source scan fits the island tests'
// strategy (tsx is not node-importable); the regexes below scope to the
// button element carrying each test id or id.
const HERO = frontendPath("islands/ProjectHero.tsx");

const buttonBlock = (source, marker) => {
  const start = source.indexOf(marker);
  assert.ok(start > 0, `ProjectHero must render ${marker}`);
  const open = source.lastIndexOf("<button", start);
  const end = source.indexOf("</button>", start);
  return source.slice(open, end);
};

test("hero-more has an accessible name and expanded state", async () => {
  const source = await readFile(HERO, "utf8");
  const block = buttonBlock(source, 'data-testid="hero-more"');
  assert.ok(
    /aria-label=(?:"[^"]+"|\{[^}]*\})/.test(block),
    "hero-more is icon-only and needs aria-label",
  );
  assert.equal(block.includes('aria-haspopup="menu"'), true, "hero-more announces its menu");
  assert.equal(block.includes("aria-expanded"), true, "hero-more exposes its expanded state");
});

test("Stop is hidden while the project is stopped", async () => {
  const source = await readFile(HERO, "utf8");
  assert.equal(
    /!isStopped\s*\|\|\s*stopBusy/.test(source) || /\{isStopped\s*\?\s*null\s*:/.test(source),
    true,
    "Stop renders only while the project is running or its own stop is in flight",
  );
});
