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
      <div className="my-3 overflow-hidden rounded-2xl border border-emerald-200 dark:border-emerald-500/35 bg-gradient-to-b from-emerald-50/90 via-white to-white dark:from-emerald-950/40 dark:via-slate-900/80 dark:to-slate-950/90 p-4 shadow-md dark:shadow-[0_8px_32px_rgba(16,185,129,0.2)] backdrop-blur-xl">
        <div className="flex items-center gap-2.5 pb-2.5 mb-2.5 border-b border-emerald-200/70 dark:border-emerald-500/25">
          <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-emerald-100 dark:bg-emerald-500/20 text-emerald-600 dark:text-emerald-400 border border-emerald-300/60 dark:border-emerald-400/30">
            <FiCheck className="text-base" />
          </div>
          <div>
            <div className="text-[13.5px] font-bold text-slate-800 dark:text-white">อนุมัติและเริ่มดำเนินการสำเร็จแล้ว</div>
            <div className="text-[11.5px] text-emerald-600 dark:text-emerald-300/80 font-mono font-medium">
              Status: Accepted & Running
            </div>
          </div>
        </div>

        <div className="space-y-1.5 text-[13px] text-slate-700 dark:text-slate-300">
          <div className="flex items-center justify-between py-1.5 px-3 rounded-xl bg-slate-50 dark:bg-white/5 border border-slate-200/70 dark:border-white/5">
            <span className="text-slate-500 dark:text-slate-400 text-[12px]">งานสแกน (Task):</span>
            <span className="font-semibold text-slate-800 dark:text-white truncate max-w-[200px]">{taskName}</span>
          </div>
          {targetHosts && (
            <div className="flex items-center justify-between py-1.5 px-3 rounded-xl bg-slate-50 dark:bg-white/5 border border-slate-200/70 dark:border-white/5">
              <span className="text-slate-500 dark:text-slate-400 text-[12px]">เป้าหมาย (Host):</span>
              <span className="font-mono font-semibold text-teal-700 dark:text-cyan-300">{targetHosts}</span>
            </div>
          )}
        </div>

        <div className="mt-3 flex items-center justify-between text-[12px] font-medium text-emerald-700 dark:text-emerald-300 bg-emerald-50 dark:bg-emerald-500/10 border border-emerald-200 dark:border-emerald-500/20 px-3 py-2 rounded-xl">
          <span className="flex items-center gap-2">
            <span className="h-2 w-2 rounded-full bg-emerald-500 dark:bg-emerald-400 animate-pulse" />
            ระบบตรึงแถบสถานะการสแกนไว้ที่ขอบล่างเรียบร้อยแล้ว
          </span>
        </div>
      </div>
    );
  }

  // ── Render Cancelled State ──
  if (isCancelled) {
    return (
      <div className="my-3 rounded-2xl border border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-slate-900/60 p-3.5 text-[13px] text-slate-600 dark:text-slate-400 backdrop-blur-xl flex items-center gap-3">
        <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-slate-200/70 dark:bg-white/5 text-slate-500 dark:text-slate-400 border border-slate-300/60 dark:border-white/10 shrink-0">
          <FiX className="text-sm" />
        </div>
        <div>
          <div className="font-semibold text-slate-700 dark:text-slate-300">ยกเลิกแผนการดำเนินงานแล้ว</div>
          <div className="text-[11.5px] text-slate-500">ไม่มีการสร้างหรือเปลี่ยนแปลงข้อมูลใดๆ ในระบบ</div>
        </div>
      </div>
    );
  }

  // ── Render Failed State ──
  if (isFailed) {
    return (
      <div className="my-3 rounded-2xl border border-rose-200 dark:border-rose-500/30 bg-rose-50/90 dark:bg-rose-950/25 p-4 text-[13px] text-rose-800 dark:text-rose-200 backdrop-blur-xl">
        <div className="flex items-center gap-2 mb-2 font-bold text-rose-700 dark:text-rose-300">
          <FiAlertCircle className="text-rose-500 dark:text-rose-400 text-base shrink-0" />
          <span>การดำเนินการไม่สำเร็จ</span>
        </div>
        <p className="text-[12.5px] text-rose-700/90 dark:text-rose-200/80 mb-3">{errorMessage || "เกิดข้อผิดพลาดในการสร้างหรือเริ่มสแกน"}</p>
        <button
          type="button"
          onClick={handleApprove}
          disabled={submitting}
          className="px-3.5 py-1.5 rounded-xl bg-rose-600 hover:bg-rose-500 text-white text-[12px] font-semibold shadow-sm transition"
        >
          ลองใหม่อีกครั้ง
        </button>
      </div>
    );
  }

  // ── Render Proposed State (Waiting for 1-click Approval) ──
  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-indigo-200/90 dark:border-indigo-500/35 bg-white dark:bg-gradient-to-b dark:from-indigo-950/30 dark:via-slate-900/70 dark:to-slate-950/90 shadow-[0_8px_28px_rgba(99,102,241,0.1)] dark:shadow-[0_12px_40px_rgba(99,102,241,0.2)] backdrop-blur-2xl relative">
      {/* Specular pastel edge highlight */}
      <div className="absolute top-0 inset-x-0 h-0.5 bg-gradient-to-r from-indigo-300 via-sky-300 to-emerald-300 dark:from-transparent dark:via-cyan-400/50 dark:to-transparent" />

      {/* Plan Header */}
      <div className="flex items-center justify-between border-b border-indigo-100 dark:border-white/10 bg-indigo-50/60 dark:bg-white/[0.04] px-4 py-3 backdrop-blur-md">
        <div className="flex items-center gap-2.5">
          <div className="flex h-7 w-7 items-center justify-center rounded-xl bg-indigo-100 dark:bg-indigo-500/20 text-indigo-600 dark:text-cyan-300 border border-indigo-200 dark:border-indigo-400/30 shadow-sm">
            <FiLayers className="text-sm" />
          </div>
          <div>
            <span className="text-[11px] font-bold tracking-wider uppercase text-indigo-600 dark:text-cyan-300">
              Execution Plan (One-Click Approval)
            </span>
            <div className="text-[13.5px] font-bold text-slate-800 dark:text-white truncate max-w-[220px] sm:max-w-[280px]">
              {data.title}
            </div>
          </div>
        </div>

        <span className="rounded-full bg-amber-100 dark:bg-amber-500/15 border border-amber-300 dark:border-amber-400/35 px-2.5 py-0.5 text-[11px] font-semibold text-amber-800 dark:text-amber-300 animate-pulse">
          รออนุมัติ
        </span>
      </div>

      <div className="p-4 space-y-3.5 text-[13px]">
        {/* Target Info Summary Pill */}
        <div className="flex flex-wrap items-center gap-2 p-3 rounded-xl bg-slate-50/90 dark:bg-white/[0.03] border border-slate-200/80 dark:border-white/10 text-[12.5px]">
          <div className="flex items-center gap-1.5 text-slate-700 dark:text-slate-300">
            <FiTarget className="text-indigo-500 dark:text-cyan-400 text-sm" />
            <span className="text-slate-500 dark:text-slate-400">เป้าหมาย:</span>
            <span className="font-bold text-slate-800 dark:text-white">{data.target_name || data.target_hosts}</span>
          </div>
          <div className="flex items-center gap-1.5 font-mono font-semibold text-sky-700 dark:text-cyan-300 bg-sky-50 dark:bg-cyan-950/40 border border-sky-200 dark:border-cyan-500/30 px-2.5 py-0.5 rounded-lg text-[12px]">
            {data.target_hosts}
          </div>
          {data.task_name && (
            <div className="flex items-center gap-1 text-slate-500 dark:text-slate-400 text-[12px]">
              <span>Task:</span>
              <span className="text-indigo-700 dark:text-indigo-200 font-semibold truncate max-w-[160px]">{data.task_name}</span>
            </div>
          )}
        </div>

        {/* Step Breakdown Timeline */}
        <div className="space-y-2.5">
          <div className="text-[12.5px] font-bold text-slate-700 dark:text-slate-300 flex items-center gap-1">
            <span>ลำดับขั้นตอนการดำเนินการ:</span>
          </div>

          <div className="space-y-2.5 pl-1">
            {data.steps && data.steps.length > 0 ? (
              data.steps.map((s, idx) => (
                <div key={s.step_number || idx} className="flex items-start gap-2.5 group">
                  <div className="flex flex-col items-center">
                    <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-indigo-100 dark:bg-indigo-600/30 text-indigo-700 dark:text-indigo-300 border border-indigo-200 dark:border-indigo-400/40 text-[11.5px] font-bold font-mono transition-colors">
                      {s.step_number || idx + 1}
                    </span>
                    {idx < data.steps.length - 1 && (
                      <span className="w-px h-3.5 bg-slate-200 dark:bg-white/15 my-0.5" />
                    )}
                  </div>
                  <div className="min-w-0 flex-1 pt-0.5">
                    <div className="text-[13px] font-bold text-slate-800 dark:text-white flex items-center gap-1.5">
                      <span>{s.title}</span>
                    </div>
                    <p className="text-[12px] text-slate-600 dark:text-slate-400 leading-relaxed mt-0.5">{s.detail}</p>
                  </div>
                </div>
              ))
            ) : (
              <div className="text-[12.5px] text-slate-600 dark:text-slate-400">
                1. สร้าง Target → 2. สร้าง Task → 3. สั่งเริ่มการสแกนทันที
              </div>
            )}
          </div>
        </div>

        {/* Description Note if any */}
        {data.description && (
          <p className="text-[12px] text-slate-600 dark:text-slate-400/90 italic bg-slate-50 dark:bg-white/[0.02] p-2.5 rounded-xl border border-slate-200/70 dark:border-white/5">
            "{data.description}"
          </p>
        )}

        {/* Action Buttons: 1-Click Approve vs Cancel */}
        <div className="flex items-center gap-2.5 pt-1.5">
          <button
            type="button"
            disabled={isExecuting}
            onClick={handleApprove}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl bg-gradient-to-r from-emerald-500 via-teal-500 to-cyan-600 hover:from-emerald-600 hover:to-cyan-700 px-3.5 py-2.5 text-[13px] font-semibold text-white shadow-[0_4px_14px_rgba(16,185,129,0.28)] transition-all hover:scale-[1.01] active:scale-[0.99] disabled:opacity-60 disabled:cursor-wait"
            title="อนุมัติและเริ่มกระบวนการทั้งหมดในคลิกเดียว"
          >
            {isExecuting ? (
              <>
                <span className="h-3.5 w-3.5 rounded-full border-2 border-white/20 border-t-white animate-spin shrink-0" />
                <span>กำลังดำเนินการ...</span>
              </>
            ) : (
              <>
                <FiCheck className="text-sm" />
                <span>อนุมัติและดำเนินการ</span>
                <FiArrowRight className="text-sm opacity-85" />
              </>
            )}
          </button>

          <button
            type="button"
            disabled={isExecuting}
            onClick={handleCancelPlan}
            className="flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 dark:border-white/15 bg-slate-100/80 dark:bg-white/[0.05] hover:bg-slate-200/80 dark:hover:bg-white/[0.1] px-3.5 py-2.5 text-[13px] font-medium text-slate-700 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white transition-all active:scale-[0.99] disabled:opacity-60"
            title="ยกเลิกแผนงานนี้"
          >
            <FiX className="text-sm" />
            <span>ยกเลิก</span>
          </button>
        </div>
      </div>
    </div>
  );
};
