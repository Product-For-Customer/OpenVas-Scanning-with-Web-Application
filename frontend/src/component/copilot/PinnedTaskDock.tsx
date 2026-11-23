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
        <div className="pointer-events-none absolute -top-1 inset-x-2.5 h-2 rounded-t-lg bg-indigo-100 border-t border-indigo-200 dark:bg-indigo-900/60 dark:border-indigo-400/30 -z-10 shadow-xs" />
      )}
      {tasks.length > 2 && (
        <div className="pointer-events-none absolute -top-2 inset-x-5 h-2 rounded-t-lg bg-indigo-50 border-t border-indigo-100 dark:bg-indigo-950/40 dark:border-indigo-500/20 -z-20 shadow-xs" />
      )}

      {/* Main Dock Container */}
      <div className="relative border-t border-slate-200/90 bg-white/95 dark:border-indigo-500/30 dark:bg-slate-950/95 backdrop-blur-2xl shadow-[0_-8px_24px_rgba(15,23,42,0.06)] dark:shadow-[0_-8px_30px_rgba(0,0,0,0.65)]">
        {/* 2.5px Progress Line along the top edge for current task */}
        <div className="absolute top-0 inset-x-0 h-[2.5px] bg-slate-100 dark:bg-white/5 overflow-hidden z-10">
          <div
            className={`h-full transition-all duration-500 ${
              isRunning
                ? "bg-gradient-to-r from-cyan-400 via-blue-500 to-indigo-500"
                : isDone
                ? "bg-gradient-to-r from-emerald-400 to-teal-500"
                : "bg-indigo-500"
            }`}
            style={{ width: `${Math.max(currentTask.progress ?? 0, 5)}%` }}
          />
        </div>

        {/* ── Mini Bar Header ── */}
        <div
          onClick={onToggleExpand}
          className="flex items-center justify-between px-3.5 py-2.5 cursor-pointer hover:bg-slate-50/80 dark:hover:bg-white/[0.04] transition-colors gap-2"
          title={isExpanded ? "คลิกเพื่อพับเก็บ" : "คลิกเพื่อกางดูรายละเอียดการสแกน"}
        >
          {/* Left: Indicator, Task Name, Target & Stack Badge */}
          <div className="flex items-center gap-2 min-w-0 flex-1">
            {currentTask.cardType === "discovery" ? (
              <span className="relative flex h-3.5 w-3.5 shrink-0 items-center justify-center">
                {isDone ? (
                  <FiShield className="text-emerald-600 dark:text-emerald-400 text-xs shrink-0" />
                ) : (
                  <FiRadio className={`text-xs text-sky-600 dark:text-cyan-400 ${isRunning ? "animate-spin" : ""}`} />
                )}
              </span>
            ) : isRunning ? (
              <span className="relative flex h-2.5 w-2.5 shrink-0">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-sky-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-sky-500" />
              </span>
            ) : isDone ? (
              <FiShield className="text-emerald-600 dark:text-emerald-400 text-xs shrink-0" />
            ) : (
              <FiActivity className="text-indigo-600 dark:text-indigo-400 text-xs shrink-0" />
            )}

            {/* Stack Count Badge */}
            {tasks.length > 1 && (
              <span className="shrink-0 inline-flex items-center gap-1 rounded-md bg-indigo-50 border border-indigo-200 text-indigo-700 dark:bg-indigo-500/20 dark:border-indigo-400/40 px-1.5 py-0.5 text-[10.5px] font-mono font-bold dark:text-indigo-200" title={`${runningCount} งานกำลังประมวลผล จากทั้งหมด ${tasks.length} งาน`}>
                <FiLayers className="text-[10.5px]" />
                {runningCount > 0 ? `${runningCount}/${tasks.length}` : tasks.length}
              </span>
            )}

            <div className="flex items-center gap-1.5 truncate">
              <span className="text-[12.5px] font-bold text-slate-800 dark:text-white truncate max-w-[155px] sm:max-w-[195px]">
                {currentTask.task_name}
              </span>
              {currentTask.hosts && (
                <span className="hidden sm:inline-flex items-center gap-0.5 text-[11px] text-slate-500 dark:text-slate-400 font-mono truncate">
                  <FiTarget className="text-sky-600 dark:text-cyan-400 text-[10.5px]" />
                  {currentTask.hosts}
                </span>
              )}
            </div>

            {/* Live Status / Progress Badge */}
            <span
              className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-mono font-bold uppercase tracking-wider ${
                isRunning
                  ? "bg-sky-50 text-sky-700 border border-sky-200 dark:bg-cyan-500/15 dark:text-cyan-300 dark:border-cyan-400/40 animate-pulse"
                  : isDone
                  ? "bg-emerald-50 text-emerald-700 border border-emerald-200 dark:bg-emerald-500/15 dark:text-emerald-300 dark:border-emerald-400/40"
                  : "bg-blue-50 text-blue-700 border border-blue-200 dark:bg-blue-500/15 dark:text-blue-300 dark:border-blue-400/40"
              }`}
            >
              {isRunning ? `${currentTask.progress ?? 0}%` : isDone ? "Done" : currentTask.status}
            </span>
          </div>

          {/* Right: Quick Switcher (if multi-task), Expand & Close */}
          <div className="flex items-center gap-1.5 shrink-0">
            {tasks.length > 1 && (
              <div
                className="flex items-center gap-0.5 bg-slate-100 border border-slate-200 dark:bg-white/5 dark:border-white/10 rounded-lg px-1.5 py-0.5 text-[10.5px] font-mono"
                onClick={(e) => e.stopPropagation()}
              >
                <button
                  type="button"
                  onClick={handlePrev}
                  className="p-0.5 text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white transition"
                  title="งานก่อนหน้า"
                >
                  <FiChevronLeft className="text-xs" />
                </button>
                <span className="text-slate-700 dark:text-slate-300 px-1 font-semibold">
                  {safeIndex + 1}/{tasks.length}
                </span>
                <button
                  type="button"
                  onClick={handleNext}
                  className="p-0.5 text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white transition"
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
              className="flex items-center gap-1 text-[11.5px] font-semibold text-slate-600 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white px-2.5 py-1 rounded-lg bg-slate-100 hover:bg-slate-200/70 dark:bg-white/5 dark:hover:bg-white/10 transition border border-slate-200/80 dark:border-white/10 active:scale-95"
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
              className="text-slate-400 hover:text-slate-800 dark:hover:text-white p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-white/10 transition"
              title="ปิดการ์ดนี้"
            >
              <FiX className="text-xs" />
            </button>
          </div>
        </div>

        {/* ── Expanded Bottom Sheet ── */}
        <motion.div
          initial={false}
          animate={{
            height: isExpanded ? "auto" : 0,
            opacity: isExpanded ? 1 : 0,
            borderTopWidth: isExpanded ? 1 : 0,
          }}
          transition={{ duration: 0.22, ease: [0.4, 0, 0.2, 1] }}
          className="overflow-hidden border-slate-200 dark:border-indigo-500/20"
          style={{ pointerEvents: isExpanded ? "auto" : "none" }}
        >
          <div className="copilot-dock-scroll-area max-h-[390px] overflow-y-auto px-3.5 pt-2.5 pb-3 bg-slate-50/90 dark:bg-slate-950/90 backdrop-blur-2xl overscroll-contain">
            {/* Multi-Task Switcher Tabs */}
            {tasks.length > 1 && (
              <div className="flex items-center gap-1.5 pb-2 mb-2 border-b border-slate-200/80 dark:border-white/10 overflow-x-auto no-scrollbar">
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
                      className={`flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-semibold transition shrink-0 ${
                        isSelected
                          ? "bg-indigo-100 text-indigo-800 border border-indigo-300 dark:bg-indigo-600/35 dark:text-white dark:border-indigo-400/50"
                          : "bg-white text-slate-600 hover:text-slate-900 border border-slate-200 dark:bg-white/[0.04] dark:text-slate-400 dark:hover:text-white dark:border-white/5"
                      }`}
                    >
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          running ? "bg-sky-500 animate-pulse" : "bg-emerald-500"
                        }`}
                      />
                      <span className="truncate max-w-[115px]">{task.task_name}</span>
                      <span className="font-mono text-[10px] opacity-75">{task.progress ?? 0}%</span>
                      {tasks.length > 1 && (
                        <span
                          onClick={(e) => {
                            e.stopPropagation();
                            onDismissTask(task.task_id);
                          }}
                          className="hover:text-red-500 ml-0.5 text-xs opacity-60 hover:opacity-100"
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
