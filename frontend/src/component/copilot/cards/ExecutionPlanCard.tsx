import React, { useState } from "react";
import {
  FiCheck,
  FiX,
  FiTarget,
  FiLayers,
  FiAlertCircle,
  FiArrowRight,
} from "react-icons/fi";
import type { ExecutionPlanCardData } from "../../../services/copilot";

interface Props {
  data: ExecutionPlanCardData;
  onConfirm: (data: ExecutionPlanCardData) => Promise<any>;
  onCancel: (data: ExecutionPlanCardData) => Promise<any>;
}

export const ExecutionPlanCard: React.FC<Props> = ({ data, onConfirm, onCancel }) => {
  const [submitting, setSubmitting] = useState(false);
  const [currentStatus, setCurrentStatus] = useState<string>(data.status || "proposed");
  const [errorMessage, setErrorMessage] = useState<string | null>(data.error || null);
  const [execResult, setExecResult] = useState<any>(null);

  const isCompleted = currentStatus === "completed" || currentStatus === "accepted";
  const isCancelled = currentStatus === "cancelled";
  const isFailed = currentStatus === "failed";
  const isExecuting = submitting || currentStatus === "pending" || currentStatus === "executing";

  const handleApprove = async () => {
    setSubmitting(true);
    setCurrentStatus("executing");
    setErrorMessage(null);
    try {
      const res = await onConfirm(data);
      setCurrentStatus("completed");
      if (res) {
        setExecResult(res.result || res);
      }
    } catch (err: any) {
      console.error("execution plan approval failed:", err);
      setCurrentStatus("failed");
      setErrorMessage(err?.response?.data?.error || err?.message || "ดำเนินการไม่สำเร็จ");
    } finally {
      setSubmitting(false);
    }
  };

  const handleCancelPlan = async () => {
    setSubmitting(true);
    try {
      await onCancel(data);
      setCurrentStatus("cancelled");
    } catch (err: any) {
      console.error("plan cancellation failed:", err);
      setCurrentStatus("cancelled");
    } finally {
      setSubmitting(false);
    }
  };

  // ── Render Completed State ──
  if (isCompleted) {
    const taskName = execResult?.task_name || data.task_name || data.title;
    const targetHosts = execResult?.hosts || data.target_hosts;
    return (
      <div className="my-3 overflow-hidden rounded-2xl border border-emerald-500/35 bg-gradient-to-b from-emerald-950/40 via-slate-900/80 to-slate-950/90 p-4 shadow-[0_8px_32px_rgba(16,185,129,0.2)] backdrop-blur-xl">
        <div className="flex items-center gap-2 pb-2.5 mb-2.5 border-b border-emerald-500/25">
          <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/20 text-emerald-400 border border-emerald-400/30">
            <FiCheck className="text-sm" />
          </div>
          <div>
            <div className="text-xs font-bold text-white">อนุมัติและเริ่มดำเนินการสำเร็จแล้ว</div>
            <div className="text-[10.5px] text-emerald-300/80 font-mono">
              Status: Accepted & Running
            </div>
          </div>
        </div>

        <div className="space-y-1.5 text-xs text-slate-300">
          <div className="flex items-center justify-between py-1 px-2.5 rounded-lg bg-white/5 border border-white/5">
            <span className="text-slate-400 text-[11px]">งานสแกน (Task):</span>
            <span className="font-semibold text-white truncate max-w-[190px]">{taskName}</span>
          </div>
          {targetHosts && (
            <div className="flex items-center justify-between py-1 px-2.5 rounded-lg bg-white/5 border border-white/5">
              <span className="text-slate-400 text-[11px]">เป้าหมาย (Host):</span>
              <span className="font-mono text-cyan-300">{targetHosts}</span>
            </div>
          )}
        </div>

        <div className="mt-3 flex items-center justify-between text-[11px] text-emerald-400 bg-emerald-500/10 border border-emerald-500/20 px-3 py-1.5 rounded-xl">
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-emerald-400 animate-pulse" />
            ระบบตรึงแถบสถานะการสแกนไว้ที่ขอบล่างเรียบร้อยแล้ว
          </span>
        </div>
      </div>
    );
  }

  // ── Render Cancelled State ──
  if (isCancelled) {
    return (
      <div className="my-3 rounded-2xl border border-white/10 bg-slate-900/60 p-3.5 text-xs text-slate-400 backdrop-blur-xl flex items-center gap-2.5">
        <div className="flex h-6 w-6 items-center justify-center rounded-lg bg-white/5 text-slate-400 border border-white/10 shrink-0">
          <FiX className="text-xs" />
        </div>
        <div>
          <div className="font-medium text-slate-300">ยกเลิกแผนการดำเนินงานแล้ว</div>
          <div className="text-[10.5px] text-slate-500">ไม่มีการสร้างหรือเปลี่ยนแปลงข้อมูลใดๆ ในระบบ</div>
        </div>
      </div>
    );
  }

  // ── Render Failed State ──
  if (isFailed) {
    return (
      <div className="my-3 rounded-2xl border border-rose-500/30 bg-rose-950/25 p-3.5 text-xs text-rose-200 backdrop-blur-xl">
        <div className="flex items-center gap-2 mb-2 font-semibold text-rose-300">
          <FiAlertCircle className="text-rose-400 text-sm shrink-0" />
          <span>การดำเนินการไม่สำเร็จ</span>
        </div>
        <p className="text-[11px] text-rose-200/80 mb-3">{errorMessage || "เกิดข้อผิดพลาดในการสร้างหรือเริ่มสแกน"}</p>
        <button
          type="button"
          onClick={handleApprove}
          disabled={submitting}
          className="px-3 py-1.5 rounded-xl bg-rose-600/30 hover:bg-rose-600/50 text-white text-[11px] font-semibold border border-rose-400/40 transition"
        >
          ลองใหม่อีกครั้ง
        </button>
      </div>
    );
  }

  // ── Render Proposed State (Waiting for 1-click Approval) ──
  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-indigo-500/35 bg-gradient-to-b from-indigo-950/30 via-slate-900/70 to-slate-950/90 shadow-[0_12px_40px_rgba(99,102,241,0.2)] backdrop-blur-2xl relative">
      {/* Specular neon edge highlight */}
      <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-cyan-400/50 to-transparent" />

      {/* Plan Header */}
      <div className="flex items-center justify-between border-b border-white/10 bg-white/[0.04] px-4 py-3 backdrop-blur-md">
        <div className="flex items-center gap-2">
          <div className="flex h-6 w-6 items-center justify-center rounded-lg bg-indigo-500/20 text-cyan-300 border border-indigo-400/30 shadow-sm">
            <FiLayers className="text-xs" />
          </div>
          <div>
            <span className="text-[11px] font-bold tracking-wider uppercase text-cyan-300">
              Execution Plan (One-Click Approval)
            </span>
            <div className="text-xs font-bold text-white truncate max-w-[210px] sm:max-w-[270px]">
              {data.title}
            </div>
          </div>
        </div>

        <span className="rounded-full bg-amber-500/15 border border-amber-400/35 px-2 py-0.5 text-[9.5px] font-semibold text-amber-300 animate-pulse">
          รออนุมัติ
        </span>
      </div>

      <div className="p-4 space-y-3.5 text-xs">
        {/* Target Info Summary Pill */}
        <div className="flex flex-wrap items-center gap-2 p-2.5 rounded-xl bg-white/[0.03] border border-white/10 text-[11.5px]">
          <div className="flex items-center gap-1.5 text-slate-300">
            <FiTarget className="text-cyan-400 text-xs" />
            <span className="text-slate-400">เป้าหมาย:</span>
            <span className="font-semibold text-white">{data.target_name || data.target_hosts}</span>
          </div>
          <div className="flex items-center gap-1.5 font-mono text-cyan-300 bg-cyan-950/40 border border-cyan-500/30 px-2 py-0.5 rounded-lg text-[11px]">
            {data.target_hosts}
          </div>
          {data.task_name && (
            <div className="flex items-center gap-1 text-slate-400 text-[11px]">
              <span>Task:</span>
              <span className="text-indigo-200 font-medium truncate max-w-[140px]">{data.task_name}</span>
            </div>
          )}
        </div>

        {/* Step Breakdown Timeline */}
        <div className="space-y-2">
          <div className="text-[11px] font-semibold text-slate-300 flex items-center gap-1">
            <span>ลำดับขั้นตอนการดำเนินการ:</span>
          </div>

          <div className="space-y-2 pl-1">
            {data.steps && data.steps.length > 0 ? (
              data.steps.map((s, idx) => (
                <div key={s.step_number || idx} className="flex items-start gap-2.5 group">
                  <div className="flex flex-col items-center">
                    <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-indigo-600/30 text-indigo-300 border border-indigo-400/40 text-[10px] font-bold font-mono group-hover:border-cyan-400 group-hover:text-cyan-300 transition-colors">
                      {s.step_number || idx + 1}
                    </span>
                    {idx < data.steps.length - 1 && (
                      <span className="w-px h-3 bg-white/15 my-0.5" />
                    )}
                  </div>
                  <div className="min-w-0 flex-1 pt-0.5">
                    <div className="text-[11.5px] font-semibold text-white flex items-center gap-1.5">
                      <span>{s.title}</span>
                    </div>
                    <p className="text-[11px] text-slate-400 leading-relaxed">{s.detail}</p>
                  </div>
                </div>
              ))
            ) : (
              <div className="text-[11px] text-slate-400">
                1. สร้าง Target → 2. สร้าง Task → 3. สั่งเริ่มการสแกนทันที
              </div>
            )}
          </div>
        </div>

        {/* Description Note if any */}
        {data.description && (
          <p className="text-[11px] text-slate-400/90 italic bg-white/[0.02] p-2 rounded-lg border border-white/5">
            "{data.description}"
          </p>
        )}

        {/* Action Buttons: 1-Click Approve vs Cancel */}
        <div className="flex items-center gap-2 pt-1.5">
          <button
            type="button"
            disabled={isExecuting}
            onClick={handleApprove}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl bg-gradient-to-r from-emerald-600 via-teal-600 to-cyan-600 hover:from-emerald-500 hover:to-cyan-500 px-3 py-2.5 text-[11.5px] font-semibold text-white shadow-[0_4px_20px_rgba(16,185,129,0.35)] border border-emerald-400/30 hover:border-emerald-300 transition-all hover:scale-[1.01] active:scale-[0.99] disabled:opacity-60 disabled:cursor-wait"
            title="อนุมัติและเริ่มกระบวนการทั้งหมดในคลิกเดียว"
          >
            {isExecuting ? (
              <>
                <span className="h-3 w-3 rounded-full border-2 border-white/20 border-t-white animate-spin shrink-0" />
                <span>กำลังดำเนินการ...</span>
              </>
            ) : (
              <>
                <FiCheck className="text-xs" />
                <span>อนุมัติและดำเนินการ</span>
                <FiArrowRight className="text-xs opacity-75" />
              </>
            )}
          </button>

          <button
            type="button"
            disabled={isExecuting}
            onClick={handleCancelPlan}
            className="flex items-center justify-center gap-1 rounded-xl border border-white/15 bg-white/[0.05] hover:bg-white/[0.1] px-3 py-2.5 text-[11.5px] font-medium text-slate-300 hover:text-white transition-all backdrop-blur-md active:scale-[0.99] disabled:opacity-60"
            title="ยกเลิกแผนงานนี้"
          >
            <FiX className="text-xs" />
            <span>ยกเลิก</span>
          </button>
        </div>
      </div>
    </div>
  );
};
