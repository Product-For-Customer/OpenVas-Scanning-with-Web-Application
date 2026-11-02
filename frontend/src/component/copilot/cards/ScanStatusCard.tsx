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
    <div className="my-3 overflow-hidden rounded-2xl border border-indigo-400/30 bg-gradient-to-b from-indigo-950/30 via-slate-900/60 to-slate-950/80 shadow-[0_8px_32px_rgba(99,102,241,0.18)] backdrop-blur-xl relative">
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-indigo-400/40 to-transparent" />

      {/* Header */}
      <div className="flex items-center justify-between border-b border-white/10 bg-white/[0.04] px-4 py-3 backdrop-blur-md">
        <div className="flex items-center gap-2 text-xs font-semibold text-indigo-300">
          <FiActivity className={isRunning ? "text-indigo-400 animate-pulse text-sm" : "text-indigo-400 text-sm"} />
          <span>Task สถานะการสแกน</span>
        </div>
        <span
          className={`rounded-full px-2.5 py-0.5 text-[10px] font-semibold uppercase tracking-wider backdrop-blur-sm ${
            isRunning
              ? "bg-amber-500/20 text-amber-200 border border-amber-400/40 animate-pulse"
              : isDone
              ? "bg-emerald-500/20 text-emerald-200 border border-emerald-400/40"
              : "bg-blue-500/20 text-blue-200 border border-blue-400/40"
          }`}
        >
          {status}
        </span>
      </div>

      {/* Body */}
      <div className="p-4 space-y-3.5 text-xs">
        <div>
          <div className="text-[13.5px] font-semibold text-white">{data.task_name}</div>
          <div className="mt-1 flex flex-wrap items-center gap-3 text-[11px] text-slate-300/80">
            <span>เป้าหมาย: <strong className="text-white">{data.hosts || data.target_name}</strong></span>
            {data.severity > 0 && (
              <span className="flex items-center gap-1 text-red-300 font-medium bg-red-950/30 border border-red-500/25 px-2 py-0.5 rounded-full">
                <FiAlertTriangle className="text-xs text-red-400" /> Severity: {data.severity.toFixed(1)}
              </span>
            )}
          </div>
        </div>

        {/* Progress Bar */}
        <div>
          <div className="flex justify-between text-[11px] font-medium text-slate-300 mb-1.5">
            <span>ความคืบหน้า</span>
            <span className="font-mono text-indigo-300 font-semibold">{data.progress}%</span>
          </div>
          <div className="h-2.5 w-full rounded-full bg-white/10 p-[1px] border border-white/10 overflow-hidden backdrop-blur-sm">
            <div
              className={`h-full transition-all duration-500 rounded-full ${
                isRunning
                  ? "bg-gradient-to-r from-cyan-400 via-blue-500 to-indigo-500 shadow-[0_0_12px_rgba(99,102,241,0.6)]"
                  : isDone
                  ? "bg-gradient-to-r from-emerald-400 to-teal-500 shadow-[0_0_10px_rgba(52,211,153,0.6)]"
                  : "bg-indigo-500"
              }`}
              style={{ width: `${Math.max(data.progress, 5)}%` }}
            />
          </div>
        </div>

        {error && (
          <div className="text-[11px] text-red-200 bg-red-950/40 p-2.5 rounded-xl border border-red-500/30 backdrop-blur-sm">
            {error}
          </div>
        )}

        {/* Action Buttons */}
        <div className="flex items-center gap-2 pt-1">
          {isRunning && (
            <button
              onClick={handleStop}
              disabled={stopping}
              className="flex-1 flex items-center justify-center gap-1.5 rounded-xl border border-red-500/40 bg-red-950/30 px-3 py-2 text-[11.5px] font-medium text-red-200 hover:bg-red-900/50 hover:text-white transition-all disabled:opacity-50 backdrop-blur-md"
            >
              <FiStopCircle className="text-xs" />
              <span>{stopping ? "กำลังหยุด..." : "หยุดสแกน"}</span>
            </button>
          )}

          <button
            onClick={() => navigate("/admin/scan-management")}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl border border-white/15 bg-white/[0.06] hover:bg-white/[0.12] px-3 py-2 text-[11.5px] font-medium text-slate-200 hover:text-white transition-all backdrop-blur-md hover:scale-[1.01] active:scale-[0.99]"
          >
            <FiExternalLink className="text-xs" />
            <span>ไปที่หน้า Scan Management</span>
          </button>
        </div>
      </div>
    </div>
  );
};
