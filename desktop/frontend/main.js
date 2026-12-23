console.log("==> main.js top level loaded! <==");
import { createActionsController } from "./modules/actions.js?v=20260301";
import { normalizeDashboardPayload, projectKey } from "./modules/dashboard.js";
import { createDashboardRefresher } from "./modules/dashboard-refresh.js";
import {
  createGlobalServicesController,
  raiseActionFeedback,
} from "./modules/global-services.js";
import { createHealthController, selectDoctorEntry } from "./modules/health.js";
import { resolveServiceTargets, shouldStopEnvLiveOnTabSwitch } from "./modules/logs.js";
import { createOnboardingController } from "./modules/onboarding.js?v=20260302";
import {
  normalizeNotification,
  notificationActionTarget,
  notificationLevel,
} from "./modules/operation-center.js";
import { resolveSyncPresetConfig } from "./modules/remotes.js";
import { createSettingsController, editorHintLabel } from "./modules/settings.js";
import { createUpdateNotifierModel } from "./modules/update-notifier.js";
import { createElement } from "react";
import { mountIsland } from "./islands/mount.js";
import { ActivityStrip } from "./islands/ActivityStrip.tsx";
import { LogsTab } from "./islands/LogsTab.tsx";
import { MetricsFooter } from "./islands/MetricsFooter.tsx";
import { SettingsDrawer } from "./islands/SettingsDrawer.tsx";
import { ActiveServices } from "./islands/ActiveServices.tsx";
import { EnvVars } from "./islands/EnvVars.tsx";
import { EnvironmentList } from "./islands/EnvironmentList.tsx";
import { ProjectHero } from "./islands/ProjectHero.tsx";
import { GlobalHealthHeader } from "./islands/GlobalHealthHeader.tsx";
import { OnboardingModal } from "./islands/OnboardingModal.tsx";
import { GlobalLogsPanel } from "./islands/GlobalLogsPanel.tsx";
import { GlobalServicesList } from "./islands/GlobalServicesList.tsx";
import { RemotesList } from "./islands/RemotesList.tsx";
import { DeployPanel } from "./islands/DeployPanel.tsx";
import { OperationCenter } from "./islands/OperationCenter.tsx";
import { SyncModal } from "./islands/SyncModal.tsx";
import { ToolPalette } from "./islands/ToolPalette.tsx";
import { DataTab } from "./islands/DataTab.tsx";
import { UpdatePrompt } from "./islands/UpdatePrompt.tsx";
import { desktopBridge } from "./services/bridge.js";
import { hasEventRuntime, onEvent } from "./services/events.js";
import { getState, setState } from "./state/store.js";
import { createToast, toastKind } from "./ui/toast.js?v=20260301";
import { byId, escapeHTML, setText } from "./utils/dom.js";
import { sanitizeUIText, sanitizeRichConfirmHTML } from "./utils/sanitize.js";
import { focusFirstElement, rememberFocus } from "./utils/focus-trap.js";
console.log("==> Finished imports <==");

const initUI = () => {
  refreshRefs();
};

const getLiveRefs = () => ({
  refresh: byId("refresh"),
  status: byId("status"),
  envList: byId("envList"),
  sidebarPanelEnvironments: byId("sidebarPanel-environments"),
  sidebarEnvActions: byId("sidebarEnvActions"),
  openSettings: byId("openSettings"),
  hardReset: byId("hardReset"),
  userAvatar: byId("userAvatar"),
  userName: byId("userName"),
  toastContainer: byId("toastContainer"),
  confirmModal: byId("confirmModal"),
  confirmIcon: byId("confirmIcon"),
  confirmTitle: byId("confirmTitle"),
  confirmMessage: byId("confirmMessage"),
  confirmCancelBtn: byId("confirmCancelBtn"),
  confirmConfirmBtn: byId("confirmConfirmBtn"),
  footerVersion: byId("footerVersion"),
  envVarsList: byId("envVarsList"),
});

let refs = getLiveRefs();

const refreshRefs = () => {
  const newRefs = getLiveRefs();
  Object.assign(refs, newRefs);
  // Propagate updated refs to controllers if they don't hold the object by reference
  // (Most do, but we keep this for safety and explicit update triggers)
  if (settingsController?.updateRefs) settingsController.updateRefs(refs);
};

const toast = createToast(refs.toastContainer);

// Status-line budget: bridge errors can carry long ANSI tails, so the line
// keeps the toast-sized cap and truncates honestly instead of growing
// unbounded. Every setStatus caller shares it.
const STATUS_MAX_CHARS = 280;

const setStatus = (message) => {
  setText(refs.status, sanitizeUIText(message, STATUS_MAX_CHARS));
};

const loadUser = async () => {
  try {
    const user = await desktopBridge.getCurrentUser();
    if (refs.userName) setText(refs.userName, user.name || user.username);
    if (refs.userAvatar) {
      const initials = (user.name || user.username || "??")
        .split(" ")
        .map((n) => n[0])
        .join("")
        .toUpperCase()
        .slice(0, 2);
      setText(refs.userAvatar, initials);
    }
  } catch (_err) {
    if (refs.userName) setText(refs.userName, "Unknown User");
  }
};

const loadFooterVersion = async () => {
  const footerVersionEl = byId("footerVersion");
  if (!footerVersionEl) return;
  const maxAttempts = 15;

  for (let attempt = 0; attempt < maxAttempts; attempt += 1) {
    try {
      const version = String(await desktopBridge.getVersion()).trim();
      if (version) {
        const normalized = version.startsWith("v") ? version : `v${version}`;
        setText(footerVersionEl, normalized);
        if (refs.footerVersion && refs.footerVersion !== footerVersionEl) {
          setText(refs.footerVersion, normalized);
        }
        return;
      }
    } catch (_err) {
      // Bridge may not be fully ready during early bootstrap.
    }

    if (attempt < maxAttempts - 1) {
      await new Promise((resolve) => setTimeout(resolve, 300));
    }
  }

  setText(footerVersionEl, "v--");
};

