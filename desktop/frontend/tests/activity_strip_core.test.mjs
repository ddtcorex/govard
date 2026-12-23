import test from "node:test";
import assert from "node:assert/strict";
import {
  formatElapsed,
  newestOperation,
  operationName,
  operationProject,
} from "../modules/activity-strip.js";

test("operationName maps every known kind to a readable label", () => {
  const cases = [
    [{ kind: "sync", args: ["staging", "db"] }, "Pull database from staging"],
    [{ kind: "sync", args: ["staging", "media"] }, "Pull media from staging"],
    [{ kind: "sync", args: ["staging", "files"] }, "Pull files from staging"],
    [{ kind: "sync", args: ["staging", "full"] }, "Pull everything from staging"],
    [{ kind: "sync", args: ["staging", "unknown"] }, "Pull from staging"],
    [{ kind: "db-dump", args: [] }, "Dump database"],
    [{ kind: "db-import", args: [] }, "Import database"],
    [{ kind: "snapshot-create", args: [] }, "Create snapshot"],
    [{ kind: "snapshot-restore", args: [] }, "Restore snapshot"],
    [{ kind: "snapshot-export", args: [] }, "Export snapshot"],
    [{ kind: "audit", args: [] }, "Run audit"],
    [{ kind: "doctor", args: [] }, "Run doctor"],
    [{ kind: "doctor-preview", args: [] }, "Preview doctor fix"],
    [{ kind: "doctor-fix", args: [] }, "Apply doctor fix"],
    [{ kind: "deploy-rollback", args: [] }, "Roll back deploy"],
    [{ kind: "sandbox-up", args: [] }, "Start sandbox"],
    [{ kind: "sandbox-down", args: [] }, "Stop sandbox"],
    [{ kind: "tool", args: [] }, "Run tool"],
    [{ kind: "deploy-sync", args: [] }, "Deploy sync"],
    [{ kind: "custom", args: [] }, "Custom"],
  ];
  for (const [op, expected] of cases) {
    assert.equal(operationName(op), expected, `${op.kind} ${JSON.stringify(op.args)}`);
  }
});

test("operationName never returns the operation id", () => {
  const op = { id: "sync:sample-project:42", kind: "sync", args: ["staging", "db"] };
  assert.equal(operationName(op).includes(op.id), false);
  assert.equal(operationName({ id: "secret-id-123", kind: "unknown-kind", args: [] }).includes("secret-id-123"), false);
});

test("operationProject returns the last path segment", () => {
  assert.equal(operationProject({ project: "sample-project" }), "sample-project");
  assert.equal(operationProject({ project: "/home/user/projects/sample-project" }), "sample-project");
  assert.equal(operationProject({ project: "" }), "");
  assert.equal(operationProject({}), "");
});

test("formatElapsed renders whole minutes and zero-padded seconds", () => {
  const now = Date.parse("2026-01-01T01:01:05Z");
  assert.equal(formatElapsed("2026-01-01T00:00:00Z", now), "61:05");
  assert.equal(formatElapsed("", now), "0:00");
  assert.equal(formatElapsed("not-a-date", now), "0:00");
  assert.equal(formatElapsed("2026-01-01T02:00:00Z", now), "0:00");
});

test("newestOperation picks the latest start and the last on ties", () => {
  const earlier = { id: "a", startedAt: "2026-01-01T00:00:00Z" };
  const later = { id: "b", startedAt: "2026-01-01T00:05:00Z" };
  assert.deepEqual(newestOperation([]), null);
  assert.equal(newestOperation([earlier, later]).id, "b");
  assert.equal(newestOperation([later, earlier]).id, "b");
  assert.equal(newestOperation([earlier, earlier]).id, "a");
  const tieA = { id: "tie-a", startedAt: "2026-01-01T00:00:00Z" };
  const tieB = { id: "tie-b", startedAt: "2026-01-01T00:00:00Z" };
  assert.equal(newestOperation([tieA, tieB]).id, "tie-b");
  const missing = { id: "missing" };
  assert.equal(newestOperation([missing, { id: "also-missing" }]).id, "also-missing");
});
