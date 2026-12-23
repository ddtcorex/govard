import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

import {
  applySyncOutputBatch,
  canOpenRemoteTarget,
  canUseFilesCapability,
  canUseSyncPreset,
  deniesEverything,
  describeSyncProgress,
  formatAuthMethodLabel,
  normalizeRemotePreset,
  normalizeRemotesPayload,
  protectedWarningCopy,
  resolveSyncPresetConfig,
  SYNC_PROGRESS_EVENT,
} from "../modules/remotes.js";
import { frontendPath } from "./support/paths.mjs";

const readIsland = (name) =>
  readFile(
    frontendPath(`islands/${name}`),
    "utf8",
  );

const readEntryPoint = (name) =>
  readFile(frontendPath(`${name}`), "utf8");

/**
 * The ids the two vanilla renderers created. renderSyncModal injected the
 * dialog (the first eleven, including the confirm button remotes.js:603 looked
 * up through the document), renderRemotes injected the hover panel and its sync
 * terminal (the last nine), and a scenario asserted them by hand; each island
 * renders one half, so these are the contract the port has to keep.
 */
const SYNC_DIALOG_IDS = [
  "syncOptionsModal",
  "syncModalIcon",
  "syncModalTitle",
  "syncModalStep1",
  "syncModalRemoteName",
  "syncModalOptionsContainer",
  "syncModalStep2",
  "previewSyncPlanBtn",
  "syncPlanOutput",
  "syncPlanLoading",
  "confirmSyncBtn",
];
const VISUAL_PANEL_IDS = [
  "visual-sync-progress-container",
  "visual-sync-scroll-viewport",
  "visual-sync-progress-line",
];

test("normalizeRemotePreset canonicalizes aliases", () => {
  assert.equal(normalizeRemotePreset("file"), "files");
  assert.equal(normalizeRemotePreset("database"), "db");
  assert.equal(normalizeRemotePreset("full"), "full");
  assert.equal(normalizeRemotePreset("unknown"), "");
});

test("normalizeRemotesPayload maps mixed-case payload fields", () => {
  const payload = normalizeRemotesPayload({
    Project: "demo",
    Remotes: [
      {
        Name: "staging",
        Host: "staging.example.com",
        User: "deploy",
        Path: "/var/www/staging",
        Port: 22,
        Protected: false,
        AuthMethod: "keychain",
        LastSync: "2m ago",
        Capabilities: ["files", "media"],
      },
    ],
    Warnings: ["warn"],
  });

  assert.equal(payload.project, "demo");
  assert.equal(payload.remotes.length, 1);
  assert.equal(payload.remotes[0].name, "staging");
  assert.equal(payload.remotes[0].authMethod, "keychain");
  assert.equal(payload.remotes[0].lastSync, "2m ago");
  assert.deepEqual(payload.remotes[0].capabilities, ["files", "media"]);
  assert.deepEqual(payload.warnings, ["warn"]);
});

test("formatAuthMethodLabel labels the auth methods it knows", () => {
  assert.equal(formatAuthMethodLabel("ssh-agent"), "SSH Agent");
  assert.equal(formatAuthMethodLabel("keyfile"), "Key File");
  assert.equal(formatAuthMethodLabel("keychain"), "Keychain");
  assert.equal(formatAuthMethodLabel(""), "Keychain");
  assert.equal(formatAuthMethodLabel("gssapi"), "gssapi");
});

test("canUseSyncPreset gates a preset on the capabilities the remote declares", () => {
  assert.equal(
    canUseSyncPreset({ capabilities: [] }, "db"),
    true,
    "a remote that declares nothing keeps every pull enabled",
  );
  assert.equal(canUseSyncPreset({}, "media"), true);
  assert.equal(
    canUseSyncPreset({ capabilities: ["files"] }, "db"),
    false,
    "a declared list without db disables the database pull",
  );
  assert.equal(canUseSyncPreset({ capabilities: ["files"] }, "media"), false);
  assert.equal(canUseSyncPreset({ capabilities: ["db"] }, "db"), true);
  assert.equal(canUseSyncPreset({ capabilities: ["db"] }, "media"), false);
  assert.equal(
    canUseSyncPreset({ capabilities: ["files"] }, "full"),
    true,
    "pull-everything has no capability of its own and is never gated",
  );
});

