import React, { useState, useEffect, useRef } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { FiCpu, FiX, FiTrash2, FiShield, FiMaximize2, FiMinimize2 } from "react-icons/fi";
import { CopilotChat } from "./CopilotChat";
import { CopilotInput } from "./CopilotInput";
import {
  streamCopilotChat,
  fetchQuickPrompts,
  type ChatMessage,
  type QuickPrompt,
  type ActionCard,
  type ConfirmationCardData,
} from "../../services/copilot";

const STORAGE_KEY = "argus_copilot_history";

export const CopilotDrawer: React.FC = () => {
  const [isOpen, setIsOpen] = useState(false);
  const [isExpanded, setIsExpanded] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>(() => {
    try {
      const saved = sessionStorage.getItem(STORAGE_KEY);
      if (saved) return JSON.parse(saved);
    } catch {}
    return [];
  });
  const [thinkingStatus, setThinkingStatus] = useState<string | null>(null);
  const [isStreaming, setIsStreaming] = useState(false);
  const [quickPrompts, setQuickPrompts] = useState<QuickPrompt[]>([]);
  const abortControllerRef = useRef<AbortController | null>(null);

  // Load quick prompts on mount
  useEffect(() => {
    fetchQuickPrompts().then((prompts) => {
      if (prompts.length > 0) setQuickPrompts(prompts);
    });
  }, []);

  // Save messages to session storage
  useEffect(() => {
    try {
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(messages));
    } catch {}
  }, [messages]);

  // Global Keyboard Shortcut: Ctrl + Space or Cmd + J
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey && e.code === "Space") || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "j")) {
        e.preventDefault();
        setIsOpen((prev) => !prev);
      } else if (e.key === "Escape" && isOpen) {
        setIsOpen(false);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isOpen]);

  const handleSendMessage = async (text: string) => {
    if (!text.trim() || isStreaming) return;

    const userMsgId = `msg-${Date.now()}`;
    const userMsg: ChatMessage = {
      id: userMsgId,
      role: "user",
      content: text,
      timestamp: Date.now(),
    };

    const botMsgId = `msg-${Date.now() + 1}`;
    const botMsg: ChatMessage = {
      id: botMsgId,
      role: "assistant",
      content: "",
      timestamp: Date.now(),
      isStreaming: true,
    };

    const newMessages = [...messages, userMsg, botMsg];
    setMessages(newMessages);
    setIsStreaming(true);
    setThinkingStatus("กำลังวิเคราะห์คำสั่ง...");

    const abortCtrl = new AbortController();
    abortControllerRef.current = abortCtrl;

    // Send payload formatted for LLM
    const apiPayload = [...messages, userMsg].map((m) => ({
      role: m.role,
      content: m.content,
    }));

    await streamCopilotChat(
      apiPayload,
      {
        onThinking: (status) => {
          setThinkingStatus(status);
        },
        onToken: (token) => {
          setThinkingStatus(null);
          setMessages((prev) =>
            prev.map((m) =>
              m.id === botMsgId
                ? { ...m, content: m.content + token, isStreaming: true }
                : m
            )
          );
        },
        onCard: (card: ActionCard) => {
          setThinkingStatus(null);
          setMessages((prev) =>
            prev.map((m) =>
              m.id === botMsgId ? { ...m, card, isStreaming: false } : m
            )
          );
        },
        onDone: () => {
          setThinkingStatus(null);
          setIsStreaming(false);
          setMessages((prev) =>
            prev.map((m) =>
              m.id === botMsgId ? { ...m, isStreaming: false } : m
            )
          );
        },
        onError: (err) => {
          setThinkingStatus(null);
          setIsStreaming(false);
          setMessages((prev) =>
            prev.map((m) =>
              m.id === botMsgId
                ? {
                    ...m,
                    content: m.content ? `${m.content}\n\n⚠️ ${err}` : `⚠️ ${err}`,
                    isStreaming: false,
                  }
                : m
            )
          );
        },
      },
      abortCtrl.signal
    );
  };

  const handleStopStreaming = () => {
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
      abortControllerRef.current = null;
    }
    setIsStreaming(false);
    setThinkingStatus(null);
    setMessages((prev) =>
      prev.map((m) => (m.isStreaming ? { ...m, isStreaming: false } : m))
    );
  };

  const handleCredentialSuccess = (cred: { id: string; name: string; login: string }) => {
    // Continue chat with safe credential reference ID (no secret password included)
    handleSendMessage(
      `[ระบบ: ผู้ใช้บันทึก Credential เรียบร้อยแล้ว - Credential ID: "${cred.id}", Name: "${cred.name}", User: "${cred.login}". ให้ดำเนินการสร้างเป้าหมายหรือเริ่มการสแกนต่อทันที]`
    );
  };

  const handleConfirmAction = (cardData: ConfirmationCardData) => {
    handleSendMessage(`ยืนยันการดำเนินการลบ ${cardData.target_id}`);
  };

  const handleCancelAction = () => {
    handleSendMessage("ยกเลิกคำสั่งนี้");
  };

  const handleClearHistory = () => {
    if (confirm("ต้องการล้างประวัติการสนทนาทั้งหมดหรือไม่?")) {
      setMessages([]);
      sessionStorage.removeItem(STORAGE_KEY);
    }
  };

  return (
    <>
      {/* Floating Trigger Button */}
      {!isOpen && (
        <motion.button
          initial={{ scale: 0, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          whileHover={{ scale: 1.05 }}
          whileTap={{ scale: 0.95 }}
          onClick={() => setIsOpen(true)}
          className="fixed bottom-6 right-6 z-40 flex items-center gap-2.5 rounded-full bg-gradient-to-r from-indigo-600 via-blue-600 to-indigo-700 px-4 py-3 text-white shadow-2xl shadow-indigo-500/40 hover:shadow-indigo-500/60 border border-indigo-400/30 backdrop-blur-md transition group"
        >
          <div className="relative flex h-6 w-6 items-center justify-center rounded-full bg-white/10">
            <FiCpu className="text-sm group-hover:rotate-12 transition-transform duration-300" />
            <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-400" />
            </span>
          </div>
          <span className="text-xs font-semibold tracking-wide">AI Copilot</span>
          <span className="rounded bg-black/30 px-1.5 py-0.5 font-mono text-[10px] text-indigo-200 border border-white/10 hidden sm:inline-block">
            Ctrl+Space
          </span>
        </motion.button>
      )}

      {/* Slide-in Copilot Drawer */}
      <AnimatePresence>
        {isOpen && (
          <>
            {/* Backdrop for mobile */}
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 0.4 }}
              exit={{ opacity: 0 }}
              onClick={() => setIsOpen(false)}
              className="fixed inset-0 z-40 bg-black/60 sm:hidden"
            />

            <motion.div
              initial={{ x: "100%", opacity: 0.5 }}
              animate={{ x: 0, opacity: 1 }}
              exit={{ x: "100%", opacity: 0 }}
              transition={{ type: "spring", damping: 28, stiffness: 260 }}
              className={`fixed top-0 right-0 z-50 flex h-full flex-col border-l border-slate-800 bg-slate-950/95 shadow-2xl backdrop-blur-xl transition-[width] duration-300 font-sans ${
                isExpanded ? "w-full md:w-[720px]" : "w-full sm:w-[480px]"
              }`}
            >
              {/* Header */}
              <div className="flex items-center justify-between border-b border-slate-800 bg-slate-900/90 px-4 py-3.5">
                <div className="flex items-center gap-3">
                  <div className="relative flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-tr from-indigo-600 to-blue-500 text-white shadow-md shadow-indigo-500/20">
                    <FiCpu className="text-base" />
                    <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
                      <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
                      <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-500" />
                    </span>
                  </div>
                  <div>
                    <div className="flex items-center gap-1.5">
                      <h2 className="text-sm font-bold text-white tracking-wide">ARGUS AI Copilot</h2>
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 border border-emerald-500/20 px-2 py-0.5 text-[10px] font-medium text-emerald-400">
                        <FiShield className="text-[10px]" /> Zero-Knowledge
                      </span>
                    </div>
                    <p className="text-[11px] text-slate-400 font-normal">Autonomous Security Operations Assistant</p>
                  </div>
                </div>

                {/* Header Controls */}
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => setIsExpanded(!isExpanded)}
                    className="hidden sm:flex h-7 w-7 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-slate-200 transition"
                    title={isExpanded ? "ย่อหน้าต่าง" : "ขยายหน้าต่าง"}
                  >
                    {isExpanded ? <FiMinimize2 className="text-xs" /> : <FiMaximize2 className="text-xs" />}
                  </button>

                  <button
                    onClick={handleClearHistory}
                    className="flex h-7 w-7 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-red-400 transition"
                    title="ล้างประวัติการแชท"
                  >
                    <FiTrash2 className="text-xs" />
                  </button>

                  <button
                    onClick={() => setIsOpen(false)}
                    className="flex h-7 w-7 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-slate-200 transition"
                    title="ปิด Copilot (Esc)"
                  >
                    <FiX className="text-sm" />
                  </button>
                </div>
              </div>

              {/* Chat Message Stream */}
              <CopilotChat
                messages={messages}
                thinkingStatus={thinkingStatus}
                isStreaming={isStreaming}
                onCredentialSuccess={handleCredentialSuccess}
                onConfirmAction={handleConfirmAction}
                onCancelAction={handleCancelAction}
              />

              {/* Chat Input */}
              <CopilotInput
                onSendMessage={handleSendMessage}
                onStopStreaming={handleStopStreaming}
                isStreaming={isStreaming}
                quickPrompts={quickPrompts}
              />
            </motion.div>
          </>
        )}
      </AnimatePresence>
    </>
  );
};
