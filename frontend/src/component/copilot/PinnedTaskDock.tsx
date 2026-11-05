import React from "react";
import { motion } from "framer-motion";
import {
  FiActivity,
  FiShield,
  FiChevronUp,
  FiChevronDown,
  FiChevronLeft,
  FiChevronRight,
  FiX,
  FiTarget,
  FiLayers,
  FiRadio,
} from "react-icons/fi";
import type { ScanStatusCardData } from "../../services/copilot";
import { ScanStatusCard } from "./cards/ScanStatusCard";
import { DiscoveryStatusCard } from "./cards/DiscoveryStatusCard";

interface Props {
  tasks: ScanStatusCardData[];
  activeIndex: number;
  onSelectIndex: (index: number) => void;
  isExpanded: boolean;
  onToggleExpand: () => void;
  onDismissTask: (taskId?: string) => void;
}

export const PinnedTaskDock: React.FC<Props> = ({
  tasks,
  activeIndex,
  onSelectIndex,
  isExpanded,
  onToggleExpand,
  onDismissTask,
}) => {
  if (!tasks || tasks.length === 0) return null;

  const safeIndex = Math.min(Math.max(0, activeIndex), tasks.length - 1);
  const currentTask = tasks[safeIndex] || tasks[0];

  const isDone =
    currentTask.status?.toLowerCase() === "done" ||
    currentTask.status?.toLowerCase() === "completed" ||
    (currentTask.progress ?? 0) >= 100;

  const isRunning =
    !isDone &&
    (currentTask.status?.toLowerCase().includes("run") ||
      currentTask.status?.toLowerCase() === "requested" ||
      currentTask.status?.toLowerCase() === "queued" ||
      currentTask.status?.toLowerCase() === "stop requested");

  const runningCount = tasks.filter(
    (t) =>
      t.status?.toLowerCase().includes("run") ||
      t.status?.toLowerCase() === "requested" ||
      t.status?.toLowerCase() === "queued"
  ).length;

  const handlePrev = (e: React.MouseEvent) => {
    e.stopPropagation();
    onSelectIndex((safeIndex - 1 + tasks.length) % tasks.length);
  };

  const handleNext = (e: React.MouseEvent) => {
    e.stopPropagation();
    onSelectIndex((safeIndex + 1) % tasks.length);
  };

  return (
    <div className="relative z-30 select-none">
      {/* ── STACKED CARD DECK VISUAL LAYERS (เมื่อมีหลายการ์ดซ้อนกัน) ── */}
      {tasks.length > 1 && (
        <div className="pointer-events-none absolute -top-1 inset-x-2.5 h-2 rounded-t-lg bg-indigo-900/60 border-t border-indigo-400/30 -z-10 shadow-sm backdrop-blur-sm" />
      )}
      {tasks.length > 2 && (
        <div className="pointer-events-none absolute -top-2 inset-x-5 h-2 rounded-t-lg bg-indigo-950/40 border-t border-indigo-500/20 -z-20 shadow-sm backdrop-blur-sm" />
      )}

      {/* Main Dock Container */}
      <div className="relative border-t border-indigo-500/30 bg-slate-950/95 backdrop-blur-2xl shadow-[0_-8px_30px_rgba(0,0,0,0.65)]">
        {/* 2.5px Neon Progress Line along the top edge for current task */}
        <div className="absolute top-0 inset-x-0 h-[2.5px] bg-white/5 overflow-hidden z-10">
          <div
            className={`h-full transition-all duration-500 ${
              isRunning
                ? "bg-gradient-to-r from-cyan-400 via-blue-500 to-indigo-500 shadow-[0_0_10px_rgba(34,211,238,0.9)]"
                : isDone
                ? "bg-gradient-to-r from-emerald-400 to-teal-500 shadow-[0_0_8px_rgba(52,211,153,0.8)]"
                : "bg-indigo-500"
            }`}
            style={{ width: `${Math.max(currentTask.progress ?? 0, 5)}%` }}
          />
        </div>

        {/* ── Mini Bar Header (~38px height) ── */}
        <div
          onClick={onToggleExpand}
          className="flex items-center justify-between px-3 py-2 cursor-pointer hover:bg-white/[0.04] transition-colors gap-2"
          title={isExpanded ? "คลิกเพื่อพับเก็บ" : "คลิกเพื่อกางดูรายละเอียดการสแกน"}
        >
          {/* Left: Indicator, Task Name, Target & Stack Badge */}
          <div className="flex items-center gap-1.5 min-w-0 flex-1">
            {currentTask.cardType === "discovery" ? (
              <span className="relative flex h-3 w-3 shrink-0 items-center justify-center">
                {isDone ? (
                  <FiShield className="text-emerald-400 text-xs shrink-0" />
                ) : (
                  <FiRadio className={`text-xs text-cyan-400 ${isRunning ? "animate-spin" : ""}`} />
                )}
              </span>
            ) : isRunning ? (
              <span className="relative flex h-2.5 w-2.5 shrink-0">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-cyan-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-cyan-500" />
              </span>
            ) : isDone ? (
              <FiShield className="text-emerald-400 text-xs shrink-0" />
            ) : (
              <FiActivity className="text-indigo-400 text-xs shrink-0" />
            )}

            {/* Stack Count Badge (ถ้ามีมากกว่า 1 การ์ด) */}
            {tasks.length > 1 && (
              <span className="shrink-0 inline-flex items-center gap-1 rounded-md bg-indigo-500/20 border border-indigo-400/40 px-1.5 py-0.2 text-[9px] font-mono font-bold text-indigo-200" title={`${runningCount} งานกำลังประมวลผล จากทั้งหมด ${tasks.length} งาน`}>
                <FiLayers className="text-[10px]" />
                {runningCount > 0 ? `${runningCount}/${tasks.length}` : tasks.length}
              </span>
            )}

            <div className="flex items-center gap-1.5 truncate">
              <span className="text-[11.5px] font-bold text-white truncate max-w-[150px] sm:max-w-[190px]">
                {currentTask.task_name}
              </span>
              {currentTask.hosts && (
                <span className="hidden sm:inline-flex items-center gap-0.5 text-[9.5px] text-slate-400 font-mono truncate">
                  <FiTarget className="text-cyan-400 text-[9.5px]" />
                  {currentTask.hosts}
                </span>
              )}
            </div>

            {/* Live Status / Progress Badge */}
            <span
              className={`shrink-0 rounded-full px-1.5 py-0.2 text-[9px] font-mono font-semibold uppercase tracking-wider ${
                isRunning
                  ? "bg-cyan-500/15 text-cyan-300 border border-cyan-400/40 animate-pulse"
                  : isDone
                  ? "bg-emerald-500/15 text-emerald-300 border border-emerald-400/40"
                  : "bg-blue-500/15 text-blue-300 border border-blue-400/40"
              }`}
            >
              {isRunning ? `${currentTask.progress ?? 0}%` : isDone ? "Done" : currentTask.status}
            </span>
          </div>

          {/* Right: Quick Switcher (if multi-task), Expand & Close */}
          <div className="flex items-center gap-1 shrink-0">
            {/* Multi-task Card Switcher (< 1/3 >) */}
            {tasks.length > 1 && (
              <div
                className="flex items-center gap-0.5 bg-white/5 border border-white/10 rounded-lg px-1 py-0.5 text-[9.5px] font-mono"
                onClick={(e) => e.stopPropagation()}
              >
                <button
                  type="button"
                  onClick={handlePrev}
                  className="p-0.5 text-slate-400 hover:text-white transition"
                  title="งานก่อนหน้า"
                >
                  <FiChevronLeft className="text-xs" />
                </button>
                <span className="text-slate-300 px-1 font-semibold">
                  {safeIndex + 1}/{tasks.length}
                </span>
                <button
                  type="button"
                  onClick={handleNext}
                  className="p-0.5 text-slate-400 hover:text-white transition"
                  title="งานถัดไป"
                >
                  <FiChevronRight className="text-xs" />
                </button>
              </div>
            )}

            {/* Toggle Expand Button */}
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onToggleExpand();
              }}
              className="flex items-center gap-1 text-[10.5px] font-medium text-slate-300 hover:text-white px-2 py-1 rounded-lg bg-white/5 hover:bg-white/10 transition border border-white/10 active:scale-95"
            >
              <span>{isExpanded ? "พับเก็บ" : "กางดู"}</span>
              {isExpanded ? (
                <FiChevronDown className="text-xs transition-transform duration-200" />
              ) : (
                <FiChevronUp className="text-xs transition-transform duration-200" />
              )}
            </button>

            {/* Dismiss Current Task Button */}
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onDismissTask(currentTask.task_id);
              }}
              className="text-slate-400 hover:text-white p-1 rounded-lg hover:bg-white/10 transition"
              title="ปิดการ์ดนี้"
            >
              <FiX className="text-xs" />
            </button>
          </div>
        </div>

        {/* ── Expanded Bottom Sheet (Always mounted to prevent layout jumps) ── */}
        <motion.div
          initial={false}
          animate={{
            height: isExpanded ? "auto" : 0,
            opacity: isExpanded ? 1 : 0,
            borderTopWidth: isExpanded ? 1 : 0,
          }}
          transition={{ duration: 0.22, ease: [0.4, 0, 0.2, 1] }}
          className="overflow-hidden border-indigo-500/20"
          style={{ pointerEvents: isExpanded ? "auto" : "none" }}
        >
          <div className="copilot-dock-scroll-area max-h-[390px] overflow-y-auto px-3.5 pt-2 pb-2.5 bg-slate-950/90 backdrop-blur-2xl overscroll-contain">
            {/* Multi-Task Switcher Tabs (เมื่อมีหลายการ์ด) */}
            {tasks.length > 1 && (
              <div className="flex items-center gap-1.5 pb-2 mb-2 border-b border-white/10 overflow-x-auto no-scrollbar">
                {tasks.map((task, idx) => {
                  const isSelected = idx === safeIndex;
                  const running =
                    task.status?.toLowerCase().includes("run") ||
                    task.status?.toLowerCase() === "requested" ||
                    task.status?.toLowerCase() === "queued";
                  return (
                    <button
                      key={task.task_id || idx}
                      type="button"
                      onClick={() => onSelectIndex(idx)}
                      className={`flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[10px] font-medium transition shrink-0 ${
                        isSelected
                          ? "bg-indigo-600/35 text-white border border-indigo-400/50 shadow-[0_0_12px_rgba(99,102,241,0.3)]"
                          : "bg-white/[0.04] text-slate-400 hover:text-white border border-white/5 hover:bg-white/[0.08]"
                      }`}
                    >
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          running ? "bg-cyan-400 animate-pulse" : "bg-emerald-400"
                        }`}
                      />
                      <span className="truncate max-w-[110px]">{task.task_name}</span>
                      <span className="font-mono text-[9px] opacity-75">{task.progress ?? 0}%</span>
                      {tasks.length > 1 && (
                        <span
                          onClick={(e) => {
                            e.stopPropagation();
                            onDismissTask(task.task_id);
                          }}
                          className="hover:text-red-400 ml-0.5 text-xs opacity-60 hover:opacity-100"
                          title="ปิดงานนี้"
                        >
                          ×
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            )}

            {/* Active Card Body */}
            {currentTask.cardType === "discovery" && currentTask.discoveryData ? (
              <DiscoveryStatusCard
                key={currentTask.task_id || safeIndex}
                data={currentTask.discoveryData}
                isDocked={true}
              />
            ) : (
              <ScanStatusCard
                key={currentTask.task_id || safeIndex}
                data={currentTask}
                isDocked={true}
              />
            )}
          </div>
        </motion.div>
      </div>
    </div>
  );
};
