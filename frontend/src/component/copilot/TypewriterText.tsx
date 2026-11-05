import React from "react";

interface Props {
  content: string;
  isStreaming?: boolean;
}

export const TypewriterText: React.FC<Props> = ({ content, isStreaming }) => {
  // Normalize collapsed Markdown/ASCII tables and joined lines for the narrow chat drawer.
  const normalizeContent = (raw: string): string => {
    if (!raw) return "";
    let text = raw.replace(/\r\n?/g, "\n");
    // If text preceding a table header is joined on the same line, split with newlines
    text = text.replace(/([^\n|])\s*(\|[ \t]*[^|\n]+[ \t]*\|)/g, "$1\n\n$2");
    // Put collapsed ASCII borders on their own lines before parsing the table.
    text = text.replace(/([^\n])\s*(\+[-=+|]{2,}\+)/g, "$1\n$2\n");
    text = text.replace(/(\+[-=+|]{2,}\+)\s*(?=[|+])/g, "$1\n");
    // If multiple markdown table rows were collapsed onto one line.
    text = text.replace(/\|[ \t]*\|/g, "|\n|");
    return text;
  };

  const isAsciiTableBorder = (l: string): boolean => /^\+[-=+|]+\+$/.test(l);

  const isTableLine = (l: string): boolean => {
    const trimmed = l.trim();
    return (trimmed.startsWith("|") && trimmed.includes("|")) || isAsciiTableBorder(trimmed);
  };

  const isSeparatorLine = (l: string): boolean => {
    const trimmed = l.trim();
    return (trimmed.startsWith("|") && /^\|[\s\-:+|]+\|$/.test(trimmed)) || isAsciiTableBorder(trimmed);
  };

  const parseTableRow = (l: string): string[] => {
    let s = l.trim();
    if (s.startsWith("|")) s = s.slice(1);
    if (s.endsWith("|")) s = s.slice(0, -1);
    return s.split("|").map((cell) => cell.trim());
  };

  // Format Markdown while keeping structured content readable in the chat drawer.
  const renderFormattedText = (text: string) => {
    const normalized = normalizeContent(text);
    const lines = normalized.split("\n");
    let inCodeBlock = false;
    let codeBlockLang = "";
    let codeBlockLines: string[] = [];
    let inTable = false;
    let tableLines: string[] = [];
    const elements: React.ReactNode[] = [];

    const flushTable = (key: string | number) => {
      if (tableLines.length === 0) return;

      const rows = tableLines
        .filter((line) => !isSeparatorLine(line))
        .map(parseTableRow)
        .filter((row) => row.some((cell) => cell !== ""));
      const headerRow = rows.length > 1 ? rows[0] : [];
      const bodyRows = rows.length > 1 ? rows.slice(1) : rows;

      elements.push(
        <div
          key={`table-${key}`}
          className="my-3 min-w-0 max-w-full divide-y divide-white/10 rounded-xl bg-black/10"
        >
          {bodyRows.map((row, ri) => {
            const hasLabelValuePair = row.length > 1;
            const label = hasLabelValuePair ? row[0] || "รายละเอียด" : "รายละเอียด";
            const values = (hasLabelValuePair ? row.slice(1) : row).filter((cell) => cell !== "");

            return (
              <div
                key={`row-${ri}`}
                className="min-w-0 px-3 py-2"
              >
                <div className="break-words text-[10.5px] font-semibold text-indigo-200 [overflow-wrap:anywhere]">
                  {renderInlineMarkdown(label)}
                </div>
                <div className="mt-1 min-w-0 space-y-1 text-[12.5px] leading-relaxed text-slate-100 [overflow-wrap:anywhere]">
                  {values.map((value, ci) => {
                    const columnLabel = headerRow[ci + 1];
                    return (
                      <div key={`value-${ci}`} className="min-w-0 break-words [overflow-wrap:anywhere]">
                        {columnLabel && !/^(ค่า|value|รายละเอียด|details?)$/i.test(columnLabel) && (
                          <span className="mr-1 text-slate-400">{renderInlineMarkdown(columnLabel)}:</span>
                        )}
                        {renderInlineMarkdown(value)}
                      </div>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>
      );

      tableLines = [];
      inTable = false;
    };

    lines.forEach((line, idx) => {
      // Check for code block fences
      if (line.trim().startsWith("```")) {
        if (inTable) flushTable(idx);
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

      // Markdown and ASCII table lines
      if (isTableLine(line)) {
        inTable = true;
        tableLines.push(line);
        return;
      }

      // If we were accumulating table lines and now reached non-table line, flush table
      if (inTable) {
        flushTable(idx);
      }

      // Headings
      if (line.startsWith("### ")) {
        elements.push(
          <h4 key={idx} className="mt-3 mb-1.5 text-sm font-bold text-white tracking-wide">
            {renderInlineMarkdown(line.replace("### ", ""))}
          </h4>
        );
        return;
      }
      if (line.startsWith("## ")) {
        elements.push(
          <h3 key={idx} className="mt-3.5 mb-2 text-base font-bold text-indigo-300 tracking-wide">
            {renderInlineMarkdown(line.replace("## ", ""))}
          </h3>
        );
        return;
      }
      if (line.startsWith("# ")) {
        elements.push(
          <h2 key={idx} className="mt-4 mb-2 text-lg font-bold text-white tracking-wide">
            {renderInlineMarkdown(line.replace("# ", ""))}
          </h2>
        );
        return;
      }

      // Blockquote
      if (line.trim().startsWith("> ")) {
        elements.push(
          <blockquote
            key={idx}
            className="my-2 border-l-2 border-indigo-400 pl-3 italic text-slate-300 text-[13px]"
          >
            {renderInlineMarkdown(line.trim().replace(/^>\s*/, ""))}
          </blockquote>
        );
        return;
      }

      // Numbered lists
      if (/^\d+\.\s+/.test(line.trim())) {
        const itemText = line.trim().replace(/^\d+\.\s+/, "");
        elements.push(
          <li key={idx} className="ml-5 list-decimal text-slate-100 my-1 leading-relaxed pl-0.5">
            {renderInlineMarkdown(itemText)}
          </li>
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

    if (inTable) {
      flushTable("end");
    }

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
    <div className="w-full min-w-0 max-w-full break-words text-[13.5px] text-slate-100 selection:bg-indigo-500/40 selection:text-white leading-[1.7] [overflow-wrap:anywhere]">
      {renderFormattedText(content)}
      {isStreaming && (
        <span className="inline-block h-4 w-2 ml-1 align-middle bg-indigo-400 animate-pulse rounded-sm" />
      )}
    </div>
  );
};
