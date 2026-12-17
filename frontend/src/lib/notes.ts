import type { Note, NoteFilter, NoteInput } from "../../bindings/persona/internal/modules/notes/models";

export const notebookColors = [
  "#b83a6b",
  "#4f46e5",
  "#0f7a7a",
  "#a35f05",
  "#157f52",
  "#6d3fc0",
  "#2856b8",
  "#64748b",
];

export const cardColors = [
  { value: "#fbe7ef", label: "Rose" },
  { value: "#eceafb", label: "Indigo" },
  { value: "#e0f3f3", label: "Teal" },
  { value: "#fbf0dc", label: "Amber" },
  { value: "#e3f3ea", label: "Green" },
  { value: "#efe8fb", label: "Violet" },
  { value: "#f1efe9", label: "Stone" },
];

export const linkModuleLabels: Record<string, string> = {
  notes: "Note",
  projects: "Project",
  todos: "Task",
  skills: "Skill",
  business: "Client",
  schedule: "Event",
};

export function linkModuleLabel(module: string): string {
  return linkModuleLabels[module] ?? module;
}

export function convertedModuleLabel(module: string): string {
  return linkModuleLabels[module] ?? module;
}

export function displayTitle(n: { title?: string | null }): string {
  return (n.title ?? "").trim() || "Untitled note";
}

export function emptyNoteFilter(overrides: Partial<NoteFilter> = {}): NoteFilter {
  return {
    view: "all",
    notebookId: 0,
    noNotebook: false,
    tag: "",
    type: "",
    search: "",
    ...overrides,
  };
}

export function emptyNoteInput(overrides: Partial<NoteInput> = {}): NoteInput {
  return {
    id: 0,
    title: "",
    bodyMd: "",
    notebookId: 0,
    pinned: false,
    color: "",
    type: "note",
    tags: [],
    ...overrides,
  };
}

export function parseTags(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(",")) {
    const t = part.trim();
    if (!t) continue;
    const key = t.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(t);
  }
  return out;
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes < 1) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("Could not read the file"));
    reader.onload = () => {
      const s = String(reader.result ?? "");
      const i = s.indexOf(",");
      resolve(i >= 0 ? s.slice(i + 1) : s);
    };
    reader.readAsDataURL(file);
  });
}

export function readFileText(file: File): Promise<string> {
  if (typeof file.text === "function") return file.text();
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("Could not read the file"));
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.readAsText(file);
  });
}

export function savedTimeLabel(iso: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return "";
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function noteIsBrainstorm(n: Note | null | undefined): boolean {
  return n?.type === "brainstorm";
}