const showToast = (message, type = "success") => {
  toast.show(message, type);
};

export const toggleModalBlur = (isVisible) => {
  const mainContent = byId("mainContent");
  if (!mainContent) return;
  if (isVisible) {
    mainContent.classList.add("blur-xs", "pointer-events-none", "select-none", "opacity-50");
  } else {
    mainContent.classList.remove("blur-xs", "pointer-events-none", "select-none", "opacity-50");
  }
};

window.addEventListener("govard:blur", (e) => {
  toggleModalBlur(!!e.detail?.isVisible);
});

const showConfirm = ({
  title,
  message,
  icon = "help",
  confirmText = "Confirm",
  cancelText = "Cancel",
  danger = false,
}) => {
  return new Promise((resolve) => {
    if (
      !refs.confirmModal ||
      !refs.confirmTitle ||
      !refs.confirmMessage ||
      !refs.confirmConfirmBtn ||
      !refs.confirmCancelBtn
    ) {
      // Fallback if elements are missing
      resolve(confirm(message || "Are you sure?"));
      return;
    }

    refs.confirmTitle.textContent = title || "Confirm Action";
    // The dialog renders rich markup (line breaks, muted notes), so the
    // message goes through the br/small allowlist instead of raw innerHTML:
    // a future caller interpolating dynamic text cannot smuggle a tag in.
    refs.confirmMessage.innerHTML =
      sanitizeRichConfirmHTML(message) || "Are you sure you want to proceed?";
    if (refs.confirmIcon) refs.confirmIcon.textContent = icon;
    refs.confirmConfirmBtn.textContent = confirmText;
    refs.confirmCancelBtn.textContent = cancelText;
    refs.confirmConfirmBtn.classList.toggle("is-danger", Boolean(danger));

    // Baseline dialog focus contract, mirroring ui/modal.js's confirm path:
    // opening moves focus into the dialog, closing hands it back.
    const restoreConfirmFocus = rememberFocus();
    const onConfirm = () => {
      cleanup();
      resolve(true);
    };
    const onCancel = () => {
      cleanup();
      resolve(false);
    };
    const cleanup = () => {
      toggleModalBlur(false);
      refs.confirmModal.classList.remove("is-visible");
      refs.confirmConfirmBtn.classList.remove("is-danger");
      refs.confirmConfirmBtn.removeEventListener("click", onConfirm);
      refs.confirmCancelBtn.removeEventListener("click", onCancel);
      refs.confirmModal.inert = true;
      restoreConfirmFocus();
    };

    refs.confirmConfirmBtn.addEventListener("click", onConfirm);
    refs.confirmCancelBtn.addEventListener("click", onCancel);
    toggleModalBlur(true);
    refs.confirmModal.classList.add("is-visible");
    refs.confirmModal.inert = false;
    if (refs.confirmCancelBtn) {
      refs.confirmCancelBtn.focus();
    } else {
      focusFirstElement(refs.confirmModal);
    }
  });
};

const showLoadingToast = (
  title = "Processing...",
  type = "info",
  initialLine = "Please wait...",
) => {
  const loadingToast = toast.showStreaming(title, type, { dedupeKey: false });
  if (loadingToast && initialLine) {
    loadingToast.update(initialLine);
    return loadingToast;
  }

  const container = refs.toastContainer;
  if (!container) {
    return null;
  }

  // Headless fallback: the toast module captured no container at startup, so
  // this path builds the element by hand. It keeps the toast contract anyway:
  // the kind goes through the shared allowlist and every string through the
  // shared sanitizer, so ANSI/control bytes and hostile kinds cannot reach
  // the DOM here either.
  const safeKind = toastKind(type, "info");
  const safeTitle =
    sanitizeUIText(title, STATUS_MAX_CHARS).trim() || "Processing...";
  const safeInitialLine =
    sanitizeUIText(initialLine, STATUS_MAX_CHARS).trim() || "Please wait...";

  const item = document.createElement("div");
  item.className = `toast toast--${safeKind} group`;
  item.innerHTML = `
    <div class="toast-indicator"></div>
    <div class="toast-icon-wrapper">
      <span class="material-symbols-outlined toast-icon">info</span>
    </div>
    <div class="toast-content">
      <div style="display:flex; align-items:center; gap:8px;">
        <p class="toast-message" style="font-weight:600; margin:0;">${escapeHTML(safeTitle)}</p>
        <span class="toast-spinner inline-block w-3 h-3 border-2 border-white/30 border-t-white rounded-full animate-spin"></span>
      </div>
      <p class="toast-stream-line text-xs font-mono opacity-80 mt-1">${escapeHTML(safeInitialLine)}</p>
    </div>
    <button class="toast-close" aria-label="Close">
      <span class="material-symbols-outlined">close</span>
    </button>
  `;
  container.appendChild(item);
  requestAnimationFrame(() => item.classList.add("is-visible"));

  const lineEl = item.querySelector(".toast-stream-line");
  const spinnerEl = item.querySelector(".toast-spinner");
  const iconEl = item.querySelector(".toast-icon");
  const closeBtn = item.querySelector(".toast-close");

  let removed = false;
  const remove = () => {
    if (removed || item.classList.contains("is-removing")) return;
    removed = true;
    item.classList.add("is-removing");
    item.classList.remove("is-visible");
    setTimeout(() => {
      item.remove();
    }, 500);
  };

  if (closeBtn) {
    closeBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      remove();
    });
  }

  return {
    update: (line) => {
      if (lineEl && line) {
        lineEl.textContent = sanitizeUIText(line, STATUS_MAX_CHARS);
      }
    },
    close: (finalLabel, finalType = "success") => {
      if (spinnerEl) spinnerEl.style.display = "none";
      if (lineEl && finalLabel) {
        lineEl.textContent = sanitizeUIText(finalLabel, STATUS_MAX_CHARS);
      }
      const finalKind = toastKind(finalType, "success");
      const iconByType = {
        success: "check_circle",
        error: "report",
        warning: "warning",
        info: "info",
      };
      if (iconEl) {
        iconEl.textContent = iconByType[finalKind] || "check_circle";
      }
      item.className = `toast toast--${finalKind} group is-visible`;
      setTimeout(remove, 4000);
    },
  };
};