test("a none-capability remote disables every pull and open", () => {
  assert.equal(deniesEverything({ capabilities: ["none"] }), true);
  assert.equal(deniesEverything({ capabilities: [] }), false);
  assert.equal(deniesEverything({}), false);
  assert.equal(deniesEverything({ capabilities: ["db"] }), false);
  assert.equal(canUseSyncPreset({ capabilities: ["none"] }, "db"), false);
  assert.equal(canUseSyncPreset({ capabilities: ["none"] }, "media"), false);
  assert.equal(canUseSyncPreset({ capabilities: ["none"] }, "full"), false);
  assert.equal(canUseFilesCapability({ capabilities: ["none"] }), false);
  assert.equal(
    canOpenRemoteTarget({ host: "stage.example.com", capabilities: ["none"] }),
    false,
  );
});

test("canUseFilesCapability gates file operations on the files capability", () => {
  assert.equal(canUseFilesCapability({ capabilities: [] }), true);
  assert.equal(canUseFilesCapability({}), true);
  assert.equal(canUseFilesCapability({ capabilities: ["files"] }), true);
  assert.equal(canUseFilesCapability({ capabilities: ["db"] }), false);
  assert.equal(canUseFilesCapability({ capabilities: ["db", "media"] }), false);
});

test("canOpenRemoteTarget requires a host and the files capability", () => {
  assert.equal(canOpenRemoteTarget({ host: "stage.example.com", capabilities: [] }), true);
  assert.equal(
    canOpenRemoteTarget({ host: "stage.example.com", capabilities: ["files"] }),
    true,
  );
  assert.equal(canOpenRemoteTarget({ host: "", capabilities: [] }), false);
  assert.equal(
    canOpenRemoteTarget({ host: "stage.example.com", capabilities: ["db"] }),
    false,
  );
});

test("the protected warning is one shared string, not production wording", () => {
  assert.equal(
    protectedWarningCopy.includes("protected remote can overwrite local data"),
    true,
    "expected protected warning copy",
  );
  assert.equal(
    protectedWarningCopy.includes("from Production can overwrite"),
    false,
    "warning copy should not hardcode production wording",
  );
  assert.equal(
    protectedWarningCopy.includes("Consider creating a snapshot before syncing."),
    true,
  );
});

test("applySyncOutputBatch rewrites on carriage return and caps the buffer", () => {
  assert.deepEqual(applySyncOutputBatch([], "first\nsecond"), ["first", "second"]);
  assert.deepEqual(
    applySyncOutputBatch(["a"], "b\rc"),
    ["c"],
    "a carriage return overwrites the line already on screen",
  );
  assert.deepEqual(
    applySyncOutputBatch([], "b\rc"),
    ["c"],
    "with nothing on screen a carriage return line is simply the first line",
  );
  assert.deepEqual(
    applySyncOutputBatch([], "\u001b[32mok\u001b[0m\n\n  "),
    ["ok"],
    "ansi sequences and blank lines never reach the terminal",
  );
  assert.deepEqual(
    applySyncOutputBatch([], "l0\nl1\nl2\nl3", 3),
    ["l1", "l2", "l3"],
    "the buffer keeps only the newest lines",
  );
});

test("resolveSyncPresetConfig fills the backend's defaults and keeps prior choices", () => {
  const options = [
    { key: "noNoise", defaultValue: false },
    { key: "compress", defaultValue: true },
  ];
  assert.deepEqual(resolveSyncPresetConfig(options, {}), {
    noNoise: false,
    compress: true,
  });
  assert.deepEqual(
    resolveSyncPresetConfig(options, { noNoise: true }),
    { noNoise: true, compress: true },
    "a stored choice wins over the default",
  );
  assert.deepEqual(resolveSyncPresetConfig(options, { gone: true }), {
    gone: true,
    noNoise: false,
    compress: true,
  });
});

test("the remotes tab and its modal are islands, not delegate markup", async () => {
  for (const entry of ["index.html", "preview.html"]) {
    const html = await readEntryPoint(entry);
    assert.equal(
      html.includes('id="remotesIsland"'),
      true,
      `${entry} is missing the remotes island container`,
    );
    assert.equal(html.includes('id="remotes"'), false, `${entry} still ships the remotes panel`);
    assert.equal(
      html.includes('id="remotesList"'),
      false,
      `${entry} still ships the container the vanilla renderer wrote into`,
    );
    assert.equal(
      html.includes('data-action="refresh-remotes"'),
      false,
      `${entry} still routes the remotes refresh through the delegate`,
    );
  }

  const list = await readIsland("RemotesList.tsx");
  assert.equal(list.includes('id="remotes"'), true, "the island must keep the remotes panel id");
  assert.equal(list.includes('id="remotesList"'), true, "missing remotes list container");
  assert.equal(list.includes('id="remotesWarnings"'), true, "missing remotes warnings list");
  assert.equal(
    list.includes('data-testid="refresh-remotes"'),
    true,
    "missing remotes refresh action",
  );
  assert.equal(
    list.includes('data-testid="remote-card"'),
    true,
    "the card needs the testid the scenarios drive",
  );

  const modal = await readIsland("SyncModal.tsx");
  for (const id of SYNC_DIALOG_IDS) {
    assert.equal(modal.includes(`id="${id}"`), true, `missing ${id} in the sync modal island`);
  }
  for (const id of VISUAL_PANEL_IDS) {
    assert.equal(list.includes(`id="${id}"`), true, `missing ${id} in the remotes list island`);
  }
});

