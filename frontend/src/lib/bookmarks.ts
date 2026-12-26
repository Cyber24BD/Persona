import type { Bookmark, Collection } from "../../bindings/persona/internal/modules/bookmarks/models";
import type { IconComponent } from "./nav";
import {
  Bookmark as BookmarkIcon,
  BookOpen,
  Briefcase,
  Code,
  FileText,
  FlaskConical,
  Folder,
  Globe,
  GraduationCap,
  Headphones,
  Heart,
  Image as ImageIcon,
  Lightbulb,
  Music,
  Newspaper,
  Palette,
  ShoppingBag,
  Star,
  Video,
} from "lucide-svelte";

export const bookmarkColors = [
  "#4f46e5",
  "#0f7a7a",
  "#157f52",
  "#a35f05",
  "#b83a6b",
  "#6d3fc0",
  "#2856b8",
  "#64748b",
];

export const highlightColors = [
  { value: "#fbf0dc", label: "Amber" },
  { value: "#fbe7ef", label: "Rose" },
  { value: "#e0f3f3", label: "Teal" },
  { value: "#e3f3ea", label: "Green" },
  { value: "#eceafb", label: "Indigo" },
  { value: "#efe8fb", label: "Violet" },
];

export const collectionIcons: { value: string; label: string; icon: IconComponent }[] = [
  { value: "folder", label: "Folder", icon: Folder },
  { value: "bookmark", label: "Bookmark", icon: BookmarkIcon },
  { value: "book-open", label: "Reading", icon: BookOpen },
  { value: "star", label: "Star", icon: Star },
  { value: "code", label: "Code", icon: Code },
  { value: "video", label: "Video", icon: Video },
  { value: "briefcase", label: "Work", icon: Briefcase },
  { value: "graduation-cap", label: "Learning", icon: GraduationCap },
  { value: "lightbulb", label: "Ideas", icon: Lightbulb },
  { value: "newspaper", label: "News", icon: Newspaper },
  { value: "music", label: "Music", icon: Music },
  { value: "shopping-bag", label: "Shopping", icon: ShoppingBag },
  { value: "globe", label: "Web", icon: Globe },
  { value: "heart", label: "Favorites", icon: Heart },
  { value: "flask", label: "Research", icon: FlaskConical },
  { value: "palette", label: "Design", icon: Palette },
];

export const contentTypeOptions: { value: string; label: string; icon: IconComponent }[] = [
  { value: "article", label: "Article", icon: FileText },
  { value: "video", label: "Video", icon: Video },
  { value: "code", label: "Code", icon: Code },
  { value: "document", label: "Document", icon: FileText },
  { value: "image", label: "Image", icon: ImageIcon },
  { value: "social", label: "Social", icon: Globe },
  { value: "product", label: "Product", icon: ShoppingBag },
  { value: "audio", label: "Audio", icon: Headphones },
  { value: "other", label: "Other", icon: Globe },
];

export function contentTypeMeta(type: string): { value: string; label: string; icon: IconComponent } {
  return contentTypeOptions.find((t) => t.value === type) ?? contentTypeOptions[0];
}

export function collectionIcon(name: string): IconComponent {
  return collectionIcons.find((i) => i.value === name)?.icon ?? Folder;
}

export interface CollectionNode {
  collection: Collection;
  depth: number;
  path: string;
  children: CollectionNode[];
}

export interface FlatCollectionOption {
  collection: Collection;
  depth: number;
  path: string;
}

function sortCollections(list: Collection[]): Collection[] {
  return [...list].sort((a, b) => a.position - b.position || a.name.localeCompare(b.name));
}

// buildCollectionTree returns root collection nodes with nested children,
// treating missing/orphaned parents as roots and guarding against cycles.
export function buildCollectionTree(list: Collection[]): CollectionNode[] {
  const byID = new Map<number, Collection>();
  for (const c of list) byID.set(c.id, c);
  const children = new Map<number, Collection[]>();
  const roots: Collection[] = [];
  for (const c of list) {
    if (c.parentId > 0 && c.parentId !== c.id && byID.has(c.parentId)) {
      const arr = children.get(c.parentId) ?? [];
      arr.push(c);
      children.set(c.parentId, arr);
    } else {
      roots.push(c);
    }
  }
  const visited = new Set<number>();
  const walk = (collection: Collection, depth: number, parentPath: string): CollectionNode | null => {
    if (visited.has(collection.id)) return null;
    visited.add(collection.id);
    const path = parentPath ? `${parentPath} / ${collection.name}` : collection.name;
    const kids = sortCollections(children.get(collection.id) ?? [])
      .map((child) => walk(child, depth + 1, path))
      .filter((n): n is CollectionNode => n != null);
    return { collection, depth, path, children: kids };
  };
  const out: CollectionNode[] = [];
  for (const c of sortCollections(roots)) {
    const node = walk(c, 0, "");
    if (node) out.push(node);
  }
  // Include any collections trapped in an unreachable cycle as roots so they
  // are never hidden from the UI.
  for (const c of sortCollections(list)) {
    if (!visited.has(c.id)) {
      const node = walk(c, 0, "");
      if (node) out.push(node);
    }
  }
  return out;
}