const resolveSyncConfigForPreset = async (preset) => {
  const state = getState();
  const project = state.selectedProject;
  const payload = await desktopBridge.getSyncPresetOptions(project || "", preset);
  const optionsDef = Array.isArray(payload?.options) ? payload.options : [];

  const currentConfigs = state.syncConfigs || {};
  // The default overlay lives in modules/remotes.js next to the island that
  // shares it; this flow only fetches the definitions and persists the result.
  const currentConfig = resolveSyncPresetConfig(optionsDef, currentConfigs[preset] || {});

  setState({
    syncConfigs: { ...currentConfigs, [preset]: currentConfig },
  });

  return currentConfig;
};

const selectProject = async (project) => {
  if (!project) return;
  // Normalize: if it's a path, use basename
  const normalized = project.includes("/") || project.includes("\\")
    ? project.split(/[\\/]+/).filter(Boolean).pop()
    : project;

  setState({ selectedProject: normalized });
  if (refs.envSelector) refs.envSelector.value = normalized;
  if (refs.logSelector) refs.logSelector.value = normalized;

  await switchSidebarMode("environments", { silent: true, skipLogs: true });

  const currentTab = document.querySelector(".tab-content.active")?.id;
  if (!currentTab || currentTab === "tab-global-services") {
    switchTab("dashboard");
  }

  await syncProjectSelectorsFrom("env");
  await refreshDashboard({ silent: true });

  const activeTabId = document
    .querySelector(".tab-content.active")
    ?.id?.replace("tab-", "");

  if (activeTabId === "logs") {
    void logsApi.refresh();
  } else if (activeTabId === "remotes") {
    remotesApi.refresh();
  } else if (activeTabId === "tools") {
    void toolPaletteApi.refresh();
  } else if (activeTabId === "data") {
    void dataTabApi.refresh();
  }
};

const switchTab = (tabId) => {
  setState({ activeTab: tabId });
  // Hiding the logs tab stops env live first: the island's stopLive flips its
  // mode, whose effect cleanup stops the backend stream too, so no orphaned
  // stream outlives the tab.
  const activeTab = document.querySelector(".tab-content.active")?.id || "";
  if (shouldStopEnvLiveOnTabSwitch({ nextTab: tabId, activeTab })) {
    void logsApi.stopLive();
  }

  const tabLinks = document.querySelectorAll('[data-action="switch-tab"]');
  const tabContents = document.querySelectorAll(".tab-content");

  tabLinks.forEach((l) => {
    l.className = "border-transparent text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:border-slate-300 dark:hover:border-slate-500 whitespace-nowrap py-3 px-4 border-b-2 font-bold text-sm flex items-center gap-2 transition-all";
    if (l instanceof HTMLElement && l.dataset.tab === tabId) {
      l.className = "border-primary text-primary dark:text-white whitespace-nowrap py-3 px-4 border-b-2 font-bold text-sm flex items-center gap-2 transition-all active";
    }
  });

  tabContents.forEach((c) => {
    c.classList.remove("active");
    c.classList.add("hidden");
  });

  const content = byId("tab-" + tabId);
  if (content) {
    content.classList.remove("hidden");
    content.classList.add("active");
  }

  const scrollContainer = byId("unifiedScrollContainer");
  const hero = byId("projectHero");
  const tabs = byId("tabsHeader");

  const tabsInner = byId("tabsHeaderInner");

  if (scrollContainer && hero && tabs && tabsInner) {
    const showHero = ["dashboard", "remotes", "logs", "deploy", "operations", "tools", "data"].includes(tabId);
    hero.classList.toggle("hidden", !showHero);
    const showPrimaryTabs = tabId !== "global-services";

    if (tabId === "dashboard") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
      refreshDashboard();
    } else if (tabId === "remotes") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
      remotesApi.refresh();
    } else if (tabId === "logs") {
      scrollContainer.classList.remove("overflow-y-auto");
      scrollContainer.classList.add("overflow-hidden");
      setState({ selectedService: "all" });
      refreshServiceSelector();
      void logsApi.refresh();
    } else if (tabId === "deploy") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
      void deployApi.refresh({ silent: true });
    } else if (tabId === "operations") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
      void operationCenterApi.refresh();
    } else if (tabId === "tools") {
      scrollContainer.classList.remove("overflow-y-auto");
      scrollContainer.classList.add("overflow-hidden");
      void toolPaletteApi.refresh();
    } else if (tabId === "data") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
      void dataTabApi.refresh();
    } else if (tabId === "global-services") {
      scrollContainer.classList.add("overflow-y-auto");
      scrollContainer.classList.remove("overflow-hidden");
    }

    // Standardize header styling across all tabs
    tabs.className = showPrimaryTabs
      ? "border-b border-border-primary shrink-0 bg-background-dark sticky top-0 z-10 w-full"
      : "hidden";
    tabsInner.className = "w-full";
  }
};

