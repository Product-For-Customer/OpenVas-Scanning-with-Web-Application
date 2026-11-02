import React, { useState } from "react";
import { FiAlertTriangle, FiCheck, FiX } from "react-icons/fi";
import type { ConfirmationCardData } from "../../../services/copilot";

interface Props {
  data: ConfirmationCardData;
  onConfirm: (data: ConfirmationCardData) => void;
  onCancel: () => void;
}

export const ConfirmationCard: React.FC<Props> = ({ data, onConfirm, onCancel }) => {
  const [confirmed, setConfirmed] = useState(false);
  const [cancelled, setCancelled] = useState(false);

  if (confirmed) {
    return (
      <div className="my-3 rounded-2xl border border-emerald-400/30 bg-emerald-950/25 p-3.5 text-xs text-emerald-200 backdrop-blur-xl shadow-[0_8px_32px_rgba(16,185,129,0.15)] flex items-center gap-2">
        <FiCheck className="text-emerald-400 text-sm shrink-0" />
        <span>ยืนยันดำเนินการ {data.title} เรียบร้อยแล้ว</span>
      </div>
    );
  }

  if (cancelled) {
    return (
      <div className="my-3 rounded-2xl border border-white/10 bg-white/[0.04] p-3.5 text-xs text-slate-300 backdrop-blur-xl flex items-center gap-2">
        <FiX className="text-slate-400 text-sm shrink-0" />
        <span>ยกเลิกคำสั่งเรียบร้อยแล้ว</span>
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-amber-400/30 bg-gradient-to-b from-amber-950/30 via-slate-900/60 to-slate-950/80 shadow-[0_8px_32px_rgba(245,158,11,0.18)] backdrop-blur-xl relative">
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-amber-400/40 to-transparent" />

      <div className="flex items-center gap-2 border-b border-white/10 bg-white/[0.04] px-4 py-3 text-xs font-semibold text-amber-300 backdrop-blur-md">
        <FiAlertTriangle className="text-sm text-amber-400" />
        <span>ต้องการยืนยันการดำเนินการ</span>
      </div>

      <div className="p-4 space-y-3.5 text-xs">
        <div className="font-semibold text-white text-[13px]">{data.title}</div>
        <p className="text-[11.5px] text-slate-200/90 leading-relaxed">{data.description}</p>

        <div className="flex items-center gap-2 pt-1.5">
          <button
            onClick={() => {
              setConfirmed(true);
              onConfirm(data);
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl bg-gradient-to-r from-red-600 to-rose-600 px-3 py-2 text-[11.5px] font-semibold text-white shadow-[0_4px_16px_rgba(239,68,68,0.4)] border border-white/20 hover:from-red-500 hover:to-rose-500 transition-all hover:scale-[1.01] active:scale-[0.99]"
          >
            <FiCheck className="text-xs" />
            <span>ยืนยันดำเนินการ</span>
          </button>
          <button
            onClick={() => {
              setCancelled(true);
              onCancel();
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl border border-white/15 bg-white/[0.06] hover:bg-white/[0.12] px-3 py-2 text-[11.5px] font-medium text-slate-200 hover:text-white transition-all backdrop-blur-md hover:scale-[1.01] active:scale-[0.99]"
          >
            <FiX className="text-xs" />
            <span>ยกเลิก</span>
          </button>
        </div>
      </div>
    </div>
  );
};
