import React, { useState } from "react";
import { FiActivity, FiStopCircle, FiExternalLink, FiAlertTriangle } from "react-icons/fi";
import { useNavigate } from "react-router-dom";
import { StopGMPTask } from "../../../services/gmp";
import type { ScanStatusCardData } from "../../../services/copilot";

interface Props {
  data: ScanStatusCardData;
}

export const ScanStatusCard: React.FC<Props> = ({ data }) => {
  const navigate = useNavigate();
  const [stopping, setStopping] = useState(false);
  const [status, setStatus] = useState(data.status);
  const [error, setError] = useState<string | null>(null);

  const isRunning = status.toLowerCase() === "running";
  const isDone = status.toLowerCase() === "done";

  const handleStop = async () => {
    if (!data.task_id) return;
    setStopping(true);
    setError(null);
    try {
      await StopGMPTask(data.task_id);
      setStatus("Stop Requested");
    } catch (err: any) {
      setError(err?.response?.data?.error || "ไม่สามารถหยุด Task ได้");
    } finally {
      setStopping(false);
    }
  };

  return (
    <div className="my-3 overflow-hidden rounded-xl border border-indigo-500/30 bg-slate-900/90 shadow-xl backdrop-blur-md">
      {/* Header */}
      <div className="flex items-center justify-between border-b border-slate-800 bg-gradient-to-r from-indigo-950/60 to-slate-900 px-4 py-2.5">
        <div className="flex items-center gap-2 text-xs font-semibold text-indigo-300">
          <FiActivity className={isRunning ? "text-indigo-400 animate-pulse" : "text-indigo-400"} />
          <span>Task สถานะการสแกน</span>
        </div>
        <span
          className={`rounded-full px-2.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider ${
            isRunning
              ? "bg-amber-500/20 text-amber-300 border border-amber-500/30 animate-pulse"
              : isDone
              ? "bg-emerald-500/20 text-emerald-300 border border-emerald-500/30"
              : "bg-blue-500/20 text-blue-300 border border-blue-500/30"
          }`}
        >
          {status}
        </span>
      </div>

      {/* Body */}
      <div className="p-4 space-y-3 text-xs">
        <div>
          <div className="text-sm font-semibold text-slate-100">{data.task_name}</div>
          <div className="mt-1 flex items-center gap-3 text-[11px] text-slate-400">
            <span>เป้าหมาย: <strong className="text-slate-200">{data.hosts || data.target_name}</strong></span>
            {data.severity > 0 && (
              <span className="flex items-center gap-1 text-red-400 font-medium">
                <FiAlertTriangle className="text-xs" /> Severity: {data.severity.toFixed(1)}
              </span>
            )}
          </div>
        </div>

        {/* Progress Bar */}
        <div>
          <div className="flex justify-between text-[11px] font-medium text-slate-300 mb-1">
            <span>ความคืบหน้า</span>
            <span className="font-mono text-indigo-400">{data.progress}%</span>
          </div>
          <div className="h-2 w-full rounded-full bg-slate-800 overflow-hidden">
            <div
              className={`h-full transition-all duration-500 rounded-full ${
                isRunning
                  ? "bg-gradient-to-r from-blue-500 to-indigo-500"
                  : isDone
                  ? "bg-emerald-500"
                  : "bg-indigo-600"
              }`}
              style={{ width: `${Math.max(data.progress, 5)}%` }}
            />
          </div>
        </div>

        {error && (
          <div className="text-[11px] text-red-400 bg-red-950/30 p-2 rounded border border-red-500/20">
            {error}
          </div>
        )}

        {/* Action Buttons */}
        <div className="flex items-center gap-2 pt-1">
          {isRunning && (
            <button
              onClick={handleStop}
              disabled={stopping}
              className="flex-1 flex items-center justify-center gap-1.5 rounded-lg border border-red-500/40 bg-red-950/30 px-3 py-1.5 text-[11px] font-medium text-red-300 hover:bg-red-900/40 transition disabled:opacity-50"
            >
              <FiStopCircle className="text-xs" />
              <span>{stopping ? "กำลังหยุด..." : "หยุดสแกน"}</span>
            </button>
          )}

          <button
            onClick={() => navigate("/admin/scan-management")}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-[11px] font-medium text-slate-200 hover:bg-slate-700 hover:text-white transition"
          >
            <FiExternalLink className="text-xs" />
            <span>ไปที่หน้า Scan Management</span>
          </button>
        </div>
      </div>
    </div>
  );
};
