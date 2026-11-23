import React, { useState } from "react";
import { FiAlertTriangle, FiCheck, FiX } from "react-icons/fi";
import type { ConfirmationCardData } from "../../../services/copilot";

interface Props {
  data: ConfirmationCardData;
  onConfirm: (data: ConfirmationCardData) => Promise<void>;
  onCancel: (data: ConfirmationCardData) => Promise<void>;
}

export const ConfirmationCard: React.FC<Props> = ({ data, onConfirm, onCancel }) => {
  const [submitting, setSubmitting] = useState(false);

  if (data.status === "completed") {
    return (
      <div className="my-3 rounded-2xl border border-emerald-200 dark:border-emerald-400/30 bg-emerald-50 dark:bg-emerald-950/25 p-3.5 text-[13px] font-medium text-emerald-800 dark:text-emerald-200 backdrop-blur-xl shadow-sm flex items-center gap-2.5">
        <FiCheck className="text-emerald-600 dark:text-emerald-400 text-base shrink-0" />
        <span>เซิร์ฟเวอร์ดำเนินการ {data.title} สำเร็จแล้ว</span>
      </div>
    );
  }

  if (data.status === "accepted") {
    return (
      <div className="my-3 rounded-2xl border border-sky-200 dark:border-sky-400/30 bg-sky-50 dark:bg-sky-950/25 p-3.5 text-[13px] font-medium text-sky-800 dark:text-sky-200 backdrop-blur-xl shadow-sm flex items-center gap-2.5">
        <FiCheck className="text-sky-600 dark:text-sky-400 text-base shrink-0" />
        <span>เซิร์ฟเวอร์ยอมรับคำขอ {data.title} แล้ว งานกำลังดำเนินการ</span>
      </div>
    );
  }

  if (data.status === "cancelled") {
    return (
      <div className="my-3 rounded-2xl border border-slate-200 dark:border-white/10 bg-slate-50 dark:bg-white/[0.04] p-3.5 text-[13px] text-slate-600 dark:text-slate-300 backdrop-blur-xl flex items-center gap-2.5">
        <FiX className="text-slate-500 dark:text-slate-400 text-base shrink-0" />
        <span>ยกเลิกคำสั่งเรียบร้อยแล้ว</span>
      </div>
    );
  }

  if (data.status === "failed") {
    return (
      <div className="my-3 rounded-2xl border border-rose-200 dark:border-red-400/30 bg-rose-50 dark:bg-red-950/25 p-3.5 text-[13px] text-rose-800 dark:text-red-200 backdrop-blur-xl flex items-center gap-2.5">
        <FiX className="text-rose-600 dark:text-red-400 text-base shrink-0" />
        <span>{data.error || "เซิร์ฟเวอร์ดำเนินการไม่สำเร็จ"}</span>
      </div>
    );
  }

  if (data.status === "pending") {
    return (
      <div className="my-3 rounded-2xl border border-amber-200 dark:border-amber-400/30 bg-amber-50 dark:bg-amber-950/25 p-3.5 text-[13px] text-amber-800 dark:text-amber-100 backdrop-blur-xl">
        กำลังรอผลยืนยันจากเซิร์ฟเวอร์{data.error ? ` — ${data.error}` : "..."}
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-amber-200 dark:border-amber-400/30 bg-white dark:bg-gradient-to-b dark:from-amber-950/30 dark:via-slate-900/60 dark:to-slate-950/80 shadow-md dark:shadow-[0_8px_32px_rgba(245,158,11,0.18)] backdrop-blur-xl relative">
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-0.5 bg-gradient-to-r from-amber-300 via-orange-300 to-rose-300 dark:from-transparent dark:via-amber-400/40 dark:to-transparent" />

      <div className="flex items-center gap-2 border-b border-amber-100 dark:border-white/10 bg-amber-50/70 dark:bg-white/[0.04] px-4 py-3 text-[13px] font-bold text-amber-800 dark:text-amber-300 backdrop-blur-md">
        <FiAlertTriangle className="text-base text-amber-600 dark:text-amber-400" />
        <span>ต้องการยืนยันการดำเนินการ</span>
      </div>

      <div className="p-4 space-y-3.5 text-[13px]">
        <div className="font-bold text-slate-800 dark:text-white text-[14px]">{data.title}</div>
        <p className="text-[12.5px] text-slate-600 dark:text-slate-200/90 leading-relaxed">{data.description}</p>

        <div className="flex items-center gap-2.5 pt-1.5">
          <button
            disabled={submitting}
            onClick={async () => {
              setSubmitting(true);
              try {
                await onConfirm(data);
              } finally {
                setSubmitting(false);
              }
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl bg-gradient-to-r from-rose-500 to-red-600 px-3.5 py-2.5 text-[12.5px] font-semibold text-white shadow-sm hover:from-rose-600 hover:to-red-700 transition-all hover:scale-[1.01] active:scale-[0.99] disabled:opacity-60 disabled:cursor-wait"
          >
            <FiCheck className="text-sm" />
            <span>{submitting ? "กำลังตรวจสอบ..." : "ยืนยันดำเนินการ"}</span>
          </button>
          <button
            disabled={submitting}
            onClick={async () => {
              setSubmitting(true);
              try {
                await onCancel(data);
              } finally {
                setSubmitting(false);
              }
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 dark:border-white/15 bg-slate-100 dark:bg-white/[0.06] hover:bg-slate-200 dark:hover:bg-white/[0.12] px-3.5 py-2.5 text-[12.5px] font-medium text-slate-700 dark:text-slate-200 hover:text-slate-900 dark:hover:text-white transition-all active:scale-[0.99] disabled:opacity-60 disabled:cursor-wait"
          >
            <FiX className="text-sm" />
            <span>ยกเลิก</span>
          </button>
        </div>
      </div>
    </div>
  );
};
