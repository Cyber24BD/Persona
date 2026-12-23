export interface HighlightPart {
  text: string;
  match: boolean;
}

const HISTORY_KEY = "persona:search-history";
const HISTORY_LIMIT = 8;

/** Split a query into unique lowercase search terms (letters, digits, underscore). */
export function queryTerms(query: string): string[] {
  const matches = query.toLowerCase().match(/[\p{L}\p{N}_]+/gu);
  if (!matches) return [];
  const out: string[] = [];
  const seen = new Set<string>();
  for (const term of matches) {
    if (!term || seen.has(term)) continue;
    seen.add(term);
    out.push(term);
  }
  return out;
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** Split text into plain parts with matched query terms flagged for safe span rendering. */
export function highlightParts(text: string, terms: string[]): HighlightPart[] {
  if (!text) return [];
  const cleaned = terms.filter((term) => term.length > 0);
  if (cleaned.length === 0) return [{ text, match: false }];
  const pattern = new RegExp(`(${cleaned.map(escapeRegExp).join("|")})`, "gi");
  const parts: HighlightPart[] = [];
  let last = 0;
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(text)) !== null) {
    if (match.index > last) parts.push({ text: text.slice(last, match.index), match: false });
    parts.push({ text: match[0], match: true });
    last = match.index + match[0].length;
    if (match[0].length === 0) pattern.lastIndex++;
  }
  if (last < text.length) parts.push({ text: text.slice(last), match: false });
  return parts;
}

function cleanHistory(raw: unknown): string[] {
  if (!Array.isArray(raw)) return [];
  const out: string[] = [];
  for (const value of raw) {
    if (typeof value !== "string") continue;
    const clean = value.trim();
    if (!clean || clean.length > 200) continue;
    if (out.some((item) => item.toLowerCase() === clean.toLowerCase())) continue;
    out.push(clean);
    if (out.length >= HISTORY_LIMIT) break;
  }
  return out;
}

export function loadSearchHistory(): string[] {
  try {
    if (typeof localStorage === "undefined") return [];
    const raw = localStorage.getItem(HISTORY_KEY);
    if (!raw) return [];
    return cleanHistory(JSON.parse(raw));
  } catch {
    return [];
  }
}

function saveHistory(items: string[]) {
  try {
    if (typeof localStorage === "undefined") return;
    localStorage.setItem(HISTORY_KEY, JSON.stringify(items));
  } catch {
    // ignore storage failures
  }
}

export function rememberSearch(items: string[], query: string): string[] {
  const clean = query.trim();
  if (!clean || clean.length > 200) return items;
  const next = [clean, ...items.filter((item) => item.toLowerCase() !== clean.toLowerCase())].slice(0, HISTORY_LIMIT);
  saveHistory(next);
  return next;
}

export function clearSearchHistory(): string[] {
  try {
    if (typeof localStorage !== "undefined") localStorage.removeItem(HISTORY_KEY);
  } catch {
    // ignore storage failures
  }
  return [];
}
