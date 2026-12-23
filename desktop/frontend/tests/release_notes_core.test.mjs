import test from "node:test";
import assert from "node:assert/strict";

import { parseReleaseNotes } from "../modules/release-notes.js";

test("headings, lists, bold text and web links are recognised", () => {
  const blocks = parseReleaseNotes(
    "## Fixed\n\n- **Fast** switch\n* see [notes](https://example.com/n)\nplain <b>text</b>",
  );
  assert.deepEqual(blocks, [
    { type: "heading", spans: [{ text: "Fixed" }] },
    {
      type: "list",
      items: [
        [{ text: "Fast", bold: true }, { text: " switch" }],
        [{ text: "see " }, { text: "notes", href: "https://example.com/n" }],
      ],
    },
    { type: "paragraph", spans: [{ text: "plain <b>text</b>" }] },
  ]);
});

test("only web links become links", () => {
  assert.deepEqual(parseReleaseNotes("[x](javascript:alert(1))"), [
    { type: "paragraph", spans: [{ text: "[x](javascript:alert(1))" }] },
  ]);
});
