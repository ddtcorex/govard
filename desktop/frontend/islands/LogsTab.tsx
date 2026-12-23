import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { hasEventRuntime, onEvent } from "../services/events.js";
import { createVisiblePoll } from "../utils/visible-interval.js";
import {
  appendCappedLogLines,
  buildLogFilename,
  downloadTextAsFile,
  filterLogsText,
  formatPendingLines,
  isViewportAtBottom,
  liveModeLabel,
  maxLogLines,
  resolveLogTarget,
  resolveServiceTargets,
  severityChipClass,
  shouldStickToBottom,
} from "../modules/logs.js";
import { getState, setState } from "../state/store.js";
import { useStore } from "../state/useStore.js";

type LogTarget = { project: string; service: string; severity: string; query: string };
type LogsBridge = {
  getLogsForService(project: string, service: string, lines?: number): Promise<unknown>;
  startLogStreamForService(project: string, service: string): Promise<unknown>;
  stopLogStream(): Promise<unknown>;
  saveLogsToFile(content: string, suggestedName: string): Promise<unknown>;
};
type ToastKind = "info" | "success" | "error" | "warning";
/** What main.js keeps calling after the tab moved into React. */
export type LogsIslandApi = {
  refresh(options?: { silent?: boolean }): Promise<void>;
  selectionChanged(): Promise<void>;
  stopLive(): void;
};
type Props = {
  bridge: LogsBridge;
  onStatus(message: string): void;
  onToast(message: string, kind?: ToastKind): void;
  registerController(api: LogsIslandApi | null): void;
  livePollMs?: number;
};

/** "off" until Live is switched on, then the mode Live actually reached. */
type LiveMode = "off" | "stream" | "poll";

const SERVICE_STRIP_ID = "logServiceSelector";
/** A live selection, read from the store rather than captured in a closure. */
const currentTarget = (): LogTarget => {
  const state = getState();
  return resolveLogTarget({
    project: state.selectedProject,
    service: state.selectedService,
    severity: state.selectedSeverity,
    query: state.logQuery,
  });
};

const serviceChipClass = (active: boolean) =>
  `h-7 px-3 rounded-md text-xs font-semibold whitespace-nowrap border transition-colors ${
    active
      ? "bg-primary/10 text-primary dark:text-white border-primary/30 shadow-[0_0_12px_rgba(13,242,89,0.1)]"
      : "text-text-tertiary dark:text-slate-400 border-transparent hover:text-text-primary dark:hover:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
  }`;

const SEVERITIES: Array<{ value: string; label: string }> = [
  { value: "all", label: "All" },
  { value: "error", label: "Error" },
  { value: "warn", label: "Warn" },
];

/**
 * The logs tab. The island owns the whole subtree the vanilla tab used to inject
 * into #tab-logs: the markup mirrors it element for element (no look change),
 * minus the data-action attributes the global delegate used to route (D5), and
 * the two things the vanilla controller could not clean up after - the live
 * interval and the logs:* subscriptions - are now React cleanup.
 *
 * Selection stays in the shared store (D6) because main.js still drives it:
 * switchTab, openServiceContext and refreshServiceSelector all write
 * selectedService, and a mounted island that captured its selection in a
 * closure would miss them. Reads render through useStore(); imperative paths
 * read the store directly, because main.js calls refresh() in the same
 * synchronous block as the setState that precedes it, before React re-renders.
 */
