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
    <div className="border-t border-white/10 bg-slate-950/60 p-3.5 backdrop-blur-2xl relative">
      {/* Subtle top specular accent */}
      <div className="absolute top-0 inset-x-0 h-px bg-gradient-to-r from-transparent via-white/20 to-transparent" />

      {/* Quick Prompt Chips */}
      {quickPrompts.length > 0 && !isStreaming && (
        <div className="mb-2.5 flex items-center gap-2 overflow-x-auto pb-1 scrollbar-none">
          {quickPrompts.map((qp, idx) => (
            <button
              key={idx}
              type="button"
              onClick={() => onSendMessage(qp.prompt)}
              className="shrink-0 rounded-full border border-white/15 bg-white/[0.06] hover:bg-white/[0.14] hover:border-indigo-400/50 px-3.5 py-1.5 text-xs font-medium text-slate-200 hover:text-white backdrop-blur-md shadow-sm transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]"
            >
              {qp.label}
            </button>
          ))}
        </div>
      )}

      {/* Input Form */}
      <form onSubmit={handleSubmit} className="relative flex items-end gap-2.5">
        <textarea
          ref={textareaRef}
          rows={1}
          value={text}
          onChange={handleTextChange}
          onKeyDown={handleKeyDown}
          placeholder="พิมพ์คำสั่งสแกน หรือสอบถามข้อมูลระบบ..."
          disabled={isStreaming}
          className="w-full resize-none rounded-2xl border border-white/15 bg-white/[0.05] hover:bg-white/[0.08] py-3 pl-4 pr-12 text-[13.5px] leading-relaxed text-white placeholder-slate-400/80 focus:border-indigo-400/60 focus:bg-white/[0.09] focus:outline-none focus:ring-2 focus:ring-indigo-400/25 disabled:opacity-50 transition-all font-normal backdrop-blur-xl shadow-inner"
        />

        {isStreaming ? (
          <button
            type="button"
            onClick={onStopStreaming}
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-tr from-red-600 to-rose-600 text-white shadow-[0_4px_16px_rgba(239,68,68,0.4)] border border-white/20 hover:from-red-500 hover:to-rose-500 transition-all duration-200 hover:scale-105 active:scale-95"
            title="หยุดการตอบ"
          >
            <FiSquare className="text-sm" />
          </button>
        ) : (
          <button
            type="submit"
            disabled={!text.trim()}
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-tr from-blue-500 to-indigo-600 text-white shadow-[0_4px_16px_rgba(79,70,229,0.4)] border border-white/20 hover:from-blue-400 hover:to-indigo-500 hover:shadow-[0_4px_24px_rgba(79,70,229,0.6)] disabled:opacity-30 disabled:pointer-events-none transition-all duration-200 hover:scale-105 active:scale-95"
            title="ส่งคำสั่ง (Enter)"
          >
            <FiSend className="text-sm ml-0.5" />
          </button>
        )}
      </form>
      <div className="mt-2 flex items-center justify-between text-[11px] text-slate-400/90 px-1">
        <span>คำสั่งจะดำเนินการผ่าน OpenVAS & ZAP ทันที</span>
        <span className="flex items-center gap-1 font-mono text-[10px] text-slate-400">
          <FiCornerDownLeft className="text-[10px]" /> Enter
        </span>
      </div>
    </div>
  );
};
