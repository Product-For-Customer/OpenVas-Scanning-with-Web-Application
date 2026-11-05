import { apiUrl, baseApi } from "./api";
import { CreateGMPCredential, type CreateCredentialRequest } from "./gmp";

export type ChatRole = "system" | "user" | "assistant" | "tool";

export type ActionCardType =
  | "credential_input"
  | "scan_status"
  | "discovery_status"
  | "remediation_script"
  | "confirmation"
  | "target_summary"
  | "vulnerability_list"
  | "execution_plan";

export interface ActionCard<T = any> {
  id: string;
  type: ActionCardType;
  title: string;
  data: T;
  timestamp: number;
}

export interface DiscoveryStatusCardData {
  subnet: string;
  status: "running" | "completed" | "failed";
  started_at: string;
  finished_at?: string;
  hosts_found: number;
  error?: string;
}

export interface CredentialInputCardData {
  type: "up" | "key" | "usk" | "snmp";
  title: string;
  description: string;
  default_name?: string;
  default_user?: string;
  target_host?: string;
  purpose?: string;
}

export interface ScanStatusCardData {
  task_id: string;
  task_name: string;
  target_id?: string;
  target_name: string;
  hosts: string;
  status: string;
  progress: number;
  severity: number;
  report_count: number;
  cardType?: "scan" | "discovery";
  discoveryData?: DiscoveryStatusCardData;
}

export interface RemediationScriptCardData {
  remediation_id: number;
  cve: string;
  vulnerability: string;
  host: string;
  severity: string;
  script_type: string;
  script: string;
  explanation: string;
}

export interface ConfirmationCardData {
  action_id: string;
  action_type: string;
  title: string;
  description: string;
  target_name?: string;
  target_id: string;
  status?: "pending" | "accepted" | "completed" | "failed" | "cancelled";
  error?: string;
}

export interface PlanStepItem {
  step_number: number;
  title: string;
  detail: string;
  action_type: string;
}

export interface ExecutionPlanCardData {
  action_id: string;
  title: string;
  description?: string;
  target_hosts: string;
  target_name: string;
  task_name?: string;
  steps: PlanStepItem[];
  status?: "proposed" | "pending" | "accepted" | "completed" | "failed" | "cancelled";
  error?: string;
  task_id?: string;
  target_id?: string;
  report_id?: string;
}

export interface ChatMessage {
  id: string;
  role: ChatRole;
  content: string;
  card?: ActionCard;
  timestamp: number;
  isStreaming?: boolean;
}

export interface QuickPrompt {
  label: string;
  prompt: string;
  icon: string;
}

// ─────────────────────────────────────────────────────────────
// Fetch Quick Suggestions
// ─────────────────────────────────────────────────────────────

export const fetchQuickPrompts = async (): Promise<QuickPrompt[]> => {
  try {
    const res = await baseApi.get("/copilot/quick-prompts");
    return res.data?.prompts || [];
  } catch (err) {
    console.error("failed to load copilot quick prompts", err);
    return [];
  }
};

export interface CopilotSessionDTO {
  id: string;
  title: string;
  created_at: string;
  updated_at: string;
  message_count: number;
  last_message: string;
}

export const ListCopilotSessions = async (): Promise<CopilotSessionDTO[]> => {
  try {
    const res = await baseApi.get("/copilot/sessions");
    return res.data?.data || [];
  } catch (err) {
    console.error("failed to list copilot sessions", err);
    return [];
  }
};

export const CreateCopilotSession = async (title?: string): Promise<CopilotSessionDTO | null> => {
  try {
    const res = await baseApi.post("/copilot/sessions", { title });
    return res.data?.data || null;
  } catch (err) {
    console.error("failed to create copilot session", err);
    return null;
  }
};

export const GetCopilotSessionMessages = async (sessionId: string): Promise<ChatMessage[]> => {
  try {
    const res = await baseApi.get(`/copilot/sessions/${sessionId}/messages`);
    const list = res.data?.data || res.data?.messages || [];
    return list.map((m: any) => ({
      id: m.id || `msg-${Math.random()}`,
      role: m.role,
      content: m.content,
      card: m.card || undefined,
      timestamp: m.timestamp || (m.created_at ? new Date(m.created_at).getTime() : Date.now()),
    }));
  } catch (err) {
    console.error(`failed to get messages for session ${sessionId}`, err);
    return [];
  }
};

