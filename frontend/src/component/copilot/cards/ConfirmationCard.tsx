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
      <div className="my-2 rounded-lg border border-amber-500/30 bg-amber-950/20 p-3 text-xs text-amber-300">
        ✅ ยืนยันดำเนินการ {data.title} เรียบร้อยแล้ว
      </div>
    );
  }

  if (cancelled) {
    return (
      <div className="my-2 rounded-lg border border-slate-700 bg-slate-900/40 p-3 text-xs text-slate-400">
        ❌ ยกเลิกคำสั่งเรียบร้อยแล้ว
      </div>
    );
  }

  return (
    <div className="my-3 overflow-hidden rounded-xl border border-amber-500/40 bg-slate-900/90 shadow-xl backdrop-blur-md">
      <div className="flex items-center gap-2 border-b border-slate-800 bg-amber-950/40 px-4 py-2.5 text-xs font-semibold text-amber-400">
        <FiAlertTriangle className="text-sm" />
        <span>ต้องการยืนยันการดำเนินการ</span>
      </div>

      <div className="p-4 space-y-3 text-xs">
        <div className="font-medium text-slate-100">{data.title}</div>
        <p className="text-[11px] text-slate-300 leading-relaxed">{data.description}</p>

        <div className="flex items-center gap-2 pt-2">
          <button
            onClick={() => {
              setConfirmed(true);
              onConfirm(data);
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-lg bg-red-600 px-3 py-1.5 text-[11px] font-medium text-white hover:bg-red-500 transition shadow"
          >
            <FiCheck className="text-xs" />
            <span>ยืนยันดำเนินการ</span>
          </button>
          <button
            onClick={() => {
              setCancelled(true);
              onCancel();
            }}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800 px-3 py-1.5 text-[11px] font-medium text-slate-300 hover:bg-slate-700 hover:text-white transition"
          >
            <FiX className="text-xs" />
            <span>ยกเลิก</span>
          </button>
        </div>
      </div>
    </div>
  );
};