const switchSidebarMode = async (mode, options = {}) => {
  const normalized =
    mode === "environments" ? "environments" : "global-services";
  setState({ sidebarMode: normalized });

  if (refs.sidebarPanelEnvironments) {
    refs.sidebarPanelEnvironments.classList.remove("hidden");
  }
  if (refs.sidebarEnvActions) {
    refs.sidebarEnvActions.classList.remove("hidden");
  }
  if (normalized === "global-services") {
    switchTab("global-services");
    await globalServicesController.refresh({ silent: Boolean(options.silent) });
    if (!options.skipLogs) {
      await globalLogsApi.refreshLogs();
    }
    return;
  }

  await globalLogsApi.stopLive();
  const activeTabId = document
    .querySelector(".tab-content.active")
    ?.id?.replace("tab-", "");
  if (!activeTabId || activeTabId === "global-services") {
    switchTab("dashboard");
  }
};

const showSystemNotification = (title, body) => {
  if (
    typeof window === "undefined" ||
    typeof window.Notification === "undefined"
  ) {
    return;
  }
  if (window.Notification.permission === "granted") {
    new window.Notification(title, { body });
    return;
  }
  if (window.Notification.permission === "default") {
    window.Notification.requestPermission().then((permission) => {
      if (permission === "granted") {
        new window.Notification(title, { body });
      }
    });
  }
};

// The toast buttons on an operation notification call back into the real
// operation surface: Retry replays the exact record bound at notify time
// through the OperationService, Open-logs opens the project's logs view.
// An unbound Retry fails closed as record unavailable without dispatching;
// backend refusals (no replay path, redacted args) surface as error toasts,
// mirroring the Operation Center island's failed-only retry contract.
const handleOperationNotificationAction = (id, note = {}) => {
  const target = notificationActionTarget(id, note);
  if (target.kind === "retry") {
    desktopBridge
      .retryOp(target.id)
      .then(() => setStatus(`Retrying ${target.id}...`))
      .catch((err) => showToast(`Could not retry ${target.id}: ${err}`, "error"));
    return;
  }
  if (target.kind === "open-logs") {
    if (!target.project) {
      switchTab("logs");
      return;
    }
    // "all" scope: the failure may come from any service, so open-logs shows the project's full log stream.
    void openServiceContext(target.project, "all");
    return;
  }
  showToast(target.reason || "Record unavailable for retry.", "error");
};

if (hasEventRuntime()) {
  onEvent("operations:notification", (payload = {}) => {
    const note = normalizeNotification(payload);
    const title = note.title || "Govard operation update";
    const body = note.body.trim() || title;
    // The tone trusts the backend level (see notificationLevel): the watcher
    // already classifies each event, so no body-substring override here.
    const level = notificationLevel(note);
    if (note.actions.length > 0) {
      toast.showOpMessage({ title, hint: body, actions: note.actions }, level, (id) =>
        handleOperationNotificationAction(id, note),
      );
    } else {
      showToast(body || title, level);
    }
    showSystemNotification(title, body || title);
  });
}

const loadDashboard = async () => {
  try {
    const data = await desktopBridge.getDashboard();
    return normalizeDashboardPayload(data);
  } catch (err) {
    console.error("Dashboard fetch error caught!", err);
    throw err;
  }
};

const syncProjectState = () => {
  const state = getState();
  const selectedProject =
    refs.envSelector?.value ||
    refs.logSelector?.value ||
    state.selectedProject ||
    "";
  setState({ selectedProject });
};

// The service strip lives inside the logs island now, so this resolves the
// selection against whatever the refreshed environment list still offers and
// writes it to the store, where the island reads it (spec D6). main.js keeps
// calling it because the selection is shared state: switching to the logs tab,
// opening a service's logs, and a dashboard refresh all go through here.
const refreshServiceSelector = () => {
  const state = getState();
  const { service } = resolveServiceTargets(
    state.environments,
    state.selectedProject,
    state.selectedService,
  );
  setState({ selectedService: service });
};

// Assigned where the health controller is created below; null until then so
// project switches during early init stay safe.
let healthController = null;
const setSelectedProject = (project) => {
  const value = String(project || "").trim();
  if (!value) return;
  setState({ selectedProject: value });
  // Health banners are keyed per project: re-derive this project's banners
  // (loading/empty meanwhile, never the previous project's).
  if (healthController) {
    void healthController.selectHealthProject(value);
  }
  if (refs.logSelector && refs.logSelector.value !== value) {
    refs.logSelector.value = value;
  }
  if (refs.envSelector && refs.envSelector.value !== value) {
    refs.envSelector.value = value;
  }
};

const openServiceContext = async (project, service) => {
  const selectedProject = String(
    project || getState().selectedProject || "",
  ).trim();
  if (!selectedProject) {
    setStatus("Select an environment first.");
    return;
  }

  setSelectedProject(selectedProject);
  switchTab("logs");

  const selectedService =
    String(service || "all")
      .trim()
      .toLowerCase() || "all";
  setState({ selectedService });
  refreshServiceSelector();

  await logsApi.refresh();
};

// The footer readout is a React island that owns its own polling interval;
// refreshDashboard reaches it through the function it registers, and the island
// hands the stub back on unmount. The preview (preview/bootstrap.js) sets a
// short interval so a behaviour test can observe the polling stop on unmount;
// production never defines that global.
const activityStripIsland = mountIsland(
  "activityStripIsland",
  createElement(ActivityStrip, {
    bridge: desktopBridge,
    onOpen: () => switchTab("operations"),
    onStatus: setStatus,
    onToast: showToast,
  }),
);

const METRICS_REFRESH_STUB = async () => null;
let refreshMetrics = METRICS_REFRESH_STUB;
const metricsIsland = mountIsland(
  "metricsIsland",
  createElement(MetricsFooter, {
    bridge: desktopBridge,
    onStatus: setStatus,
    registerRefresh: (fn) => {
      refreshMetrics = fn || METRICS_REFRESH_STUB;
    },
    intervalMs: window.__govardPreviewMetricsIntervalMs ?? 15000,
  }),
);
if (window.__govardPreviewMetricsIntervalMs) window.__govardMetricsIsland = metricsIsland;

