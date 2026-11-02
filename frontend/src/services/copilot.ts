import { apiUrl, baseApi } from "./api";
import { CreateGMPCredential, type CreateCredentialRequest } from "./gmp";

export type ChatRole = "system" | "user" | "assistant" | "tool";

export type ActionCardType =
  | "credential_input"
  | "scan_status"
  | "remediation_script"
  | "confirmation"
  | "target_summary"
  | "vulnerability_list";

export interface ActionCard<T = any> {
  id: string;
  type: ActionCardType;
  title: string;
  data: T;
  timestamp: number;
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

// ─────────────────────────────────────────────────────────────
// Stream Chat using Server-Sent Events (fetch + ReadableStream)
// ─────────────────────────────────────────────────────────────

export interface StreamChatCallbacks {
  onThinking?: (status: string) => void;
  onToken?: (token: string) => void;
  onCard?: (card: ActionCard) => void;
  onDone?: () => void;
  onError?: (err: string) => void;
}

export const streamCopilotChat = async (
  messages: { role: ChatRole; content: string }[],
  callbacks: StreamChatCallbacks,
  signal?: AbortSignal
): Promise<void> => {
  try {
    const res = await fetch(`${apiUrl}/copilot/chat`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "ngrok-skip-browser-warning": "true",
      },
      credentials: "include",
      body: JSON.stringify({ messages }),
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
