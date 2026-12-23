import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import {
  composite,
  contrastRatio,
  parseColor,
  relativeLuminance,
} from "./support/contrast.mjs";
import { frontendPath } from "./support/paths.mjs";

const stripComments = (css) => css.replace(/\/\*[\s\S]*?\*\//g, "");

const tokensInBlocks = (css, selectorPattern) => {
  const map = {};
  for (const match of css.matchAll(selectorPattern)) {
    for (const prop of match[1].matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)) {
      map[prop[1]] = prop[2].trim();
    }
  }
  return map;
};

test("contrast helpers measure known colours", () => {
  assert.ok(contrastRatio("#047857", "#ffffff") >= 4.5);
  assert.ok(contrastRatio("#000000", "#ffffff") > 20);
  assert.ok(contrastRatio("#ffffff", "#ffffff") === 1);
  assert.deepEqual(parseColor("rgb(4, 120, 87)"), parseColor("#047857"));
  assert.equal(parseColor("#fff").r, 255);
  assert.equal(parseColor("#fff").a, 1);
  assert.equal(parseColor("rgba(10, 20, 30, 0.5)").a, 0.5);
  assert.ok(relativeLuminance("#ffffff") > relativeLuminance("#000000"));
  const halfBlack = composite("rgba(0, 0, 0, 0.5)", "#ffffff");
  assert.ok(Math.abs(halfBlack.r - 127.5) < 1);
  assert.ok(contrastRatio(halfBlack, "#ffffff") < contrastRatio("#000000", "#ffffff"));
  assert.deepEqual(composite("rgba(0, 0, 0, 0)", "#123456"), parseColor("#123456"));
});

test("every theme text token reaches 4.5:1 on the surfaces it is used on", async () => {
  const css = stripComments(
    await readFile(frontendPath("assets/styles-src.css"), "utf8"),
  );
  const light = tokensInBlocks(css, /:root\s*\{([^}]*)\}/g);
  const dark = tokensInBlocks(css, /\.dark\s*\{([^}]*)\}/g);
  const textTokens = [
    "--text-primary",
    "--text-secondary",
    "--text-tertiary",
    "--primary-text",
  ];
  const backgroundTokens = [
    "--bg-primary",
    "--bg-secondary",
    "--bg-tertiary",
    "--bg-accent",
    "--surface-primary",
    "--surface-secondary",
  ];
  for (const [theme, tokens] of [
    ["light", light],
    ["dark", dark],
  ]) {
    const base = parseColor(tokens["--bg-primary"]);
    for (const bgName of backgroundTokens) {
      assert.ok(tokens[bgName], `${theme} is missing ${bgName}`);
      let background = parseColor(tokens[bgName]);
      if (background.a < 1) {
        background = composite(background, base);
      }
      for (const textName of textTokens) {
        assert.ok(tokens[textName], `${theme} is missing ${textName}`);
        const ratio = contrastRatio(parseColor(tokens[textName]), background);
        assert.ok(
          ratio >= 4.5,
          `${theme} ${textName} (${tokens[textName]}) on ${bgName} (${tokens[bgName]}) is ${ratio.toFixed(2)}:1`,
        );
      }
    }
  }
});