// The logs tab is an island too: it owns the markup the vanilla tab used to
// inject, plus the live interval and the logs:* subscriptions the controller
// could never clean up after. main.js keeps its own triggers (tab switch,
// dashboard refresh, project change) through the controller the island
// registers, so no path fetches the same buffer twice. The preview
// (preview/bootstrap.js) shortens the poll and exposes the island so a
// behaviour test can watch it stop on unmount; production defines no such
// global.
const LOGS_API_STUB = {
  refresh: async () => null,
  selectionChanged: async () => {},
  stopLive: () => {},
};
let logsApi = LOGS_API_STUB;
const logsIsland = mountIsland(
  "logsIsland",
  createElement(LogsTab, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    registerController: (api) => {
      logsApi = api || LOGS_API_STUB;
    },
    livePollMs: window.__govardPreviewLogsPollMs ?? 2000,
  }),
);
if (window.__govardPreviewLogsPollMs) window.__govardLogsIsland = logsIsland;

// The remotes tab and its sync dialog are islands over the same seam the logs
// tab uses: each registers the imperative API main.js still calls, and every
// control they own calls back into main.js. The card buttons that open the
// dialog live inside the list island and the dialog lives in its own mount
// point, so the list hands the open request up and main.js routes it down.
const REMOTES_API_STUB = {
  refresh: async () => {},
  runSync: async () => {},
};
let remotesApi = REMOTES_API_STUB;
const SYNC_MODAL_API_STUB = {
  open: async () => {},
  close: () => {},
};
let syncModalApi = SYNC_MODAL_API_STUB;

const remotesIsland = mountIsland(
  "remotesIsland",
  createElement(RemotesList, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    onOpenSyncModal: (remote, preset) => void syncModalApi.open(remote, preset),
    // Deploy opens the Deploy tab with that remote selected and starts nothing.
    onOpenDeploy: (remote) => {
      deployApi.selectRemote(remote);
      switchTab("deploy");
    },
    // A finished or failed sync refreshes the dashboard, which is what reloads
    // the remotes list itself - the island is the reader of the same store.
    onSyncSettled: () => refreshDashboard({ silent: true }),
    registerApi: (api) => {
      remotesApi = api || REMOTES_API_STUB;
    },
  }),
);

// The deploy tab is a read-only island over the DeployService routes: releases,
// status and plan/check panes for the picked remote. It registers the same
// refresh API shape the other tabs use, so tab switches and dashboard refreshes
// reach it without a second fetch path.
const DEPLOY_API_STUB = {
  refresh: async () => {},
  selectRemote: () => {},
};
let deployApi = DEPLOY_API_STUB;

const deployIsland = mountIsland(
  "deployIsland",
  createElement(DeployPanel, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    registerApi: (api) => {
      deployApi = api || DEPLOY_API_STUB;
    },
  }),
);

// The tools tab is an island over the same seam the logs tab uses: it
// registers the imperative API main.js still calls on tab switches.
const TOOL_PALETTE_API_STUB = {
  refresh: async () => {},
};
let toolPaletteApi = TOOL_PALETTE_API_STUB;
const toolPaletteIsland = mountIsland(
  "toolPaletteIsland",
  createElement(ToolPalette, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    registerApi: (api) => {
      toolPaletteApi = api || TOOL_PALETTE_API_STUB;
    },
  }),
);

const syncModalIsland = mountIsland(
  "syncOptionsModalMount",
  createElement(SyncModal, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    onModalBlur: toggleModalBlur,
    onConfirmSync: ({ remote, preset, config }) => {
      void remotesApi.runSync({
        project: getState().selectedProject,
        remoteName: remote,
        preset,
        config,
      });
    },
    registerApi: (api) => {
      syncModalApi = api || SYNC_MODAL_API_STUB;
    },
  }),
);

// The operations tab is an island over the OperationService surface: the
// running list with real cancel plus history with a Retry where the backend
// allows replay. It refreshes itself on operations:changed and
// operations:notification; main.js keeps a refresh handle for tab switches,
// handed back on unmount.
const OPERATIONS_API_STUB = {
  refresh: async () => {},
};
let operationCenterApi = OPERATIONS_API_STUB;
const operationCenterIsland = mountIsland(
  "operationCenterIsland",
  createElement(OperationCenter, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    registerApi: (api) => {
      operationCenterApi = api || OPERATIONS_API_STUB;
    },
  }),
);

// The data tab is an island over the same seam the logs tab uses: it
// registers the imperative API main.js still calls on tab switches and
// project changes, and every control calls back through the bridge.
const DATA_TAB_API_STUB = {
  refresh: async () => {},
};
let dataTabApi = DATA_TAB_API_STUB;
const dataTabIsland = mountIsland(
  "dataTabIsland",
  createElement(DataTab, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    registerApi: (api) => {
      dataTabApi = api || DATA_TAB_API_STUB;
    },
  }),
);





// The sidebar's loading frame is a store flag the list island reads: main.js
// raises it instead of writing skeleton markup into a subtree React owns. The
// metric skeletons went with the footer tiles (#425).
const renderAllSkeletons = () => {
  setState({ envListLoading: true });
};

// The orchestration lives in modules/dashboard-refresh.js (dependency-injected
// for node tests); main.js only binds the production collaborators. The panel
// closures read the `let` bindings at call time because islands re-register
// them after mount.
const refreshDashboard = createDashboardRefresher({
  loadDashboard,
  getState,
  setState,
  projectKey,
  selectProject: setSelectedProject,
  refreshServiceSelector,
  renderAllSkeletons,
  setStatus,
  panels: {
    refreshMetrics: (opts) => refreshMetrics(opts),
    refreshRemotes: (opts) => remotesApi.refresh(opts),
    refreshGlobalServices: (opts) => globalServicesController.refresh(opts),
    refreshLogs: () => logsApi.refresh(),
    loadFooterVersion: () => loadFooterVersion(),
  },
});

