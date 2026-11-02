import React from "react";

interface Props {
  content: string;
  isStreaming?: boolean;
}

export const TypewriterText: React.FC<Props> = ({ content, isStreaming }) => {
  // Simple clean markdown parser for Chat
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
              className="my-2 overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-3 font-mono text-[11px] text-emerald-400"
            >
              {codeBlockLang && (
                <div className="mb-1 text-[10px] uppercase font-semibold text-slate-500">
                  {codeBlockLang}
                </div>
              )}
              <pre className="whitespace-pre-wrap">{codeBlockLines.join("\n")}</pre>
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
          <h4 key={idx} className="mt-2 mb-1 text-xs font-bold text-slate-100">
            {line.replace("### ", "")}
          </h4>
        );
        return;
      }
      if (line.startsWith("## ")) {
        elements.push(
          <h3 key={idx} className="mt-2.5 mb-1 text-sm font-bold text-indigo-300">
            {line.replace("## ", "")}
          </h3>
        );
        return;
      }

      // Bullet points
      if (line.trim().startsWith("- ") || line.trim().startsWith("* ")) {
        const bulletText = line.trim().replace(/^[-*]\s+/, "");
        elements.push(
          <li key={idx} className="ml-4 list-disc text-slate-200 my-0.5 leading-relaxed">
            {renderInlineMarkdown(bulletText)}
          </li>
        );
        return;
      }

      // Empty line
      if (!line.trim()) {
        elements.push(<div key={idx} className="h-1.5" />);
        return;
      }

      // Normal paragraph
      elements.push(
        <p key={idx} className="text-slate-200 leading-relaxed my-0.5">
          {renderInlineMarkdown(line)}
        </p>
      );
    });

    if (inCodeBlock && codeBlockLines.length > 0) {
      elements.push(
        <div
          key="code-unfinished"
          className="my-2 overflow-x-auto rounded-lg border border-slate-800 bg-slate-950 p-3 font-mono text-[11px] text-emerald-400"
        >
          <pre className="whitespace-pre-wrap">{codeBlockLines.join("\n")}</pre>
        </div>
      );
    }

    return elements;
  };

  const renderInlineMarkdown = (text: string): React.ReactNode => {
    // Parse bold **text** and inline code `code`
    const parts = text.split(/(\*\*.*?\*\*|`.*?`)/g);
    return parts.map((part, i) => {
      if (part.startsWith("**") && part.endsWith("**")) {
        return (
          <strong key={i} className="font-semibold text-slate-100">
            {part.slice(2, -2)}
          </strong>
        );
      }
      if (part.startsWith("`") && part.endsWith("`")) {
        return (
          <code
            key={i}
            className="rounded bg-slate-800/80 px-1 py-0.5 text-[11px] font-mono text-indigo-300 border border-slate-700/50"
          >
            {part.slice(1, -1)}
          </code>
        );
      }
      return part;
    });
  };

  return (
    <div className="text-xs text-slate-200 selection:bg-indigo-500/30">
      {renderFormattedText(content)}
      {isStreaming && (
        <span className="inline-block h-3.5 w-1.5 ml-0.5 align-middle bg-indigo-400 animate-pulse rounded-sm" />
      )}
    </div>
  );
};
