/**
 * Pure helpers behind the footer activity strip: readable operation names,
 * elapsed time and the project display name. The backend returns operation
 * kinds like "snapshot-create" and sync args like ["staging", "db"]; the strip
 * must never show an internal id or an absolute project folder.
 */

const SYNC_PRESET_LABELS = {
  db: "database",
  media: "media",
  files: "files",
  full: "everything",
};

const OPERATION_LABELS = {
  "db-dump": "Dump database",
  "db-import": "Import database",
  "snapshot-create": "Create snapshot",
  "snapshot-restore": "Restore snapshot",
  "snapshot-export": "Export snapshot",
  audit: "Run audit",
  doctor: "Run doctor",
  "doctor-preview": "Preview doctor fix",
  "doctor-fix": "Apply doctor fix",
  "deploy-rollback": "Roll back deploy",
  "sandbox-up": "Start sandbox",
  "sandbox-down": "Stop sandbox",
  tool: "Run tool",
};

/**
 * @param {any} op normalized operation.
 * @returns {string} readable name, never op.id.
 */
export const operationName = (op = {}) => {
  const kind = String(op?.kind ?? "").trim();
  const args = Array.isArray(op?.args) ? op.args.map((value) => String(value ?? "")) : [];
  if (kind === "sync") {
    const remote = args[0] ?? "";
    const preset = String(args[1] ?? "").trim().toLowerCase();
    const what = SYNC_PRESET_LABELS[preset];
    return what ? `Pull ${what} from ${remote}` : `Pull from ${remote}`;
  }
  if (OPERATION_LABELS[kind]) {
    return OPERATION_LABELS[kind];
  }
  if (!kind) {
    return "";
  }
  const words = kind.replace(/-/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
};

/**
 * @param {any[]} ops running operations, oldest first.
 * @returns {any | null} the op with the latest startedAt; ties and invalid
 * timestamps pick the last entry.
 */
export const newestOperation = (ops) => {
  const list = Array.isArray(ops) ? ops : [];
  let best = null;
  let bestTime = NaN;
  for (const op of list) {
    if (!op) continue;
    const parsed = Date.parse(String(op.startedAt ?? ""));
    const valid = Number.isFinite(parsed);
    if (best === null) {
      best = op;
      bestTime = valid ? parsed : NaN;
      continue;
    }
    const bestValid = Number.isFinite(bestTime);
    if (!valid || !bestValid) {
      best = op;
      bestTime = valid ? parsed : NaN;
      continue;
    }
    if (parsed >= bestTime) {
      best = op;
      bestTime = parsed;
    }
  }
  return best;
};

/**
 * @param {string} startedAt ISO timestamp.
 * @param {number} [now] epoch ms.
 * @returns {string} "M:SS", never negative; "0:00" for a missing or invalid start.
 */
export const formatElapsed = (startedAt, now = Date.now()) => {
  const start = Date.parse(String(startedAt ?? ""));
  const end = Number(now);
  if (!Number.isFinite(start) || !Number.isFinite(end)) {
    return "0:00";
  }
  const total = Math.max(0, Math.floor((end - start) / 1000));
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
};

/**
 * @param {any} op normalized operation.
 * @returns {string} the display name; absolute folders collapse to their last segment.
 */
export const operationProject = (op = {}) => {
  const project = String(op?.project ?? "").trim();
  if (!project) return "";
  if (!/[\\/]/.test(project)) return project;
  return project.split(/[\\/]+/).filter(Boolean).pop() || "";
};
