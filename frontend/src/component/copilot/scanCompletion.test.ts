import { describe, expect, it } from "vitest";
import type { GMPTaskDTO } from "../../services/gmp";
import type { WebScanResultDTO } from "../../services/webscan";
import { advanceScanWatch, emptyScanWatchState } from "./scanCompletion";

const task = (status: string) => ({ id: "task-1", name: "Production scan", status, severity: 7.2 }) as GMPTaskDTO;
const web = (status: WebScanResultDTO["status"]) => ({
  id: 42, status, high: 1, medium: 2, low: 3,
}) as WebScanResultDTO;

describe("scan completion watcher", () => {
  it("notifies once when an observed OpenVAS task completes, then handles a later rerun", () => {
    const started = advanceScanWatch(emptyScanWatchState(), [task("Running")], undefined, 1000);
    expect(started.completions).toHaveLength(0);
    const finished = advanceScanWatch(started.state, [task("Done")], undefined, 2000);
    expect(finished.completions).toMatchObject([{ kind: "gmp", id: "task-1", status: "Done", severity: 7.2 }]);
    expect(advanceScanWatch(finished.state, [task("Done")], undefined, 3000).completions).toHaveLength(0);
    const rerun = advanceScanWatch(finished.state, [task("Running")], undefined, 4000);
    expect(advanceScanWatch(rerun.state, [task("Done")], undefined, 5000).completions).toHaveLength(1);
  });

  it("notifies for a completed ZAP scan after reload, without alerting on old completed results", () => {
    expect(advanceScanWatch(emptyScanWatchState(), undefined, [web("completed")]).completions).toHaveLength(0);
    const running = advanceScanWatch(emptyScanWatchState(), undefined, [web("spidering")], 1000);
    const restored = JSON.parse(JSON.stringify(running.state));
    const finished = advanceScanWatch(restored, undefined, [web("completed")], 2000);
    expect(finished.completions).toMatchObject([{ kind: "web", id: "42", status: "completed", high: 1 }]);
  });

  it("keeps active scans when one status endpoint fails", () => {
    const started = advanceScanWatch(emptyScanWatchState(), [task("Running")], [web("active_scanning")], 1000);
    const afterFailure = advanceScanWatch(started.state, undefined, [web("completed")], 2000);
    expect(afterFailure.completions).toMatchObject([{ kind: "web", id: "42" }]);
    expect(afterFailure.state.gmp["task-1"]).toBeDefined();
  });
});
