// Formatting helpers that turn raw AI tool names and JSON arguments into
// human-readable labels for approval cards and the tool activity strip.

export type ToolAction = "create" | "update" | "delete" | "read" | "other";

const MODULE_NOUNS: Record<string, string> = {
  projects: "project",
  todos: "task",
  habits: "habit",
  notes: "note",
  skills: "skill",
  events: "event",
  schedule: "event",
  calendars: "calendar",
  clients: "client",
  deals: "deal",
  invoices: "invoice",
  money: "money entry",
  time: "time entry",
  whiteboards: "whiteboard",
};

const TOOL_TITLES: Record<string, string> = {
  habits_log: "Log habit check-in",
  todos_complete: "Complete task",
  whiteboards_add_node: "Add board node",
  whiteboards_add_edge: "Link board nodes",
  money_create: "Record money entry",
  time_create: "Add time entry",
  invoices_create: "Create invoice",
  events_create: "Create calendar event",
  events_update: "Update calendar event",
  events_delete: "Delete calendar event",
};

const KEY_LABELS: Record<string, string> = {
  id: "ID",
  projectId: "Project ID",
  habitId: "Habit ID",
  clientId: "Client ID",
  columnId: "Column",
  stageId: "Stage",
  notebookId: "Notebook",
  descriptionMd: "Description",
  dueDate: "Due date",
  dueTime: "Due time",
  startDate: "Start date",
  endDate: "End date",
  start: "Starts",
  end: "Ends",
  reminderAt: "Reminder",
  reminderTime: "Reminder time",
  repeatRule: "Repeat",
  targetType: "Target type",
  targetValue: "Target",
  timesPerWeek: "Times per week",
  date: "Date",
  kind: "Kind",
  status: "Status",
  priority: "Priority",
  pinned: "Pinned",
  tags: "Tags",
  color: "Color",
  icon: "Icon",
  unit: "Unit",
  value: "Value",
  note: "Note",
  mood: "Mood",
  title: "Title",
  name: "Name",
  email: "Email",
  phone: "Phone",
  amount: "Amount",
  notes: "Notes",
  search: "Search",
  query: "Search text",
  limit: "Limit",
  view: "View",
};

function capitalize(text: string): string {
  if (!text) return text;
  return text[0].toUpperCase() + text.slice(1);
}

/** Turns a camelCase or snake_case key into a readable label. */
export function humanizeKey(key: string): string {
  if (KEY_LABELS[key]) return KEY_LABELS[key];
  const words = key
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_-]+/g, " ")
    .trim()
    .toLowerCase();
  return capitalize(words.replace(/\bid\b/g, "ID").replace(/\bmd\b/g, "markdown"));
}

/** A short human title for a tool name, for example "Create task". */
export function toolTitle(name: string): string {
  const raw = (name || "").trim();
  if (TOOL_TITLES[raw]) return TOOL_TITLES[raw];
  const idx = raw.indexOf("_");
  if (idx <= 0) return humanizeKey(raw || "tool");
  const prefix = raw.slice(0, idx);
  const rest = raw.slice(idx + 1);
  const noun = MODULE_NOUNS[prefix] ?? humanizeKey(prefix).toLowerCase();
  const parts = rest.split("_");
  const verbWord = parts[0] ?? "";
  const extra = parts.slice(1).join(" ");
  if (verbWord === "create") return `Create ${noun}`;
  if (verbWord === "update") return `Update ${noun}`;
  if (verbWord === "delete") return `Delete ${noun}`;
  if (verbWord === "complete") return `Complete ${noun}`;
  if (verbWord === "log") return `Log ${noun}`;
  if (verbWord === "add") return extra ? `Add ${extra} to ${noun}` : `Add ${noun}`;
  if (verbWord === "list") return `List ${noun}s`;
  if (verbWord === "get") return `Get ${noun}`;
  if (verbWord === "search") return `Search ${noun}s`;
  return capitalize(humanizeKey(rest).toLowerCase()) + ` ${noun}`;
}

