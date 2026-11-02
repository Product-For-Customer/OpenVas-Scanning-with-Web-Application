import React, { useState, useRef, useEffect } from "react";
import { FiSend, FiSquare, FiCornerDownLeft } from "react-icons/fi";
import type { QuickPrompt } from "../../services/copilot";

interface Props {
  onSendMessage: (text: string) => void;
  onStopStreaming: () => void;
  isStreaming: boolean;
  quickPrompts: QuickPrompt[];
}

export const CopilotInput: React.FC<Props> = ({
  onSendMessage,
  onStopStreaming,
  isStreaming,
  quickPrompts,
}) => {
  const [text, setText] = useState("");
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (!isStreaming) {
      textareaRef.current?.focus();
    }
  }, [isStreaming]);

  const handleSubmit = (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!text.trim() || isStreaming) return;
    onSendMessage(text.trim());
    setText("");
    if (textareaRef.current) {
      textareaRef.current.style.height = "auto";
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSubmit();
    }
  };

  const handleTextChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    setText(e.target.value);
    // Auto-adjust height
    e.target.style.height = "auto";
    e.target.style.height = `${Math.min(e.target.scrollHeight, 120)}px`;
  };

  return (
    <div className="border-t border-slate-800 bg-slate-950/90 p-3 backdrop-blur-md">
      {/* Quick Prompt Chips */}
      {quickPrompts.length > 0 && !isStreaming && (
        <div className="mb-2 flex items-center gap-1.5 overflow-x-auto pb-1 scrollbar-none">
          {quickPrompts.map((qp, idx) => (
            <button
              key={idx}
              type="button"
              onClick={() => onSendMessage(qp.prompt)}
              className="shrink-0 rounded-full border border-slate-800 bg-slate-900/80 px-2.5 py-1 text-[11px] text-slate-300 hover:border-indigo-500/50 hover:bg-indigo-950/30 hover:text-indigo-200 transition"
            >
              {qp.label}
            </button>
          ))}
        </div>
      )}

      {/* Input Form */}
      <form onSubmit={handleSubmit} className="relative flex items-end gap-2">
        <textarea
          ref={textareaRef}
          rows={1}
          value={text}
          onChange={handleTextChange}
          onKeyDown={handleKeyDown}
          placeholder="พิมพ์คำสั่งสแกน หรือสอบถามข้อมูลระบบ..."
          disabled={isStreaming}
          className="w-full resize-none rounded-xl border border-slate-800 bg-slate-900/90 py-2.5 pl-3.5 pr-10 text-xs text-slate-100 placeholder-slate-500 focus:border-indigo-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 disabled:opacity-60 transition"
        />

        {isStreaming ? (
          <button
            type="button"
            onClick={onStopStreaming}
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-red-600 text-white shadow-md hover:bg-red-500 transition"
            title="หยุดการตอบ"
          >
            <FiSquare className="text-xs" />
          </button>
        ) : (
          <button
            type="submit"
            disabled={!text.trim()}
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-tr from-indigo-600 to-blue-500 text-white shadow-md hover:from-indigo-500 hover:to-blue-400 disabled:opacity-30 disabled:pointer-events-none transition"
            title="ส่งคำสั่ง (Enter)"
          >
            <FiSend className="text-xs ml-0.5" />
          </button>
        )}
      </form>
      <div className="mt-1 flex items-center justify-between text-[10px] text-slate-500 px-1">
        <span>คำสั่งจะดำเนินการผ่าน OpenVAS & ZAP ทันที</span>
        <span className="flex items-center gap-1 font-mono">
          <FiCornerDownLeft className="text-[9px]" /> Enter
        </span>
      </div>
    </div>
  );
};
