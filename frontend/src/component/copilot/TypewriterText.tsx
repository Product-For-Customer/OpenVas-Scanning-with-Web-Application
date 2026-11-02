import React from "react";

interface Props {
  content: string;
  isStreaming?: boolean;
}

export const TypewriterText: React.FC<Props> = ({ content, isStreaming }) => {
  // Enhanced markdown parser with spacious typography for Thai & English
  const renderFormattedText = (text: string) => {
    const lines = text.split("\n");
    let inCodeBlock = false;
    let codeBlockLang = "";
    let codeBlockLines: string[] = [];
    const elements: React.ReactNode[] = [];

    lines.forEach((line, idx) => {
      // Check for code block fences
      if (line.trim().startsWith("```")) {
        if (!inCodeBlock) {
          inCodeBlock = true;
          codeBlockLang = line.trim().replace("```", "");
          codeBlockLines = [];
        } else {
          inCodeBlock = false;
          elements.push(
            <div
              key={`code-${idx}`}
              className="my-3 overflow-x-auto rounded-2xl border border-white/15 bg-black/60 p-4 font-mono text-[12px] text-emerald-300 shadow-[inset_0_1px_1px_rgba(255,255,255,0.1)] backdrop-blur-md"
            >
              {codeBlockLang && (
                <div className="mb-2 inline-block rounded-md bg-white/10 px-2 py-0.5 text-[10px] uppercase font-bold tracking-wider text-slate-300 border border-white/10">
                  {codeBlockLang}
                </div>
              )}
              <pre className="whitespace-pre-wrap leading-relaxed">{codeBlockLines.join("\n")}</pre>
            </div>
          );
        }
        return;
      }

      if (inCodeBlock) {
        codeBlockLines.push(line);
        return;
      }

      // Headings
      if (line.startsWith("### ")) {
        elements.push(
          <h4 key={idx} className="mt-3 mb-1.5 text-sm font-bold text-white tracking-wide">
            {line.replace("### ", "")}
          </h4>
        );
        return;
      }
      if (line.startsWith("## ")) {
        elements.push(
          <h3 key={idx} className="mt-3.5 mb-2 text-base font-bold text-indigo-300 tracking-wide">
            {line.replace("## ", "")}
          </h3>
        );
        return;
      }

      // Bullet points
      if (line.trim().startsWith("- ") || line.trim().startsWith("* ")) {
        const bulletText = line.trim().replace(/^[-*]\s+/, "");
        elements.push(
          <li key={idx} className="ml-5 list-disc text-slate-100 my-1 leading-relaxed pl-0.5">
            {renderInlineMarkdown(bulletText)}
          </li>
        );
        return;
      }

      // Empty line / paragraph break
      if (!line.trim()) {
        elements.push(<div key={idx} className="h-2" />);
        return;
      }

      // Warning / Note callout in text
      if (line.includes("⚠️ หมายเหตุ:") || line.includes("⚠️")) {
        elements.push(
          <div
            key={idx}
            className="my-2.5 rounded-2xl border border-amber-400/30 bg-amber-950/25 px-4 py-3 text-[12.5px] leading-relaxed text-amber-200 shadow-[0_4px_20px_rgba(245,158,11,0.12)] backdrop-blur-md"
          >
            {renderInlineMarkdown(line)}
          </div>
        );
        return;
      }

      // Normal paragraph
      elements.push(
        <p key={idx} className="text-slate-100 leading-relaxed my-1 font-normal tracking-[0.01em]">
          {renderInlineMarkdown(line)}
        </p>
      );
    });

    if (inCodeBlock && codeBlockLines.length > 0) {
      elements.push(
        <div
          key="code-unfinished"
          className="my-3 overflow-x-auto rounded-2xl border border-white/15 bg-black/60 p-4 font-mono text-[12px] text-emerald-300 shadow-[inset_0_1px_1px_rgba(255,255,255,0.1)] backdrop-blur-md"
        >
          <pre className="whitespace-pre-wrap leading-relaxed">{codeBlockLines.join("\n")}</pre>
        </div>
      );
    }

    return elements;
  };

  const renderInlineMarkdown = (text: string): React.ReactNode => {
    const parts = text.split(/(\*\*.*?\*\*|`.*?`)/g);
    return parts.map((part, i) => {
      if (part.startsWith("**") && part.endsWith("**")) {
        return (
          <strong key={i} className="font-semibold text-white tracking-wide">
            {part.slice(2, -2)}
          </strong>
        );
      }
      if (part.startsWith("`") && part.endsWith("`")) {
        return (
          <code
            key={i}
            className="rounded-md bg-white/10 px-1.5 py-0.5 text-[12px] font-mono text-indigo-200 border border-white/15 font-medium backdrop-blur-sm"
          >
            {part.slice(1, -1)}
          </code>
        );
      }
      return part;
    });
  };

  return (
    <div className="text-[13.5px] text-slate-100 selection:bg-indigo-500/40 selection:text-white leading-[1.7]">
      {renderFormattedText(content)}
      {isStreaming && (
        <span className="inline-block h-4 w-2 ml-1 align-middle bg-indigo-400 animate-pulse rounded-sm" />
      )}
    </div>
  );
};