const onboardingController = createOnboardingController({
  bridge: desktopBridge,
  refs,
  onStatus: setStatus,
  onToast: showToast,
  onProjectAdded: refreshDashboard,
  onSelectProject: selectProject,
  onRunBootstrapSync: async ({ projectPath, remoteName, preset, config }) => {
    const normalizedProjectPath = String(projectPath || "").trim();
    const normalizedRemote = String(remoteName || "").trim();
    const normalizedPreset = String(preset || "full")
      .trim()
      .toLowerCase();
    if (!normalizedProjectPath || !normalizedRemote) {
      return;
    }

    // 1. Select the project (normalized name)
    const projectName = normalizedProjectPath.split(/[\\/]+/).filter(Boolean).pop();
    await selectProject(projectName || normalizedProjectPath);

    // 2. Clear onboarding modal if still open
    onboardingController.toggleModal(false);

    // 3. Switch to Remotes tab (this also calls remotesApi.refresh() internally)
    switchTab("remotes");

    // 4. Force refresh to finish before exposing progress UI
    await remotesApi.refresh();

    const resolvedConfig =
      config && Object.keys(config).length > 0
        ? { ...config }
        : await resolveSyncConfigForPreset(normalizedPreset);

    // 5. Run sync which will unhide the progress container in Remotes tab
    await remotesApi.runSync({
      project: projectName || normalizedProjectPath,
      remoteName: normalizedRemote,
      preset: normalizedPreset,
      config: resolvedConfig,
    });
  },
  getExistingDomains: () =>
    (getState().environments || [])
      .map((item) => ({
        domain: String(item?.domain || item?.Domain || "")
          .trim()
          .toLowerCase(),
        project: String(
          item?.project || item?.Project || item?.name || item?.Name || "",
        )
          .trim()
          .toLowerCase(),
      }))
      .filter((entry) => entry.domain),
});

// The onboarding modal is the settings drawer's shape, for the same reason: the
// controller is a 700-line wizard that writes into 33 elements and is covered by
// DOM-coupled unit tests, so the island renders the structure once and hands it
// the elements it needs. The controller captured `refs` by reference, so this
// assign is all it takes for its lookups to see them; `open-onboarding` keeps
// calling the controller, which still owns the modal's visibility.
const ONBOARDING_API_STUB = { open: () => {} };
let onboardingApi = ONBOARDING_API_STUB;

const onboardingIsland = mountIsland(
  "onboardingModalMount",
  createElement(OnboardingModal, {
    controller: onboardingController,
    registerRefs: (islandRefs) => {
      Object.assign(refs, islandRefs);
    },
    registerApi: (api) => {
      onboardingApi = api || ONBOARDING_API_STUB;
    },
  }),
);

const actionsController = createActionsController({
  bridge: desktopBridge,
  getProject: () => getState().selectedProject,
  refreshDashboard,
  onStatus: setStatus,
  onToast: showToast,
  onToastLoading: showLoadingToast,
});

const settingsController = createSettingsController({
  bridge: desktopBridge,
  refs,
  onStatus: setStatus,
  onToast: showToast,
  onApply: (settings) => setText(byId("openIdeHint"), editorHintLabel(settings.codeEditor)),
});

// The update prompt is a React island over a headless model; the model owns the
// background check timers and the dismissed-version and settings-drawer rules.
// The preview (preview/bootstrap.js) asks for the model on window so a
// behaviour test can drive checks itself; production never defines that global.
const updateNotifierModel = createUpdateNotifierModel({
  settingsController,
  onStatus: setStatus,
  isSettingsDrawerOpen: () =>
    Boolean(refs.settingsDrawer) && !refs.settingsDrawer.classList.contains("hidden"),
});
const updatePromptIsland = mountIsland(
  "updatePromptIsland",
  createElement(UpdatePrompt, { model: updateNotifierModel }),
);
if (window.__govardPreviewExposeUpdatePrompt) window.__govardUpdatePromptModel = updateNotifierModel;

const setSettingsDrawerOpen = (open) => {
  settingsController.toggleDrawer(open);
  updateNotifierModel.syncWithSettingsDrawer();
};

// The settings drawer is an island that keeps its controller rather than porting
// it (spec, island contract): the controller's update state machine is covered by
// unit tests against fake refs, so the island renders the structure once and
// hands the controller the real elements through the seam it already had
// (updateRefs). main.js still creates the controller because the update-notifier
// model holds that exact object, and it keeps the open/close contract below,
// which isSettingsDrawerOpen and the update prompt both read.
const resetSettings = async () => {
  const confirmed = await showConfirm({
    title: "Reset Settings",
    message:
      "Are you sure you want to reset all settings to defaults?<br><small class='text-text-tertiary opacity-70'>This will overwrite your proxy, IDE, and UI preferences.</small>",
    icon: "restart_alt",
    confirmText: "Reset Defaults",
    cancelText: "Cancel",
  });

  if (confirmed) {
    await settingsController.reset();
  }
};

const settingsIsland = mountIsland(
  "settingsDrawerMount",
  createElement(SettingsDrawer, {
    bridge: desktopBridge,
    controller: settingsController,
    onOpenChange: setSettingsDrawerOpen,
    onResetSettings: resetSettings,
    onToast: showToast,
    registerRefs: (islandRefs) => {
      Object.assign(refs, islandRefs);
      settingsController.updateRefs(refs);
    },
  }),
);

