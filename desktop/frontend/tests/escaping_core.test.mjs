import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { frontendPath } from "./support/paths.mjs";

// Same document stub as actions_core.test.mjs: modal.js resolves its
// elements at module scope, so the import needs a document present.
const loadActionsModule = async () => {
  const previousDocument = globalThis.document;
  globalThis.document = { getElementById: () => null };
  try {
    return await import("../modules/actions.js");
  } finally {
    globalThis.document = previousDocument;
  }
};

test("delete confirm renders a hostile project name as inert text", async () => {
  const { buildDeleteConfirmMessage } = await loadActionsModule();
  const hostile = `<img src=x onerror=alert(1)>`;
  const message = buildDeleteConfirmMessage(hostile);
  assert.equal(
    message.includes("<img"),
    false,
    "the project name must be escaped where the dialog uses innerHTML",
  );
  assert.ok(
    message.includes("&lt;img"),
    "the escaped name must still identify the project",
  );
  assert.ok(message.includes("Docker containers"), "the dialog names the Docker containers that go");
  assert.ok(message.includes("local database"), "the dialog names the local database that goes");
  assert.ok(message.includes("source code stays"), "the dialog says the source code stays");
  assert.ok(message.includes("snapshot"), "the dialog says only a snapshot can bring the database back");
  assert.equal(
    /PERMANENTLY delete project/.test(message),
    false,
    "the old permanent-delete copy is gone",
  );
});

test("main.js has no unescaped interpolation in innerHTML templates", async () => {
  const src = await readFile(
    frontendPath("main.js"),
    "utf8",
  );
  // showConfirm keeps innerHTML deliberately for rich text, so it is not
  // scanned here; its callers are pinned by the test above. Every other
  // innerHTML template in main.js must escape its interpolations.
  const templates = [...src.matchAll(/\.innerHTML\s*=\s*`([\s\S]*?)`;/g)];
  assert.ok(templates.length > 0, "expected at least one innerHTML template");
  for (const [, body] of templates) {
    for (const interp of body.matchAll(/\$\{([^}]+)\}/g)) {
      assert.ok(
        /escapeHTML\(/.test(interp[1]),
        `unescaped interpolation in main.js innerHTML: \${${interp[1]}}`,
      );
    }
  }
});
