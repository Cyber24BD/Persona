import { marked } from "marked";
import DOMPurify from "dompurify";

function escapeLabel(text: string): string {
  return text.replace(/([\\`*_{}\[\]()#+\-.!|>~])/g, "\\$1");
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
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

interface VideoEmbed {
  kind: "iframe" | "video";
  src: string;
}

function parseVideoUrl(raw: string): VideoEmbed | null {
  const clean = raw.trim().replace(/^<|>$/g, "");
  if (!clean) return null;
  let url: URL;
  try {
    url = new URL(clean);
  } catch {
    return null;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return null;
  const host = url.hostname.toLowerCase().replace(/^www\./, "");

  if (host === "youtu.be") {
    const id = url.pathname.split("/").filter(Boolean)[0] ?? "";
    if (/^[A-Za-z0-9_-]{6,20}$/.test(id)) {
      return { kind: "iframe", src: `https://www.youtube-nocookie.com/embed/${id}` };
    }
    return null;
  }

  if (host === "youtube.com" || host === "m.youtube.com" || host === "music.youtube.com" || host === "youtube-nocookie.com") {
    let id = "";
    if (url.pathname === "/watch") {
      id = url.searchParams.get("v") ?? "";
    } else {
      const parts = url.pathname.split("/").filter(Boolean);
      if (parts[0] === "embed" || parts[0] === "shorts" || parts[0] === "live") {
        id = parts[1] ?? "";
      }
    }
    if (/^[A-Za-z0-9_-]{6,20}$/.test(id)) {
      return { kind: "iframe", src: `https://www.youtube-nocookie.com/embed/${id}` };
    }
    return null;
  }

  if (host === "vimeo.com" || host === "player.vimeo.com") {
    const parts = url.pathname.split("/").filter(Boolean);
    const id = parts[0] === "video" ? (parts[1] ?? "") : (parts.find((p) => /^\d+$/.test(p)) ?? "");
    if (/^\d+$/.test(id)) {
      return { kind: "iframe", src: `https://player.vimeo.com/video/${id}` };
    }
    return null;
  }

  if (host === "loom.com") {
    const parts = url.pathname.split("/").filter(Boolean);
    const id = parts[0] === "share" || parts[0] === "embed" ? (parts[1] ?? "") : "";
    if (/^[A-Za-z0-9]+$/.test(id)) {
      return { kind: "iframe", src: `https://www.loom.com/embed/${id}` };
    }
    return null;
  }

  if (/\.(mp4|m4v|webm|ogv|ogg|mov)$/i.test(url.pathname)) {
    return { kind: "video", src: url.href };
  }
  return null;
}

export function isSupportedVideoUrl(raw: string): boolean {
  return parseVideoUrl(raw) != null;
}

function videoEmbedHtml(rawUrl: string, caption = ""): string {
  const embed = parseVideoUrl(rawUrl);
  if (!embed) return "";
  const captionText = caption.trim();
  const title = captionText || "Embedded video";
  const cap = captionText ? `<figcaption>${escapeHtml(captionText)}</figcaption>` : "";
  const data = ` data-md-source="${escapeHtml(embed.src)}" data-md-raw-source="${escapeHtml(rawUrl.trim().replace(/^<|>$/g, ""))}" data-md-caption="${escapeHtml(captionText)}"`;
  if (embed.kind === "video") {
    return `<figure class="media-embed video-embed"${data}><video controls preload="metadata" src="${escapeHtml(embed.src)}"></video>${cap}</figure>`;
  }
  return `<figure class="media-embed video-embed"${data}><iframe src="${escapeHtml(embed.src)}" title="${escapeHtml(title)}" sandbox="allow-scripts allow-same-origin allow-presentation allow-popups" referrerpolicy="strict-origin-when-cross-origin" loading="lazy" allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; web-share" allowfullscreen></iframe>${cap}</figure>`;
}

const VIDEO_DIRECTIVE_RE = /^@\[(?:video|embed)\]\(\s*(<[^>\n]+>|[^\s)]+)(?:\s+["']([^"'\n]*)["'])?\s*\)\s*$/i;
const BARE_VIDEO_URL_RE = /^<?(https?:\/\/[^\s<>]+)>?\s*$/i;

export function preprocessVideoEmbeds(md: string): string {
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
    const trimmedLine = line.trim();
    let html = "";
    const directive = trimmedLine.match(VIDEO_DIRECTIVE_RE);
    if (directive) {
      html = videoEmbedHtml(directive[1], directive[2] ?? "");
    } else {
      const bare = trimmedLine.match(BARE_VIDEO_URL_RE);
      if (bare) html = videoEmbedHtml(bare[1]);
    }
    if (html) {
      if (out.length > 0 && out[out.length - 1].trim() !== "") out.push("");
      out.push(html);
      out.push("");
    } else {
      out.push(line);
    }
  }
  return out.join("\n");
}

function isAllowedIframeSrc(src: string): boolean {
  try {
    const u = new URL(src);
    if (u.protocol !== "https:") return false;
    const host = u.hostname.toLowerCase();
    if (host === "www.youtube-nocookie.com" || host === "www.youtube.com") return u.pathname.startsWith("/embed/");
    if (host === "player.vimeo.com") return u.pathname.startsWith("/video/");
    if (host === "www.loom.com") return u.pathname.startsWith("/embed/");
  } catch {
    return false;
  }
  return false;
}

let purifyHooksInstalled = false;
function ensurePurifyHooks() {
  if (purifyHooksInstalled) return;
  purifyHooksInstalled = true;
  DOMPurify.addHook("afterSanitizeElements", (node) => {
    if (node.nodeName === "IFRAME") {
      const src = (node as Element).getAttribute("src") ?? "";
      if (!isAllowedIframeSrc(src)) node.parentNode?.removeChild(node);
    }
  });
}

// renderMarkdown converts Markdown with wiki links and video embeds to sanitized HTML.
export function renderMarkdown(md: string): string {
  ensurePurifyHooks();
  const source = preprocessVideoEmbeds(preprocessWikiLinks(md ?? ""));
  let html = "";
  try {
    html = marked.parse(source, { async: false, gfm: true, breaks: true }) as string;
  } catch {
    html = "";
  }
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ["style", "script", "object", "embed", "form", "button", "textarea", "select"],
    FORBID_ATTR: ["srcdoc"],
    ADD_TAGS: ["iframe", "video", "source"],
    ADD_ATTR: ["sandbox", "allowfullscreen", "allow", "controls", "preload", "poster", "playsinline", "loading", "frameborder", "referrerpolicy"],
    ADD_DATA_URI_TAGS: ["img"],
  });
}