test("the remote card keeps its control order and its loading markers", async () => {
  const list = await readIsland("RemotesList.tsx");

  const openIndex = list.indexOf('data-testid="open-remote-url"');
  const testIndex = list.indexOf('data-testid="remote-test"');
  assert.equal(openIndex >= 0, true, "missing open-remote-url action button");
  assert.equal(testIndex >= 0, true, "missing remote-test action button");
  assert.equal(
    openIndex < testIndex,
    true,
    "open-remote-url button should be rendered to the left of remote-test",
  );
  assert.equal(
    list.includes("CONNECTED"),
    false,
    "connected badge should no longer be rendered",
  );
  for (const testid of ["open-remote-shell", "open-remote-db", "open-remote-sftp"]) {
    assert.equal(list.includes(`data-testid="${testid}"`), true, `missing ${testid} action button`);
  }
  for (const label of ["Opening SSH...", "Opening Database...", "Opening SFTP..."]) {
    assert.equal(
      list.includes(`data-loading-label="${label}"`),
      true,
      `open action button should define the ${label} loading label`,
    );
  }
  assert.equal(
    list.includes('data-role="label"'),
    true,
    "open action buttons should include label span for loading updates",
  );
});

test("the toast renders the structured progress message, not raw log lines", () => {
  assert.equal(SYNC_PROGRESS_EVENT, "sync:progress");
  const desc = describeSyncProgress({
    phase: "db",
    percent: 60,
    message: "[32mImporting database dump[0m",
  });
  assert.equal(desc.phase, "db");
  assert.equal(desc.percent, 60);
  assert.equal(desc.message.includes(""), false, "ansi escapes must not reach the toast");
  assert.equal(desc.message.includes("Importing database dump"), true);
});

test("describeSyncProgress falls back to a short human message", () => {
  assert.equal(
    describeSyncProgress({ phase: "transfer", percent: 40, message: "" }).message,
    "Transferring files...",
  );
  assert.equal(
    describeSyncProgress({ phase: "nope", percent: NaN, message: "  " }).phase,
    "working",
  );
  assert.equal(
    describeSyncProgress({ phase: "working", percent: 0, message: "" }).message,
    "Working...",
  );
  const capped = describeSyncProgress({ phase: "db", percent: 60, message: "x".repeat(500) });
  assert.equal([...capped.message].length <= 140, true, "toast message must stay short");
});

test("the remotes island renders structured progress, keeping raw lines in the panel", async () => {
  const list = await readIsland("RemotesList.tsx");
  assert.equal(
    list.includes("sync:progress"),
    true,
    "the island must subscribe to the structured progress event",
  );
  assert.equal(
    list.includes("describeSyncProgress"),
    true,
    "the toast message must go through the progress helper",
  );
  assert.equal(
    list.includes("sync:output"),
    true,
    "raw sync lines must stay wired to the progress panel",
  );
});

test("the card renders the module's auth summary and its capability gate", async () => {
  const list = await readIsland("RemotesList.tsx");
  assert.equal(
    list.includes("formatAuthMethodLabel"),
    true,
    "the auth summary must go through the module's label helper",
  );
  assert.equal(list.includes("Auth: "), true, "expected the auth summary line");
  assert.equal(
    list.includes("canUseSyncPreset"),
    true,
    "the pull buttons must be gated by the module's capability helper",
  );
  assert.equal(
    list.includes("protectedWarningCopy"),
    true,
    "the protected notice must render the shared copy",
  );
  assert.equal(
    list.includes("canOpenRemoteTarget"),
    true,
    "the open buttons must be gated by the module's target helper",
  );
  assert.equal(
    list.includes("bridge.openRemoteURL"),
    true,
    "the open-URL button must call the bridge instead of sitting dead",
  );
});

test("sync preset disable is scoped to the syncing (project, remote)", async () => {
  const list = await readIsland("RemotesList.tsx");
  assert.equal(
    list.includes("isPresetBlockedBySync"),
    true,
    "the preset gate must go through the scoped helper, not an inline condition",
  );
  assert.equal(
    list.includes("selectedProject"),
    true,
    "the preset gate must read the selected project for its scope",
  );
  assert.equal(
    list.includes("isSyncingThisRemote"),
    true,
    "the card must derive a per-(project, remote) syncing flag",
  );
  assert.equal(
    list.includes("isSyncingCard"),
    false,
    "the duplicate isSyncingCard alias must be gone",
  );
});

