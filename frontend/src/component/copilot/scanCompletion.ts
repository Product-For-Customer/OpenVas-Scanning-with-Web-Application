import type { GMPTaskDTO } from "../../services/gmp";
import type { WebScanResultDTO } from "../../services/webscan";

const ACTIVE_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

type ActiveScan = { name: string; seenAt: number };

export type ScanWatchState = {
  gmp: Record<string, ActiveScan>;
  web: Record<string, ActiveScan>;
};

export type ScanCompletion = {
  kind: "gmp" | "web";
  id: string;
  name: string;
  status: string;
  severity?: number;
  high?: number;
  medium?: number;
  low?: number;
};

export const emptyScanWatchState = (): ScanWatchState => ({ gmp: {}, web: {} });

export const advanceScanWatch = (
  previous: ScanWatchState,
  tasks?: GMPTaskDTO[],
  webResults?: WebScanResultDTO[],
  now = Date.now()
): { state: ScanWatchState; completions: ScanCompletion[] } => {
  const state: ScanWatchState = {
    gmp: { ...previous.gmp },
    web: { ...previous.web },
  };
  const completions: ScanCompletion[] = [];

  for (const active of [state.gmp, state.web]) {
    for (const [id, scan] of Object.entries(active)) {
      if (!scan || now - scan.seenAt > ACTIVE_MAX_AGE_MS) delete active[id];
    }
  }

  if (tasks) {
    for (const task of tasks) {
      if (!task.id) continue;
      const status = task.status?.toLowerCase().trim() ?? "";
      if (["running", "requested", "queued", "stop requested"].includes(status)) {
        state.gmp[task.id] = { name: task.name, seenAt: now };
      } else if (["done", "stopped", "interrupted"].includes(status) && state.gmp[task.id]) {
        completions.push({
          kind: "gmp", id: task.id, name: task.name || state.gmp[task.id].name,
          status: task.status, severity: task.severity,
        });
        delete state.gmp[task.id];
      }
    }
  }

  if (webResults) {
    for (const result of webResults) {
      if (!result.id) continue;
      const id = String(result.id);
      const status = result.status?.toLowerCase().trim() ?? "";
      if (["spidering", "active_scanning"].includes(status)) {
        state.web[id] = { name: `Web scan #${id}`, seenAt: now };
      } else if (["completed", "failed", "stopped"].includes(status) && state.web[id]) {
        completions.push({
          kind: "web", id, name: state.web[id].name, status: result.status,
          high: result.high, medium: result.medium, low: result.low,
        });
        delete state.web[id];
      }
    }
  }

  return { state, completions };
};