export function LogsTab({ bridge, onStatus, onToast, registerController, livePollMs = 2000 }: Props) {
  const state = useStore();
  const [lines, setLines] = useState<string[]>([]);
  const [notice, setNotice] = useState("Select an environment to view logs.");
  const [liveMode, setLiveMode] = useState<LiveMode>("off");
  /** Autoscroll stays on unless the user opts out: the default preserves the old yank. */
  const [autoscroll, setAutoscroll] = useState(true);
  /** Lines that arrived while the pane was scrolled up (or autoscroll was off). */
  const [pending, setPending] = useState(0);
  const viewport = useRef<HTMLDivElement | null>(null);
  /** Whether the pane reads as pinned to the bottom; scroll position, not state. */
  const atBottomRef = useRef(true);
  const prevLineCount = useRef(0);

  const target = resolveLogTarget({
    project: state.selectedProject,
    service: state.selectedService,
    severity: state.selectedSeverity,
    query: state.logQuery,
  });
  const { targets } = resolveServiceTargets(
    state.environments,
    state.selectedProject,
    state.selectedService,
  );

  /** Bumped by every load: only the newest request may write the pane. */
  const loadRequest = useRef(0);

  const load = useCallback(async () => {
    const request = loadRequest.current + 1;
    loadRequest.current = request;
    const { project, service } = currentTarget();
    if (!project) {
      setLines([]);
      setNotice("Select an environment to view logs.");
      return;
    }
    setNotice("Loading logs...");
    try {
      // Two arguments, exactly as the vanilla controller called it: the bridge
      // owns the tail default (1000 lines), so the backend sees the same
      // request it saw before the migration.
      const raw = await bridge.getLogsForService(project, service);
      if (loadRequest.current !== request) {
        return;
      }
      setLines(String(raw ?? "").split("\n").slice(-maxLogLines));
      setNotice("");
    } catch (err) {
      if (loadRequest.current !== request) {
        return;
      }
      setLines([]);
      setNotice(`Failed to load logs: ${err}`);
    }
  }, [bridge]);

  const startLive = useCallback(async () => {
    const { project, service } = currentTarget();
    if (!project) {
      onStatus("Select an environment to stream logs.");
      return;
    }
    // Optimistic: the button flips as soon as the user asks, and the mode
    // settles to "poll" if the backend stream is not available.
    setLiveMode("stream");
    // The stream starts by sending the last lines again.
    setLines([]);
    setPending(0);
    setNotice("");
    if (bridge.startLogStreamForService && hasEventRuntime()) {
      try {
        await bridge.startLogStreamForService(project, service);
        return;
      } catch (_err) {
        // Fall back to polling.
      }
    }
    setLiveMode("poll");
    await load();
  }, [bridge, load, onStatus]);

  // Flipping the mode is what stops the backend stream: the live-lifecycle
  // effect below owns the stream, so its cleanup calls stopLogStream on the
  // transition to "off". main.js calls this when the tab hides, which is what
  // keeps a hidden tab from orphaning its stream.
  const stopLive = useCallback(() => {
    setLiveMode("off");
  }, []);

  const toggleLive = useCallback(async () => {
    if (liveMode !== "off") {
      stopLive();
      return;
    }
    await startLive();
  }, [liveMode, startLive, stopLive]);

  const selectService = useCallback(
    async (service: string) => {
      // Write the selection before anything reads it: the reload below resolves
      // the target from the store, so the order matters.
      setState({ selectedService: service });
      // A new target owns a new buffer: the pill counted the old one's lines.
      setPending(0);
      atBottomRef.current = true;
      if (liveMode !== "off") {
        stopLive();
        await startLive();
        return;
      }
      await load();
    },
    [liveMode, load, startLive, stopLive],
  );

  const clearLogs = useCallback(() => {
    stopLive();
    setLines([]);
    prevLineCount.current = 0;
    setPending(0);
    atBottomRef.current = true;
    setNotice("");
    onStatus("Logs cleared.");
    onToast("Logs cleared successfully.", "success");
  }, [onStatus, onToast, stopLive]);

  const downloadLogs = useCallback(async () => {
    const output = lines.join("\n").trim();
    if (!output) {
      onStatus("No logs available to download.");
      onToast("No logs available to download.", "warning");
      return;
    }
    const { project, service } = currentTarget();
    const filename = buildLogFilename({ scope: "environment", project, service });

    let nativeExportError: unknown = null;
    if (bridge.saveLogsToFile) {
      try {
        const response = await bridge.saveLogsToFile(output, filename);
        const message = String(response || "").trim();
        if (message.toLowerCase().includes("cancelled")) {
          onStatus(message || "Log export cancelled.");
          return;
        }
        onStatus(message || "Logs downloaded successfully.");
        onToast("Logs downloaded successfully.", "success");
        return;
      } catch (err) {
        nativeExportError = err;
      }
    }

    const downloaded = downloadTextAsFile(output, filename);
    if (!downloaded) {
      onStatus(
        nativeExportError !== null
          ? `Failed to download logs: ${nativeExportError}`
          : "Failed to download logs.",
      );
      onToast("Failed to download logs.", "error");
      return;
    }
    onStatus("Logs downloaded successfully.");
    onToast("Logs downloaded successfully.", "success");
  }, [bridge, lines, onStatus, onToast]);

  // main.js keeps its own triggers (tab switch, dashboard refresh, project
  // change) rather than the island watching the store, so no path fetches the
  // same buffer twice.
  const selectionChanged = useCallback(async () => {
    // A new project owns a new buffer, like a service switch does.
    setPending(0);
    atBottomRef.current = true;
    if (liveMode !== "off") {
      stopLive();
      await startLive();
      return;
    }
    await load();
  }, [liveMode, load, startLive, stopLive]);

  useEffect(() => {
    registerController({ refresh: load, selectionChanged, stopLive });
    // Handing the API back on unmount is what stops main.js's own call sites
    // from reaching an island that no longer exists: the island's timers die
    // with it, but the closures main.js kept would not (the same contract the
    // remotes, sync, global-logs and onboarding islands follow with
    // registerApi(null)).
    return () => registerController(null);
  }, [registerController, load, selectionChanged, stopLive]);

  // The first value never waits for main.js's first refreshDashboard, which can
  // run before React has mounted at all.
  useEffect(() => {
    void load();
  }, [load]);

  // One effect owns the whole live lifecycle, so unmounting is what stops the
  // poll and the backend stream (Review Focus 2). The poll pauses while the
  // window is hidden and reloads once on return.
  useEffect(() => {
    if (liveMode === "off") return undefined;
    if (liveMode !== "poll") {
      return () => {
        void Promise.resolve(bridge.stopLogStream()).catch(() => {});
      };
    }
    const poll = createVisiblePoll({
      intervalMs: livePollMs,
      onTick: () => void load(),
      doc: document,
    });
    return () => {
      poll.dispose();
      void Promise.resolve(bridge.stopLogStream()).catch(() => {});
    };
  }, [liveMode, livePollMs, load, bridge]);

  useEffect(() => {
    if (!hasEventRuntime()) return undefined;
    const offs = [
      onEvent("logs:line", (line: unknown) => {
        setLines((prev) => appendCappedLogLines(prev, line, maxLogLines));
      }),
      onEvent("logs:status", (message: unknown) => {
        const text = String(message ?? "").trim();
        if (!text) return;
        onStatus(text);
        onToast(text, "success");
      }),
      onEvent("logs:error", (message: unknown) => {
        const text =
          message && typeof message === "object"
            ? String((message as { message?: unknown }).message ?? "")
            : String(message ?? "").trim();
        if (!text) return;
        onStatus(text);
        onToast(text, "error");
      }),
    ];
    return () => offs.forEach((off) => off());
  }, [onStatus, onToast]);

  // The pane sticks to the bottom only while the autoscroll toggle is on
  // (its default, preserving the old behavior) and the user never scrolled
  // up. Otherwise new lines pile into the pill counter and the viewport stays
  // where the user left it. Only the buffer moves the pane: filtering leaves
  // the user where they were, which is what the vanilla controller did.
  const jumpToBottom = useCallback(() => {
    const el = viewport.current;
    if (el) el.scrollTop = el.scrollHeight;
    atBottomRef.current = true;
    setPending(0);
  }, []);

  const handleViewportScroll = useCallback(() => {
    const el = viewport.current;
    if (!el) return;
    const atBottom = isViewportAtBottom(el);
    atBottomRef.current = atBottom;
    if (atBottom) {
      setPending((prev) => (prev === 0 ? prev : 0));
    }
  }, []);

  useEffect(() => {
    const added = lines.length - prevLineCount.current;
    prevLineCount.current = lines.length;
    if (shouldStickToBottom({ autoscroll, atBottom: atBottomRef.current })) {
      const el = viewport.current;
      if (el) el.scrollTop = el.scrollHeight;
      setPending((prev) => (prev === 0 ? prev : 0));
      return;
    }
    if (added > 0) {
      setPending((prev) => prev + added);
    }
  }, [lines, autoscroll]);

  const filtered = useMemo(
    () => filterLogsText(lines.join("\n"), target.severity, target.query),
    [lines, target.severity, target.query],
  );
  const output = notice || filtered || "No logs match the current filters.";

  return (
    <div className="px-6 lg:px-10 py-6 max-w-[1248px] w-full mx-auto flex-1 flex flex-col gap-6 overflow-hidden h-full">
      <div className="flex-1 flex flex-col gap-4 overflow-hidden h-full min-h-0">
        <div className="flex-1 flex flex-col rounded-xl border border-slate-200 dark:border-border-primary bg-white dark:bg-background-primary overflow-hidden shadow-lg relative">
          <div className="p-3 border-b border-slate-200 dark:border-border-primary bg-slate-50 dark:bg-surface-primary">
            <div className="flex flex-wrap items-center justify-between gap-3 min-h-[40px]">
              <div className="flex items-center gap-3 min-w-0 h-full">
                <div className="flex items-center justify-center size-8 bg-primary/10 rounded-lg text-primary">
                  <span className="material-symbols-outlined text-xl">receipt_long</span>
                </div>
                <div className="flex items-center gap-3">
                  <h3 className="text-sm font-bold text-slate-800 dark:text-white leading-none">Logs</h3>
                  {liveMode !== "off" && (
                    <span className="text-[10px] uppercase tracking-wider text-primary bg-primary/10 border border-primary/20 px-2.5 py-0.5 rounded-full font-bold leading-none">
                      Live Stream
                    </span>
                  )}
                </div>
              </div>
              <div className="flex items-center gap-2 ml-auto h-full">
                <div className="relative flex items-center">
                  <span className="absolute left-2.5 flex items-center">
                    <span className="material-symbols-outlined text-text-tertiary text-base">search</span>
                  </span>
                  <input
                    id="logSearch"
                    data-testid="log-search"
                    className="bg-surface-secondary text-xs text-text-primary dark:text-white pl-8 pr-3 py-2 rounded-md border border-border-primary focus:border-primary/50 focus:outline-hidden placeholder-text-tertiary w-44 md:w-56"
                    placeholder="Filter logs..."
                    type="text"
                    value={target.query}
                    onChange={(event) => setState({ logQuery: event.target.value })}
                  />
                </div>
                <button
                  type="button"
                  data-testid="clear-logs"
                  className="size-9 flex items-center justify-center rounded-md text-primary hover:text-primary hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                  title="Clear Logs"
                  onClick={clearLogs}
                >
                  <span className="material-symbols-outlined text-[18px]">block</span>
                </button>
                <button
                  type="button"
                  data-testid="download-logs"
                  className="size-9 flex items-center justify-center rounded-md text-text-tertiary dark:text-primary hover:text-text-primary dark:hover:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                  title="Download Logs"
                  onClick={() => void downloadLogs()}
                >
                  <span className="material-symbols-outlined text-[18px]">download</span>
                </button>
              </div>
            </div>
            <div className="mt-3 flex flex-col gap-2 xl:flex-row xl:items-center xl:justify-between">
              <div className="flex flex-col gap-2 min-w-0 flex-1 lg:flex-row lg:items-center">
                <div className="flex items-center gap-2 bg-surface-secondary dark:bg-surface-secondary rounded-lg p-1.5 border border-border-primary min-w-0 flex-1">
                  <span className="h-7 inline-flex items-center leading-none text-[10px] uppercase tracking-wide text-text-tertiary px-1 shrink-0">
                    Service
                  </span>
                  <div
                    id={SERVICE_STRIP_ID}
                    className="flex items-center gap-1 min-w-0 flex-1 overflow-x-auto service-strip-scroll"
                  >
                    {targets.map((service) => (
                      <button
                        key={service}
                        type="button"
                        data-testid={`service-${service}`}
                        data-service={service}
                        className={serviceChipClass(service === target.service)}
                        onClick={() => void selectService(service)}
                      >
                        {service}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="flex items-center gap-2 bg-surface-secondary dark:bg-surface-secondary rounded-lg p-1.5 border border-border-primary shrink-0">
                  <span className="text-[10px] uppercase tracking-wide text-text-tertiary px-1 shrink-0">
                    Severity
                  </span>
                  <div id="logSeverity" className="flex gap-1">
                    {SEVERITIES.map((severity) => (
                      <button
                        key={severity.value}
                        type="button"
                        data-testid={`severity-${severity.value}`}
                        data-severity={severity.value}
                        className={severityChipClass(severity.value === target.severity)}
                        onClick={() => setState({ selectedSeverity: severity.value })}
                      >
                        {severity.label}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                <button
                  id="toggleLive"
                  type="button"
                  data-testid="toggle-live"
                  data-live-mode={liveMode}
                  className={
                    liveMode === "off"
                      ? "h-8 px-3 rounded-md text-xs font-semibold text-text-tertiary dark:text-slate-400 hover:text-text-primary dark:hover:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                      : "h-8 px-3 rounded-md text-xs font-semibold bg-primary text-slate-900 hover:bg-primary/90 transition-colors"
                  }
                  title={
                    liveMode === "stream"
                      ? "Live log stream active"
                      : liveMode === "poll"
                        ? "Live log polling active (stream unavailable)"
                        : "Start live log tail"
                  }
                  onClick={() => void toggleLive()}
                >
                  {liveModeLabel(liveMode)}
                </button>
                <button
                  type="button"
                  data-testid="autoscroll-toggle"
                  aria-pressed={autoscroll}
                  className={
                    autoscroll
                      ? "h-8 px-3 rounded-md text-xs font-semibold text-primary dark:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                      : "h-8 px-3 rounded-md text-xs font-semibold text-text-tertiary dark:text-slate-400 hover:text-text-primary dark:hover:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                  }
                  title={autoscroll ? "Stop following new log lines" : "Follow new log lines"}
                  onClick={() => setAutoscroll((prev) => !prev)}
                >
                  {autoscroll ? "Autoscroll: On" : "Autoscroll: Off"}
                </button>
                <button
                  type="button"
                  data-testid="refresh-logs"
                  className="h-8 px-3 rounded-md text-xs font-semibold text-text-tertiary dark:text-slate-400 hover:text-text-primary dark:hover:text-white hover:bg-slate-100 dark:hover:bg-surface-secondary transition-all"
                  onClick={() => void load()}
                >
                  Refresh
                </button>
              </div>
            </div>
          </div>
          <div
            id="logOutputViewport"
            ref={viewport}
            onScroll={handleViewportScroll}
            className="flex-1 overflow-y-auto px-4 pb-4 pt-2 terminal-text text-xs bg-slate-900 dark:bg-background-primary custom-scrollbar log-pane-scroll text-slate-300 dark:text-slate-300"
          >
            <pre id="logOutput" className="m-0 font-mono whitespace-pre-wrap">{output}</pre>
          </div>
          {pending > 0 && (
            <button
              type="button"
              data-testid="new-lines-pill"
              className="absolute bottom-4 left-1/2 -translate-x-1/2 h-7 px-3 rounded-full text-xs font-semibold bg-primary text-slate-900 hover:bg-primary/90 shadow-lg transition-colors"
              title="Jump to the newest log lines"
              onClick={jumpToBottom}
            >
              {formatPendingLines(pending)}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
