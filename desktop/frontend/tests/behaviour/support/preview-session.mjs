// @ts-check
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { frontendRoot } from "../../support/paths.mjs";
import { findFreePort, killChrome, launchChrome, openTab } from "./cdp.mjs";
import { startVite } from "./dev-server.mjs";

export const FRONTEND_DIR = frontendRoot;

/**
 * Boots the real app against the preview seam once and hands the scenario a
 * ready session: throwaway dev server on an OS-allocated port, headless Chrome
 * on another, and Chrome and vite torn down even when the scenario fails.
 *
 * Every behaviour file shares this so the boot contract lives in one place. The
 * wait for __govardPreviewBooted is part of it: the app writes "Status: Ready"
 * while later boot loads still run, and those overwrite the status line and
 * reload the log panes under a scenario that starts earlier.
 *
 * @param {import("node:test").TestContext} t
 * @returns {Promise<import("./cdp.mjs").Session | null>} null when skipped
 */
export async function withPreview(t) {
  const chromeBin = process.env.CHROME_BIN;
  if (!chromeBin) {
    t.skip("CHROME_BIN not set");
    return null;
  }
  const vite = await startVite({ cwd: FRONTEND_DIR });
  const chromePort = await findFreePort();
  const userDataDir = mkdtempSync(join(tmpdir(), "govard-cdp-"));
  const chrome = launchChrome({ chromeBin, port: chromePort, userDataDir });
  t.after(async () => {
    // SIGKILL: a graceful kill can leave the debug port held by a zombie long
    // enough to fail the next scenario's Chrome start.
    await killChrome(chrome);
    await vite.stop();
    rmSync(userDataDir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
  });
  const session = await openTab({ port: chromePort, url: `${vite.baseUrl}/preview.html`, chrome });
  t.after(async () => {
    await session.close();
  });
  await session.navigate(`${vite.baseUrl}/preview.html`);
  await session.waitFor(`window.__govardPreviewBooted`, true, {
    timeoutMs: 30000,
  });
  return session;
}
