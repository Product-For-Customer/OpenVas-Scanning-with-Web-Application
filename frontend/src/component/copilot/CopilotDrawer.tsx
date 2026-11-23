import React, { useState, useEffect, useRef, useMemo } from "react";
import { motion, AnimatePresence } from "framer-motion";
import {
  FiCpu,
  FiX,
  FiTrash2,
  FiShield,
  FiMaximize2,
  FiMinimize2,
  FiClock,
  FiPlus,
  FiChevronDown,
  FiEdit2,
  FiCheck,
  FiMessageSquare,
} from "react-icons/fi";
import { useStateContext } from "../../contexts/ProviderContext";
import { useAuth } from "../../contexts/AuthContext";
import { baseApi } from "../../services/api";
import type { GMPTaskDTO } from "../../services/gmp";
import type { WebScanResultDTO } from "../../services/webscan";
import { CopilotChat } from "./CopilotChat";
import { CopilotInput } from "./CopilotInput";
import { PinnedTaskDock } from "./PinnedTaskDock";
import { advanceScanWatch, emptyScanWatchState, type ScanWatchState } from "./scanCompletion";
import {
  streamCopilotChat,
  fetchQuickPrompts,
  confirmCopilotAction,
  cancelCopilotAction,
  ListCopilotSessions,
  GetCopilotSessionMessages,
  UpdateCopilotSession,
  DeleteCopilotSession,
  type CopilotSessionDTO,
  type ChatMessage,
  type QuickPrompt,
  type ActionCard,
  type ScanStatusCardData,
  type DiscoveryStatusCardData,
} from "../../services/copilot";

const STORAGE_KEY = "argus_copilot_history";

export const triggerCopilotAutoRefresh = (action?: string) => {
  window.dispatchEvent(new CustomEvent("argus:refresh-data", { detail: { action } }));
  if (action === "create_scan_target" || action === "create_target" || action === "update_scan_target" || action === "update_target" || action === "delete_scan_target" || action === "delete_target") {
    window.dispatchEvent(new CustomEvent("argus:refresh-targets", { detail: { action } }));
  } else if (action === "create_and_start_scan" || action === "create_scan_task" || action === "create_task" || action === "start_scan_task" || action === "stop_scan_task" || action === "delete_scan_task") {
    window.dispatchEvent(new CustomEvent("argus:refresh-tasks", { detail: { action } }));
    window.dispatchEvent(new CustomEvent("argus:refresh-targets", { detail: { action } }));
  } else if (action === "trigger_nmap_discovery") {
    window.dispatchEvent(new CustomEvent("argus:refresh-discovery", { detail: { action } }));
  } else if (action === "trigger_webscan") {
    window.dispatchEvent(new CustomEvent("argus:refresh-webscan", { detail: { action } }));
  } else if (action === "trigger_remediation_rescan") {
    window.dispatchEvent(new CustomEvent("argus:refresh-remediation", { detail: { action } }));
  }
};

const mapCardToTask = (card: { type: string; data: any }): ScanStatusCardData | null => {
  if (card.type === "scan_status" && card.data) {
    return card.data as ScanStatusCardData;
  }
  if (card.type === "discovery_status" && card.data) {
    const d = card.data as DiscoveryStatusCardData;
    return {
      task_id: `discovery-${d.subnet.replace(/[^a-zA-Z0-9]/g, "-")}`,
      task_name: `Asset Discovery (${d.subnet})`,
      target_name: d.subnet,
      hosts: d.subnet,
      status: d.status === "completed" ? "Done" : d.status === "failed" ? "Failed" : "Running",
      progress: d.status === "completed" ? 100 : 50,
      severity: 0,
      report_count: d.hosts_found ?? 0,
      cardType: "discovery",
      discoveryData: d,
    };
  }
  return null;
};

