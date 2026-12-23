import { useEffect, useRef, useState } from "react";
import { domainLabel, dotTone, isStoppedStatus, localEnvironmentURL, projectKey, statusTone } from "../modules/dashboard.js";
import { envActionProgressLabel } from "../modules/operations.js";
import { useStore } from "../state/useStore.js";

type Env = Record<string, unknown>;
type Props = {
  onAction(action: string, project: string): void;
  onRetry(): void;
  onOpenOnboarding(): void;
};

const STATUS_BADGE_BASE =
  "px-3 py-1 rounded-full border text-xs font-bold uppercase tracking-wide neon-glow flex items-center gap-1.5";

const CARD_PADDING = (compact: boolean) => (compact ? "px-4 py-2.5" : "px-6 py-5");
const QUIET_BUTTON =
  "h-10 px-4 bg-surface-secondary text-text-primary border border-border-primary rounded-lg text-sm font-bold hover:bg-background-secondary transition-all active:scale-95 flex items-center justify-center gap-2 disabled:opacity-50 disabled:cursor-not-allowed";
const MENU_ITEM =
  "w-full px-3 py-2 rounded-md text-left text-sm font-medium flex items-center gap-2 disabled:opacity-50 disabled:cursor-not-allowed";

/** The technology dot palette renderProjectHero picked by name substring. */
const technologyTone = (tech: string) => {
  const name = String(tech || "").toLowerCase();
  if (name.includes("mysql") || name.includes("maria")) {
    return { color: "bg-yellow-500", shadow: "rgba(234, 179, 8, 0.5)" };
  }
  if (name.includes("redis") || name.includes("cache")) {
    return { color: "bg-red-500", shadow: "rgba(239, 68, 68, 0.5)" };
  }
  if (name.includes("python")) {
    return { color: "bg-green-600", shadow: "rgba(22, 163, 74, 0.5)" };
  }
  if (name.includes("node")) {
    return { color: "bg-green-500", shadow: "rgba(34, 197, 94, 0.5)" };
  }
  return { color: "bg-blue-500", shadow: "rgba(59, 130, 246, 0.5)" };
};

/**
 * The project hero. It reads the shared store (spec D6) so a dashboard refresh
 * reaches it without main.js re-rendering anything. The active tab in the store
 * sizes the card: the dashboard gets the full glyph and technology badges, the
 * other tabs a compact single-purpose strip.
 */