// The dashboard's four surfaces are islands over the same store. Every control
// they own calls back into the code that already handled it: the environment
// actions live in actions.js (main.js only forwards), selectProject and
// openServiceContext are main.js's own, and the terminal/copy bodies are the
// delegate branches deleted with this change.
const environmentListIsland = mountIsland(
  "envList",
  createElement(EnvironmentList, {
    onSelect: (project) => void selectProject(project),
    onToggle: (project) => void actionsController.handle("toggle-env", project),
    onSwitchSidebarMode: () => void switchSidebarMode("global-services"),
    onRetry: () => void refreshDashboard(),
    onOpenOnboarding: () => onboardingApi.open(),
  }),
);
const projectHeroIsland = mountIsland(
  "projectHero",
  createElement(ProjectHero, {
    onAction: (action, project) => void actionsController.handle(action, project),
    onRetry: () => void refreshDashboard(),
    onOpenOnboarding: () => onboardingApi.open(),
  }),
);
const activeServicesIsland = mountIsland(
  "activeServicesList",
  createElement(ActiveServices, {
    onOpenLogs: (project, service) =>
      void openServiceContext(project, service, "logs"),
    onOpenTerminal: (project, service) => {
      if (!project || !service) return;
      desktopBridge
        .startServiceTerminalInOS(project, service, "", "sh")
        .catch((err) => showToast(`Failed to launch OS Terminal: ${err}`, "error"));
    },
  }),
);
const envVarsIsland = mountIsland(
  "envVarsList",
  createElement(EnvVars, {
    onCopy: (text) => {
      if (!text) return;
      navigator.clipboard
        .writeText(text)
        .then(() => showToast("Copied to clipboard!", "success"))
        .catch((err) => showToast(`Failed to copy: ${err}`, "error"));
    },
  }),
);

const globalServicesController = createGlobalServicesController({
  bridge: desktopBridge,
  getState,
  setState,
  onStatus: setStatus,
  onToast: showToast,
});

// The ops deck and the card list are islands over that controller: it publishes
// the snapshot, the feedback line and the selected service into the store, and
// each island derives what it renders from them (D6). Their controls call back
// into the controller, which stays the only thing that talks to the bridge for
// these actions, so the routing-settle loop and the refresh cadence are
// unchanged. The Logs panel is still vanilla markup in this change.
healthController = createHealthController({
  bridge: desktopBridge,
  getState,
  setState,
  onStatus: setStatus,
  onToast: showToast,
});

// Health actions scope to the selected project ("" when none). Banners are
// keyed per project scope in the store; the Go side hard-refuses
// project-touching fixes with no usable scope.
const healthProject = () => String(getState().selectedProject || "");
const healthCallbacks = {
  project: "",
  onRunDoctor: () => void healthController.runDoctor(healthProject()),
  onCancelDoctor: () => void healthController.cancelDoctor(),
  onApplySafeFix: (check) => void healthController.applySafeFix(healthProject(), check),
  onPreviewFix: (check) => void healthController.previewFix(healthProject(), check),
  onConfirmPreview: () => {
    // The token lives in module-local controller state, never the store.
    const pending = healthController.pendingPreview();
    const report = selectDoctorEntry(getState()).report;
    const check = (report?.checks || []).find((item) => item.id === pending.checkId);
    if (!check) {
      return;
    }
    void healthController.applyFix(healthProject(), check, pending.previewId, true);
  },
  onClosePreview: () => healthController.closePreview(),
  onRunAudit: () => void healthController.runAudit(healthProject()),
  onCancelAudit: () => void healthController.cancelAudit(),
};
onEvent("audit:progress", (payload = {}) => healthController.handleAuditProgress(payload));
// Fill the audit banner from the persisted last result without running
// anything; a miss is neutral (never-ran state), never an error toast.
// Then recover any audit or doctor run that started before this panel
// mounted, so its Cancel is available immediately.
void healthController.refreshBanner(healthProject());
void healthController.recoverAuditOp(healthProject());
void healthController.recoverDoctorOp(healthProject());

const globalHealthIsland = mountIsland(
  "globalHealthIsland",
  createElement(GlobalHealthHeader, {
    onBulkAction: (action) => globalServicesController.runBulkAction(action),
    health: healthCallbacks,
  }),
);

const globalServicesListIsland = mountIsland(
  "globalServicesList",
  createElement(GlobalServicesList, {
    onSelectService: (serviceId) =>
      globalServicesController.selectService(serviceId),
    onServiceAction: (action, serviceId) =>
      globalServicesController.runServiceAction(action, serviceId),
  }),
);

// The log pane registers the two things main.js still drives in it: the two
// refreshes and the stop-on-leave. Its poll and its three event subscriptions
// belong to the island, so unmounting is what stops them.
const GLOBAL_LOGS_API_STUB = {
  refreshLogs: async () => {},
  stopLive: async () => {},
};
let globalLogsApi = GLOBAL_LOGS_API_STUB;

const globalLogsIsland = mountIsland(
  "globalLogsIsland",
  createElement(GlobalLogsPanel, {
    bridge: desktopBridge,
    onStatus: setStatus,
    onToast: showToast,
    onFeedback: (message, tone) => raiseActionFeedback(setState, message, tone),
    registerApi: (api) => {
      globalLogsApi = api || GLOBAL_LOGS_API_STUB;
    },
    pollMs: window.__govardPreviewGlobalLogsPollMs ?? 2000,
  }),
);
if (window.__govardPreviewGlobalLogsPollMs) {
  window.__govardGlobalLogsIsland = globalLogsIsland;
}

