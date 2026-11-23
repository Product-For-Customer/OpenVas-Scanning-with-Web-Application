import React, { useEffect, useState, useCallback, useRef } from "react";
import { motion } from "framer-motion";
import {
  FiRadio,
  FiServer,
  FiExternalLink,
  FiCheckCircle,
  FiChevronDown,
  FiChevronUp,
  FiCrosshair,
  FiCpu,
} from "react-icons/fi";
import {
  GetDiscoveryScanStatus,
  ListDiscoveredHosts,
  type DiscoveredHostDTO,
  type DiscoveryScanStatusDTO,
} from "../../../services/discovery";
import type { DiscoveryStatusCardData } from "../../../services/copilot";

interface Props {
  data: DiscoveryStatusCardData;
  isDocked?: boolean;
}

export const DiscoveryStatusCard: React.FC<Props> = ({ data, isDocked = false }) => {
  const [status, setStatus] = useState<DiscoveryScanStatusDTO | null>(null);
  const [recentHosts, setRecentHosts] = useState<DiscoveredHostDTO[]>([]);
  const [showAllHosts, setShowAllHosts] = useState(false);
  const [elapsedSeconds, setElapsedSeconds] = useState(0);
  const hasNotifiedDoneRef = useRef(false);

  // Poll status & newly found hosts in this subnet while scanning
  const refreshData = useCallback(async () => {
    try {
      const [st, hostsRes] = await Promise.all([
        GetDiscoveryScanStatus(),
        ListDiscoveredHosts({ page: 1, pageSize: 20, subnet: data.subnet }),
      ]);
      if (st) setStatus(st);
      if (hostsRes?.data) setRecentHosts(hostsRes.data);
    } catch (e) {
      console.error("Discovery card poll error:", e);
    }
  }, [data.subnet]);

  useEffect(() => {
    void refreshData();
    const interval = setInterval(() => {
      void refreshData();
    }, 2000);
    return () => clearInterval(interval);
  }, [refreshData]);

  // Elapsed timer
  useEffect(() => {
    const isRunning = status?.is_running ?? data.status === "running";
    if (!isRunning) return;
    const start = new Date(status?.started_at || data.started_at || Date.now()).getTime();
    const timer = setInterval(() => {
      setElapsedSeconds(Math.max(0, Math.floor((Date.now() - start) / 1000)));
    }, 1000);
    return () => clearInterval(timer);
  }, [status?.is_running, status?.started_at, data.status, data.started_at]);

  const isRunning = status?.is_running ?? data.status === "running";
  const hostsCount =
    (status?.hosts_found && status.hosts_found > 0)
      ? status.hosts_found
      : recentHosts.length > 0
      ? recentHosts.length
      : data.hosts_found ?? 0;
  const isDone = !isRunning && (status?.finished_at || data.status === "completed" || recentHosts.length > 0);

  // Sync state back to Copilot Drawer Dock and chat bubbles
  useEffect(() => {
    const taskId = `discovery-${(data.subnet || "").replace(/[^a-zA-Z0-9]/g, "-")}`;
    const progressBucket = Math.floor(elapsedSeconds / 5);
    const currentProgress = isDone ? 100 : Math.min(Math.max(20 + progressBucket * 10, 25), 90);
    const currentStatus = isDone ? "Done" : isRunning ? "Running" : "Failed";

    window.dispatchEvent(
      new CustomEvent("argus:copilot-update-task", {
        detail: {
          task_id: taskId,
          status: currentStatus,
          progress: currentProgress,
          report_count: hostsCount,
        },
      })
    );

    if (isDone && !hasNotifiedDoneRef.current) {
      hasNotifiedDoneRef.current = true;
      window.dispatchEvent(
        new CustomEvent("argus:copilot-task-completed", {
          detail: {
            task_id: taskId,
            task_name: `Asset Discovery (${data.subnet})`,
            status: "Done",
            progress: 100,
            severity: 0,
          },
        })
      );
    }
  }, [isDone, isRunning, Math.floor(elapsedSeconds / 5), hostsCount, data.subnet]);

  // Discovery 4-Phase Progress
  const phase = isRunning
    ? elapsedSeconds < 4
      ? { step: 1, label: "Ping Sweep (ICMP/ARP)", desc: "กำลังส่งสัญญาณค้นหาโฮสต์ที่เปิดอยู่ในวงเครือข่าย" }
      : elapsedSeconds < 12
      ? { step: 2, label: "Port Scan (SYN/TCP)", desc: "กำลังตรวจสอบพอร์ตยอดนิยม (Top Ports) บนโฮสต์ที่ตอบรับ" }
      : { step: 3, label: "Service & Hostname ID", desc: "กำลังระบุชื่อ Hostname, NetBIOS, SSL Cert และ OS" }
    : { step: 4, label: "เสร็จสมบูรณ์", desc: `ค้นพบอุปกรณ์ทั้งหมด ${hostsCount} โฮสต์ พร้อมบันทึกรายการ` };

  const handleOpenDiscovery = () => {
    window.location.href = "/admin/discovery";
  };

  const handleScanWithOpenVAS = () => {
    const ips = recentHosts.map((h) => h.ip_address).join(", ");
    window.dispatchEvent(
      new CustomEvent("argus:copilot-send-message", {
        detail: {
          text: ips
            ? `ช่วยสร้าง Scan Task OpenVAS และสแกนช่องโหว่ให้กับเป้าหมาย: ${ips} หน่อยครับ`
            : `ช่วยสร้าง Scan Task OpenVAS และสแกนช่องโหว่ให้กับวง ${data.subnet} หน่อยครับ`,
        },
      })
    );
  };

  return (
    <motion.div
      initial={{ opacity: 0, y: 10 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.3 }}
      className={`rounded-2xl border transition-all duration-300 ${
        isDocked
          ? "border-sky-200 dark:border-cyan-500/30 bg-white dark:bg-slate-900/90 shadow-lg p-3.5 backdrop-blur-xl"
          : "border-sky-200/90 dark:border-cyan-500/25 bg-white dark:bg-slate-900/80 shadow-md p-4 backdrop-blur-md"
      }`}
    >
      {/* ── CARD HEADER ── */}
      <div className="flex items-center justify-between gap-3 border-b border-slate-200/80 dark:border-white/10 pb-2.5">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-sky-100 dark:bg-cyan-500/20 border border-sky-200 dark:border-cyan-400/30 text-sky-600 dark:text-cyan-300 shrink-0">
            <FiRadio className={`text-base ${isRunning ? "animate-spin" : ""}`} />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h4 className="text-[13px] font-bold text-slate-800 dark:text-white truncate tracking-wide">
                Network Asset Discovery
              </h4>
              <span className="rounded-md bg-sky-50 dark:bg-cyan-500/10 px-1.5 py-0.5 text-[10.5px] font-mono font-semibold text-sky-700 dark:text-cyan-300 border border-sky-200 dark:border-cyan-400/20">
                Nmap
              </span>
            </div>
            <div className="flex items-center gap-1.5 text-[12px] text-slate-500 dark:text-slate-400">
              <span>วงเครือข่าย:</span>
              <span className="font-mono font-semibold text-sky-700 dark:text-cyan-200">{data.subnet}</span>
            </div>
          </div>
        </div>

        {/* Live Status Badge */}
        <div className="shrink-0">
          <span
            className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-mono font-bold tracking-wider uppercase border shadow-sm ${
              isRunning
                ? "bg-sky-50 dark:bg-cyan-500/15 text-sky-700 dark:text-cyan-300 border-sky-300 dark:border-cyan-400/40 animate-pulse"
                : isDone
                ? "bg-emerald-50 dark:bg-emerald-500/15 text-emerald-700 dark:text-emerald-300 border-emerald-300 dark:border-emerald-400/40"
                : "bg-rose-50 dark:bg-rose-500/15 text-rose-700 dark:text-rose-300 border-rose-300 dark:border-rose-400/40"
            }`}
          >
            <span
              className={`h-1.5 w-1.5 rounded-full ${
                isRunning ? "bg-sky-500 dark:bg-cyan-400" : isDone ? "bg-emerald-500 dark:bg-emerald-400" : "bg-rose-500 dark:bg-rose-400"
              }`}
            />
            {isRunning ? `RUNNING (${elapsedSeconds}s)` : isDone ? "COMPLETED" : "FAILED"}
          </span>
        </div>
      </div>

      {/* ── PHASE & ARROWS (COMPACT) ── */}
      <div className="mt-2.5 rounded-xl border border-slate-200/70 dark:border-white/5 bg-slate-50/80 dark:bg-white/[0.02] p-3">
        <div className="flex items-center justify-between text-xs mb-1.5">
          <span className="font-bold text-slate-800 dark:text-white flex items-center gap-1.5 text-[12.5px]">
            {isDone ? (
              <FiCheckCircle className="text-emerald-500 dark:text-emerald-400 text-sm shrink-0" />
            ) : (
              <FiCpu className="text-sky-500 dark:text-cyan-400 text-sm shrink-0 animate-pulse" />
            )}
            {phase.label}
          </span>
          <span className="text-[12px] font-mono text-sky-700 dark:text-cyan-300 font-bold">
            พบ {hostsCount} โฮสต์
          </span>
        </div>
        <p className="text-[12px] text-slate-600 dark:text-slate-400 mb-2 leading-relaxed">{phase.desc}</p>

        {/* 4 Process Steps with Directional Arrows */}
        <div className="flex items-center justify-between gap-1 pt-2 border-t border-slate-200/70 dark:border-white/5 text-[11px] font-mono">
          <span
            className={`transition-colors font-medium ${
              phase.step === 1 ? "text-sky-700 dark:text-cyan-300 font-bold" : phase.step > 1 ? "text-emerald-600 dark:text-emerald-400" : "text-slate-400 dark:text-slate-500"
            }`}
          >
            ① Ping
          </span>
          <span className={`text-[11px] ${phase.step >= 2 ? "text-sky-500 dark:text-cyan-400" : "text-slate-300 dark:text-slate-600"}`}>➔</span>
          <span
            className={`transition-colors font-medium ${
              phase.step === 2 ? "text-sky-700 dark:text-cyan-300 font-bold" : phase.step > 2 ? "text-emerald-600 dark:text-emerald-400" : "text-slate-400 dark:text-slate-500"
            }`}
          >
            ② Port
          </span>
          <span className={`text-[11px] ${phase.step >= 3 ? "text-sky-500 dark:text-cyan-400" : "text-slate-300 dark:text-slate-600"}`}>➔</span>
          <span
            className={`transition-colors font-medium ${
              phase.step === 3 ? "text-sky-700 dark:text-cyan-300 font-bold" : phase.step > 3 ? "text-emerald-600 dark:text-emerald-400" : "text-slate-400 dark:text-slate-500"
            }`}
          >
            ③ Identity
          </span>
          <span className={`text-[11px] ${phase.step >= 4 ? "text-emerald-500 dark:text-emerald-400" : "text-slate-300 dark:text-slate-600"}`}>➔</span>
          <span
            className={`transition-colors font-medium ${
              phase.step === 4 ? "text-emerald-700 dark:text-emerald-300 font-bold" : "text-slate-400 dark:text-slate-500"
            }`}
          >
            ④ สรุปผล
          </span>
        </div>
      </div>

      {/* ── DISCOVERED HOSTS PREVIEW ── */}
      {recentHosts.length > 0 && (
        <div className="mt-2.5 rounded-xl border border-slate-200/80 dark:border-white/5 bg-slate-50/50 dark:bg-black/20 p-2.5">
          <div className="flex items-center justify-between mb-2">
            <span className="text-[12px] font-bold text-slate-700 dark:text-slate-300 flex items-center gap-1.5">
              <FiServer className="text-sky-600 dark:text-cyan-400 text-xs" />
              อุปกรณ์ที่ตรวจพบ ({recentHosts.length})
            </span>
            {recentHosts.length > 3 && (
              <button
                type="button"
                onClick={() => setShowAllHosts(!showAllHosts)}
                className="text-[11.5px] font-medium text-sky-600 dark:text-cyan-400 hover:underline flex items-center gap-0.5 transition"
              >
                <span>{showAllHosts ? "ย่อลง" : "ดูทั้งหมด"}</span>
                {showAllHosts ? <FiChevronUp /> : <FiChevronDown />}
              </button>
            )}
          </div>

          <div className="space-y-1.5">
            {(showAllHosts ? recentHosts : recentHosts.slice(0, 3)).map((h) => (
              <div
                key={h.id || h.ip_address}
                className="flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg bg-white dark:bg-white/[0.03] hover:bg-slate-100/70 dark:hover:bg-white/[0.06] border border-slate-200/70 dark:border-white/5 transition text-xs font-mono"
              >
                <div className="flex items-center gap-2 min-w-0">
                  <span className="h-2 w-2 rounded-full bg-emerald-500 dark:bg-emerald-400 shrink-0" />
                  <span className="font-bold text-slate-800 dark:text-white text-[12px]">{h.ip_address}</span>
                  {h.hostname ? (
                    <span className="rounded bg-indigo-50 dark:bg-indigo-500/20 text-indigo-700 dark:text-indigo-300 px-1.5 py-0.5 text-[10.5px] truncate max-w-[130px] border border-indigo-200 dark:border-indigo-400/30">
                      {h.hostname}
                    </span>
                  ) : (
                    <span className="text-slate-400 dark:text-slate-500 text-[10.5px] italic">ไม่มีชื่อโฮสต์</span>
                  )}
                </div>

                <div className="flex items-center gap-1.5 shrink-0">
                  {h.open_ports && (
                    <span className="rounded bg-sky-50 dark:bg-cyan-500/10 text-sky-700 dark:text-cyan-300 px-1.5 py-0.5 text-[10.5px] border border-sky-200 dark:border-cyan-400/20 truncate max-w-[100px]">
                      Ports: {h.open_ports}
                    </span>
                  )}
                  {h.is_known_target ? (
                    <span className="text-[10.5px] font-medium text-emerald-700 dark:text-emerald-400 bg-emerald-50 dark:bg-emerald-500/10 px-1.5 py-0.5 rounded border border-emerald-200 dark:border-emerald-500/20">
                      เป้าหมายแล้ว
                    </span>
                  ) : (
                    <span className="text-[10.5px] font-medium text-amber-700 dark:text-amber-400 bg-amber-50 dark:bg-amber-500/10 px-1.5 py-0.5 rounded border border-amber-200 dark:border-amber-500/20">
                      อุปกรณ์ใหม่
                    </span>
                  )}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* ── ACTION BUTTONS ── */}
      <div className="mt-3 pt-2.5 border-t border-slate-200/80 dark:border-white/10 flex items-center justify-end gap-2 flex-wrap">
        <button
          type="button"
          onClick={handleOpenDiscovery}
          className="h-8 px-3 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-white/5 dark:hover:bg-white/10 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-white/10 text-[12px] font-medium flex items-center gap-1.5 transition active:scale-95 whitespace-nowrap"
        >
          <FiExternalLink className="text-xs" />
          <span>หน้าจัดการ Discovery</span>
        </button>

        <button
          type="button"
          onClick={handleScanWithOpenVAS}
          className="h-8 px-3 rounded-lg bg-gradient-to-r from-sky-500 to-indigo-600 hover:from-sky-600 hover:to-indigo-700 text-white text-[12px] font-semibold flex items-center gap-1.5 shadow-sm transition active:scale-95 whitespace-nowrap"
        >
          <FiCrosshair className="text-xs" />
          <span>สแกนช่องโหว่ด้วย OpenVAS</span>
        </button>
      </div>
    </motion.div>
  );
};