export const CopilotDrawer: React.FC = () => {
  const { themeSettings, setThemeSettings, currentColor } = useStateContext();
  const { user, can } = useAuth();
  const accentGrad = `linear-gradient(135deg, ${currentColor}, color-mix(in srgb, ${currentColor} 65%, #a855f7))`;
  const canViewScans = can("threat_intel", "view");
  const [isOpen, setIsOpen] = useState(false);
  const [unreadScans, setUnreadScans] = useState(0);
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
  const [showClearConfirm, setShowClearConfirm] = useState(false);
  const [pinnedTasks, setPinnedTasks] = useState<ScanStatusCardData[]>([]);
  const [activeTaskIndex, setActiveTaskIndex] = useState(0);
  const [isPinnedExpanded, setIsPinnedExpanded] = useState(false);
  const abortControllerRef = useRef<AbortController | null>(null);
  const isOpenRef = useRef(isOpen);
  const drawerRef = useRef<HTMLDivElement>(null);

  // Lock background webpage scroll while Copilot Drawer is open
  // This completely eliminates scroll chaining to the background webpage with zero JS wheel overhead
  useEffect(() => {
    if (!isOpen) return;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = prevOverflow;
    };
  }, [isOpen]);

  // Multi-session states (Database-backed)
  const [sessions, setSessions] = useState<CopilotSessionDTO[]>([]);
  const [currentSessionId, setCurrentSessionId] = useState<string | null>(() => {
    return localStorage.getItem("argus_copilot_session_active");
  });
  const [showSessionList, setShowSessionList] = useState(false);
  const [editingSessionId, setEditingSessionId] = useState<string | null>(null);
  const [editingTitle, setEditingTitle] = useState("");
  const sessionListRef = useRef<HTMLDivElement>(null);
  const sessionBtnRef = useRef<HTMLButtonElement>(null);

  // Close session history dropdown when clicking outside or pressing Escape
  useEffect(() => {
    if (!showSessionList) return;

    const handleClickOutside = (e: MouseEvent | TouchEvent) => {
      const target = e.target as Node;
      if (
        sessionListRef.current &&
        !sessionListRef.current.contains(target) &&
        sessionBtnRef.current &&
        !sessionBtnRef.current.contains(target)
      ) {
        setShowSessionList(false);
      }
    };

    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setShowSessionList(false);
      }
    };

    document.addEventListener("mousedown", handleClickOutside);
    document.addEventListener("touchstart", handleClickOutside);
    window.addEventListener("keydown", handleKeyDown);

    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
      document.removeEventListener("touchstart", handleClickOutside);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [showSessionList]);

  const currentSession = useMemo(
    () => sessions.find((s) => s.id === currentSessionId),
    [sessions, currentSessionId]
  );

  const loadSessions = async () => {
    try {
      const list = await ListCopilotSessions();
      setSessions(list);
      return list;
    } catch {
      return [];
    }
  };

  // Restore active session & messages from DB
  useEffect(() => {
    if (!user?.id) return;
    const sessionKey = `argus_copilot_session_${user.id}`;
    void (async () => {
      const list = await loadSessions();
      const savedId = localStorage.getItem(sessionKey);
      let targetId = savedId;
      if (list && list.length > 0) {
        if (!targetId || !list.some((s) => s.id === targetId)) {
          targetId = list[0].id;
        }
      }
      if (targetId) {
        setCurrentSessionId(targetId);
        localStorage.setItem(sessionKey, targetId);
        const msgs = await GetCopilotSessionMessages(targetId);
        if (msgs.length > 0) {
          setMessages(msgs);
        }
      }
    })();
  }, [user?.id]);

  const handleSelectSession = async (sessionId: string) => {
    if (isStreaming) return;
    setCurrentSessionId(sessionId);
    if (user?.id) {
      localStorage.setItem(`argus_copilot_session_${user.id}`, sessionId);
    }
    setShowSessionList(false);
    const msgs = await GetCopilotSessionMessages(sessionId);
    setMessages(msgs);

    const taskMsgs = msgs.filter(
      (m) => (m.card?.type === "scan_status" || m.card?.type === "discovery_status") && m.card.data
    );
    const uniqueTasks: ScanStatusCardData[] = [];
    const seen = new Set<string>();
    for (let i = taskMsgs.length - 1; i >= 0; i--) {
      const t = mapCardToTask(taskMsgs[i].card!);
      if (t) {
        const id = t.task_id || t.task_name;
        if (id && !seen.has(id)) {
          seen.add(id);
          uniqueTasks.unshift(t);
        }
      }
    }
    setPinnedTasks(uniqueTasks);
    setActiveTaskIndex(Math.max(0, uniqueTasks.length - 1));
  };

  const handleNewChat = () => {
    if (isStreaming) return;
    setCurrentSessionId(null);
    if (user?.id) {
      localStorage.removeItem(`argus_copilot_session_${user.id}`);
    }
    setMessages([]);
    setPinnedTasks([]);
    setShowSessionList(false);
  };

  const handleStartRename = (s: CopilotSessionDTO, e: React.MouseEvent) => {
    e.stopPropagation();
    setEditingSessionId(s.id);
    setEditingTitle(s.title);
  };

  const handleSaveRename = async (sessionId: string, e?: React.MouseEvent | React.FormEvent) => {
    e?.stopPropagation();
    if (!editingTitle.trim()) return;
    try {
      await UpdateCopilotSession(sessionId, editingTitle.trim());
      setSessions((prev) =>
        prev.map((s) => (s.id === sessionId ? { ...s, title: editingTitle.trim() } : s))
      );
      setEditingSessionId(null);
    } catch (err) {
      console.error("failed to rename session", err);
    }
  };

  const handleDeleteSession = async (sessionId: string, e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await DeleteCopilotSession(sessionId);
      setSessions((prev) => prev.filter((s) => s.id !== sessionId));
      if (currentSessionId === sessionId) {
        handleNewChat();
      }
    } catch (err) {
      console.error("failed to delete session", err);
    }
  };

  useEffect(() => {
    isOpenRef.current = isOpen;
    if (isOpen) setUnreadScans(0);
  }, [isOpen]);

  // The drawer stays mounted in MainLayout, so this also watches scans while
  // the chat is closed. Active IDs survive a reload in this browser.
  useEffect(() => {
    if (!user?.id || !canViewScans) return;
    const storageKey = `argus_copilot_scan_watch:${user.id}`;
    let watchState: ScanWatchState = emptyScanWatchState();
    try {
      const saved = JSON.parse(localStorage.getItem(storageKey) || "null");
      if (saved && typeof saved === "object") {
        watchState = {
          gmp: saved.gmp && typeof saved.gmp === "object" ? saved.gmp : {},
          web: saved.web && typeof saved.web === "object" ? saved.web : {},
        };
      }
    } catch { /* Ignore invalid prior state. */ }

    let active = true;
    let polling = false;
    const checkScans = async () => {
      if (polling || !active) return;
      polling = true;
      try {
        const [taskResponse, webResponse] = await Promise.allSettled([
          baseApi.get("/gmp/tasks"),
          baseApi.get("/webscan/results"),
        ]);
        if (!active) return;
        const taskData = taskResponse.status === "fulfilled"
          ? taskResponse.value.data?.data ?? taskResponse.value.data : undefined;
        const webData = webResponse.status === "fulfilled"
          ? webResponse.value.data?.data ?? webResponse.value.data : undefined;
        const { state, completions } = advanceScanWatch(
          watchState,
          Array.isArray(taskData) ? taskData as GMPTaskDTO[] : undefined,
          Array.isArray(webData) ? webData as WebScanResultDTO[] : undefined
        );
        watchState = state;
        try { localStorage.setItem(storageKey, JSON.stringify(state)); } catch { /* Storage is optional. */ }
        if (completions.length === 0) return;

        setMessages((previous) => [...previous, ...completions.map((scan, index): ChatMessage => {
          const succeeded = scan.status.toLowerCase() === "done" || scan.status.toLowerCase() === "completed";
          const details = scan.kind === "gmp"
            ? `Task ID: ${scan.id}${typeof scan.severity === "number" ? ` · Severity: ${scan.severity}` : ""}`
            : `Result ID: ${scan.id} · High: ${scan.high ?? 0} · Medium: ${scan.medium ?? 0} · Low: ${scan.low ?? 0}`;
          return {
            id: `scan-notice-${scan.kind}-${scan.id}-${Date.now()}-${index}`,
            role: "assistant",
            content: `${succeeded ? "✅ สแกนเสร็จแล้ว" : "⚠️ สแกนสิ้นสุดแล้ว"}: ${scan.name}\nสถานะ: ${scan.status}\n${details}`,
            timestamp: Date.now(),
          };
        })]);
        if (!isOpenRef.current) setUnreadScans((count) => count + completions.length);
      } finally {
        polling = false;
      }
    };

    void checkScans();
    const timer = window.setInterval(() => { void checkScans(); }, 10000);
    const onRefresh = () => { void checkScans(); };
    window.addEventListener("focus", onRefresh);
    window.addEventListener("argus:refresh-tasks", onRefresh);
    window.addEventListener("argus:refresh-webscan", onRefresh);
    return () => {
      active = false;
      window.clearInterval(timer);
      window.removeEventListener("focus", onRefresh);
      window.removeEventListener("argus:refresh-tasks", onRefresh);
      window.removeEventListener("argus:refresh-webscan", onRefresh);
    };
  }, [user?.id, canViewScans]);

  // Sync: When Copilot opens, close other right-side drawers and panels (Remediation, ThemeSettings)
  useEffect(() => {
    if (isOpen) {
      // 1. Notify right-side drawers (e.g. Remediation detail drawer) to close
      window.dispatchEvent(new CustomEvent("argus:copilot-opened"));

      // Also trigger any open Ant Design drawer close button as fail-safe
      const antdCloseBtn = document.querySelector<HTMLButtonElement>(".ant-drawer-open .ant-drawer-close");
      if (antdCloseBtn) {
        antdCloseBtn.click();
      }

      // 2. Close appearance / theme settings right-panel if open
      if (themeSettings) {
        setThemeSettings(false);
      }
    }
  }, [isOpen, setThemeSettings, themeSettings]);

  // Sync: When any other right drawer / panel is opened, close Copilot
  useEffect(() => {
    const handleOtherDrawerOpened = () => {
      setIsOpen(false);
    };
    window.addEventListener("argus:drawer-opened", handleOtherDrawerOpened);
    return () => window.removeEventListener("argus:drawer-opened", handleOtherDrawerOpened);
  }, []);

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

  // Auto-bind all active or recent scan tasks from history into pinnedTasks stack
  useEffect(() => {
    if (pinnedTasks.length > 0) return;
    const taskMsgs = messages.filter(
      (m) => (m.card?.type === "scan_status" || m.card?.type === "discovery_status") && m.card.data
    );
    if (taskMsgs.length > 0) {
      const uniqueTasks: ScanStatusCardData[] = [];
      const seen = new Set<string>();
      // Scan backwards to get recent tasks
      for (let i = taskMsgs.length - 1; i >= 0; i--) {
        const t = mapCardToTask(taskMsgs[i].card!);
        if (t) {
          const id = t.task_id || t.task_name;
          if (id && !seen.has(id)) {
            seen.add(id);
            uniqueTasks.unshift(t);
          }
        }
      }
      setPinnedTasks(uniqueTasks);
      setActiveTaskIndex(Math.max(0, uniqueTasks.length - 1));
    }
  }, [messages, pinnedTasks.length]);

  // Listen for manual pin request from inline chat chips
  useEffect(() => {
    const handlePinTask = (e: Event) => {
      const { data, type, expand } = (e as CustomEvent).detail || {};
      if (data) {
        const taskItem =
          type === "discovery" || data.subnet
            ? mapCardToTask({ type: "discovery_status", data })!
            : (data as ScanStatusCardData);

        setPinnedTasks((prev) => {
          const idx = prev.findIndex((t) =>
            taskItem.task_id ? t.task_id === taskItem.task_id : t.task_name === taskItem.task_name
          );
          if (idx >= 0) {
            setActiveTaskIndex(idx);
            return prev;
          }
          const next = [...prev, taskItem];
          setActiveTaskIndex(next.length - 1);
          return next;
        });
        if (typeof expand === "boolean") {
          setIsPinnedExpanded(expand);
        }
      }
    };
    window.addEventListener("argus:copilot-pin-task", handlePinTask);
    return () => window.removeEventListener("argus:copilot-pin-task", handlePinTask);
  }, []);

  // Dismiss a specific task from the stacked dock
  const handleDismissTask = (taskId?: string) => {
    setPinnedTasks((prev) => {
      const next = prev.filter((t) => (taskId ? t.task_id !== taskId : false));
      if (next.length === 0) {
        setIsPinnedExpanded(false);
      }
      return next;
    });
    setActiveTaskIndex((prev) => Math.max(0, prev - 1));
  };

  // Sync real-time updates from ScanStatusCard and DiscoveryStatusCard into messages state and pinnedTasks
  useEffect(() => {
    const handleTaskCardUpdate = (e: Event) => {
      const { task_id, status, progress, severity, report_count } = (e as CustomEvent).detail || {};
      if (!task_id) return;

      setMessages((prev) => {
        let changed = false;
        const next = prev.map((msg) => {
          if (msg.card?.type === "scan_status" && msg.card.data?.task_id === task_id) {
            const nextStatus = status ?? msg.card.data.status;
            const nextProg = typeof progress === "number" ? progress : msg.card.data.progress;
            const nextSev = typeof severity === "number" ? severity : msg.card.data.severity;
            if (
              msg.card.data.status !== nextStatus ||
              msg.card.data.progress !== nextProg ||
              msg.card.data.severity !== nextSev
            ) {
              changed = true;
              return {
                ...msg,
                card: {
                  ...msg.card,
                  data: {
                    ...msg.card.data,
                    status: nextStatus,
                    progress: nextProg,
                    severity: nextSev,
                  },
                },
              };
            }
          }
          if (msg.card?.type === "discovery_status") {
            const cardTaskId = `discovery-${(msg.card.data?.subnet || "").replace(/[^a-zA-Z0-9]/g, "-")}`;
            if (cardTaskId === task_id) {
              const nextStatus = status === "Done" ? "completed" : status === "Failed" ? "failed" : "running";
              const nextHosts = typeof report_count === "number" ? report_count : msg.card.data.hosts_found;
              if (
                msg.card.data.status !== nextStatus ||
                msg.card.data.hosts_found !== nextHosts
              ) {
                changed = true;
                return {
                  ...msg,
                  card: {
                    ...msg.card,
                    data: {
                      ...msg.card.data,
                      status: nextStatus,
                      hosts_found: nextHosts,
                    },
                  },
                };
              }
            }
          }
          return msg;
        });
        return changed ? next : prev;
      });

      // Also keep all tasks in pinnedTasks stack in sync
      setPinnedTasks((current) => {
        let changed = false;
        const next = current.map((t) => {
          if (t.task_id !== task_id) return t;
          const nextStatus = status ?? t.status;
          const nextProg = typeof progress === "number" ? progress : t.progress;
          const nextSev = typeof severity === "number" ? severity : t.severity;
          const nextReports = typeof report_count === "number" ? report_count : t.report_count;
          if (
            t.status !== nextStatus ||
            t.progress !== nextProg ||
            t.severity !== nextSev ||
            t.report_count !== nextReports
          ) {
            changed = true;
            return {
              ...t,
              status: nextStatus,
              progress: nextProg,
              severity: nextSev,
              report_count: nextReports,
            };
          }
          return t;
        });
        return changed ? next : current;
      });
    };
    window.addEventListener("argus:copilot-update-task", handleTaskCardUpdate);
    return () => window.removeEventListener("argus:copilot-update-task", handleTaskCardUpdate);
  }, []);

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

    // Keep the most recent 8 messages to maintain dialog context while strictly preventing TPM/Rate Limit overages
    const recentHistory = messages.slice(-8);
    const apiPayload = [...recentHistory, userMsg].map((m) => ({
      role: m.role,
      content: m.content,
    }));

    let hasExecutedAction = false;
    let lastActionName = "";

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
          if ((card.type === "scan_status" || card.type === "discovery_status") && card.data) {
            const newTask = mapCardToTask(card);
            if (newTask) {
              setPinnedTasks((prev) => {
                const idx = prev.findIndex((t) =>
                  newTask.task_id ? t.task_id === newTask.task_id : t.task_name === newTask.task_name
                );
                if (idx >= 0) {
                  const next = [...prev];
                  next[idx] = { ...next[idx], ...newTask };
                  setActiveTaskIndex(idx);
                  return next;
                }
                const next = [...prev, newTask];
                setActiveTaskIndex(next.length - 1);
                return next;
              });
              setIsPinnedExpanded(false);
            }
          }
        },
        onSession: (sessionId: string) => {
          setCurrentSessionId(sessionId);
          if (user?.id) {
            localStorage.setItem(`argus_copilot_session_${user.id}`, sessionId);
          }
          void loadSessions();
        },
        onActionDone: (action: string) => {
          hasExecutedAction = true;
          lastActionName = action;
          triggerCopilotAutoRefresh(action);
        },
        onDone: () => {
          setThinkingStatus(null);
          setIsStreaming(false);
          setMessages((prev) =>
            prev.map((m) =>
              m.id === botMsgId ? { ...m, isStreaming: false } : m
            )
          );
          if (hasExecutedAction) {
            triggerCopilotAutoRefresh(lastActionName);
          }
          void loadSessions();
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
      abortCtrl.signal,
      currentSessionId || undefined
    );
  };

  // Listen for quick action prompts dispatched from cards (e.g. ScanStatusCard)
  useEffect(() => {
    const handleQuickAction = (e: Event) => {
      const { text } = (e as CustomEvent).detail || {};
      if (text && !isStreaming) {
        setIsOpen(true);
        void handleSendMessage(text);
      }
    };
    window.addEventListener("argus:copilot-send-message", handleQuickAction);
    return () => window.removeEventListener("argus:copilot-send-message", handleQuickAction);
  }, [handleSendMessage, isStreaming]);

  // Proactive notification in chat thread when a task completes
  useEffect(() => {
    const handleTaskCompleted = (e: Event) => {
      const { task_name, target_name, severity } = (e as CustomEvent).detail || {};
      const notifId = `notif-${Date.now()}`;
      const notifMsg: ChatMessage = {
        id: notifId,
        role: "assistant",
        content: `🎯 **การสแกนเป้าหมาย "${target_name || task_name}" เสร็จสมบูรณ์แล้วครับ!** (คะแนนความรุนแรง: **${(severity ?? 0).toFixed(1)}**)\n\nระบบสรุปผลลัพธ์และจัดกลุ่มช่องโหว่ฝังไว้ในการ์ดด้านบนเรียบร้อยแล้ว คุณสามารถคลิกปุ่ม **ขอ Fix Script** หรือพิมพ์สั่งให้สรุปรายละเอียดต่อได้ทันทีครับ`,
        timestamp: Date.now(),
      };
      setMessages((prev) => {
        if (prev.some((m) => m.content.includes(`"${target_name || task_name}" เสร็จสมบูรณ์แล้ว`))) {
          return prev;
        }
        return [...prev, notifMsg];
      });
      if (!isOpenRef.current) {
        setUnreadScans((c) => c + 1);
      }
    };
    window.addEventListener("argus:copilot-task-completed", handleTaskCompleted);
    return () => window.removeEventListener("argus:copilot-task-completed", handleTaskCompleted);
  }, []);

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

  const updateConfirmation = (actionId: string, status: any, error?: string) => {
    setMessages((prev) =>
      prev.map((msg) => {
        if (
          (msg.card?.type !== "confirmation" && msg.card?.type !== "execution_plan") ||
          msg.card.data?.action_id !== actionId
        )
          return msg;
        return { ...msg, card: { ...msg.card, data: { ...msg.card.data, status, error } } };
      })
    );
  };

  const handleConfirmAction = async (cardData: any) => {
    try {
      const response = await confirmCopilotAction(cardData.action_id);
      const isOk = response.status === "accepted" || response.status === "completed";
      updateConfirmation(cardData.action_id, isOk ? response.status : "failed");

      const action = cardData.action_type;
      if (action === "delete_target") triggerCopilotAutoRefresh("delete_scan_target");
      else if (action === "delete_task") triggerCopilotAutoRefresh("delete_scan_task");
      else if (action === "full_webscan") triggerCopilotAutoRefresh("trigger_webscan");

      // Auto-refresh targets and tasks for execution plans
      triggerCopilotAutoRefresh("create_scan_target");
      triggerCopilotAutoRefresh("create_scan_task");

      // If an execution plan started a scan task, auto-pin to PinnedTaskDock
      const res = (response.result || response) as any;
      if (res?.task_id && res?.task_name) {
        window.dispatchEvent(
          new CustomEvent("argus:copilot-pin-task", {
            detail: {
              data: {
                task_id: res.task_id,
                task_name: res.task_name,
                hosts: res.hosts || cardData.target_hosts,
                status: "Running",
                progress: 0,
                severity: 0,
                report_count: 0,
              },
              expand: false,
            },
          })
        );
      }

      if (!isOk) {
        updateConfirmation(cardData.action_id, "failed", "เซิร์ฟเวอร์ยังไม่ยืนยันว่าดำเนินการสำเร็จ");
      }
      return response;
    } catch (error: any) {
      const serverRejected = error?.serverStatus === "failed";
      updateConfirmation(
        cardData.action_id,
        serverRejected ? "failed" : "pending",
        serverRejected
          ? error?.message || "เซิร์ฟเวอร์ดำเนินการไม่สำเร็จ"
          : "ไม่ได้รับผลตอบกลับจากเซิร์ฟเวอร์ จึงยังยืนยันผลการดำเนินการไม่ได้"
      );
      throw error;
    }
  };

  const handleCancelAction = async (cardData: any) => {
    try {
      await cancelCopilotAction(cardData.action_id);
      updateConfirmation(cardData.action_id, "cancelled");
    } catch (error: any) {
      updateConfirmation(cardData.action_id, "failed", error?.message || "ยกเลิกคำขอไม่สำเร็จ");
    }
  };

  const handleClearHistory = () => {
    setShowClearConfirm(true);
  };

  return (
    <>
      {/* Floating Trigger Button - Pastel / Theme-synced Orb */}
      <AnimatePresence>
        {!isOpen && (
          <motion.button
            key="copilot-floating-trigger"
            initial={{ scale: 0.8, opacity: 0 }}
            animate={{ scale: 1, opacity: 1 }}
            exit={{ scale: 0.8, opacity: 0 }}
            transition={{ duration: 0.2, ease: "easeOut" }}
            whileHover={{ scale: 1.05 }}
            whileTap={{ scale: 0.95 }}
            onClick={() => setIsOpen(true)}
            style={{
              background: accentGrad,
              boxShadow: `0 10px 28px -6px ${currentColor}65`,
            }}
            className="fixed bottom-6 right-6 z-40 flex items-center gap-2.5 rounded-full px-4 py-3 text-white border border-white/30 transition-all group"
          >
            {unreadScans > 0 && (
              <span role="status" aria-live="polite" className="absolute bottom-full right-0 mb-2 whitespace-nowrap rounded-xl border border-emerald-200 bg-white px-3.5 py-2 text-[12.5px] font-semibold text-emerald-700 shadow-lg dark:border-emerald-500/30 dark:bg-slate-900 dark:text-emerald-200">
                มีสแกนสิ้นสุดแล้ว {unreadScans} งาน · เปิดดู
              </span>
            )}
            <div className="relative flex h-6 w-6 items-center justify-center rounded-full bg-white/20 backdrop-blur-sm border border-white/25">
              <FiCpu className="text-sm group-hover:rotate-12 transition-transform duration-300" />
              <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-300 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-400" />
              </span>
            </div>
            <span className="text-[13px] font-bold tracking-wide">AI Copilot</span>
            {unreadScans > 0 && (
              <span className="rounded-full bg-emerald-400 px-2 py-0.5 text-[11px] font-bold text-slate-950" aria-label={`${unreadScans} scan notifications`}>
                {unreadScans > 9 ? "9+" : unreadScans}
              </span>
            )}
            <span className="rounded-full bg-white/15 px-2 py-0.5 font-mono text-[10.5px] text-white border border-white/20 hidden sm:inline-block">
              Ctrl+Space
            </span>
          </motion.button>
        )}
      </AnimatePresence>

      {/* Slide-in Copilot Drawer - Adaptive Light/Dark & Pastel Theme Sheet */}
      <AnimatePresence>
        {isOpen && (
          <>
            {/* Backdrop overlay */}
            <motion.div
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setIsOpen(false)}
              className="fixed inset-0 z-40 bg-slate-900/25 dark:bg-black/45 backdrop-blur-xs transition-all sm:hidden"
            />

            <motion.div
              ref={drawerRef}
              data-allow-popup-scroll="true"
              initial={{ x: "100%", opacity: 0.5 }}
              animate={{ x: 0, opacity: 1 }}
              exit={{ x: "100%", opacity: 0 }}
              transition={{ type: "spring", damping: 28, stiffness: 260 }}
              className={`fixed top-0 right-0 z-50 flex h-full flex-col border-l border-slate-200/85 bg-[#f8fafc]/95 text-slate-800 backdrop-blur-2xl shadow-[-16px_0_48px_rgba(15,23,42,0.12)] dark:border-white/10 dark:bg-[#0d0b1a]/95 dark:text-slate-100 dark:shadow-[0_0_50px_rgba(0,0,0,0.85)] transition-[width] duration-300 font-sans overflow-hidden overscroll-contain ${
                isExpanded ? "w-full md:w-[740px]" : "w-full sm:w-[500px]"
              }`}
            >
              {/* Soft Pastel Diffused Glow Elements */}
              <div className="pointer-events-none absolute inset-0 overflow-hidden -z-10">
                <div
                  className="absolute -top-24 -right-24 h-80 w-80 rounded-full blur-3xl opacity-20 dark:opacity-15"
                  style={{ backgroundColor: currentColor }}
                />
                <div className="absolute top-1/2 -left-20 h-72 w-72 rounded-full bg-sky-300/20 dark:bg-blue-500/10 blur-3xl" />
                <div className="absolute -bottom-24 right-10 h-80 w-80 rounded-full bg-purple-300/20 dark:bg-violet-600/15 blur-3xl" />
              </div>

              {/* Header */}
              <div className="flex items-center justify-between border-b border-slate-200/80 bg-white/90 dark:border-white/10 dark:bg-white/[0.04] backdrop-blur-xl px-4 py-3.5 shadow-xs relative">
                <div className="flex items-center gap-3 min-w-0">
                  <div
                    style={{
                      background: accentGrad,
                      boxShadow: `0 6px 18px -4px ${currentColor}55`,
                    }}
                    className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-white border border-white/25"
                  >
                    <FiCpu className="text-base" />
                    <span className="absolute -top-0.5 -right-0.5 flex h-2.5 w-2.5">
                      <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75" />
                      <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-500 border border-white dark:border-slate-900" />
                    </span>
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <h2 className="text-[13.5px] font-bold text-slate-800 dark:text-white tracking-wide shrink-0">
                        ARGUS AI Copilot
                      </h2>
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 border border-emerald-200 px-2 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-500/15 dark:border-emerald-400/30 dark:text-emerald-300 shrink-0">
                        <FiShield className="text-[10px]" /> Zero-Knowledge
                      </span>
                    </div>

                    {/* Session Switcher Button */}
                    <button
                      ref={sessionBtnRef}
                      type="button"
                      onClick={() => {
                        setShowSessionList((prev) => {
                          const next = !prev;
                          if (next) void loadSessions();
                          return next;
                        });
                      }}
                      className="mt-0.5 flex items-center gap-1.5 text-[12px] text-slate-500 hover:text-slate-900 dark:text-slate-300 dark:hover:text-white transition group truncate max-w-[200px] sm:max-w-[250px]"
                      title="คลิกเพื่อดูหรือสลับประวัติการสนทนา"
                    >
                      <FiClock className="text-[11px] shrink-0 transition-transform group-hover:rotate-12" style={{ color: currentColor }} />
                      <span className="truncate font-semibold text-slate-700 dark:text-slate-200">
                        {currentSession ? currentSession.title : "สนทนาใหม่"}
                      </span>
                      <FiChevronDown className="text-[11px] opacity-60 shrink-0" />
                    </button>
                  </div>
                </div>

                {/* Header Controls */}
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    onClick={handleNewChat}
                    style={{
                      backgroundColor: `color-mix(in srgb, ${currentColor} 12%, transparent)`,
                      color: currentColor,
                      borderColor: `color-mix(in srgb, ${currentColor} 28%, transparent)`,
                    }}
                    className="flex items-center gap-1 h-8 px-2.5 rounded-xl border text-[12px] font-semibold transition hover:opacity-85 active:scale-95 shadow-2xs dark:text-white"
                    title="เริ่มการสนทนาใหม่ (+ New Chat)"
                  >
                    <FiPlus className="text-xs" />
                    <span className="hidden sm:inline">แชทใหม่</span>
                  </button>

                  <button
                    onClick={() => setIsExpanded(!isExpanded)}
                    className="hidden sm:flex h-8 w-8 items-center justify-center rounded-xl text-slate-500 hover:bg-slate-100 hover:text-slate-800 dark:text-slate-300 dark:hover:bg-white/10 dark:hover:text-white border border-transparent hover:border-slate-200 dark:hover:border-white/10 transition"
                    title={isExpanded ? "ย่อหน้าต่าง" : "ขยายหน้าต่าง"}
                  >
                    {isExpanded ? <FiMinimize2 className="text-xs" /> : <FiMaximize2 className="text-xs" />}
                  </button>

                  <button
                    onClick={handleClearHistory}
                    className="flex h-8 w-8 items-center justify-center rounded-xl text-slate-500 hover:bg-rose-50 hover:text-rose-600 dark:text-slate-300 dark:hover:bg-white/10 dark:hover:text-rose-400 border border-transparent hover:border-rose-200 dark:hover:border-white/10 transition"
                    title="ลบหรือล้างประวัติการสนทนานี้"
                  >
                    <FiTrash2 className="text-xs" />
                  </button>

                  <button
                    onClick={() => setIsOpen(false)}
                    className="flex h-8 w-8 items-center justify-center rounded-xl text-slate-500 hover:bg-slate-100 hover:text-slate-800 dark:text-slate-300 dark:hover:bg-white/10 dark:hover:text-white border border-transparent hover:border-slate-200 dark:hover:border-white/10 transition"
                    title="ปิด Copilot (Esc)"
                  >
                    <FiX className="text-base" />
                  </button>
                </div>
              </div>

              {/* Session History Modal / Dropdown Panel */}
              <AnimatePresence>
                {showSessionList && (
                  <>
                    {/* Backdrop to capture clicks inside drawer and slightly dim background */}
                    <motion.div
                      initial={{ opacity: 0 }}
                      animate={{ opacity: 1 }}
                      exit={{ opacity: 0 }}
                      transition={{ duration: 0.15 }}
                      onClick={() => setShowSessionList(false)}
                      className="absolute inset-0 z-35 bg-slate-900/15 dark:bg-black/35 backdrop-blur-[1px]"
                    />

                    <motion.div
                      ref={sessionListRef}
                      initial={{ opacity: 0, y: -8, scale: 0.98 }}
                      animate={{ opacity: 1, y: 0, scale: 1 }}
                      exit={{ opacity: 0, y: -8, scale: 0.98 }}
                      transition={{ duration: 0.18 }}
                      className="absolute top-[58px] inset-x-3 z-40 rounded-2xl border border-slate-200/90 bg-white/98 p-4 shadow-2xl dark:border-white/15 dark:bg-[#12101f]/98 backdrop-blur-2xl"
                    >
                    <div className="flex items-center justify-between pb-2.5 mb-2.5 border-b border-slate-100 dark:border-white/10">
                      <div className="flex items-center gap-2 text-[13px] font-bold text-slate-800 dark:text-white">
                        <FiMessageSquare style={{ color: currentColor }} />
                        <span>ประวัติการสนทนา ({sessions.length})</span>
                      </div>
                      <button
                        type="button"
                        onClick={handleNewChat}
                        style={{ background: accentGrad }}
                        className="flex items-center gap-1 px-3 py-1 rounded-xl text-[11.5px] font-semibold text-white transition shadow-xs hover:opacity-90"
                      >
                        <FiPlus className="text-xs" /> สนทนาใหม่
                      </button>
                    </div>

                    <div className="copilot-session-scroll-area max-h-72 overflow-y-auto space-y-1.5 pr-1 no-scrollbar overscroll-contain">
                      {sessions.length === 0 ? (
                        <div className="py-6 text-center text-[12.5px] text-slate-400 dark:text-slate-400">
                          ยังไม่มีประวัติการสนทนา เริ่มส่งคำสั่งเพื่อบันทึกลงฐานข้อมูล
                        </div>
                      ) : (
                        sessions.map((s) => {
                          const isCurrent = s.id === currentSessionId;
                          const isEditing = s.id === editingSessionId;
                          return (
                            <div
                              key={s.id}
                              onClick={() => !isEditing && handleSelectSession(s.id)}
                              className={`group flex items-center justify-between p-2.5 rounded-xl transition cursor-pointer ${
                                isCurrent
                                  ? "bg-blue-50/90 border border-blue-200 text-slate-900 dark:bg-indigo-600/25 dark:border-indigo-500/40 dark:text-white"
                                  : "hover:bg-slate-50 border border-transparent text-slate-700 hover:text-slate-900 dark:hover:bg-white/5 dark:text-slate-300 dark:hover:text-white"
                              }`}
                            >
                              <div className="flex items-center gap-2.5 min-w-0 flex-1 mr-2">
                                <span
                                  className={`h-2 w-2 rounded-full shrink-0 ${
                                    isCurrent ? "bg-emerald-500 shadow-[0_0_8px_rgba(16,185,129,0.6)]" : "bg-slate-300 dark:bg-slate-600"
                                  }`}
                                />
                                {isEditing ? (
                                  <input
                                    type="text"
                                    value={editingTitle}
                                    onChange={(e) => setEditingTitle(e.target.value)}
                                    onKeyDown={(e) => {
                                      if (e.key === "Enter") handleSaveRename(s.id, e);
                                      if (e.key === "Escape") setEditingSessionId(null);
                                    }}
                                    onClick={(e) => e.stopPropagation()}
                                    autoFocus
                                    className="bg-white dark:bg-black/50 border border-blue-400 rounded-lg px-2 py-1 text-[12.5px] text-slate-800 dark:text-white focus:outline-none w-full"
                                  />
                                ) : (
                                  <div className="truncate">
                                    <div className="text-[13px] font-semibold truncate">{s.title || "บทสนทนา"}</div>
                                    <div className="text-[11px] text-slate-400 flex items-center gap-2">
                                      <span>
                                        {new Date(s.updated_at).toLocaleDateString([], {
                                          month: "short",
                                          day: "numeric",
                                          hour: "2-digit",
                                          minute: "2-digit",
                                        })}
                                      </span>
                                      {s.message_count > 0 && <span>· {s.message_count} ข้อความ</span>}
                                    </div>
                                  </div>
                                )}
                              </div>

                              <div className="flex items-center gap-1 opacity-70 group-hover:opacity-100 shrink-0">
                                {isEditing ? (
                                  <button
                                    type="button"
                                    onClick={(e) => handleSaveRename(s.id, e)}
                                    className="p-1.5 text-emerald-600 hover:text-emerald-700 dark:text-emerald-400 transition"
                                    title="บันทึกชื่อ"
                                  >
                                    <FiCheck className="text-xs" />
                                  </button>
                                ) : (
                                  <>
                                    <button
                                      type="button"
                                      onClick={(e) => handleStartRename(s, e)}
                                      className="p-1.5 text-slate-400 hover:text-blue-600 dark:hover:text-indigo-300 transition"
                                      title="เปลี่ยนชื่อ"
                                    >
                                      <FiEdit2 className="text-xs" />
                                    </button>
                                    <button
                                      type="button"
                                      onClick={(e) => handleDeleteSession(s.id, e)}
                                      className="p-1.5 text-slate-400 hover:text-rose-500 transition"
                                      title="ลบประวัตินี้"
                                    >
                                      <FiTrash2 className="text-xs" />
                                    </button>
                                  </>
                                )}
                              </div>
                            </div>
                          );
                        })
                      )}
                    </div>
                  </motion.div>
                </>
              )}
            </AnimatePresence>

              {/* Chat Message Stream */}
              <CopilotChat
                messages={messages}
                thinkingStatus={thinkingStatus}
                isStreaming={isStreaming}
                onCredentialSuccess={handleCredentialSuccess}
                onConfirmAction={handleConfirmAction}
                onCancelAction={handleCancelAction}
                isDockExpanded={isPinnedExpanded && pinnedTasks.length > 0}
              />

              {/* Pinned Task Stack Dock (Sticky above input, stacked cards) */}
              {pinnedTasks.length > 0 && (
                <PinnedTaskDock
                  tasks={pinnedTasks}
                  activeIndex={activeTaskIndex}
                  onSelectIndex={setActiveTaskIndex}
                  isExpanded={isPinnedExpanded}
                  onToggleExpand={() => setIsPinnedExpanded((prev) => !prev)}
                  onDismissTask={handleDismissTask}
                />
              )}

              {/* Chat Input */}
              <CopilotInput
                onSendMessage={handleSendMessage}
                onStopStreaming={handleStopStreaming}
                isStreaming={isStreaming}
                quickPrompts={quickPrompts}
              />

              {/* Clear History Confirmation Modal */}
              <AnimatePresence>
                {showClearConfirm && (
                  <motion.div
                    initial={{ opacity: 0 }}
                    animate={{ opacity: 1 }}
                    exit={{ opacity: 0 }}
                    className="absolute inset-0 z-50 flex items-center justify-center p-5 bg-slate-900/35 dark:bg-slate-950/80 backdrop-blur-xs"
                    onClick={() => setShowClearConfirm(false)}
                  >
                    <motion.div
                      initial={{ scale: 0.9, opacity: 0, y: 12 }}
                      animate={{ scale: 1, opacity: 1, y: 0 }}
                      exit={{ scale: 0.9, opacity: 0, y: 12 }}
                      transition={{ type: "spring", damping: 26, stiffness: 320 }}
                      onClick={(e) => e.stopPropagation()}
                      className="w-full max-w-sm rounded-2xl border border-slate-200 bg-white p-6 shadow-2xl dark:border-white/15 dark:bg-[#12101f]"
                    >
                      <div className="flex flex-col items-center text-center">
                        <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-rose-50 border border-rose-200 text-rose-500 dark:bg-rose-500/15 dark:border-rose-500/30 dark:text-rose-400 mb-3.5">
                          <FiTrash2 className="text-xl" />
                        </div>
                        <h3 className="text-[16px] font-bold text-slate-800 dark:text-white tracking-wide">ล้างประวัติการสนทนา?</h3>
                        <p className="mt-2 text-[13px] text-slate-500 dark:text-slate-300/80 leading-relaxed">
                          ข้อความและผลลัพธ์ทั้งหมดในการสนทนานี้จะถูกลบออกจากหน่วยความจำชั่วคราว คุณจะไม่สามารถกู้คืนได้
                        </p>
                      </div>

                      <div className="mt-6 flex gap-3">
                        <button
                          type="button"
                          onClick={() => setShowClearConfirm(false)}
                          className="flex-1 rounded-xl border border-slate-200 bg-slate-50 hover:bg-slate-100 dark:border-white/15 dark:bg-white/5 dark:hover:bg-white/10 px-4 py-2.5 text-[13px] font-semibold text-slate-700 dark:text-slate-200 transition"
                        >
                          ยกเลิก
                        </button>
                        <button
                          type="button"
                          onClick={async () => {
                            if (currentSessionId) {
                              try {
                                await DeleteCopilotSession(currentSessionId);
                                setSessions((prev) => prev.filter((s) => s.id !== currentSessionId));
                              } catch (e) {
                                console.error(e);
                              }
                            }
                            handleNewChat();
                            sessionStorage.removeItem(STORAGE_KEY);
                            setShowClearConfirm(false);
                          }}
                          className="flex-1 rounded-xl bg-rose-500 hover:bg-rose-600 px-4 py-2.5 text-[13px] font-semibold text-white shadow-sm transition"
                        >
                          ล้างประวัติ
                        </button>
                      </div>
                    </motion.div>
                  </motion.div>
                )}
              </AnimatePresence>
            </motion.div>
          </>
        )}
      </AnimatePresence>
    </>
  );
};