document.addEventListener("click", async (event) => {
  const target = event.target;
  if (!(target instanceof HTMLElement)) {
    return;
  }

  const action = target.closest("[data-action]")?.dataset.action;
  const targetElement = target.closest("[data-action]");
  if (!action) {
    return;
  }
  event.preventDefault();

  if (action === "open-onboarding") {
    // The island owns opening now: it toggles the modal the controller renders
    // into and re-asks for the framework list, which is fetched data.
    onboardingApi.open();
    return;
  }
  if (action === "open-settings") {
    setSettingsDrawerOpen(true);
    return;
  }
  if (action === "switch-tab") {
    const tab = targetElement.dataset.tab;
    if (tab) {
      switchTab(tab);
    }
    return;
  }

  await actionsController.handle(action, targetElement.dataset.env || "");
});

const bindRuntimeListeners = () => {
  if (hasEventRuntime()) {
    onEvent("onboarding:progress", (payload = {}) => {
      onboardingController.handleProgress(payload);
    });
  }

  if (refs.refresh) {
    refs.refresh.addEventListener("click", () => {
      refreshDashboard();
    });
  }

  if (refs.openSettings) {
    refs.openSettings.addEventListener("click", () =>
      setSettingsDrawerOpen(true),
    );
  }

  if (refs.hardReset) {
    refs.hardReset.addEventListener("click", async () => {
      const confirmed = await showConfirm({
        title: "Restart Govard Desktop",
        message:
          "Are you sure you want to restart Govard Desktop?<br><small class='text-text-tertiary opacity-70'>This will reload the application process.</small>",
        icon: "restart_alt",
        confirmText: "Restart",
        cancelText: "Cancel",
      });

      if (!confirmed) {
        return;
      }
      showToast("Restarting application...", "info");
      try {
        await desktopBridge.restartDesktopApp();
      } catch (err) {
        showToast(`Restart failed: ${err}`, "error");
      }
    });
  }
};

document.addEventListener("keydown", (event) => {
  const target = event.target;
  if (target instanceof HTMLElement) {
    const isNativeControl = Boolean(
      target.closest("button, input, select, textarea, a"),
    );
    if (!isNativeControl && (event.key === "Enter" || event.key === " ")) {
      const actionTarget = target.closest('[data-action][role="button"]');
      if (actionTarget instanceof HTMLElement) {
        event.preventDefault();
        actionTarget.click();
        return;
      }
    }
  }

  if (event.key === "Escape") {
    setSettingsDrawerOpen(false);
  }
  if ((event.ctrlKey || event.metaKey) && event.key === ",") {
    event.preventDefault();
    setSettingsDrawerOpen(true);
  }
});

const syncProjectSelectorsFrom = async (source) => {
  if (source === "env") {
    // envSelector is the source of truth if logSelector is gone
  }
  syncProjectState();
  refreshServiceSelector();
  // The island decides whether a changed selection means "restart the stream"
  // or "reload the buffer" - the live mode lives there now.
  await logsApi.selectionChanged();
  await remotesApi.refresh({ silent: true });
};

const bindDynamicControlListeners = () => {
  if (refs.envSelector) {
    refs.envSelector.addEventListener("change", async () => {
      await syncProjectSelectorsFrom("env");
    });
  }



};

if (window.matchMedia) {
  window
    .matchMedia("(prefers-color-scheme: dark)")
    .addEventListener("change", () => {
      if ((refs.themeSelect?.value || "system") === "system") {
        settingsController.load();
      }
    });
}

const bootstrap = async () => {
  try {
    setStatus("Status: Initializing...");
    setState({
      selectedService: "all",
      selectedSeverity: "all",
      logQuery: "",
      globalLogSeverity: "all",
      globalLogQuery: "",
    });

    // Run core loads in parallel
    await Promise.allSettled([
      loadUser(),
      loadFooterVersion(),
      settingsController.load(),
      refreshDashboard(),
      onboardingController.loadFrameworkOptions(),
    ]).catch((e) => console.error("Parallel bootstrap error:", e));
    if (getState().sidebarMode === "global-services") {
      await globalLogsApi.refreshLogs();
    }
    await loadFooterVersion();
    setTimeout(() => {
      loadFooterVersion();
    }, 1500);

    updateNotifierModel.scheduleBackgroundChecks();
    setStatus("Status: Ready");
  } catch (err) {
    console.error("Bootstrap fatal error:", err);
    setStatus("Status: Error");
  }
};

let markBootSettled;
/** Resolves once every boot load has settled, whether it succeeded or not. */
export const bootSettled = new Promise((resolve) => {
  markBootSettled = resolve;
});

const initApp = () => {
  console.log("==> App Initializing! <==");
  try {
    initUI();
    bindRuntimeListeners();
    bindDynamicControlListeners();
    switchTab("dashboard");
    const sidebar = switchSidebarMode(getState().sidebarMode, {
      silent: true,
      skipLogs: true,
    }).catch((err) => {
      console.error("Failed to initialize sidebar mode:", err);
    });
    void Promise.all([sidebar, bootstrap()]).then(markBootSettled);
  } catch (err) {
    console.error("Error in app initialization:", err);
  }
};

if (document.readyState === "loading") {
  window.addEventListener("DOMContentLoaded", initApp);
} else {
  initApp();
}

window.addEventListener("beforeunload", () => {
  updateNotifierModel.clearTimers();
  updatePromptIsland?.unmount();
  activityStripIsland?.unmount();
  metricsIsland?.unmount();
  logsIsland?.unmount();
  settingsIsland?.unmount();
  environmentListIsland?.unmount();
  projectHeroIsland?.unmount();
  activeServicesIsland?.unmount();
  envVarsIsland?.unmount();
  remotesIsland?.unmount();
  deployIsland?.unmount();
  syncModalIsland?.unmount();
  dataTabIsland?.unmount();
  globalHealthIsland?.unmount();
  globalServicesListIsland?.unmount();
  globalLogsIsland?.unmount();
  onboardingIsland?.unmount();
});
