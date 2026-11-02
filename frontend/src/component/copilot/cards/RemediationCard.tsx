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
    <div className="my-3 overflow-hidden rounded-xl border border-violet-500/30 bg-slate-900/90 shadow-xl backdrop-blur-md">
      {/* Header */}
      <div className="flex items-center justify-between border-b border-slate-800 bg-gradient-to-r from-violet-950/60 to-slate-900 px-4 py-2.5">
        <div className="flex items-center gap-2 text-xs font-semibold text-violet-300">
          <FiTool className="text-violet-400" />
          <span>Automated Fix Script</span>
        </div>
        <span className="rounded-full bg-violet-500/10 border border-violet-500/20 px-2 py-0.5 text-[10px] font-medium text-violet-300 uppercase">
          {data.script_type || "script"}
        </span>
      </div>

      <div className="p-4 space-y-3 text-xs">
        <div>
          <div className="text-sm font-semibold text-slate-100">{data.vulnerability}</div>
          <div className="mt-1 flex items-center gap-3 text-[11px] text-slate-400">
            <span>โฮสต์: <strong className="text-slate-200">{data.host}</strong></span>
            {data.cve && <span>CVE: <strong className="text-indigo-400">{data.cve}</strong></span>}
            <span className="rounded bg-red-950/40 border border-red-500/30 px-1.5 py-0.5 text-[10px] font-semibold text-red-300">
              {data.severity}
            </span>
          </div>
        </div>

        {data.explanation && (
          <p className="text-[11px] text-slate-300 bg-slate-950/40 p-2.5 rounded-lg border border-slate-800 leading-relaxed">
            {data.explanation}
          </p>
        )}

        {/* Script Block */}
        <div className="relative rounded-lg border border-slate-800 bg-slate-950 p-3 font-mono text-[11px] text-emerald-400 overflow-x-auto">
          <button
            onClick={handleCopy}
            className="absolute top-2 right-2 flex items-center gap-1 rounded bg-slate-800/80 px-2 py-1 text-[10px] text-slate-300 hover:bg-slate-700 hover:text-white transition"
          >
            {copied ? <FiCheck className="text-emerald-400" /> : <FiCopy />}
            <span>{copied ? "คัดลอกแล้ว" : "คัดลอก"}</span>
          </button>
          <pre className="pr-16 whitespace-pre-wrap">{data.script || "# No automated script available"}</pre>
        </div>

        {/* Action Buttons */}
        <div className="flex items-center gap-2 pt-1">
          <button
            onClick={() => navigate("/admin/remediation")}
            className="flex-1 flex items-center justify-center gap-1.5 rounded-lg border border-slate-700 bg-slate-800/80 px-3 py-1.5 text-[11px] font-medium text-slate-200 hover:bg-slate-700 hover:text-white transition"
          >
            <FiExternalLink className="text-xs" />
            <span>ดูใน Closed-Loop Remediation</span>
          </button>
        </div>
      </div>
    </div>
  );
};