export const UpdateCopilotSession = async (sessionId: string, title: string): Promise<void> => {
  await baseApi.put(`/copilot/sessions/${sessionId}`, { title });
};

export const DeleteCopilotSession = async (sessionId: string): Promise<void> => {
  await baseApi.delete(`/copilot/sessions/${sessionId}`);
};

// ─────────────────────────────────────────────────────────────
// Stream Chat using Server-Sent Events (fetch + ReadableStream)
// ─────────────────────────────────────────────────────────────

export interface StreamChatCallbacks {
  onThinking?: (status: string) => void;
  onToken?: (token: string) => void;
  onCard?: (card: ActionCard) => void;
  onSession?: (sessionId: string) => void;
  onActionDone?: (action: string) => void;
  onDone?: () => void;
  onError?: (err: string) => void;
}

export const streamCopilotChat = async (
  messages: { role: ChatRole; content: string }[],
  callbacks: StreamChatCallbacks,
  signal?: AbortSignal,
  sessionId?: string
): Promise<void> => {
  try {
    const res = await fetch(`${apiUrl}/copilot/chat`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "ngrok-skip-browser-warning": "true",
      },
      credentials: "include",
      body: JSON.stringify({ messages, session_id: sessionId }),
      signal,
    });

    if (!res.ok) {
      const errText = await res.text();
      callbacks.onError?.(`HTTP ${res.status}: ${errText || "Request failed"}`);
      return;
    }

    if (!res.body) {
      callbacks.onError?.("No response body for streaming");
      return;
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder("utf-8");
    let buffer = "";

    while (true) {
      const { done, value } = await reader.read();
      if (done) break;

      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n\n");
      buffer = lines.pop() || "";

      for (const block of lines) {
        if (!block.trim()) continue;

        let eventType = "";
        let dataStr = "";

        const subLines = block.split("\n");
        for (const line of subLines) {
          if (line.startsWith("event: ")) {
            eventType = line.replace("event: ", "").trim();
          } else if (line.startsWith("data: ")) {
            dataStr = line.replace("data: ", "").trim();
          }
        }

        if (eventType === "done") {
          callbacks.onDone?.();
          return;
        }

        if (dataStr) {
          try {
            const payload = JSON.parse(dataStr);
            if (payload.type === "thinking" && payload.content) {
              callbacks.onThinking?.(payload.content);
            } else if (payload.type === "token" && payload.content) {
              callbacks.onToken?.(payload.content);
            } else if (payload.type === "card" && payload.card) {
              callbacks.onCard?.(payload.card);
            } else if (payload.type === "session" && payload.content) {
              callbacks.onSession?.(payload.content);
            } else if (payload.type === "action_done" && payload.content) {
              callbacks.onActionDone?.(payload.content);
            } else if (payload.type === "error" && payload.content) {
              callbacks.onError?.(payload.content);
            }
          } catch (e) {
            console.warn("Failed to parse SSE JSON chunk:", dataStr);
          }
        }
      }
    }

    callbacks.onDone?.();
  } catch (err: any) {
    if (err.name === "AbortError") {
      callbacks.onDone?.();
      return;
    }
    callbacks.onError?.(err?.message || "Failed to communicate with AI Copilot");
  }
};

const submitCopilotAction = async (path: string, actionId: string): Promise<{ status: string; error?: string; result?: unknown }> => {
  const res = await fetch(`${apiUrl}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "ngrok-skip-browser-warning": "true" },
    credentials: "include",
    body: JSON.stringify({ action_id: actionId }),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const error = new Error(body.error || `HTTP ${res.status}: action request failed`) as Error & { serverStatus?: string };
    error.serverStatus = body.status;
    throw error;
  }
  return body;
};

export const confirmCopilotAction = (actionId: string) =>
  submitCopilotAction("/copilot/actions/confirm", actionId);

export const cancelCopilotAction = (actionId: string) =>
  submitCopilotAction("/copilot/actions/cancel", actionId);

// ─────────────────────────────────────────────────────────────
// Zero-Knowledge Credential Submission (Direct to Backend)
// ─────────────────────────────────────────────────────────────

export const saveZeroKnowledgeCredential = async (
  req: CreateCredentialRequest
): Promise<{ id: string }> => {
  // Directly sends credentials to OpenVAS via local Backend
  // Never touches the LLM context or Cloud logs
  return await CreateGMPCredential(req);
};
