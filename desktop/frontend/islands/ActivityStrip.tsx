import { useCallback, useEffect, useRef, useState } from "react";
import { hasEventRuntime, onEvent } from "../services/events.js";
import {
  OPERATIONS_CHANGED_EVENT,
  OPERATIONS_NOTIFICATION_EVENT,
  normalizeOpList,
} from "../modules/operation-center.js";
import {
  formatElapsed,
  newestOperation,
  operationName,
  operationProject,
} from "../modules/activity-strip.js";

type RunningOp = {
  id: string;
  project: string;
  kind: string;
  args: string[];
  startedAt: string;
};

type ActivityBridge = {
  listOps(): Promise<unknown>;
  cancelOp(id: string): Promise<unknown>;
};

type ToastKind = "info" | "success" | "error" | "warning";

type Props = {
  bridge: ActivityBridge;
  onOpen(): void;
  onStatus(message: string): void;
  onToast(message: string, kind?: ToastKind): void;
};

const errorMessage = (err: unknown) =>
  err instanceof Error ? err.message : String(err);

/**
 * The footer's running-work strip. The Operations tab already owns the op
 * lists and event subscriptions; this island shows the newest running op from
 * the same `ListOps` route on every tab. Updates come only from mount and the
 * two operations events - a one-second timer advances the elapsed clock
 * without polling the backend.
 */
export function ActivityStrip({ bridge, onOpen, onStatus, onToast }: Props) {
  const [ops, setOps] = useState<RunningOp[]>([]);
  const [now, setNow] = useState(() => Date.now());
  const [canceling, setCanceling] = useState(false);
  const requestRef = useRef(0);
  const cancelingRef = useRef(false);

  const refresh = useCallback(async () => {
    const request = requestRef.current + 1;
    requestRef.current = request;
    try {
      const raw = await bridge.listOps();
      if (requestRef.current !== request) {
        return;
      }
      setOps(normalizeOpList(raw).ops as RunningOp[]);
      setNow(Date.now());
    } catch {
      // Keep the last list; a failed poll is not worth a toast.
    }
  }, [bridge]);

  useEffect(() => {
    void refresh();
    if (!hasEventRuntime()) {
      return;
    }
    const offChanged = onEvent(OPERATIONS_CHANGED_EVENT, () => {
      void refresh();
    });
    const offNotification = onEvent(OPERATIONS_NOTIFICATION_EVENT, () => {
      void refresh();
    });
    return () => {
      offChanged();
      offNotification();
    };
  }, [refresh]);

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);

  // The status text lives in the footer next to this island; the tab link
  // carries the total count. Both are outside the island's subtree, so its
  // effect's cleanup hands them back when it unmounts.
  useEffect(() => {
    const status = document.getElementById("status");
    if (status) {
      status.classList.toggle("hidden", ops.length > 0);
    }
    const count = document.getElementById("operationsCount");
    if (count) {
      count.textContent = String(ops.length);
      count.classList.toggle("hidden", ops.length === 0);
    }
    return () => {
      status?.classList.remove("hidden");
      count?.classList.add("hidden");
    };
  }, [ops.length]);

  const newest = newestOperation(ops);
  const newestName = newest ? operationName(newest) : "";
  const newestProject = newest ? operationProject(newest) : "";

  const cancelAction = useCallback(async () => {
    if (!newest || cancelingRef.current) {
      return;
    }
    cancelingRef.current = true;
    setCanceling(true);
    const name = operationName(newest);
    try {
      const cancelled = await bridge.cancelOp(newest.id);
      if (cancelled) {
        onStatus(`Cancelling ${name}...`);
      } else {
        onToast(`${name} already finished.`, "info");
      }
    } catch (err) {
      onToast(`Could not cancel ${name}: ${errorMessage(err)}`, "error");
    } finally {
      cancelingRef.current = false;
      setCanceling(false);
      void refresh();
    }
  }, [newest, bridge, onStatus, onToast, refresh]);

  if (!newest) {
    return null;
  }

  return (
    <>
      <span
        className="material-symbols-outlined text-[14px] text-primary animate-spin"
        aria-hidden="true"
      >
        sync
      </span>
      <button
        type="button"
        data-testid="activity-operation"
        title="Show in Operations"
        onClick={onOpen}
        className="min-w-0 truncate text-xs font-semibold text-text-primary hover:text-primary"
      >
        {newestName}
      </button>
      {newestProject !== "" ? (
        <span data-testid="activity-project" className="min-w-0 truncate text-xs text-text-secondary">
          {newestProject}
        </span>
      ) : null}
      <span data-testid="activity-elapsed" className="shrink-0 text-xs font-mono text-text-secondary">
        {formatElapsed(newest.startedAt, now)}
      </span>
      <button
        type="button"
        data-testid="activity-cancel"
        aria-label={`Cancel ${newestName}`}
        disabled={canceling}
        onClick={() => void cancelAction()}
        className="ml-1 h-6 shrink-0 px-2 rounded-md border border-border-primary bg-surface-secondary text-xs font-semibold text-text-primary hover:bg-background-secondary disabled:opacity-50"
      >
        Cancel
      </button>
    </>
  );
}
