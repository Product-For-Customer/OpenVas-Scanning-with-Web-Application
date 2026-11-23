import React, { useEffect, useRef, useState, useCallback } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { FiCpu, FiUser, FiChevronUp, FiArrowDown } from "react-icons/fi";
import { useStateContext } from "../../contexts/ProviderContext";
import { TypewriterText } from "./TypewriterText";
import { CredentialInputCard } from "./cards/CredentialInputCard";
import { RemediationCard } from "./cards/RemediationCard";
import { ConfirmationCard } from "./cards/ConfirmationCard";
import { ExecutionPlanCard } from "./cards/ExecutionPlanCard";
import type { ChatMessage } from "../../services/copilot";

interface Props {
  messages: ChatMessage[];
  thinkingStatus: string | null;
  isStreaming: boolean;
  isDockExpanded?: boolean;
  onCredentialSuccess: (cred: { id: string; name: string; login: string }) => void;
  onConfirmAction: (data: any) => Promise<any>;
  onCancelAction: (data: any) => Promise<any>;
}

export const CopilotChat: React.FC<Props> = ({
  messages,
  thinkingStatus,
  isStreaming,
  isDockExpanded = false,
  onCredentialSuccess,
  onConfirmAction,
  onCancelAction,
}) => {
  const { currentColor } = useStateContext();
  const accentGrad = `linear-gradient(135deg, ${currentColor}, color-mix(in srgb, ${currentColor} 65%, #a855f7))`;
  const containerRef = useRef<HTMLDivElement>(null);
  const bottomRef = useRef<HTMLDivElement>(null);
  const [showScrollBottomBtn, setShowScrollBottomBtn] = useState(false);
  const showBtnRef = useRef(false);
  const userScrolledUpRef = useRef(false);
  const prevMessagesLengthRef = useRef(messages.length);
  const prevFirstMessageIdRef = useRef<string | undefined>(messages[0]?.id);

  const scrollToBottom = useCallback((smooth = true) => {
    if (!containerRef.current) return;
    const { scrollHeight, clientHeight } = containerRef.current;
    userScrolledUpRef.current = false;
    showBtnRef.current = false;
    setShowScrollBottomBtn(false);
    if (smooth) {
      containerRef.current.scrollTo({
        top: scrollHeight - clientHeight,
        behavior: "smooth",
      });
    } else {
      containerRef.current.scrollTop = scrollHeight - clientHeight;
    }
  }, []);

  // Authoritative scroll state calculator:
  // Dynamically determines whether user is pinned to bottom,
  // controls show/hide of the scroll button with hysteresis, and cleans up when content fits without overflow.
  const checkScrollState = useCallback(() => {
    if (!containerRef.current) return;

    const { scrollTop, scrollHeight, clientHeight } = containerRef.current;
    const maxScroll = scrollHeight - clientHeight;
    const isOverflowing = maxScroll > 15;
    const distanceFromBottom = Math.max(0, scrollHeight - scrollTop - clientHeight);

    // If container content fits entirely within viewport without scrolling (e.g. when dock collapses):
    if (!isOverflowing) {
      userScrolledUpRef.current = false;
      if (showBtnRef.current) {
        showBtnRef.current = false;
        setShowScrollBottomBtn(false);
      }
      return;
    }

    // Boundary alignment:
    if (distanceFromBottom <= 5) {
      userScrolledUpRef.current = false;
    } else {
      userScrolledUpRef.current = true;
    }

    // Visual button display with hysteresis:
    // Shows only when user is genuinely reading history (> 100px from bottom)
    // and content has meaningful overflow (> 100px).
    // Hides cleanly when returning near bottom (<= 30px).
    const SHOW_THRESHOLD = 100;
    const HIDE_THRESHOLD = 30;

    if (distanceFromBottom > SHOW_THRESHOLD && maxScroll > 100) {
      if (!showBtnRef.current) {
        showBtnRef.current = true;
        setShowScrollBottomBtn(true);
      }
    } else if (distanceFromBottom <= HIDE_THRESHOLD) {
      if (showBtnRef.current) {
        showBtnRef.current = false;
        setShowScrollBottomBtn(false);
      }
    }
  }, []);

  const handleScroll = useCallback(() => {
    checkScrollState();
  }, [checkScrollState]);

  // Synchronously flag scroll-up intent on wheel before layout/observers execute
  const handleWheel = useCallback((e: React.WheelEvent) => {
    if (e.deltaY < 0) {
      userScrolledUpRef.current = true;
    }
  }, []);

  // Smart Auto-scroll: Only auto-scroll on new messages or when pinned to bottom
  useEffect(() => {
    const prevLength = prevMessagesLengthRef.current;
    const currentLength = messages.length;
    const firstId = messages[0]?.id;
    const lastMessage = messages[messages.length - 1];

    // Case 1: Session changed or freshly opened
    if (firstId !== prevFirstMessageIdRef.current) {
      prevFirstMessageIdRef.current = firstId;
      prevMessagesLengthRef.current = currentLength;
      userScrolledUpRef.current = false;
      showBtnRef.current = false;
      setShowScrollBottomBtn(false);
      setTimeout(() => scrollToBottom(false), 50);
      return;
    }

    // Case 2: New message appended
    if (currentLength > prevLength) {
      prevMessagesLengthRef.current = currentLength;
      if (lastMessage?.role === "user") {
        // User just sent a message: always jump to bottom
        userScrolledUpRef.current = false;
        showBtnRef.current = false;
        setShowScrollBottomBtn(false);
        scrollToBottom(true);
      } else {
        // Assistant message arrived: only scroll down if user hasn't scrolled up
        if (!userScrolledUpRef.current) {
          scrollToBottom(true);
        }
      }
      return;
    }

    // Case 3: Message count unchanged (e.g. Card polling, status updates)
    // CRITICAL: NEVER auto-scroll on polling updates if user is reading history!
    if (isStreaming && !userScrolledUpRef.current) {
      scrollToBottom(false);
    }
  }, [messages, thinkingStatus, isStreaming, scrollToBottom]);

  // Maintain bottom anchor when container resizes (dock toggle, card size changes, window resize)
  useEffect(() => {
    if (!containerRef.current) return;
    const el = containerRef.current;

    const ro = new ResizeObserver(() => {
      // If user was pinned to the bottom, keep them anchored smoothly at the bottom
      if (!userScrolledUpRef.current) {
        el.scrollTop = el.scrollHeight - el.clientHeight;
      }
      checkScrollState();
    });

    ro.observe(el);
    return () => ro.disconnect();
  }, [checkScrollState]);

  // When dock expands or collapses, re-evaluate scroll state once transition finishes
  useEffect(() => {
    const timer = setTimeout(checkScrollState, 260);
    return () => clearTimeout(timer);
  }, [isDockExpanded, checkScrollState]);

  return (
    <div className="relative flex-1 min-h-0 flex flex-col overscroll-contain">
      <div
        ref={containerRef}
        onScroll={handleScroll}
        onWheel={handleWheel}
        className="copilot-chat-scroll-area flex-1 overflow-y-auto px-4 py-4 space-y-4 overscroll-contain"
      >
      {messages.length === 0 && (
        <div className="flex flex-col items-center justify-center h-full min-h-[320px] text-center px-4">
          <div
            style={{
              background: accentGrad,
              boxShadow: `0 12px 32px -6px ${currentColor}55`,
            }}
            className="relative mb-3.5 flex h-16 w-16 items-center justify-center rounded-2xl border border-white/30"
          >
            <FiCpu className="text-3xl text-white" />
            <span className="absolute -top-1 -right-1 flex h-4 w-4">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex rounded-full h-4 w-4 bg-emerald-500 border-2 border-white dark:border-slate-900" />
            </span>
          </div>
          <h3 className="text-[17px] font-bold text-slate-800 dark:text-white tracking-wide">
            ARGUS Tactical Copilot
          </h3>
          <p className="mt-1.5 text-[13.5px] text-slate-500 dark:text-slate-300 max-w-[320px] leading-relaxed">
            สั่งการและควบคุมระบบ OpenVAS, ค้นหาเครื่อง, สแกนเว็บ, และดูช่องโหว่ได้โดยตรงผ่านแชท
          </p>
          <div className="mt-4 flex items-center gap-2 rounded-full bg-emerald-50 border border-emerald-200/80 dark:bg-white/5 dark:border-white/10 px-4 py-1.5 text-[12px] font-medium text-emerald-700 dark:text-slate-300 shadow-2xs">
            <span className="h-2 w-2 rounded-full bg-emerald-500 shadow-[0_0_8px_rgba(16,185,129,0.7)]" />
            <span>Zero-Knowledge Secret Protection Active</span>
          </div>
        </div>
      )}

      <AnimatePresence initial={false}>
        {messages.map((msg) => (
          <motion.div
            key={msg.id}
            initial={{ opacity: 0, y: 12, scale: 0.98 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            transition={{ duration: 0.22, ease: "easeOut" }}
            className={`flex items-start gap-3 ${msg.role === "user" ? "flex-row-reverse" : "flex-row"}`}
          >
            {/* Avatar */}
            <div
              style={
                msg.role === "user"
                  ? { background: accentGrad, boxShadow: `0 4px 14px -3px ${currentColor}50` }
                  : { color: currentColor }
              }
              className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-sm font-semibold shadow-xs ${
                msg.role === "user"
                  ? "text-white border border-white/25"
                  : "bg-white border border-slate-200/90 dark:bg-white/10 dark:border-white/15"
              }`}
            >
              {msg.role === "user" ? <FiUser className="text-[15px]" /> : <FiCpu className="text-[15px]" />}
            </div>

            {/* Bubble */}
            <div className={`max-w-[88%] ${msg.role === "user" ? "text-right" : "text-left"}`}>
              <div
                style={
                  msg.role === "user"
                    ? {
                        background: accentGrad,
                        boxShadow: `0 6px 20px -6px ${currentColor}50`,
                      }
                    : undefined
                }
                className={`inline-block rounded-2xl px-4 py-3 text-left ${
                  msg.role === "user"
                    ? "text-white rounded-tr-none font-medium text-[14px] leading-relaxed border border-white/20"
                    : "bg-white border border-slate-200/85 text-slate-800 rounded-tl-none shadow-xs dark:bg-white/[0.06] dark:border-white/15 dark:text-slate-100 dark:shadow-[0_8px_32px_rgba(0,0,0,0.35)]"
                }`}
              >
                {/* Content: Bouncing Dots when waiting/thinking, or TypewriterText when streaming */}
                {msg.role === "assistant" && msg.isStreaming && !msg.content.trim() ? (
                  <div className="flex items-center gap-3 py-1.5 px-1 min-w-[210px]">
                    <div className="flex items-center gap-1.5">
                      {[0, 1, 2].map((i) => (
                        <motion.span
                          key={i}
                          className={`h-2.5 w-2.5 rounded-full ${
                            i === 0
                              ? "bg-indigo-500 dark:bg-indigo-400"
                              : i === 1
                              ? "bg-blue-500 dark:bg-blue-400"
                              : "bg-cyan-500 dark:bg-cyan-400"
                          }`}
                          animate={{
                            y: ["0px", "-7px", "0px"],
                            opacity: [0.35, 1, 0.35],
                            scale: [0.85, 1.2, 0.85],
                          }}
                          transition={{
                            duration: 0.9,
                            repeat: Infinity,
                            ease: "easeInOut",
                            delay: i * 0.18,
                          }}
                        />
                      ))}
                    </div>
                    <span className="text-[13px] font-medium text-slate-600 dark:text-indigo-200/90 tracking-wide animate-pulse">
                      {thinkingStatus || "กำลังประมวลผล..."}
                    </span>
                  </div>
                ) : (
                  <TypewriterText content={msg.content} isStreaming={msg.isStreaming} />
                )}

                {/* Render Attached Action Card */}
                {msg.card && (
                  <div className="mt-3 text-left">
                    {msg.card.type === "credential_input" && (
                      <CredentialInputCard
                        data={msg.card.data}
                        onSuccess={onCredentialSuccess}
                      />
                    )}
                    {msg.card.type === "scan_status" && (() => {
                      const isTaskDone =
                        msg.card.data.status?.toLowerCase() === "done" ||
                        msg.card.data.status?.toLowerCase() === "completed" ||
                        (msg.card.data.progress ?? 0) >= 100;
                      return (
                        <div
                          className={`mt-2 p-2.5 px-3 rounded-xl border flex items-center justify-between text-xs gap-2 shadow-2xs ${
                            isTaskDone
                              ? "border-emerald-200 bg-emerald-50/80 dark:border-emerald-500/30 dark:bg-emerald-950/20"
                              : "border-blue-200 bg-blue-50/70 dark:border-indigo-500/25 dark:bg-indigo-950/30"
                          }`}
                        >
                          <div className="flex items-center gap-2 truncate">
                            {isTaskDone ? (
                              <span className="h-2 w-2 rounded-full bg-emerald-500 shrink-0" />
                            ) : (
                              <span className="flex h-2 w-2 relative shrink-0">
                                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75" />
                                <span className="relative inline-flex rounded-full h-2 w-2 bg-blue-500" />
                              </span>
                            )}
                            <span className="font-bold text-slate-800 dark:text-white truncate text-[12.5px]">
                              {msg.card.data.task_name}
                            </span>
                            <span
                              className={`font-mono text-[11px] font-semibold shrink-0 ${
                                isTaskDone ? "text-emerald-700 dark:text-emerald-300" : "text-blue-700 dark:text-slate-400"
                              }`}
                            >
                              ({isTaskDone ? "Done" : msg.card.data.status})
                            </span>
                          </div>
                          <button
                            type="button"
                            onClick={() => {
                              window.dispatchEvent(
                                new CustomEvent("argus:copilot-pin-task", {
                                  detail: { data: msg.card!.data, expand: true },
                                })
                              );
                            }}
                            className={`shrink-0 flex items-center gap-1 text-[11.5px] font-semibold px-2.5 py-1 rounded-lg border transition active:scale-95 ${
                              isTaskDone
                                ? "text-emerald-700 bg-white hover:bg-emerald-100 border-emerald-300 dark:text-emerald-300 dark:bg-emerald-500/15 dark:hover:bg-emerald-500/25 dark:border-emerald-400/30"
                                : "text-blue-700 bg-white hover:bg-blue-100 border-blue-300 dark:text-cyan-300 dark:bg-cyan-500/15 dark:hover:bg-cyan-500/25 dark:border-cyan-400/30"
                            }`}
                            title="ตรึงและกางดูที่แถบสถานะด้านล่าง"
                          >
                            <span>ดูที่แถบล่าง</span>
                            <FiChevronUp className="text-xs" />
                          </button>
                        </div>
                      );
                    })()}
                    {msg.card.type === "discovery_status" && (() => {
                      const isDiscoveryDone =
                        msg.card.data.status?.toLowerCase() === "done" ||
                        msg.card.data.status?.toLowerCase() === "completed";
                      return (
                        <div
                          className={`mt-2 p-2.5 px-3 rounded-xl border flex items-center justify-between text-xs gap-2 shadow-2xs ${
                            isDiscoveryDone
                              ? "border-emerald-200 bg-emerald-50/80 dark:border-emerald-500/30 dark:bg-emerald-950/20"
                              : "border-sky-200 bg-sky-50/80 dark:border-cyan-500/30 dark:bg-cyan-950/30"
                          }`}
                        >
                          <div className="flex items-center gap-2 truncate">
                            {isDiscoveryDone ? (
                              <span className="h-2 w-2 rounded-full bg-emerald-500 shrink-0" />
                            ) : (
                              <span className="flex h-2 w-2 relative shrink-0">
                                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-sky-400 opacity-75" />
                                <span className="relative inline-flex rounded-full h-2 w-2 bg-sky-500" />
                              </span>
                            )}
                            <span className="font-bold text-slate-800 dark:text-white truncate text-[12.5px]">
                              Asset Discovery ({msg.card.data.subnet})
                            </span>
                            <span
                              className={`font-mono text-[11px] font-semibold shrink-0 ${
                                isDiscoveryDone ? "text-emerald-700 dark:text-emerald-300" : "text-sky-700 dark:text-cyan-300"
                              }`}
                            >
                              ({isDiscoveryDone ? "Done" : msg.card.data.status})
                            </span>
                          </div>
                          <button
                            type="button"
                            onClick={() => {
                              window.dispatchEvent(
                                new CustomEvent("argus:copilot-pin-task", {
                                  detail: { data: msg.card!.data, type: "discovery", expand: true },
                                })
                              );
                            }}
                            className={`shrink-0 flex items-center gap-1 text-[11.5px] font-semibold px-2.5 py-1 rounded-lg border transition active:scale-95 ${
                              isDiscoveryDone
                                ? "text-emerald-700 bg-white hover:bg-emerald-100 border-emerald-300 dark:text-emerald-300 dark:bg-emerald-500/15 dark:hover:bg-emerald-500/25 dark:border-emerald-400/30"
                                : "text-sky-700 bg-white hover:bg-sky-100 border-sky-300 dark:text-cyan-300 dark:bg-cyan-500/15 dark:hover:bg-cyan-500/25 dark:border-cyan-400/30"
                            }`}
                            title="ตรึงและกางดูที่แถบสถานะด้านล่าง"
                          >
                            <span>ดูที่แถบล่าง</span>
                            <FiChevronUp className="text-xs" />
                          </button>
                        </div>
                      );
                    })()}
                    {msg.card.type === "remediation_script" && (
                      <RemediationCard data={msg.card.data} />
                    )}
                    {msg.card.type === "confirmation" && (
                      <ConfirmationCard
                        data={msg.card.data}
                        onConfirm={onConfirmAction}
                        onCancel={() => onCancelAction(msg.card!.data)}
                      />
                    )}
                    {msg.card.type === "execution_plan" && (
                      <ExecutionPlanCard
                        data={msg.card.data}
                        onConfirm={onConfirmAction}
                        onCancel={onCancelAction}
                      />
                    )}
                  </div>
                )}
              </div>

              <div className="mt-1 px-1 text-[11px] text-slate-400 dark:text-slate-400 font-mono">
                {new Date(msg.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
              </div>
            </div>
          </motion.div>
        ))}
      </AnimatePresence>

      {/* Tool Calling / Secondary Activity Indicator */}
      {thinkingStatus && messages.some((m) => m.isStreaming && m.content.trim().length > 0) && (
        <motion.div
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          className="flex items-center gap-2.5 rounded-xl border border-indigo-200 bg-indigo-50/90 text-indigo-800 dark:border-indigo-400/30 dark:bg-indigo-950/40 px-4 py-2.5 text-[13px] dark:text-indigo-200 shadow-xs"
        >
          <div className="flex items-center gap-1">
            {[0, 1, 2].map((i) => (
              <motion.span
                key={i}
                className="h-1.5 w-1.5 rounded-full bg-indigo-500 dark:bg-indigo-400"
                animate={{ opacity: [0.3, 1, 0.3], scale: [0.8, 1.2, 0.8] }}
                transition={{ duration: 0.8, repeat: Infinity, delay: i * 0.15 }}
              />
            ))}
          </div>
          <span className="font-medium text-[12.5px] tracking-wide animate-pulse">{thinkingStatus}</span>
        </motion.div>
      )}

      <div ref={bottomRef} />
      </div>

      {/* Floating Scroll-to-Bottom Button */}
      <AnimatePresence>
        {showScrollBottomBtn && (
          <motion.button
            key="copilot-scroll-bottom-btn"
            type="button"
            initial={{ opacity: 0, y: 10, scale: 0.9 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 10, scale: 0.9 }}
            transition={{ duration: 0.18, ease: "easeOut" }}
            whileHover={{ scale: 1.05 }}
            whileTap={{ scale: 0.95 }}
            onClick={() => scrollToBottom(true)}
            className="absolute bottom-3 right-4 z-20 flex items-center gap-1.5 rounded-full border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 dark:border-indigo-400/40 dark:bg-slate-900/90 dark:hover:bg-slate-800 px-3.5 py-1.5 text-[12px] font-semibold dark:text-indigo-200 shadow-lg transition-colors group cursor-pointer"
          >
            <FiArrowDown className="text-xs group-hover:translate-y-0.5 transition-transform" />
            <span>เลื่อนลงล่างสุด</span>
          </motion.button>
        )}
      </AnimatePresence>
    </div>
  );
};
