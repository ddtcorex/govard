import path from "node:path";
import { fileURLToPath } from "node:url";
const supportDir = path.dirname(fileURLToPath(import.meta.url));
export const frontendRoot = path.resolve(supportDir, "..", "..");
export const repoRoot = path.resolve(frontendRoot, "..", "..");
export function frontendPath(...parts) { return path.join(frontendRoot, ...parts); }
export function repoPath(...parts) { return path.join(repoRoot, ...parts); }
