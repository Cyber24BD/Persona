import { renderMarkdown } from "./markdown";

// Markdown <-> rich editor DOM helpers. Notes are still stored as Markdown,
// but the editor shows real headings, lists, quotes and formatted text instead
// of raw Markdown syntax.

const BLOCK_TAGS = new Set([
  "ADDRESS",
  "ARTICLE",
  "ASIDE",
  "BLOCKQUOTE",
  "DIV",
  "DL",
  "FIGCAPTION",
  "FIGURE",
  "FOOTER",
  "H1",
  "H2",
  "H3",
  "H4",
  "H5",
  "H6",
  "HEADER",
  "HR",
  "LI",
  "MAIN",
  "NAV",
  "OL",
  "P",
  "PRE",
  "SECTION",
  "TABLE",
  "UL",
]);

function isBlockElement(node: Node): node is HTMLElement {
  return node.nodeType === Node.ELEMENT_NODE && BLOCK_TAGS.has((node as HTMLElement).tagName);
}

function escapeInlineText(text: string): string {
  return text
    .replace(/\u00a0/g, " ")
    .replace(/\\/g, "\\\\")
    .replace(/`/g, "\\`")
    .replace(/\*/g, "\\*")
    .replace(/_/g, "\\_")
    .replace(/\[/g, "\\[")
    .replace(/\]/g, "\\]")
    .replace(/</g, "\\<")
    .replace(/>/g, "\\>")
    .replace(/~/g, "\\~");
}

// protectLineStarts escapes Markdown block syntax at the start of a plain text
// line so typing "# hello" or "- item" stays literal text until the toolbar
// turns it into a heading or list.
function protectLineStarts(text: string): string {
  return text
    .split("\n")
    .map((line) =>
      line
        .replace(/^(\s*)(#{1,6})(?=\s)/, (_, ws: string, marks: string) => ws + marks.split("").map(() => "\\#").join(""))
        .replace(/^(\s*)(>)(?=\s|$)/, "$1\\$2")
        .replace(/^(\s*)([-+])(?=\s)/, "$1\\$2")
        .replace(/^(\s*)(\d+)\.(?=\s)/, "$1$2\\."),
    )
    .join("\n");
}

function wrapEmphasis(inner: string, marker: string): string {
  if (!inner) return "";
  const match = inner.match(/^(\s*)([\s\S]*?)(\s*)$/);
  if (!match || !match[2]) return inner;
  return `${match[1]}${marker}${match[2]}${marker}${match[3]}`;
}

function serializeInlineCode(node: Node): string {
  const text = node.textContent ?? "";
  if (!text) return "";
  const runs = text.match(/`+/g) ?? [];
  const length = runs.length ? Math.max(...runs.map((run) => run.length)) + 1 : 1;
  const fence = "`".repeat(length);
  const pad = text.startsWith("`") || text.endsWith("`") ? " " : "";
  return `${fence}${pad}${text}${pad}${fence}`;
}

function decodeWikiTitle(href: string): string {
  try {
    return decodeURIComponent(href.slice("#wiki:".length));
  } catch {
    return href.slice("#wiki:".length);
  }
}

function serializeInlineNode(node: Node): string {
  if (node.nodeType === Node.TEXT_NODE) {
    return escapeInlineText(node.textContent ?? "");
  }
  if (node.nodeType !== Node.ELEMENT_NODE) return "";
  const el = node as HTMLElement;
  const tag = el.tagName;
  switch (tag) {
    case "BR":
      return "\n";
    case "STRONG":
    case "B":
      return wrapEmphasis(serializeInlineChildren(el), "**");
    case "EM":
    case "I":
      return wrapEmphasis(serializeInlineChildren(el), "*");
    case "CODE":
      return serializeInlineCode(el);
    case "DEL":
    case "S":
    case "STRIKE": {
      const inner = serializeInlineChildren(el);
      return inner.trim() ? `~~${inner}~~` : inner;
    }
    case "A": {
      const href = el.getAttribute("href") ?? "";
      const label = serializeInlineChildren(el);
      if (href.startsWith("#wiki:")) return `[[${decodeWikiTitle(href)}]]`;
      if (!href) return label;
      const target = href.replace(/\(/g, "%28").replace(/\)/g, "%29").replace(/\s/g, "%20");
      return `[${label || target}](${target})`;
    }
    case "IMG": {
      const src = el.getAttribute("src") ?? "";
      if (!src) return "";
      const alt = (el.getAttribute("alt") ?? "").replace(/[[\]]/g, "");
      const escaped = src.replace(/\(/g, "%28").replace(/\)/g, "%29");
      return `![${alt}](${escaped})`;
    }
    case "INPUT":
      return "";
    case "FIGURE":
      if (el.classList.contains("media-embed")) return serializeMediaFigure(el);
      return serializeInlineChildren(el);
    case "VIDEO": {
      const src = el.getAttribute("src") ?? "";
      return src ? `@[video](<${src}>)` : "";
    }
    default: {
      // execCommand can wrap text in spans/fonts when styleWithCSS slips in.
      const style = el.getAttribute("style") ?? "";
      const inner = serializeInlineChildren(el);
      if (tag === "SPAN" || tag === "FONT") {
        if (/font-weight\s*:\s*(bold|[6-9]00)/i.test(style)) return wrapEmphasis(inner, "**");
        if (/font-style\s*:\s*italic/i.test(style)) return wrapEmphasis(inner, "*");
      }
      return inner;
    }
  }
}

function serializeInlineChildren(node: Node): string {
  let out = "";
  node.childNodes.forEach((child) => {
    out += serializeInlineNode(child);
  });
  return out;
}

function serializeMediaFigure(el: HTMLElement): string {
  const raw = (el.getAttribute("data-md-raw-source") || el.getAttribute("data-md-source") || "").trim();
  const src =
    raw ||
    el.querySelector("iframe")?.getAttribute("src") ||
    el.querySelector("video")?.getAttribute("src") ||
    "";
  if (!src) return "";
  const caption = (
    el.getAttribute("data-md-caption") ||
    el.querySelector("figcaption")?.textContent ||
    ""
  )
    .trim()
    .replace(/"/g, "'");
  if (/^https?:\/\//i.test(src)) {
    return caption ? `@[video](<${src}> "${caption}")` : `@[video](<${src}>)`;
  }
  return caption ? `@[video](<${src}> "${caption}")` : `@[video](<${src}>)`;
}

function serializeList(list: HTMLElement, depth: number): string {
  const ordered = list.tagName === "OL";
  let number = Number(list.getAttribute("start") || "1") || 1;
  const lines: string[] = [];
  for (const child of Array.from(list.children)) {
    if (child.tagName !== "LI") continue;
    const li = child as HTMLLIElement;
    const checkbox =
      (li.querySelector(':scope > input[type="checkbox"]') as HTMLInputElement | null) ??
      (li.querySelector('input[type="checkbox"]') as HTMLInputElement | null);
    const isTask = checkbox != null || li.dataset.task === "true";
    const checked = checkbox ? checkbox.checked : li.dataset.checked === "true";
    let prefix = ordered ? `${number++}. ` : "- ";
    if (isTask) prefix = checkbox && checked ? "- [x] " : "- [ ] ";

    let content = "";
    for (const node of Array.from(li.childNodes)) {
      if (node instanceof HTMLElement && (node.tagName === "UL" || node.tagName === "OL")) continue;
      if (node instanceof HTMLInputElement && node.type === "checkbox") continue;
      content += serializeInlineNode(node);
    }
    content = protectLineStarts(content.trim());
    lines.push(`${"  ".repeat(depth)}${prefix}${content}`);
    for (const nested of Array.from(li.children)) {
      if (nested.tagName === "UL" || nested.tagName === "OL") {
        const nestedList = serializeList(nested as HTMLElement, depth + 1).replace(/\n$/, "");
        if (nestedList) lines.push(nestedList);
      }
    }
  }
  return lines.join("\n") + (lines.length ? "\n" : "");
}

function serializeTable(table: HTMLElement): string {
  const rows = Array.from(table.querySelectorAll("tr"));
  if (rows.length === 0) return "";
  const cells = rows.map((row) =>
    Array.from(row.children)
      .filter((cell) => cell.tagName === "TD" || cell.tagName === "TH")
      .map((cell) =>
        serializeInlineChildren(cell)
          .replace(/\s*\n+\s*/g, "<br>")
          .replace(/\|/g, "\\|")
          .trim(),
      ),
  );
  const columns = Math.max(...cells.map((row) => row.length));
  if (columns === 0) return "";
  const pad = (row: string[]) => {
    const next = row.slice();
    while (next.length < columns) next.push("");
    return next;
  };
  const lines = [`| ${pad(cells[0]).join(" | ")} |`, `| ${Array(columns).fill("---").join(" | ")} |`];
  for (const row of cells.slice(1)) lines.push(`| ${pad(row).join(" | ")} |`);
  return lines.join("\n");
}

function serializeCodeBlock(pre: HTMLElement): string {
  const code = pre.querySelector(":scope > code") ?? pre;
  const language = (code.getAttribute("class") || pre.getAttribute("class") || "").match(/language-([\w+-]+)/)?.[1] ?? "";
  const text = (code.textContent ?? "").replace(/\n$/, "");
  const backtickRuns = text.match(/`+/g) ?? [];
  const fence = "`".repeat(Math.max(3, ...backtickRuns.map((run) => run.length + 1)));
  return `${fence}${language}\n${text}\n${fence}`;
}

function serializeBlock(el: HTMLElement): string {
  const tag = el.tagName;
  if (/^H[1-6]$/.test(tag)) {
    const level = Number(tag[1]);
    const text = serializeInlineChildren(el).trim();
    return text ? `${"#".repeat(level)} ${protectLineStarts(text)}` : "";
  }
  if (tag === "P" || tag === "DIV" || tag === "SECTION" || tag === "ARTICLE" || tag === "HEADER" || tag === "FOOTER") {
    const childBlocks = Array.from(el.childNodes).filter(isBlockElement);
    if (childBlocks.length > 0) {
      return serializeBlocks(el);
    }
    const text = serializeInlineChildren(el).replace(/^\n+|\n+$/g, "");
    return text ? protectLineStarts(text) : "";
  }
  if (tag === "UL" || tag === "OL") {
    return serializeList(el, 0).replace(/\n$/, "");
  }
  if (tag === "BLOCKQUOTE") {
    const inner = serializeBlocks(el);
    if (!inner) return "";
    return inner
      .split("\n")
      .map((line) => (line ? `> ${line}` : ">"))
      .join("\n");
  }
  if (tag === "PRE") return serializeCodeBlock(el);
  if (tag === "HR") return "---";
  if (tag === "TABLE") return serializeTable(el);
  if (tag === "FIGURE") {
    if (el.classList.contains("media-embed")) return serializeMediaFigure(el);
    return serializeBlocks(el);
  }
  if (tag === "IMG") return serializeInlineNode(el);
  return serializeInlineChildren(el);
}

function serializeBlocks(container: Node): string {
  const blocks: string[] = [];
  let inlineRun = "";
  const flushInline = () => {
    const text = protectLineStarts(inlineRun.replace(/^\n+|\n+$/g, ""));
    if (text.trim()) blocks.push(text);
    inlineRun = "";
  };
  container.childNodes.forEach((child) => {
    if (isBlockElement(child)) {
      flushInline();
      const block = serializeBlock(child);
      if (block) blocks.push(block);
    } else if (child.nodeType === Node.TEXT_NODE) {
      if ((child.textContent ?? "").trim() || inlineRun.length) inlineRun += serializeInlineNode(child);
    } else {
      inlineRun += serializeInlineNode(child);
    }
  });
  flushInline();
  return blocks.join("\n\n");
}

// markdownToEditorHtml renders Markdown into sanitized HTML for the
// contenteditable editor and makes task checkboxes interactive.
export function markdownToEditorHtml(md: string): string {
  if (!md || !md.trim()) return "";
  const html = renderMarkdown(md);
  const template = document.createElement("template");
  template.innerHTML = html;
  template.content.querySelectorAll('input[type="checkbox"]').forEach((node) => {
    const input = node as HTMLInputElement;
    input.removeAttribute("disabled");
    input.setAttribute("contenteditable", "false");
    input.classList.add("md-task-checkbox");
    input.closest("li")?.classList.add("task-list-item");
  });
  return template.innerHTML;
}

// editorHtmlToMarkdown converts the edited rich DOM back to the Markdown
// stored by the notes module.
export function editorHtmlToMarkdown(root: HTMLElement): string {
  const md = serializeBlocks(root);
  return md.replace(/[ \t]+\n/g, "\n").trim();
}