const syncOn = (project, remote, id = `sync:${project}:1`) => ({ id, project, remote });
const blocked = async (input) =>
  (await import("../modules/remotes.js")).isPresetBlockedBySync(input);

test("isPresetBlockedBySync blocks only the syncing (project, remote)", async () => {
  const runningSyncs = [syncOn("demo", "staging")];
  const on = (selectedProject, remoteName) =>
    blocked({ runningSyncs, selectedProject, remoteName });
  assert.equal(await on("demo", "staging"), true, "the syncing card itself must be blocked");
  assert.equal(await on("demo", "production"), false, "another remote stays free");
  assert.equal(await on("other", "staging"), false, "the same remote in another project stays free");
  assert.equal(await blocked({ selectedProject: "demo", remoteName: "staging" }), false);
  assert.equal(await blocked({}), false, "an empty state must block nothing");
});

test("two projects syncing at once each block only their own card", async () => {
  const runningSyncs = [syncOn("alpha", "staging"), syncOn("beta", "production")];
  const on = (selectedProject, remoteName) =>
    blocked({ runningSyncs, selectedProject, remoteName });
  assert.equal(await on("alpha", "staging"), true);
  assert.equal(await on("beta", "production"), true);
  assert.equal(await on("alpha", "production"), false);
  assert.equal(await on("beta", "staging"), false);
});

test("runningSyncsFrom keeps sync operations with their remote and preset", async () => {
  const { runningSyncsFrom } = await import("../modules/remotes.js");
  assert.deepEqual(
    runningSyncsFrom([
      { ID: "sync:demo:1", Project: "demo", Kind: "sync", Args: ["staging", "db", "noPii=true"], StartedAt: "2026-01-01T00:00:00Z" },
      { ID: "tool:demo", Project: "demo", Kind: "tool" },
    ]),
    [{ id: "sync:demo:1", project: "demo", remote: "staging", preset: "db", startedAt: "2026-01-01T00:00:00Z" }],
  );
  assert.deepEqual(runningSyncsFrom(), []);
});

test("normalizeSyncResult accepts the payload or a bare string", async () => {
  const { normalizeSyncResult } = await import("../modules/remotes.js");
  assert.deepEqual(normalizeSyncResult({ opId: "a", project: "demo", message: "done" }), { opId: "a", project: "demo", message: "done" });
  assert.deepEqual(normalizeSyncResult("done"), { opId: "", project: "", message: "done" });
  assert.deepEqual(normalizeSyncResult(), { opId: "", project: "", message: "" });
});

test("a second project stays actionable while another project syncs", async () => {
  const list = await readIsland("RemotesList.tsx");
  // The global gate disabled every preset while any sync ran
  // (`!anySyncing || isSyncing` on the remote name alone): it must be gone,
  // replaced by the scoped flag so a sync in project A leaves project B enabled.
  assert.equal(
    list.includes("!anySyncing || isSyncing"),
    false,
    "the global anySyncing gate must be replaced by the per-(project, remote) scope",
  );
});

test("isPresetBlockedBySync matches project identity case-insensitively", async () => {
  assert.equal(
    await blocked({ runningSyncs: [syncOn("Demo", "staging")], selectedProject: "demo", remoteName: "staging" }),
    true,
    "project identity is case-insensitive everywhere else, the gate must match it",
  );
});

test("isSameProject follows the backend canonical project name", async () => {
  const { isSameProject } = await import("../modules/remotes.js");
  assert.equal(isSameProject("My Shop", "my-shop"), true);
  assert.equal(isSameProject("My.Shop", "my-shop"), true);
  assert.equal(isSameProject(" ops-e2e ", "ops-e2e"), true);
  assert.equal(isSameProject("ops-e2e", "ops-e2e-2"), false);
});

test("remotes list drops the diagram and places the sync log below the cards", async () => {
  const list = await readIsland("RemotesList.tsx");
  assert.equal(list.includes("visual-source-box"), false, "the source diagram is gone");
  assert.equal(list.includes("visual-center-ring"), false, "the center diagram is gone");
  assert.equal(list.includes("Destination"), false, "the destination label is gone");
  const cards = list.indexOf('id="remotesCards"');
  const progress = list.indexOf('id="visual-sync-progress-container"');
  assert.ok(cards > 0, "the cards container carries id remotesCards");
  assert.ok(progress > cards, "the sync log renders after the cards container");
});