/** Classifies a tool name into create / update / delete / read / other. */
export function toolAction(name: string): ToolAction {
  const raw = (name || "").trim();
  if (raw.endsWith("_delete")) return "delete";
  if (raw.endsWith("_create") || raw.endsWith("_log") || raw.endsWith("_add") || raw.includes("_add_")) return "create";
  if (raw.endsWith("_update") || raw.endsWith("_complete")) return "update";
  if (raw.endsWith("_list") || raw.endsWith("_get") || raw.endsWith("_search") || raw.endsWith("_overview")) return "read";
  return "other";
}

/** Reads a JSON object from an unknown value (object or JSON string). */
export function asRecord(value: unknown): Record<string, unknown> | null {
  if (value === null || value === undefined) return null;
  if (typeof value === "string") {
    const text = value.trim();
    if (!text) return null;
    try {
      const parsed = JSON.parse(text);
      return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : null;
    } catch {
      return null;
    }
  }
  if (typeof value === "object" && !Array.isArray(value)) return value as Record<string, unknown>;
  return null;
}

export function prettyJSON(value: unknown): string {
  if (value === null || value === undefined) return "";
  let current: unknown = value;
  if (typeof value === "string") {
    try {
      current = JSON.parse(value);
    } catch {
      return value;
    }
  }
  try {
    return JSON.stringify(current, null, 2);
  } catch {
    return String(value);
  }
}

export function clip(text: string, max = 160): string {
  const flat = text.replace(/\s+/g, " ").trim();
  return flat.length > max ? flat.slice(0, max - 1) + "…" : flat;
}

export function isEmptyValue(value: unknown): boolean {
  if (value === null || value === undefined) return true;
  if (typeof value === "string") return value.trim() === "";
  if (Array.isArray(value)) return value.length === 0;
  return false;
}

/** Formats an argument value for display in an approval card. */
export function formatValue(value: unknown, max = 260): string {
  if (value === null || value === undefined) return "—";
  if (typeof value === "boolean") return value ? "Yes" : "No";
  if (typeof value === "number") return String(value);
  if (typeof value === "string") {
    const trimmed = value.trim();
    if (!trimmed) return "—";
    return trimmed.length > max ? trimmed.slice(0, max - 1) + "…" : trimmed;
  }
  if (Array.isArray(value)) {
    if (value.length === 0) return "—";
    return clip(
      value.map((item) => formatValue(item, max)).join(", "),
      max,
    );
  }
  if (typeof value === "object") {
    try {
      return clip(JSON.stringify(value), max);
    } catch {
      return String(value);
    }
  }
  return String(value);
}

/** True when two argument values differ (compares JSON for objects/arrays). */
export function valuesDiffer(a: unknown, b: unknown): boolean {
  if (a === b) return false;
  try {
    return JSON.stringify(a) !== JSON.stringify(b);
  } catch {
    return String(a) !== String(b);
  }
}

export interface ResultInfo {
  ok: boolean;
  error: string;
  data: unknown;
}

/** Unwraps the {ok, data, error} envelope stored for a tool result. */
export function toolResult(raw: string): ResultInfo {
  if (!raw || !raw.trim()) return { ok: false, error: "", data: null };
  try {
    const parsed = JSON.parse(raw);
    if (parsed && typeof parsed === "object" && "ok" in parsed) {
      const record = parsed as Record<string, unknown>;
      return {
        ok: record.ok === true,
        error: typeof record.error === "string" ? record.error : "",
        data: record.data ?? null,
      };
    }
    return { ok: true, error: "", data: parsed };
  } catch {
    return { ok: true, error: "", data: raw };
  }
}

/** One-line summary of what a tool result contained. */
export function resultSummary(raw: string): string {
  const info = toolResult(raw);
  if (!info.ok) return info.error || "The tool call failed.";
  const data = info.data;
  if (Array.isArray(data)) return `${data.length} item${data.length === 1 ? "" : "s"}`;
  if (data && typeof data === "object") {
    const keys = Object.keys(data as Record<string, unknown>);
    return keys.length === 0 ? "Done" : `${keys.length} field${keys.length === 1 ? "" : "s"}`;
  }
  if (typeof data === "string") return clip(data, 80);
  if (data === null || data === undefined) return "Done";
  return String(data);
}
