import React, { useState } from "react";
import { FiTool, FiCopy, FiCheck, FiExternalLink } from "react-icons/fi";
import { useNavigate } from "react-router-dom";
import type { RemediationScriptCardData } from "../../../services/copilot";

interface Props {
  data: RemediationScriptCardData;
}

export const RemediationCard: React.FC<Props> = ({ data }) => {
  const navigate = useNavigate();
  const [copied, setCopied] = useState(false);

  const handleCopy = () => {
    if (!data.script) return;
    navigator.clipboard.writeText(data.script);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="my-3 overflow-hidden rounded-2xl border border-emerald-200 dark:border-emerald-400/30 bg-white dark:bg-gradient-to-b dark:from-emerald-950/30 dark:via-slate-900/60 dark:to-slate-950/80 shadow-md dark:shadow-[0_8px_32px_rgba(16,185,129,0.18)] backdrop-blur-xl relative">
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-0.5 bg-gradient-to-r from-emerald-300 via-teal-300 to-sky-300 dark:from-transparent dark:via-emerald-400/40 dark:to-transparent" />

      {/* Header */}
      <div className="flex items-center justify-between border-b border-emerald-100 dark:border-white/10 bg-emerald-50/70 dark:bg-white/[0.04] px-4 py-3 backdrop-blur-md">
        <div className="flex items-center gap-2 text-[12.5px] font-bold text-emerald-800 dark:text-emerald-300">
          <FiTool className="text-emerald-600 dark:text-emerald-400 text-sm" />
          <span>Automated Remediation Script</span>
        </div>
        <span className="rounded-full bg-emerald-100 dark:bg-emerald-500/15 border border-emerald-300 dark:border-emerald-400/30 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-800 dark:text-emerald-200 uppercase">
          {data.script_type || "script"}
        </span>
      </div>

      <div className="p-4 space-y-3.5 text-[13px]">
        <div>
          <div className="text-[14px] font-bold text-slate-800 dark:text-white">{data.vulnerability}</div>
          <div className="mt-1.5 flex flex-wrap items-center gap-3 text-[12px] text-slate-600 dark:text-slate-300/80">
            <span>โฮสต์: <strong className="text-slate-800 dark:text-white">{data.host}</strong></span>
            {data.cve && <span>CVE: <strong className="text-indigo-600 dark:text-indigo-300 font-mono">{data.cve}</strong></span>}
            <span className="rounded-full bg-rose-100 dark:bg-red-950/40 border border-rose-200 dark:border-red-500/30 px-2.5 py-0.5 text-[11px] font-bold text-rose-700 dark:text-red-300">
              {data.severity}
            </span>
          </div>
        </div>

        {data.explanation && (
          <p className="text-[12.5px] text-slate-700 dark:text-slate-200/90 bg-slate-50 dark:bg-white/[0.04] p-3 rounded-xl border border-slate-200/80 dark:border-white/10 leading-relaxed">
            {data.explanation}
          </p>
        )}

        {/* Script Block */}
        <div className="relative rounded-xl border border-slate-200 dark:border-white/15 bg-slate-900 dark:bg-black/60 p-3.5 font-mono text-[12px] text-emerald-300 overflow-x-auto shadow-inner">
          <button
            onClick={handleCopy}
            className="absolute top-2.5 right-2.5 flex items-center gap-1.5 rounded-lg border border-white/15 bg-white/10 px-2.5 py-1 text-[11px] text-slate-200 hover:bg-white/20 hover:text-white backdrop-blur-md transition-all"
          >
            {copied ? <FiCheck className="text-emerald-400" /> : <FiCopy />}
            <span>{copied ? "คัดลอกแล้ว" : "คัดลอก"}</span>
          </button>
          <pre className="pr-16 whitespace-pre-wrap leading-relaxed">{data.script || "# No automated script available"}</pre>
        </div>

        {/* Action Buttons */}
        <div className="flex items-center gap-2 pt-1">
          <button
            onClick={() => navigate("/admin/remediation")}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 dark:border-white/15 bg-slate-100/80 dark:bg-white/[0.06] hover:bg-slate-200/80 dark:hover:bg-white/[0.12] px-3 py-2 text-[12.5px] font-semibold text-slate-700 dark:text-slate-200 hover:text-slate-900 dark:hover:text-white transition-all hover:scale-[1.01] active:scale-[0.99]"
          >
            <FiExternalLink className="text-xs" />
            <span>ดูใน Closed-Loop Remediation</span>
          </button>
        </div>
      </div>
    </div>
  );
};
