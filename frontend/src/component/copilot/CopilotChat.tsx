import React, { useEffect, useRef } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { FiCpu, FiUser } from "react-icons/fi";
import { TypewriterText } from "./TypewriterText";
import { CredentialInputCard } from "./cards/CredentialInputCard";
import { ScanStatusCard } from "./cards/ScanStatusCard";
import { RemediationCard } from "./cards/RemediationCard";
import { ConfirmationCard } from "./cards/ConfirmationCard";
import type { ChatMessage, ConfirmationCardData } from "../../services/copilot";

interface Props {
  messages: ChatMessage[];
  thinkingStatus: string | null;
  isStreaming: boolean;
  onCredentialSuccess: (cred: { id: string; name: string; login: string }) => void;
  onConfirmAction: (data: ConfirmationCardData) => void;
  onCancelAction: () => void;
}

export const CopilotChat: React.FC<Props> = ({
  messages,
  thinkingStatus,
  isStreaming,
  onCredentialSuccess,
  onConfirmAction,
  onCancelAction,
}) => {
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, thinkingStatus, isStreaming]);

  return (
    <div className="flex-1 overflow-y-auto px-4 py-4 space-y-4 scroll-smooth">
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
                    {msg.card.type === "scan_status" && (
                      <ScanStatusCard data={msg.card.data} />
                    )}
                    {msg.card.type === "remediation_script" && (
                      <RemediationCard data={msg.card.data} />
                    )}
                    {msg.card.type === "confirmation" && (
                      <ConfirmationCard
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
  );
};
