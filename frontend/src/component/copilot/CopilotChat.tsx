import React, { useEffect, useRef, useState, useCallback } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { FiCpu, FiUser, FiChevronUp, FiArrowDown } from "react-icons/fi";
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
          <div className="relative mb-3 flex h-16 w-16 items-center justify-center rounded-2xl bg-gradient-to-tr from-indigo-500/80 to-blue-500/80 shadow-[0_8px_32px_rgba(99,102,241,0.35)] border border-white/25 backdrop-blur-xl">
            <FiCpu className="text-3xl text-white" />
            <span className="absolute -top-1 -right-1 flex h-4 w-4">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex rounded-full h-4 w-4 bg-emerald-500 border-2 border-slate-900" />
            </span>
          </div>
          <h3 className="text-base font-bold text-white tracking-wide">ARGUS Tactical Copilot</h3>
          <p className="mt-1.5 text-xs text-slate-300 max-w-[300px] leading-relaxed">
            สั่งการและควบคุมระบบ OpenVAS, ค้นหาเครื่อง, สแกนเว็บ, และดูช่องโหว่ได้โดยตรงผ่านแชท
          </p>
          <div className="mt-4 flex items-center gap-2 rounded-full bg-white/5 border border-white/10 px-3.5 py-1 text-[11px] text-slate-300 backdrop-blur-md shadow-sm">
            <span className="h-2 w-2 rounded-full bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.8)]" />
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
            {/* Avatar - Glassmorphic Token */}
            <div
              className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-xl text-sm font-semibold shadow-md ${
                msg.role === "user"
                  ? "bg-gradient-to-tr from-blue-500/80 to-indigo-600/80 text-white border border-white/20 shadow-[0_4px_16px_rgba(37,99,235,0.3)] backdrop-blur-md"
                  : "bg-white/10 text-indigo-300 border border-white/15 shadow-[0_4px_16px_rgba(0,0,0,0.3)] backdrop-blur-md"
              }`}
            >
              {msg.role === "user" ? <FiUser className="text-sm" /> : <FiCpu className="text-sm" />}
            </div>

            {/* Bubble - Frosted Glass Container */}
            <div className={`max-w-[88%] ${msg.role === "user" ? "text-right" : "text-left"}`}>
              <div
                className={`inline-block rounded-2xl px-4 py-3 shadow-md text-left ${
                  msg.role === "user"
                    ? "bg-gradient-to-r from-blue-600/85 to-indigo-600/85 text-white rounded-tr-none font-medium text-[13.5px] leading-relaxed border border-white/20 backdrop-blur-xl shadow-[0_4px_24px_rgba(37,99,235,0.25)]"
                    : "bg-white/[0.06] border border-white/15 text-slate-100 rounded-tl-none backdrop-blur-2xl shadow-[0_8px_32px_rgba(0,0,0,0.35)]"
                }`}
              >
                {/* Content: Bouncing Dots when waiting/thinking, or TypewriterText when streaming */}
                {msg.role === "assistant" && msg.isStreaming && !msg.content.trim() ? (
                  <div className="flex items-center gap-3 py-1.5 px-1 min-w-[200px]">
                    <div className="flex items-center gap-1.5">
                      {[0, 1, 2].map((i) => (
                        <motion.span
                          key={i}
                          className={`h-2.5 w-2.5 rounded-full ${
                            i === 0
                              ? "bg-indigo-400 shadow-[0_0_10px_rgba(129,140,248,0.9)]"
                              : i === 1
                              ? "bg-blue-400 shadow-[0_0_10px_rgba(96,165,250,0.9)]"
                              : "bg-cyan-400 shadow-[0_0_10px_rgba(34,211,238,0.9)]"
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
                    <span className="text-xs font-medium text-indigo-200/90 tracking-wide animate-pulse">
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
                          className={`mt-2 p-2 px-3 rounded-xl border flex items-center justify-between text-xs gap-2 backdrop-blur-sm shadow-sm ${
                            isTaskDone
                              ? "border-emerald-500/30 bg-emerald-950/20"
                              : "border-indigo-500/25 bg-indigo-950/30"
                          }`}
                        >
                          <div className="flex items-center gap-2 truncate">
                            {isTaskDone ? (
                              <span className="h-2 w-2 rounded-full bg-emerald-400 shrink-0 shadow-[0_0_8px_rgba(52,211,153,0.8)]" />
                            ) : (
                              <span className="flex h-2 w-2 relative shrink-0">
                                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-cyan-400 opacity-75" />
                                <span className="relative inline-flex rounded-full h-2 w-2 bg-cyan-500" />
                              </span>
                            )}
                            <span className="font-semibold text-white truncate text-[11px]">
                              {msg.card.data.task_name}
                            </span>
                            <span
                              className={`font-mono text-[10px] shrink-0 ${
                                isTaskDone ? "text-emerald-300" : "text-slate-400"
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
                            className={`shrink-0 flex items-center gap-1 text-[10.5px] font-semibold px-2 py-0.5 rounded-lg border transition shadow-sm active:scale-95 ${
                              isTaskDone
                                ? "text-emerald-300 hover:text-white bg-emerald-500/15 hover:bg-emerald-500/25 border-emerald-400/30"
                                : "text-cyan-300 hover:text-white bg-cyan-500/15 hover:bg-cyan-500/25 border-cyan-400/30"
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
                          className={`mt-2 p-2 px-3 rounded-xl border flex items-center justify-between text-xs gap-2 backdrop-blur-sm shadow-sm ${
                            isDiscoveryDone
                              ? "border-emerald-500/30 bg-emerald-950/20"
                              : "border-cyan-500/30 bg-cyan-950/30"
                          }`}
                        >
                          <div className="flex items-center gap-2 truncate">
                            {isDiscoveryDone ? (
                              <span className="h-2 w-2 rounded-full bg-emerald-400 shrink-0 shadow-[0_0_8px_rgba(52,211,153,0.8)]" />
                            ) : (
                              <span className="flex h-2 w-2 relative shrink-0">
                                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-cyan-400 opacity-75" />
                                <span className="relative inline-flex rounded-full h-2 w-2 bg-cyan-500" />
                              </span>
                            )}
                            <span className="font-semibold text-white truncate text-[11px]">
                              Asset Discovery ({msg.card.data.subnet})
                            </span>
                            <span
                              className={`font-mono text-[10px] shrink-0 ${
                                isDiscoveryDone ? "text-emerald-300" : "text-cyan-300"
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
                            className={`shrink-0 flex items-center gap-1 text-[10.5px] font-semibold px-2 py-0.5 rounded-lg border transition shadow-sm active:scale-95 ${
                              isDiscoveryDone
                                ? "text-emerald-300 hover:text-white bg-emerald-500/15 hover:bg-emerald-500/25 border-emerald-400/30"
                                : "text-cyan-300 hover:text-white bg-cyan-500/15 hover:bg-cyan-500/25 border-cyan-400/30"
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

              <div className="mt-1 px-1 text-[10px] text-slate-400 font-mono">
                {new Date(msg.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
              </div>
            </div>
          </motion.div>
        ))}
      </AnimatePresence>

      {/* Tool Calling / Secondary Activity Indicator (Shown when message content has already started streaming) */}
      {thinkingStatus && messages.some((m) => m.isStreaming && m.content.trim().length > 0) && (
        <motion.div
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          className="flex items-center gap-2.5 rounded-xl border border-indigo-400/30 bg-indigo-950/40 px-4 py-2 text-xs text-indigo-200 backdrop-blur-xl shadow-[0_4px_20px_rgba(99,102,241,0.2)]"
        >
          <div className="flex items-center gap-1">
            {[0, 1, 2].map((i) => (
              <motion.span
                key={i}
                className="h-1.5 w-1.5 rounded-full bg-indigo-400"
                animate={{ opacity: [0.3, 1, 0.3], scale: [0.8, 1.2, 0.8] }}
                transition={{ duration: 0.8, repeat: Infinity, delay: i * 0.15 }}
              />
            ))}
          </div>
          <span className="font-medium text-[12px] tracking-wide animate-pulse">{thinkingStatus}</span>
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
            className="absolute bottom-3 right-4 z-20 flex items-center gap-1.5 rounded-full border border-indigo-400/40 bg-slate-900/90 hover:bg-slate-850 px-3.5 py-1.5 text-[11px] font-semibold text-indigo-200 hover:text-white shadow-[0_4px_20px_rgba(0,0,0,0.65)] backdrop-blur-md transition-colors group cursor-pointer"
          >
            <FiArrowDown className="text-xs group-hover:translate-y-0.5 transition-transform" />
            <span>เลื่อนลงล่างสุด</span>
          </motion.button>
        )}
      </AnimatePresence>
    </div>
  );
};
