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
              className="my-3 overflow-x-auto rounded-xl border border-slate-700/80 bg-slate-950 p-3.5 font-mono text-[12px] text-emerald-400 shadow-inner"
            >
              {codeBlockLang && (
                <div className="mb-1.5 text-[11px] uppercase font-bold tracking-wider text-slate-400">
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
            className="my-2 rounded-xl border border-amber-500/30 bg-amber-950/20 px-3.5 py-2.5 text-[12.5px] leading-relaxed text-amber-200"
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
          className="my-3 overflow-x-auto rounded-xl border border-slate-700/80 bg-slate-950 p-3.5 font-mono text-[12px] text-emerald-400"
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
            className="rounded-md bg-slate-800/90 px-1.5 py-0.5 text-[12px] font-mono text-indigo-300 border border-slate-700/60 font-medium"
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