export function ProjectHero({ onAction, onRetry, onOpenOnboarding }: Props) {
  const state = useStore();
  const [menuOpen, setMenuOpen] = useState(false);
  const moreRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);

  // Opening the menu moves focus onto its first item, and a click anywhere
  // outside the trigger or the menu closes it.
  useEffect(() => {
    if (!menuOpen) return;
    const first = menuRef.current?.querySelector<HTMLButtonElement>('[role="menuitem"]:not(:disabled)');
    first?.focus();
    const onOutsideClick = (event: MouseEvent) => {
      const target = event.target as Node | null;
      if (moreRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setMenuOpen(false);
    };
    document.addEventListener("click", onOutsideClick, true);
    return () => document.removeEventListener("click", onOutsideClick, true);
  }, [menuOpen]);

  const environments = Array.isArray(state.environments) ? state.environments : [];
  const env = (environments.find(
    (item: Env) => projectKey(item) === state.selectedProject,
  ) || null) as Env | null;
  const project = env ? projectKey(env) : String(state.selectedProject || "");
  const dashboardError = String(state.dashboardError || "");
  const compact = state.activeTab !== "dashboard";

  if (!env) {
    // A failed dashboard fetch must never render fake projects: with nothing
    // real to show, the hero renders its offline state (with its own Retry
    // control) on error, or an invite into onboarding when simply empty.
    if (dashboardError) {
      return (
        <div className="relative rounded-2xl overflow-hidden group border border-slate-200 dark:border-border-primary w-full">
          <HeroBackdrop />
          <div className={`relative z-20 flex flex-col md:flex-row md:items-center justify-between gap-6 ${CARD_PADDING(compact)}`}>
            <div className="flex items-start gap-6 flex-1 min-w-0">
              <HeroGlyph compact={compact} />
              <div className="flex-1 min-w-0">
                <h2 id="projectTitle" className={`${compact ? "text-base" : "text-2xl"} font-bold text-slate-900 dark:text-white tracking-tight truncate`} title="Dashboard offline">
                  Dashboard offline
                </h2>
                <p className="mt-2 text-sm text-text-secondary dark:text-slate-400">
                  Could not reach the desktop bridge. No projects to show.
                </p>
              </div>
            </div>
            <div className="flex items-center gap-3 shrink-0">
              <button
                type="button"
                data-testid="dashboard-retry"
                className="h-10 px-6 bg-primary text-slate-900 rounded-lg text-sm font-bold hover:bg-primary/90 transition-all flex items-center gap-2 shadow-lg shadow-primary/10 active:scale-95"
                title="Retry loading the dashboard"
                onClick={onRetry}
              >
                <span className="material-symbols-outlined text-lg">refresh</span>
                Retry
              </button>
            </div>
          </div>
        </div>
      );
    }
    if (!state.envListLoading) {
      return (
        <div className="relative rounded-2xl overflow-hidden group border border-slate-200 dark:border-border-primary w-full">
          <HeroBackdrop />
          <div className={`relative z-20 flex flex-col md:flex-row md:items-center justify-between gap-6 ${CARD_PADDING(compact)}`}>
            <div className="flex items-start gap-6 flex-1 min-w-0">
              <HeroGlyph compact={compact} />
              <div className="flex-1 min-w-0">
                <h2 id="projectTitle" className={`${compact ? "text-base" : "text-2xl"} font-bold text-slate-900 dark:text-white tracking-tight truncate`} title="No environments yet">
                  No environments yet
                </h2>
                <p className="mt-2 text-sm text-text-secondary dark:text-slate-400">
                  Onboard your first project to get started.
                </p>
              </div>
            </div>
            <div className="flex items-center gap-3 shrink-0">
              <button
                type="button"
                data-testid="dashboard-empty-onboarding"
                className="h-10 px-6 bg-primary text-slate-900 rounded-lg text-sm font-bold hover:bg-primary/90 transition-all flex items-center gap-2 shadow-lg shadow-primary/10 active:scale-95"
                title="Add your first project"
                onClick={onOpenOnboarding}
              >
                <span className="material-symbols-outlined text-lg">add</span>
                Add project
              </button>
            </div>
          </div>
        </div>
      );
    }
    return (
      <div className="relative rounded-2xl overflow-hidden group border border-slate-200 dark:border-border-primary w-full">
        <HeroBackdrop />
        <div className={`relative z-20 flex flex-col md:flex-row md:items-center justify-between gap-6 ${CARD_PADDING(compact)}`}>
          <div className="flex items-start gap-6 flex-1 min-w-0">
            <HeroGlyph compact={compact} />
            <div className="flex-1 min-w-0">
              <div className="flex items-center gap-3 mb-2">
                <h2 id="projectTitle" className={`${compact ? "text-base" : "text-2xl"} font-bold text-slate-900 dark:text-white tracking-tight truncate`} title="Loading...">
                  Loading...
                </h2>
              </div>
              <a
                id="projectUrl"
                href="#"
                target="_blank"
                className="mb-2 text-emerald-700 dark:text-primary hover:text-emerald-800 dark:hover:text-primary/80 transition-colors text-sm font-bold flex items-center gap-1 leading-none min-w-0 truncate hidden"
              >
                <span id="projectUrlText" className="min-w-0 truncate"></span>
                <span className="material-symbols-outlined text-[16px] shrink-0 transition-colors">open_in_new</span>
              </a>
              {compact ? null : (
                <div
                  id="projectTechnologies"
                  className="mt-3 flex flex-wrap gap-2 text-xs text-text-secondary dark:text-slate-400 min-h-[26px]"
                ></div>
              )}
            </div>
          </div>
        </div>
      </div>
    );
  }

  const title = domainLabel(env);
  const status = String(env.Status || env.status || "stopped").toLowerCase();
  const url = localEnvironmentURL(env);
  const gitBranch = String(env.GitBranch || env.gitBranch || "");
  const techs = Array.isArray(env.Technologies)
    ? (env.Technologies as string[])
    : Array.isArray(env.technologies)
      ? (env.technologies as string[])
      : [];
  const isStopped = isStoppedStatus(status);
  const isSyncing = status === "syncing";
  // The env lock for this project, published by modules/operations.js into
  // busyEnvs: while held, every hero action for this project is visibly
  // disabled, and only the control that started the held action spins and
  // shows its progress label. Other projects stay enabled.
  const busyEnvs = (state.busyEnvs || {}) as Record<string, string>;
  const busyLabel = project ? String(busyEnvs[project] || "") : "";
  const isEnvBusy = busyLabel !== "";
  const isLocked = isSyncing || isEnvBusy;
  const restartBusy = busyLabel === "env-start" || busyLabel === "env-restart";
  const stopBusy = busyLabel === "env-stop";
  const moreBusy = busyLabel === "env-pull" || busyLabel === "env-delete";
  const pausedTitle = "Sync in progress — environment actions are paused";
  const busyTitle = isEnvBusy ? envActionProgressLabel(busyLabel) || "Working..." : pausedTitle;
  const restartLabel = isStopped ? "Start" : "Restart";
  const restartIcon = isStopped ? "play_arrow" : "restart_alt";

  const closeMenu = (restoreFocus = true) => {
    setMenuOpen(false);
    if (restoreFocus) moreRef.current?.focus();
  };

  const onMenuKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      closeMenu();
      return;
    }
    if (event.key === "Tab") {
      closeMenu(false);
      return;
    }
    const items = Array.from(
      menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [],
    );
    if (items.length === 0) return;
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === "ArrowDown") {
      event.preventDefault();
      items[(index + 1) % items.length]?.focus();
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      items[(index - 1 + items.length) % items.length]?.focus();
    } else if (event.key === "Home") {
      event.preventDefault();
      items[0]?.focus();
    } else if (event.key === "End") {
      event.preventDefault();
      items[items.length - 1]?.focus();
    }
  };

  const statusBadge = (
    <span
      id="projectStatusBadge"
      className={`${STATUS_BADGE_BASE} ${statusTone(status)}`}
    >
      <span data-role="project-status-dot" className={`w-2 h-2 rounded-full ${dotTone(status)}`}></span>
      <span id="projectStatusText">
        {status.charAt(0).toUpperCase() + status.slice(1)}
      </span>
    </span>
  );
  const branchBadge = (
    <span
      id="projectGitBranchBadge"
      className={`max-w-[200px] px-3 py-1 rounded-full bg-slate-500/10 dark:bg-slate-500/20 border border-slate-500/30 text-text-secondary dark:text-slate-400 text-xs font-bold tracking-wide flex items-center gap-1.5${gitBranch ? "" : " hidden"}`}
      title={gitBranch ? `Git Branch: ${gitBranch}` : "Current Git Branch"}
    >
      <span className="material-symbols-outlined text-[14px]">call_split</span>
      <span id="projectGitBranchText" className="font-mono truncate">
        {gitBranch}
      </span>
    </span>
  );

  return (
    <div className="relative rounded-2xl group border border-slate-200 dark:border-border-primary w-full">
      <div className="absolute inset-0 rounded-2xl overflow-hidden">
        <HeroBackdrop />
      </div>
      <div className={`relative z-20 flex items-center justify-between gap-6 ${CARD_PADDING(compact)}`}>
        <div className={`flex items-center flex-1 min-w-0 ${compact ? "gap-3" : "gap-5"}`}>
          <HeroGlyph compact={compact} />
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-3 min-w-0">
              <h2
                id="projectTitle"
                className={`${compact ? "text-base" : "text-2xl"} min-w-0 truncate font-bold text-slate-900 dark:text-white tracking-tight`}
                title={title}
              >
                {title}
              </h2>
              {statusBadge}
              {compact ? branchBadge : null}
            </div>
            <div className={compact ? "" : "mt-2 flex items-center gap-3 min-w-0"}>
              <a
                id="projectUrl"
                href={url || "#"}
                title={url}
                target="_blank"
                className={`${compact ? "mt-0.5 text-xs" : "text-sm"} w-fit min-w-0 truncate text-emerald-700 dark:text-primary hover:text-emerald-800 dark:hover:text-primary/80 transition-colors font-bold flex items-center gap-1 leading-none${url ? "" : " hidden"}`}
                onClick={(event) => {
                  if (!url) return;
                  event.preventDefault();
                  onAction("env-open", project);
                }}
              >
                <span id="projectUrlText" className="min-w-0 truncate">{url}</span>
                <span className="material-symbols-outlined text-[16px] shrink-0 transition-colors">open_in_new</span>
              </a>
              {compact ? null : branchBadge}
            </div>
            {compact ? null : (
              <div
                id="projectTechnologies"
                className="mt-3 flex flex-wrap gap-2 text-xs text-text-secondary dark:text-slate-400"
              >
                {techs.map((tech) => {
                  const tone = technologyTone(tech);
                  return (
                    <span
                      key={tech}
                      className="flex items-center gap-1.5 bg-slate-100 dark:bg-surface-secondary px-2 py-0.5 rounded-sm border border-slate-300 dark:border-border-primary"
                    >
                      <span
                        className={`w-1.5 h-1.5 rounded-full ${tone.color}`}
                        style={{ boxShadow: `0 0 8px ${tone.shadow}` }}
                      ></span>
                      <span className="text-[11px] font-black text-slate-800 dark:text-slate-200">{tech}</span>
                    </span>
                  );
                })}
              </div>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <button
            id="heroRestartBtn"
            type="button"
            data-testid="hero-restart"
            data-env={project}
            className="h-10 px-6 bg-primary text-slate-900 rounded-lg text-sm font-bold hover:bg-primary/90 transition-all flex items-center gap-2 shadow-lg shadow-primary/10 active:scale-95 disabled:opacity-50 disabled:cursor-not-allowed"
            title={isLocked ? busyTitle : `${restartLabel} Environment`}
            disabled={isLocked}
            onClick={() => onAction(isStopped ? "env-start" : "env-restart", project)}
          >
            <span className={`material-symbols-outlined text-lg${restartBusy ? " animate-spin" : ""}`}>{restartBusy ? "sync" : restartIcon}</span>
            {restartBusy ? envActionProgressLabel(busyLabel) : restartLabel}
          </button>
          {!isStopped || stopBusy ? (
            <button
              id="heroStopBtn"
              type="button"
              data-testid="hero-stop"
              data-env={project}
              className={QUIET_BUTTON}
              title={isLocked && !stopBusy ? busyTitle : "Stop Environment"}
              disabled={isLocked}
              onClick={() => onAction("env-stop", project)}
            >
              <span className={`material-symbols-outlined text-lg${stopBusy ? " animate-spin" : ""}`}>{stopBusy ? "sync" : "stop"}</span>
              {stopBusy ? envActionProgressLabel(busyLabel) : "Stop"}
            </button>
          ) : null}
          <div className="relative">
            <button
              ref={moreRef}
              id="heroMoreBtn"
              type="button"
              data-testid="hero-more"
              aria-haspopup="menu"
              aria-expanded={menuOpen}
              aria-disabled={isLocked ? "true" : undefined}
              aria-label={moreBusy ? envActionProgressLabel(busyLabel) : "More actions"}
              title={isLocked ? busyTitle : "More actions"}
              className={`${QUIET_BUTTON} px-3`}
              onClick={() => {
                if (isLocked) return;
                setMenuOpen((open) => !open);
              }}
            >
              {moreBusy ? (
                <>
                  <span className="material-symbols-outlined text-lg animate-spin">sync</span>
                  {envActionProgressLabel(busyLabel)}
                </>
              ) : (
                <span aria-hidden="true" className="tracking-widest leading-none">...</span>
              )}
            </button>
            {menuOpen ? (
              <div
                ref={menuRef}
                role="menu"
                aria-label="Project actions"
                className="absolute right-0 top-11 z-50 w-56 p-1 rounded-lg border border-border-primary bg-background-secondary shadow-2xl"
                onKeyDown={onMenuKeyDown}
              >
                <button
                  id="heroPullBtn"
                  type="button"
                  role="menuitem"
                  data-testid="hero-pull"
                  data-env={project}
                  tabIndex={-1}
                  disabled={isLocked}
                  className={`${MENU_ITEM} text-text-primary hover:bg-surface-primary`}
                  onClick={() => {
                    closeMenu();
                    onAction("env-pull", project);
                  }}
                >
                  <span className="material-symbols-outlined text-lg" aria-hidden="true">download</span>
                  Pull images
                </button>
                <button
                  type="button"
                  role="menuitem"
                  data-testid="hero-xdebug"
                  tabIndex={-1}
                  disabled={isLocked || isStopped}
                  className={`${MENU_ITEM} text-text-primary hover:bg-surface-primary disabled:opacity-50 disabled:cursor-not-allowed`}
                  onClick={() => {
                    closeMenu();
                    onAction("toggle-xdebug", project);
                  }}
                >
                  <span className="material-symbols-outlined text-lg" aria-hidden="true">bug_report</span>
                  {env?.xdebug ? "Turn Xdebug off" : "Turn Xdebug on"}
                </button>
                <div
                  role="separator"
                  data-testid="hero-menu-separator"
                  className="my-1 h-px bg-border-primary"
                ></div>
                <button
                  id="heroDeleteBtn"
                  type="button"
                  role="menuitem"
                  data-testid="hero-delete"
                  data-env={project}
                  tabIndex={-1}
                  disabled={isLocked}
                  className={`${MENU_ITEM} text-red-600 dark:text-red-400 hover:bg-red-500/10`}
                  onClick={() => {
                    closeMenu();
                    onAction("env-delete", project);
                  }}
                >
                  <span className="material-symbols-outlined text-lg" aria-hidden="true">delete</span>
                  Delete project
                </button>
              </div>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  );
}

function HeroBackdrop() {
  return (
    <div className="absolute inset-0 z-0">
      <div className="absolute inset-0 bg-linear-to-t from-surface-secondary via-surface-secondary/80 to-surface-secondary/30 z-10"></div>
      <div className="absolute inset-0 opacity-30 overflow-hidden">
        <div className="absolute inset-0 bg-[radial-gradient(circle_at_50%_50%,rgba(var(--primary-rgb),0.07)_0%,transparent_70%)]"></div>
        <div className="absolute inset-0 bg-[linear-gradient(45deg,var(--bg-primary)_25%,transparent_25%,transparent_50%,var(--bg-primary)_50%,var(--bg-primary)_75%,transparent_75%,transparent)] bg-size-[48px_48px]"></div>
        <div className="absolute inset-0 bg-[repeating-linear-gradient(0deg,transparent,transparent_1px,#0df25905_1px,#0df25905_2px)] bg-size-[100%_4px]"></div>
      </div>
    </div>
  );
}

function HeroGlyph({ compact = false }: { compact?: boolean }) {
  return (
    <div
      data-testid="hero-glyph"
      className={`${compact ? "h-10 w-10 rounded-lg" : "h-20 w-20 rounded-xl"} bg-surface-primary dark:bg-white/5 backdrop-blur-md border border-border-primary dark:border-white/10 flex items-center justify-center shadow-2xl shrink-0 group-hover:scale-105 transition-transform duration-500`}
    >
      <span
        className="material-symbols-outlined text-primary drop-shadow-[0_0_15px_rgba(var(--primary-rgb),0.3)]"
        style={{ fontSize: compact ? "24px" : "42px" }}
      >
        layers
      </span>
    </div>
  );
}
