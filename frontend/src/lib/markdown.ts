import { marked } from "marked";
import DOMPurify from "dompurify";

function escapeLabel(text: string): string {
  return text.replace(/([\\`*_{}\[\]()#+\-.!|>~])/g, "\\$1");
}

// replaceWikiLinks swaps [[Target]] for markdown links inside one line of
// prose, leaving inline code spans untouched.
function replaceWikiLinks(text: string): string {
  let out = "";
  let i = 0;
  while (i < text.length) {
    if (text[i] === "`") {
      let ticks = 0;
      while (text[i + ticks] === "`") ticks++;
      const fence = "`".repeat(ticks);
      const end = text.indexOf(fence, i + ticks);
      if (end !== -1) {
        out += text.slice(i, end + ticks);
        i = end + ticks;
        continue;
      }
      out += text.slice(i, i + ticks);
      i += ticks;
      continue;
    }
    if (text[i] === "[" && text[i + 1] === "[") {
      const end = text.indexOf("]]", i + 2);
      if (end !== -1) {
        const raw = text.slice(i + 2, end);
        const target = raw.trim();
        if (target && !raw.includes("\n") && !raw.includes("[") && !raw.includes("]")) {
          out += `[${escapeLabel(target)}](#wiki:${encodeURIComponent(target)})`;
          i = end + 2;
          continue;
        }
      }
    }
    out += text[i];
    i++;
  }
  return out;
}

// preprocessWiki turns [[Wiki links]] into links outside fenced code blocks.
export function preprocessWikiLinks(md: string): string {
  const lines = md.replace(/\r\n?/g, "\n").split("\n");
  let fence = "";
  const out: string[] = [];
  for (const line of lines) {
    const trimmed = line.trimStart();
    const m = trimmed.match(/^(`{3,}|~{3,})/);
    if (m) {
      const marker = m[1][0].repeat(m[1].length);
      if (!fence) {
        fence = marker;
        out.push(line);
        continue;
      }
      if (trimmed.startsWith(fence)) {
        fence = "";
        out.push(line);
        continue;
      }
    }
    if (fence) {
      out.push(line);
      continue;
    }
    out.push(replaceWikiLinks(line));
  }
  return out.join("\n");
}

// renderMarkdown converts Markdown with wiki links to sanitized HTML.
export function renderMarkdown(md: string): string {
  const source = preprocessWikiLinks(md ?? "");
  let html = "";
  try {
    html = marked.parse(source, { async: false, gfm: true, breaks: true }) as string;
  } catch {
    html = "";
  }
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ["style", "script", "iframe", "object", "embed", "form", "button", "textarea", "select"],
  });
}
