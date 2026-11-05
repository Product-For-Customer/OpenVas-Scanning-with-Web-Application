import React, { useState, useEffect, useCallback } from "react";
import {
  FiActivity,
  FiStopCircle,
  FiExternalLink,
  FiAlertTriangle,
  FiShield,
  FiCode,
  FiSend,
  FiList,
  FiChevronDown,
  FiChevronUp,
  FiTarget,
} from "react-icons/fi";
import { useNavigate } from "react-router-dom";
import { StopGMPTask, ListGMPTasks } from "../../../services/gmp";
import { ListVulnerability } from "../../../services";
import type { ScanStatusCardData } from "../../../services/copilot";

interface Props {
  data: ScanStatusCardData;
  isDocked?: boolean;
}

interface VulnSummary {
  critical: number;
  high: number;
  medium: number;
  low: number;
  info: number;
  total: number;
  topFindings: {
    name: string;
    level: string;
    port: string;
    severity: number;
  }[];
}

export const ScanStatusCard: React.FC<Props> = ({ data, isDocked = false }) => {
  const navigate = useNavigate();
  const [stopping, setStopping] = useState(false);
  const [status, setStatus] = useState(data.status);
  const [progress, setProgress] = useState(data.progress ?? 0);
  const [severity, setSeverity] = useState(data.severity ?? 0);
  const [error, setError] = useState<string | null>(null);

  // Findings state
  const [vulnSummary, setVulnSummary] = useState<VulnSummary | null>(null);
  const [loadingFindings, setLoadingFindings] = useState(false);
  const [showAllFindings, setShowAllFindings] = useState(false);
  const [notifiedCompletion, setNotifiedCompletion] = useState(false);

  const isRunning =
    status?.toLowerCase().includes("run") ||
    status?.toLowerCase() === "requested" ||
    status?.toLowerCase() === "queued" ||
    status?.toLowerCase() === "stop requested";
  const isDone = status?.toLowerCase() === "done" || progress >= 100;

  // Dispatch interactive action prompt to Copilot chat
  const sendQuickPrompt = (promptText: string) => {
    window.dispatchEvent(
      new CustomEvent("argus:copilot-send-message", {
        detail: { text: promptText },
      })
    );
  };

  // Load findings for this task
  const fetchTaskFindings = useCallback(async () => {
    if (!data.task_id && !data.task_name) return;
    setLoadingFindings(true);
    try {
      const allVulns = await ListVulnerability();
      if (Array.isArray(allVulns)) {
        const matched = allVulns.filter(
          (v) =>
            v.task_id === data.task_id ||
            v.task_name === data.task_name ||
            (data.hosts && v.host_ip && v.host_ip.includes(data.hosts.trim()))
        );

        const crit = matched.filter((v) => v.level === "Critical").length;
        const high = matched.filter((v) => v.level === "High").length;
        const med = matched.filter((v) => v.level === "Medium").length;
        const low = matched.filter((v) => v.level === "Low").length;
        const info = matched.filter((v) => v.level === "Info").length;

        const sorted = [...matched]
          .sort((a, b) => (b.severity ?? 0) - (a.severity ?? 0))
          .map((v) => ({
            name: v.vulnerability_name || "Unknown finding",
            level: v.level,
            port: v.port,
            severity: v.severity ?? 0,
          }));

        setVulnSummary({
          critical: crit,
          high: high,
          medium: med,
          low: low,
          info: info,
          total: matched.length,
          topFindings: sorted,
        });
      }
    } catch {
      // silent
    } finally {
      setLoadingFindings(false);
    }
  }, [data.task_id, data.task_name, data.hosts]);

  // Load findings when done
  useEffect(() => {
    if (isDone) {
      void fetchTaskFindings();
    }
  }, [isDone, fetchTaskFindings]);

  // Real-time synchronization with OpenVAS / GMP
  useEffect(() => {
    if (!data.task_id) return;
    const isFinished = ["done", "stopped", "interrupted"].includes(status?.toLowerCase() ?? "");
    if (isFinished) return;

    let mounted = true;
    const fetchLatestTask = async () => {
      try {
        const tasks = await ListGMPTasks();
        if (!mounted) return;
        const current = tasks.find((t) => t.id === data.task_id);
        if (current) {
          const newStatus = current.status || status;
          const newProgress =
            typeof current.progress === "number" && current.progress >= 0
              ? current.progress
              : newStatus.toLowerCase() === "done"
              ? 100
              : progress;
          const newSeverity =
            typeof current.severity === "number" && current.severity > 0
              ? current.severity
              : severity;

          const hasChanged =
            newStatus !== status || newProgress !== progress || newSeverity !== severity;

          if (hasChanged) {
            setStatus(newStatus);
            setProgress(newProgress);
            setSeverity(newSeverity);

            // Notify CopilotDrawer to persist updated values in history
            window.dispatchEvent(
              new CustomEvent("argus:copilot-update-task", {
                detail: {
                  task_id: data.task_id,
                  status: newStatus,
                  progress: newProgress,
                  severity: newSeverity,
                },
              })
            );
          }

          // If task just finished, notify drawer proactively
          if (newStatus.toLowerCase() === "done" && !notifiedCompletion) {
            setNotifiedCompletion(true);
            window.dispatchEvent(
              new CustomEvent("argus:copilot-task-completed", {
                detail: {
                  task_id: data.task_id,
                  task_name: data.task_name,
                  target_name: data.hosts || data.target_name,
                  severity: newSeverity,
                },
              })
            );
          }
        }
      } catch {
        // silent
      }
    };

    // Initial check
    void fetchLatestTask();

    // Poll every 3 seconds while task is active
    const timer = setInterval(() => {
      void fetchLatestTask();
    }, 3000);

    // Sync whenever dashboard or scan-management refreshes
    const handleRefresh = () => {
      void fetchLatestTask();
    };
    window.addEventListener("argus:refresh-tasks", handleRefresh);

    return () => {
      mounted = false;
      clearInterval(timer);
      window.removeEventListener("argus:refresh-tasks", handleRefresh);
    };
  }, [data.task_id, status, progress, severity, notifiedCompletion, data.task_name, data.hosts, data.target_name]);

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

  // Compute what the scanner/agent is currently executing
  const getPhaseInfo = (statusStr: string, pct: number) => {
    const s = statusStr?.toLowerCase() ?? "";
    if (s === "requested" || s === "queued") {
      return {
        step: 1,
        title: "กำลังจัดคิว & เตรียมเครื่องสแกน",
        sub: "ส่งคำสั่งเข้า OpenVAS Engine และจัดสรรคิว",
        icon: "⏳",
        color: "text-amber-400",
        bg: "bg-amber-500/15 border-amber-500/30",
      };
    }
    if (s.includes("stop")) {
      return {
        step: 2,
        title: "กำลังหยุดการสแกน",
        sub: "OpenVAS กำลังบันทึกผลและปิดการเชื่อมต่อ",
        icon: "🛑",
        color: "text-red-400",
        bg: "bg-red-500/15 border-red-500/30",
      };
    }
    if (s === "done" || pct >= 100) {
      return {
        step: 4,
        title: "การสแกนเสร็จสมบูรณ์ 100%",
        sub: "วิเคราะห์และสรุปผลช่องโหว่เรียบร้อยแล้ว",
        icon: "✅",
        color: "text-emerald-400",
        bg: "bg-emerald-500/15 border-emerald-500/30",
      };
    }
    if (pct < 20) {
      return {
        step: 2,
        title: "กำลังสำรวจเครือข่าย & พอร์ต",
        sub: `ตรวจสอบพอร์ตที่เปิดอยู่บน ${data.hosts || data.target_name || "เป้าหมาย"}`,
        icon: "🔍",
        color: "text-cyan-400",
        bg: "bg-cyan-500/15 border-cyan-500/30",
      };
    }
    if (pct < 80) {
      return {
        step: 3,
        title: "กำลังรันชุดตรวจจับช่องโหว่ NVTs",
        sub: "ทดสอบ CVEs, Exploit Scripts, และการตั้งค่าที่ผิดพลาด",
        icon: "⚡",
        color: "text-indigo-400",
        bg: "bg-indigo-500/15 border-indigo-500/30",
      };
    }
    return {
      step: 4,
      title: "กำลังประมวลผลสรุปความเสี่ยง",
      sub: "คำนวณ CVSS Score และจัดทำรายงานผลการสแกน",
      icon: "📊",
      color: "text-blue-400",
      bg: "bg-blue-500/15 border-blue-500/30",
    };
  };

  const phase = getPhaseInfo(status, progress);

  return (
    <div
      className={`overflow-hidden transition-all ${
        isDocked
          ? "m-0 rounded-xl border border-white/10 bg-white/[0.02]"
          : "my-2 rounded-xl border border-indigo-400/30 bg-gradient-to-b from-indigo-950/40 via-slate-900/70 to-slate-950/90 shadow-xl backdrop-blur-2xl"
      } relative`}
    >
      {/* Specular accent line */}
      <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-indigo-400/50 to-transparent" />

      {/* Header (Compact) */}
      <div className="flex items-center justify-between border-b border-white/10 bg-white/[0.04] px-3.5 py-2 backdrop-blur-md">
        <div className="flex items-center gap-1.5 text-[11px] font-semibold text-indigo-300">
          {isDone ? (
            <FiShield className="text-emerald-400 text-xs" />
          ) : (
            <FiActivity className={isRunning ? "text-indigo-400 animate-pulse text-xs" : "text-indigo-400 text-xs"} />
          )}
          <span>{isDone ? "ผลการสแกนความปลอดภัย" : "Task สถานะการสแกน"}</span>
        </div>
        <span
          className={`rounded-full px-2 py-0.5 text-[9.5px] font-semibold uppercase tracking-wider backdrop-blur-sm ${
            isRunning
              ? "bg-amber-500/20 text-amber-200 border border-amber-400/40 animate-pulse shadow-[0_0_8px_rgba(245,158,11,0.25)]"
              : isDone
              ? "bg-emerald-500/20 text-emerald-200 border border-emerald-400/40 shadow-[0_0_8px_rgba(16,185,129,0.25)]"
              : "bg-blue-500/20 text-blue-200 border border-blue-400/40"
          }`}
        >
          {status}
        </span>
      </div>

      {/* Body (Compact Spacing) */}
      <div className="p-3 space-y-2.5 text-xs">
        {/* Task Info Row */}
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0 flex-1">
            <div className="text-[12.5px] font-bold text-white truncate" title={data.task_name}>
              {data.task_name}
            </div>
            <div className="flex items-center gap-1 text-[10px] text-slate-400 font-mono mt-0.5">
              <FiTarget className="text-cyan-400 shrink-0 text-xs" />
              <span className="truncate">{data.hosts || data.target_name || "-"}</span>
              {data.task_id && (
                <span className="text-slate-500 opacity-60 ml-1 shrink-0" title={data.task_id}>
                  • {data.task_id.slice(0, 8)}
                </span>
              )}
            </div>
          </div>
          {severity > 0 && (
            <span
              className={`shrink-0 flex items-center gap-1 font-semibold px-2 py-0.5 rounded-full text-[10px] border ${
                severity >= 7
                  ? "bg-red-950/50 text-red-300 border-red-500/40 shadow-[0_0_10px_rgba(239,68,68,0.2)]"
                  : severity >= 4
                  ? "bg-amber-950/50 text-amber-300 border-amber-500/40"
                  : "bg-blue-950/50 text-blue-300 border-blue-500/40"
              }`}
            >
              <FiAlertTriangle className="text-[10px]" /> CVSS {severity.toFixed(1)}
            </span>
          )}
        </div>

        {/* ── 1. ACTIVE RUNNING STATE: Live Phase & Progress Bar ── */}
        {isRunning && (
          <>
            {/* Live Phase Indicator (สิ่งที่ Agent กำลังทำอยู่) */}
            <div className={`p-2 rounded-xl border ${phase.bg} backdrop-blur-sm transition-all`}>
              <div className="flex items-center justify-between mb-0.5">
                <div className="flex items-center gap-1.5">
                  <span className="text-sm shrink-0">{phase.icon}</span>
                  <span className={`text-[11px] font-semibold ${phase.color}`}>{phase.title}</span>
                </div>
                <span className="flex h-1.5 w-1.5 relative shrink-0">
                  <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-cyan-400 opacity-75" />
                  <span className="relative inline-flex rounded-full h-1.5 w-1.5 bg-cyan-500" />
                </span>
              </div>
              <p className="text-[10px] text-slate-300/80 leading-tight pl-5">{phase.sub}</p>

              {/* 4-Step Mini Progress Breadcrumb with Dynamic Glowing Arrows */}
              <div className="flex items-center justify-between text-[9px] pt-1.5 border-t border-white/10 mt-1.5 font-mono select-none">
                <span
                  className={`transition-all duration-300 ${
                    phase.step === 1
                      ? "text-amber-300 font-bold drop-shadow-[0_0_8px_rgba(251,191,36,0.8)] animate-pulse"
                      : phase.step > 1
                      ? "text-emerald-400 font-semibold"
                      : "text-slate-500 opacity-40"
                  }`}
                >
                  ① จัดคิว
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step >= 2
                      ? "text-cyan-400 font-bold drop-shadow-[0_0_8px_rgba(34,211,238,0.9)] scale-110"
                      : phase.step === 1
                      ? "text-amber-300/80 font-bold animate-pulse drop-shadow-[0_0_6px_rgba(251,191,36,0.6)]"
                      : "text-white/20"
                  }`}
                >
                  ➔
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step === 2
                      ? "text-cyan-300 font-bold drop-shadow-[0_0_8px_rgba(34,211,238,0.8)] animate-pulse"
                      : phase.step > 2
                      ? "text-emerald-400 font-semibold"
                      : "text-slate-500 opacity-40"
                  }`}
                >
                  ② พอร์ต
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step >= 3
                      ? "text-indigo-400 font-bold drop-shadow-[0_0_8px_rgba(129,140,248,0.9)] scale-110"
                      : phase.step === 2
                      ? "text-cyan-300/80 font-bold animate-pulse drop-shadow-[0_0_6px_rgba(34,211,238,0.6)]"
                      : "text-white/20"
                  }`}
                >
                  ➔
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step === 3
                      ? "text-indigo-300 font-bold drop-shadow-[0_0_8px_rgba(129,140,248,0.8)] animate-pulse"
                      : phase.step > 3
                      ? "text-emerald-400 font-semibold"
                      : "text-slate-500 opacity-40"
                  }`}
                >
                  ③ ตรวจ NVTs
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step >= 4
                      ? "text-emerald-400 font-bold drop-shadow-[0_0_8px_rgba(52,211,153,0.9)] scale-110"
                      : phase.step === 3
                      ? "text-indigo-300/80 font-bold animate-pulse drop-shadow-[0_0_6px_rgba(129,140,248,0.6)]"
                      : "text-white/20"
                  }`}
                >
                  ➔
                </span>

                <span
                  className={`transition-all duration-300 ${
                    phase.step >= 4
                      ? "text-blue-300 font-bold drop-shadow-[0_0_8px_rgba(96,165,250,0.8)] animate-pulse"
                      : "text-slate-500 opacity-40"
                  }`}
                >
                  ④ สรุปผล
                </span>
              </div>
            </div>

            {/* Progress Bar (Compact) */}
            <div>
              <div className="flex justify-between text-[10px] font-medium text-slate-300 mb-1">
                <span>ความคืบหน้า</span>
                <span className="font-mono text-cyan-300 font-semibold">{progress}%</span>
              </div>
              <div className="h-1.5 w-full rounded-full bg-white/10 p-[1px] border border-white/10 overflow-hidden backdrop-blur-sm">
                <div
                  className="h-full transition-all duration-500 rounded-full bg-gradient-to-r from-cyan-400 via-blue-500 to-indigo-500 shadow-[0_0_8px_rgba(34,211,238,0.6)]"
                  style={{ width: `${Math.max(progress, 5)}%` }}
                />
              </div>
            </div>
          </>
        )}

        {/* ── 2. COMPLETED STATE: Compact Results & Severity Breakdown ── */}
        {isDone && (
          <div className="space-y-2 pt-0.5">
            {/* Severity Counter Pills (Compact Grid) */}
            {vulnSummary ? (
              <div className="grid grid-cols-5 gap-1 text-center font-mono text-[9px]">
                <div className="rounded-lg border border-red-500/30 bg-red-950/40 py-1 px-0.5 text-red-300">
                  <div className="text-[8px] text-red-400/80 uppercase">Crit</div>
                  <div className="font-bold text-[11px] leading-tight">{vulnSummary.critical}</div>
                </div>
                <div className="rounded-lg border border-orange-500/30 bg-orange-950/40 py-1 px-0.5 text-orange-300">
                  <div className="text-[8px] text-orange-400/80 uppercase">High</div>
                  <div className="font-bold text-[11px] leading-tight">{vulnSummary.high}</div>
                </div>
                <div className="rounded-lg border border-yellow-500/30 bg-yellow-950/40 py-1 px-0.5 text-yellow-300">
                  <div className="text-[8px] text-yellow-400/80 uppercase">Med</div>
                  <div className="font-bold text-[11px] leading-tight">{vulnSummary.medium}</div>
                </div>
                <div className="rounded-lg border border-emerald-500/30 bg-emerald-950/40 py-1 px-0.5 text-emerald-300">
                  <div className="text-[8px] text-emerald-400/80 uppercase">Low</div>
                  <div className="font-bold text-[11px] leading-tight">{vulnSummary.low}</div>
                </div>
                <div className="rounded-lg border border-blue-500/30 bg-blue-950/40 py-1 px-0.5 text-blue-300">
                  <div className="text-[8px] text-blue-400/80 uppercase">Info</div>
                  <div className="font-bold text-[11px] leading-tight">{vulnSummary.info}</div>
                </div>
              </div>
            ) : loadingFindings ? (
              <div className="grid grid-cols-5 gap-1 text-center font-mono text-[9px] animate-pulse">
                <div className="rounded-lg border border-white/10 bg-white/5 py-1 px-0.5">
                  <div className="text-[8px] text-slate-500 uppercase">Crit</div>
                  <div className="h-3 w-3 bg-white/10 rounded mx-auto mt-0.5" />
                </div>
                <div className="rounded-lg border border-white/10 bg-white/5 py-1 px-0.5">
                  <div className="text-[8px] text-slate-500 uppercase">High</div>
                  <div className="h-3 w-3 bg-white/10 rounded mx-auto mt-0.5" />
                </div>
                <div className="rounded-lg border border-white/10 bg-white/5 py-1 px-0.5">
                  <div className="text-[8px] text-slate-500 uppercase">Med</div>
                  <div className="h-3 w-3 bg-white/10 rounded mx-auto mt-0.5" />
                </div>
                <div className="rounded-lg border border-white/10 bg-white/5 py-1 px-0.5">
                  <div className="text-[8px] text-slate-500 uppercase">Low</div>
                  <div className="h-3 w-3 bg-white/10 rounded mx-auto mt-0.5" />
                </div>
                <div className="rounded-lg border border-white/10 bg-white/5 py-1 px-0.5">
                  <div className="text-[8px] text-slate-500 uppercase">Info</div>
                  <div className="h-3 w-3 bg-white/10 rounded mx-auto mt-0.5" />
                </div>
              </div>
            ) : (
              <div className="rounded-lg border border-white/10 bg-white/5 py-1.5 px-2 text-center text-[10px] text-slate-300">
                ✅ สแกนเสร็จสิ้น ไม่พบช่องโหว่รุนแรง
              </div>
            )}

            {/* Top Findings (Collapsible to save vertical height) */}
            {vulnSummary && vulnSummary.topFindings.length > 0 && (
              <div className="space-y-1">
                <button
                  type="button"
                  onClick={() => setShowAllFindings(!showAllFindings)}
                  className="w-full flex items-center justify-between text-[10px] text-slate-300 hover:text-white px-2 py-1 rounded-lg bg-white/[0.03] border border-white/10 hover:bg-white/[0.06] transition"
                >
                  <span className="flex items-center gap-1 font-medium text-slate-200">
                    <FiList className="text-cyan-400 text-xs" />
                    พบทั้งหมด <strong className="text-white font-mono">{vulnSummary.total}</strong> รายการ
                  </span>
                  <span className="text-cyan-400 flex items-center gap-0.5 text-[9.5px]">
                    {showAllFindings ? "ย่อลง" : "ดู Top 3"}
                    {showAllFindings ? <FiChevronUp /> : <FiChevronDown />}
                  </span>
                </button>

                {showAllFindings && (
                  <div className="space-y-1 pt-0.5 max-h-36 overflow-y-auto pr-0.5">
                    {vulnSummary.topFindings.slice(0, 3).map((item, idx) => (
                      <div
                        key={idx}
                        className="flex items-center justify-between gap-1.5 px-2 py-1 rounded-md border border-white/10 bg-white/[0.02] text-[9.5px]"
                      >
                        <span className="truncate flex-1 text-slate-200" title={item.name}>
                          {item.name}
                        </span>
                        <div className="flex items-center gap-1 shrink-0 font-mono text-[8.5px]">
                          {item.port && <span className="text-slate-400">{item.port}</span>}
                          <span
                            className={`px-1 py-0.2 rounded font-semibold ${
                              item.level === "Critical"
                                ? "bg-red-500/20 text-red-300 border border-red-500/40"
                                : item.level === "High"
                                ? "bg-orange-500/20 text-orange-300 border border-orange-500/40"
                                : item.level === "Medium"
                                ? "bg-yellow-500/20 text-yellow-300 border border-yellow-500/40"
                                : "bg-blue-500/20 text-blue-300 border border-blue-500/40"
                            }`}
                          >
                            {item.level}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            {/* Quick-Action Prompt Chips (Compact Row) */}
            <div className="flex items-center gap-1.5 pt-0.5 overflow-x-auto no-scrollbar">
              <button
                type="button"
                onClick={() =>
                  sendQuickPrompt(
                    `ขอสคริปต์แก้ไขช่องโหว่ (Fix Script) สำหรับงานสแกน "${data.task_name}" เป้าหมาย ${data.hosts || data.target_name}`
                  )
                }
                className="shrink-0 flex items-center gap-1 rounded-lg border border-emerald-500/30 bg-emerald-950/30 px-2 py-1 text-[9.5px] font-medium text-emerald-200 hover:bg-emerald-900/50 hover:text-white transition backdrop-blur-md active:scale-95"
              >
                <FiCode className="text-[10px]" />
                <span>Fix Script</span>
              </button>

              <button
                type="button"
                onClick={() =>
                  sendQuickPrompt(
                    `สรุปรายการช่องโหว่ทั้งหมดของงานสแกน "${data.task_name}" ในรูปแบบตารางอย่างละเอียด`
                  )
                }
                className="shrink-0 flex items-center gap-1 rounded-lg border border-indigo-500/30 bg-indigo-950/30 px-2 py-1 text-[9.5px] font-medium text-indigo-200 hover:bg-indigo-900/50 hover:text-white transition backdrop-blur-md active:scale-95"
              >
                <FiList className="text-[10px]" />
                <span>แจงช่องโหว่</span>
              </button>

              <button
                type="button"
                onClick={() =>
                  sendQuickPrompt(
                    `ส่งรายงานผลการสแกนของงาน "${data.task_name}" เข้าช่องทาง LINE Notify`
                  )
                }
                className="shrink-0 flex items-center gap-1 rounded-lg border border-sky-500/30 bg-sky-950/30 px-2 py-1 text-[9.5px] font-medium text-sky-200 hover:bg-sky-900/50 hover:text-white transition backdrop-blur-md active:scale-95"
              >
                <FiSend className="text-[10px]" />
                <span>ส่ง LINE</span>
              </button>
            </div>
          </div>
        )}

        {error && (
          <div className="text-[10.5px] text-red-200 bg-red-950/40 p-2 rounded-xl border border-red-500/30 backdrop-blur-sm">
            {error}
          </div>
        )}

        {/* Action Buttons (Compact Height h-8) */}
        <div className="flex items-center gap-2 pt-1 border-t border-white/10">
          {isRunning && (
            <button
              type="button"
              onClick={handleStop}
              disabled={stopping}
              className="flex-1 h-8 flex items-center justify-center gap-1 rounded-lg border border-red-500/40 bg-red-950/40 hover:bg-red-900/60 px-2 text-[10.5px] font-medium text-red-200 hover:text-white transition-all disabled:opacity-50 backdrop-blur-md active:scale-[0.98]"
            >
              <FiStopCircle className="text-xs shrink-0" />
              <span className="truncate whitespace-nowrap">{stopping ? "กำลังหยุด..." : "หยุดสแกน"}</span>
            </button>
          )}

          <button
            type="button"
            onClick={() => navigate("/admin/scan-management")}
            className={`${
              isRunning ? "flex-1" : "w-full"
            } h-8 flex items-center justify-center gap-1 rounded-lg border border-white/15 bg-white/[0.06] hover:bg-white/[0.12] px-2 text-[10.5px] font-medium text-slate-200 hover:text-white transition-all backdrop-blur-md hover:scale-[1.01] active:scale-[0.98]`}
            title="เปิดหน้าจัดการสแกน (Scan Management)"
          >
            <FiExternalLink className="text-xs shrink-0" />
            <span className="truncate whitespace-nowrap">
              {isRunning ? "หน้าจัดการสแกน" : "เปิดหน้าจัดการสแกน (Scan Management)"}
            </span>
          </button>
        </div>
      </div>
    </div>
  );
};
