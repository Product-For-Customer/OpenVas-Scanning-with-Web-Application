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
        <div className="flex flex-col items-center justify-center h-full min-h-[300px] text-center px-4">
          <div className="relative mb-3 flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-tr from-indigo-600 to-blue-500 shadow-lg shadow-indigo-500/20">
            <FiCpu className="text-2xl text-white" />
            <span className="absolute -top-1 -right-1 flex h-3.5 w-3.5">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex rounded-full h-3.5 w-3.5 bg-emerald-500 border-2 border-slate-900" />
            </span>
          </div>
          <h3 className="text-sm font-semibold text-slate-100">ARGUS Tactical Copilot</h3>
          <p className="mt-1 text-xs text-slate-400 max-w-[280px] leading-relaxed">
            สั่งการและควบคุมระบบ OpenVAS, ค้นหาเครื่อง, สแกนเว็บ, และดูช่องโหว่ได้โดยตรงผ่านแชท
          </p>
          <div className="mt-4 flex items-center gap-1.5 rounded-full bg-slate-900/80 border border-slate-800 px-3 py-1 text-[11px] text-slate-400">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
            <span>Zero-Knowledge Credential Protection Active</span>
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
            className={`flex items-start gap-2.5 ${msg.role === "user" ? "flex-row-reverse" : "flex-row"}`}
          >
            {/* Avatar */}
            <div
              className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-xl text-sm font-semibold shadow-md ${
                msg.role === "user"
                  ? "bg-gradient-to-tr from-blue-600 to-indigo-600 text-white shadow-blue-500/20"
                  : "bg-slate-800 text-indigo-400 border border-slate-700/80 shadow-slate-900/40"
              }`}
            >
              {msg.role === "user" ? <FiUser className="text-sm" /> : <FiCpu className="text-sm" />}
            </div>

            {/* Bubble */}
            <div className={`max-w-[88%] ${msg.role === "user" ? "text-right" : "text-left"}`}>
              <div
                className={`inline-block rounded-2xl px-4 py-3 shadow-sm text-left ${
                  msg.role === "user"
                    ? "bg-gradient-to-r from-blue-600 to-indigo-600 text-white rounded-tr-none font-medium text-[13.5px] leading-relaxed shadow-blue-500/10"
                    : "bg-[#131722]/95 border border-slate-700/70 text-slate-100 rounded-tl-none backdrop-blur-md shadow-xl"
                }`}
              >
                <TypewriterText content={msg.content} isStreaming={msg.isStreaming} />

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

              <div className="mt-1 px-1 text-[10px] text-slate-500 font-mono">
                {new Date(msg.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
              </div>
            </div>
          </motion.div>
        ))}
      </AnimatePresence>

      {/* Thinking / Tool Calling Indicator */}
      {thinkingStatus && (
        <motion.div
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          className="flex items-center gap-2.5 rounded-xl border border-indigo-500/20 bg-indigo-950/20 px-3.5 py-2 text-xs text-indigo-300 backdrop-blur-sm"
        >
          <div className="relative flex h-2.5 w-2.5">
            <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-indigo-400 opacity-75" />
            <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-indigo-500" />
          </div>
          <span className="font-mono text-[11px] animate-pulse">{thinkingStatus}</span>
        </motion.div>
      )}

      <div ref={bottomRef} />
    </div>
  );
};
