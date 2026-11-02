import React, { useState, useEffect, useRef } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { FiCpu, FiX, FiTrash2, FiShield, FiMaximize2, FiMinimize2 } from "react-icons/fi";
import { useStateContext } from "../../contexts/ProviderContext";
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
  const { activeMenu, setActiveMenu, themeSettings, setThemeSettings, screenSize } = useStateContext();
  const [isOpen, setIsOpen] = useState(false);
  const [isExpanded, setIsExpanded] = useState(false);
  const wasActiveMenuBeforeCopilotRef = useRef<boolean>(false);
  const prevActiveMenuRef = useRef<boolean>(activeMenu);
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

  // Sync: When Copilot opens, hide/close other sidebars and drawers
  useEffect(() => {
    if (isOpen) {
      // 1. Notify any other drawers (e.g. Remediation detail drawer) to close
      window.dispatchEvent(new CustomEvent("argus:copilot-opened"));

      // Also trigger any open Ant Design drawer close button as fail-safe
      const antdCloseBtn = document.querySelector<HTMLButtonElement>(".ant-drawer-open .ant-drawer-close");
      if (antdCloseBtn) {
        antdCloseBtn.click();
      }

      // 2. Close appearance / theme settings panel if open
      if (themeSettings) {
        setThemeSettings(false);
      }

      // 3. Hide / collapse left navigation sidebar if it was expanded
      if (activeMenu) {
        wasActiveMenuBeforeCopilotRef.current = true;
        setActiveMenu(false);
      }
    } else {
      // When Copilot closes, restore left sidebar if it was expanded on desktop
      const isDesktop = typeof screenSize === "number" ? screenSize > 900 : true;
      if (wasActiveMenuBeforeCopilotRef.current && isDesktop) {
        setActiveMenu(true);
      }
      wasActiveMenuBeforeCopilotRef.current = false;
    }
  }, [isOpen, screenSize, setActiveMenu, setThemeSettings]);

  // Sync: When any other drawer / sidebar is opened, close Copilot
  useEffect(() => {
    const handleOtherDrawerOpened = () => {
      setIsOpen(false);
    };
    window.addEventListener("argus:drawer-opened", handleOtherDrawerOpened);
    return () => window.removeEventListener("argus:drawer-opened", handleOtherDrawerOpened);
  }, []);

  // Sync: If the user explicitly opens / expands the left sidebar while Copilot is open, close Copilot
  useEffect(() => {
    if (!prevActiveMenuRef.current && activeMenu && isOpen) {
      wasActiveMenuBeforeCopilotRef.current = false;
      setIsOpen(false);
    }
    prevActiveMenuRef.current = activeMenu;
  }, [activeMenu, isOpen]);

  // Sync: Watch for any Ant Design Drawer or external side sheet opening in DOM
  useEffect(() => {
    const observer = new MutationObserver(() => {
      if (document.querySelector(".ant-drawer-open")) {
        setIsOpen((open) => {
          if (open) return false;
          return open;
        });
      }
    });

    observer.observe(document.body, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["class"],
    });

    return () => observer.disconnect();
  }, []);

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
      {/* Floating Trigger Button - Frosted Glass Orb */}
      {!isOpen && (
        <motion.button
          initial={{ scale: 0, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          whileHover={{ scale: 1.05 }}
          whileTap={{ scale: 0.95 }}
          onClick={() => setIsOpen(true)}
          className="fixed bottom-6 right-6 z-40 flex items-center gap-2.5 rounded-full bg-indigo-600/70 hover:bg-indigo-600/90 backdrop-blur-xl px-4 py-3 text-white shadow-[0_8px_32px_rgba(99,102,241,0.35)] hover:shadow-[0_8px_32px_rgba(99,102,241,0.55)] border border-white/25 transition group"
        >
          <div className="relative flex h-6 w-6 items-center justify-center rounded-full bg-white/15 backdrop-blur-sm border border-white/20">
            <FiCpu className="text-sm group-hover:rotate-12 transition-transform duration-300" />
            <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
              <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-400" />
            </span>
          </div>
          <span className="text-xs font-semibold tracking-wide">AI Copilot</span>
          <span className="rounded-full bg-white/10 px-2 py-0.5 font-mono text-[10px] text-indigo-100 border border-white/15 hidden sm:inline-block">
            Ctrl+Space
          </span>
        </motion.button>
      )}

      {/* Slide-in Copilot Drawer - Premium Glassmorphic Sheet */}
      <AnimatePresence>
        {isOpen && (
          <>
            {/* Backdrop overlay */}
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setIsOpen(false)}
              className="fixed inset-0 z-40 bg-black/40 backdrop-blur-sm transition-all sm:hidden"
            />

            <motion.div
              initial={{ x: "100%", opacity: 0.5 }}
              animate={{ x: 0, opacity: 1 }}
              exit={{ x: "100%", opacity: 0 }}
              transition={{ type: "spring", damping: 28, stiffness: 260 }}
              className={`fixed top-0 right-0 z-50 flex h-full flex-col border-l border-white/15 bg-slate-950/80 backdrop-blur-2xl shadow-[0_0_50px_rgba(0,0,0,0.85)] transition-[width] duration-300 font-sans overflow-hidden ${
                isExpanded ? "w-full md:w-[720px]" : "w-full sm:w-[480px]"
              }`}
            >
              {/* Diffused Glow Elements (Behind Glass) */}
              <div className="pointer-events-none absolute inset-0 overflow-hidden -z-10">
                <div className="absolute -top-24 -right-24 h-80 w-80 rounded-full bg-indigo-500/15 blur-3xl" />
                <div className="absolute top-1/2 -left-20 h-72 w-72 rounded-full bg-blue-500/10 blur-3xl" />
                <div className="absolute -bottom-24 right-10 h-80 w-80 rounded-full bg-violet-600/15 blur-3xl" />
              </div>

              {/* Glassmorphic Header */}
              <div className="flex items-center justify-between border-b border-white/10 bg-white/5 backdrop-blur-xl px-4 py-3.5 shadow-sm">
                <div className="flex items-center gap-3">
                  <div className="relative flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-tr from-indigo-500/80 to-blue-500/80 text-white shadow-[0_4px_16px_rgba(99,102,241,0.3)] border border-white/20 backdrop-blur-md">
                    <FiCpu className="text-base" />
                    <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
                      <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
                      <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-400" />
                    </span>
                  </div>
                  <div>
                    <div className="flex items-center gap-1.5">
                      <h2 className="text-sm font-bold text-white tracking-wide">ARGUS AI Copilot</h2>
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 border border-emerald-400/30 px-2 py-0.5 text-[10px] font-medium text-emerald-300 backdrop-blur-sm">
                        <FiShield className="text-[10px]" /> Zero-Knowledge
                      </span>
                    </div>
                    <p className="text-[11px] text-slate-300/80 font-normal">Autonomous Security Operations</p>
                  </div>
                </div>

                {/* Header Controls */}
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => setIsExpanded(!isExpanded)}
                    className="hidden sm:flex h-8 w-8 items-center justify-center rounded-lg text-slate-300 hover:bg-white/10 hover:text-white border border-transparent hover:border-white/10 transition"
                    title={isExpanded ? "ย่อหน้าต่าง" : "ขยายหน้าต่าง"}
                  >
                    {isExpanded ? <FiMinimize2 className="text-xs" /> : <FiMaximize2 className="text-xs" />}
                  </button>

                  <button
                    onClick={handleClearHistory}
                    className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-300 hover:bg-white/10 hover:text-red-400 border border-transparent hover:border-white/10 transition"
                    title="ล้างประวัติการแชท"
                  >
                    <FiTrash2 className="text-xs" />
                  </button>

                  <button
                    onClick={() => setIsOpen(false)}
                    className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-300 hover:bg-white/10 hover:text-white border border-transparent hover:border-white/10 transition"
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

              {/* Glassmorphic Chat Input */}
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