export function flattenCollectionTree(list: Collection[]): FlatCollectionOption[] {
  const out: FlatCollectionOption[] = [];
  const walk = (nodes: CollectionNode[]) => {
    for (const node of nodes) {
      out.push({ collection: node.collection, depth: node.depth, path: node.path });
      walk(node.children);
    }
  };
  walk(buildCollectionTree(list));
  return out;
}

export function collectionPathLabel(list: Collection[], id: number | null | undefined): string {
  if (!id) return "";
  return flattenCollectionTree(list).find((opt) => opt.collection.id === id)?.path ?? "Collection";
}

export function descendantCollectionIds(list: Collection[], id: number): Set<number> {
  const children = new Map<number, number[]>();
  for (const c of list) {
    if (c.parentId > 0 && c.parentId !== c.id) {
      const arr = children.get(c.parentId) ?? [];
      arr.push(c.id);
      children.set(c.parentId, arr);
    }
  }
  const out = new Set<number>();
  const queue = [...(children.get(id) ?? [])];
  while (queue.length > 0) {
    const current = queue.shift()!;
    if (current === id || out.has(current)) continue;
    out.add(current);
    queue.push(...(children.get(current) ?? []));
  }
  return out;
}

export function bookmarkTitle(b: Pick<Bookmark, "title" | "domain" | "url">): string {
  const title = (b.title ?? "").trim();
  if (title) return title;
  const domain = (b.domain ?? "").trim();
  if (domain) return domain;
  return (b.url ?? "").trim() || "Untitled link";
}

export function bookmarkStatusMeta(status: string): { label: string; chip: string } {
  switch (status) {
    case "reading":
      return { label: "Reading", chip: "chip-accent" };
    case "read":
      return { label: "Read", chip: "chip-ok" };
    case "archived":
      return { label: "Archived", chip: "chip-neutral" };
    default:
      return { label: "Unread", chip: "chip-warn" };
  }
}

export function bookmarkStatusDot(status: string): string {
  switch (status) {
    case "reading":
      return "bg-accent";
    case "read":
      return "bg-ok";
    case "archived":
      return "bg-muted";
    default:
      return "bg-warn";
  }
}

export function linkStatusMeta(status: string, code = 0): { label: string; chip: string } {
  switch (status) {
    case "ok":
      return { label: code > 0 ? `OK · ${code}` : "Link OK", chip: "chip-ok" };
    case "redirect":
      return { label: code > 0 ? `Moved · ${code}` : "Redirects", chip: "chip-info" };
    case "broken":
      return { label: code > 0 ? `Broken · ${code}` : "Broken", chip: "chip-bad" };
    case "blocked":
      return { label: "Blocked", chip: "chip-warn" };
    default:
      return { label: "Not checked", chip: "chip-neutral" };
  }
}

export function metadataStatusMeta(status: string): { label: string; chip: string } {
  switch (status) {
    case "ok":
      return { label: "Details fetched", chip: "chip-ok" };
    case "error":
      return { label: "Fetch failed", chip: "chip-bad" };
    case "skipped":
      return { label: "Details provided", chip: "chip-neutral" };
    default:
      return { label: "Needs details", chip: "chip-warn" };
  }
}

export function readingTimeLabel(minutes: number): string {
  if (!minutes || minutes <= 0) return "";
  if (minutes < 60) return `${minutes} min read`;
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return m ? `${h}h ${m}m read` : `${h}h read`;
}

export function formatWordCount(n: number): string {
  if (!n || n <= 0) return "";
  return `${new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 }).format(n)} words`;
}

export function faviconFallback(bookmark: Pick<Bookmark, "faviconUrl" | "url" | "domain">): string {
  if (bookmark.faviconUrl) return bookmark.faviconUrl;
  try {
    const u = new URL(bookmark.url);
    return `${u.protocol}//${u.host}/favicon.ico`;
  } catch {
    return "";
  }
}

export function domainInitial(b: Pick<Bookmark, "title" | "domain" | "url">): string {
  const source = (b.domain || b.title || b.url || "?").trim();
  return source.replace(/^www\./i, "").charAt(0).toUpperCase() || "?";
}

export function formatOpened(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  const diff = Date.now() - d.getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}
