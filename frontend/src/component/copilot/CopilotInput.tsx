import React, { useState, useRef, useEffect } from "react";
import { FiSend, FiSquare, FiCornerDownLeft } from "react-icons/fi";
import { useStateContext } from "../../contexts/ProviderContext";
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
  const { currentColor } = useStateContext();
  const accentGrad = `linear-gradient(135deg, ${currentColor}, color-mix(in srgb, ${currentColor} 65%, #a855f7))`;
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
    <div className="border-t border-slate-200/85 bg-white/95 dark:border-white/10 dark:bg-slate-950/75 p-4 backdrop-blur-2xl relative">
      {/* Quick Prompt Chips */}
      {quickPrompts.length > 0 && !isStreaming && (
        <div className="mb-3 flex items-center gap-2 overflow-x-auto pb-1 scrollbar-none">
          {quickPrompts.map((qp, idx) => (
            <button
              key={idx}
              type="button"
              onClick={() => onSendMessage(qp.prompt)}
              className="shrink-0 rounded-full border border-slate-200/90 bg-slate-50/90 hover:bg-blue-50/80 hover:border-blue-300 text-slate-700 hover:text-blue-700 dark:border-white/15 dark:bg-white/[0.06] dark:hover:bg-white/[0.14] dark:hover:border-indigo-400/50 px-3.5 py-1.5 text-[12.5px] font-medium dark:text-slate-200 dark:hover:text-white shadow-2xs transition-all duration-200 hover:scale-[1.02] active:scale-[0.98]"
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
          className="w-full resize-none rounded-2xl border border-slate-200/90 bg-slate-50/70 hover:bg-white py-3 pl-4 pr-12 text-[14px] leading-relaxed text-slate-800 placeholder-slate-400 focus:border-blue-400 focus:bg-white focus:outline-none focus:ring-2 focus:ring-blue-100 dark:border-white/15 dark:bg-white/[0.05] dark:hover:bg-white/[0.08] dark:text-white dark:placeholder-slate-400/80 dark:focus:border-indigo-400/60 dark:focus:bg-white/[0.09] dark:focus:ring-indigo-400/25 disabled:opacity-50 transition-all font-normal shadow-2xs"
        />

        {isStreaming ? (
          <button
            type="button"
            onClick={onStopStreaming}
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-tr from-red-500 to-rose-600 text-white shadow-md border border-white/25 hover:from-red-600 hover:to-rose-700 transition-all duration-200 hover:scale-105 active:scale-95"
            title="หยุดการตอบ"
          >
            <FiSquare className="text-sm" />
          </button>
        ) : (
          <button
            type="submit"
            disabled={!text.trim()}
            style={{
              background: accentGrad,
              boxShadow: `0 6px 18px -4px ${currentColor}55`,
            }}
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl text-white border border-white/25 hover:opacity-95 disabled:opacity-35 disabled:pointer-events-none transition-all duration-200 hover:scale-105 active:scale-95"
            title="ส่งคำสั่ง (Enter)"
          >
            <FiSend className="text-sm ml-0.5" />
          </button>
        )}
      </form>
      <div className="mt-2 flex items-center justify-between text-[11.5px] text-slate-400 dark:text-slate-400/90 px-1">
        <span>คำสั่งจะดำเนินการผ่าน OpenVAS & ZAP ทันที</span>
        <span className="flex items-center gap-1 font-mono text-[11px] text-slate-400">
          <FiCornerDownLeft className="text-[11px]" /> Enter
        </span>
      </div>
    </div>
  );
};
