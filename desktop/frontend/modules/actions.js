import { confirm } from "../ui/modal.js";
import { escapeHTML } from "../utils/dom.js";
import { beginOperation, endOperation, operationLabel, releaseWhenSettled } from "./operations.js";

// The backend owns per-operation timeouts (up to 15 minutes for `up`);
// this is only a hard backstop so a lost RPC can never hang the UI.
// It must stay above the backend maximum, and its message must defer to
// the backend's instead of inventing a second timeout story.
export const ACTION_BACKSTOP_MS = 16 * 60 * 1000;

export const ACTION_BACKSTOP_MESSAGE =
  "The backend stopped responding after 16 minutes; the operation may have been interrupted. Check the dashboard for partial state.";

export const buildDeleteConfirmMessage = (project) =>
  `This removes <span class="text-primary font-bold">${escapeHTML(project)}</span> from Govard, its Docker containers, its local database, and its deploy sandbox.<br><br>
The project source code stays in place. The database cannot be recovered unless you have a snapshot.`;

export const createActionsController = ({
  bridge,
  getProject,
  refreshDashboard,
  onStatus,
  onToast,
  onToastLoading,
}) => {
  const MIN_LOADING_TOAST_MS = 700;

  const runEnvironmentAction = async (
    fn,
    project,
    fallbackMessage,
    loadingLabel = "Processing environment...",
    opAction = "",
  ) => {
    if (!project) {
      onStatus("Please select an environment first.");
      return;
    }
    // One mutating operation per project: a double-click or a Start-then-Stop
    // race reports instead of running two engine operations at once.
    let opToken = null;
    const opKey = opAction ? `env:${project}` : "";
    if (opKey) {
      opToken = beginOperation(opKey, opAction);
      if (opToken === null) {
        onStatus(
          `Cannot start ${opAction}: ${operationLabel(opKey)} is already running for ${project}.`,
        );
        return;
      }
    }
    let loadingToast = null;
    let loadingStartedAt = 0;
    let backstopTimer = null;
    let backstopFired = false;
    let actionPromise = null;
    const waitForToastVisibility = async () => {
      if (!loadingToast || loadingStartedAt <= 0) {
        return;
      }
      const elapsed = Date.now() - loadingStartedAt;
      const remaining = Math.max(0, MIN_LOADING_TOAST_MS - elapsed);
      if (remaining > 0) {
        await new Promise((resolve) => setTimeout(resolve, remaining));
      }
    };

    try {
      onStatus(`Processing ${project}...`);
      loadingToast = onToastLoading?.(loadingLabel, "info", "Please wait...");
      loadingStartedAt = Date.now();

      const backstopPromise = new Promise((_, reject) => {
        backstopTimer = setTimeout(
          () => {
            backstopFired = true;
            reject(new Error(ACTION_BACKSTOP_MESSAGE));
          },
          ACTION_BACKSTOP_MS,
        );
      });

      actionPromise = fn(project);
      const message = await Promise.race([actionPromise, backstopPromise]);
      onStatus(message || fallbackMessage);
      if (loadingToast) {
        await waitForToastVisibility();
        loadingToast.close(message || fallbackMessage, "success");
      } else {
        onToast(message || fallbackMessage, "success");
      }
      await refreshDashboard({ silent: true });
    } catch (err) {
      const message = `${fallbackMessage}: ${err}`;
      onStatus(message);
      if (loadingToast) {
        await waitForToastVisibility();
        loadingToast.close(message, "error");
      } else {
        onToast(message, "error");
      }
      // The refresh is what closes the loading frame raised above, and a failed
      // action can still have changed containers half way, so the list has to
      // be re-read on this path too.
      await refreshDashboard({ silent: true });
    } finally {
      if (backstopTimer !== null) {
        clearTimeout(backstopTimer);
      }
      if (opToken !== null) {
        // When the backstop won, the backend call is still running: hold the
        // project's lock until it settles instead of admitting a duplicate.
        if (backstopFired) {
          releaseWhenSettled(opToken, actionPromise);
        } else {
          endOperation(opToken);
        }
      }
    }
  };

  const handle = async (action, explicitProject = "") => {
    const project = explicitProject || getProject();

    if (action === "env-start") {
      await runEnvironmentAction(
        bridge.startEnvironment,
        project,
        `Started ${project} successfully`,
        `Starting ${project} (recreating containers)...`,
        action,
      );
      return;
    }
    if (action === "env-restart") {
      await runEnvironmentAction(
        bridge.restartEnvironment,
        project,
        `Restarted ${project} successfully`,
        `Restarting ${project}...`,
        action,
      );
      return;
    }
    if (action === "env-stop") {
      await runEnvironmentAction(
        bridge.stopEnvironment,
        project,
        `Stopped ${project} successfully`,
        `Stopping ${project}...`,
        action,
      );
      return;
    }
    if (action === "env-pull") {
      await runEnvironmentAction(
        bridge.pullEnvironment,
        project,
        `Pulled images for ${project}`,
        `Pulling images for ${project}...`,
        action,
      );
      return;
    }
    if (action === "env-delete") {
      const confirmed = await confirm({
        title: "Delete project",
        message: buildDeleteConfirmMessage(project),
        icon: "delete_forever",
        confirmLabel: "Delete project and data",
        cancelLabel: "Cancel",
        danger: true,
      });
      if (!confirmed) return;

      await runEnvironmentAction(
        bridge.deleteProject,
        project,
        `Deleted ${project} from Govard`,
        `Deleting ${project}...`,
        action,
      );
      return;
    }
    if (action === "env-open") {
      await runEnvironmentAction(
        bridge.openEnvironment,
        project,
        `Opened ${project} in browser`,
      );
      return;
    }
    if (action === "toggle-env") {
      await runEnvironmentAction(
        bridge.toggleEnvironment,
        project,
        `Toggled ${project} state`,
        "Processing environment...",
        action,
      );
      return;
    }

    if (action === "toggle-xdebug") {
      // It recreates the PHP container, so it holds the project like a restart.
      await runEnvironmentAction(
        (name) => bridge.quickActionForProject(action, name),
        project,
        `Toggled Xdebug for ${project}`,
        `Recreating the PHP container for ${project}...`,
        "env-restart",
      );
      return;
    }

    // "check-health" is gone: the container-count stub behind it was replaced
    // by the doctor/audit health panels (HealthPanels island), so the action
    // no longer reaches the bridge.
    if (
      [
        "open-pma",
        "open-folder",
        "open-ide",
        "open-db-client",
        "open-mail-client",
      ].includes(action)
    ) {
      try {
        const message = await bridge.quickActionForProject(action, project);
        onStatus(message);
        onToast(message, "success");
        await refreshDashboard();
      } catch (err) {
        const message = `Action failed: ${err}`;
        onStatus(message);
        onToast(message, "error");
      }
    }
  };

  return { handle };
};
