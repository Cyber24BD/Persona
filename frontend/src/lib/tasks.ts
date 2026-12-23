import type { Task, TaskInput } from "../../bindings/persona/internal/modules/todos/models";

export interface PriorityMeta {
  value: number;
  label: string;
  chip: string;
}

export const priorities: PriorityMeta[] = [
  { value: 0, label: "None", chip: "chip-neutral" },
  { value: 1, label: "Low", chip: "chip-info" },
  { value: 2, label: "Medium", chip: "chip-teal" },
  { value: 3, label: "High", chip: "chip-warn" },
  { value: 4, label: "Urgent", chip: "chip-bad" },
];

export function priorityMeta(p: number): PriorityMeta {
  return priorities.find((x) => x.value === p) ?? priorities[0];
}

export const repeatOptions = [
  { value: "none", label: "Does not repeat" },
  { value: "daily", label: "Daily" },
  { value: "weekly", label: "Weekly" },
  { value: "monthly", label: "Monthly" },
];

export function repeatLabel(rule: string): string {
  switch (rule) {
    case "daily":
      return "Daily";
    case "weekly":
      return "Weekly";
    case "monthly":
      return "Monthly";
    default:
      return "";
  }
}

const pad = (n: number) => String(n).padStart(2, "0");

export function formatISODate(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function todayISO(): string {
  return formatISODate(new Date());
}

export function parseISODate(iso: string): Date {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y || 1970, (m || 1) - 1, d || 1);
}

export function addDays(iso: string, days: number): string {
  const d = parseISODate(iso);
  d.setDate(d.getDate() + days);
  return formatISODate(d);
}

export function dayDiff(iso: string, today: string): number {
  const a = parseISODate(iso).getTime();
  const b = parseISODate(today).getTime();
  return Math.round((a - b) / 86400000);
}

export function formatDay(iso: string, withYear = false): string {
  if (!iso) return "";
  const d = parseISODate(iso);
  if (isNaN(d.getTime())) return iso;
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric", ...(withYear ? { year: "numeric" } : {}) });
}

export interface DueInfo {
  label: string;
  tone: "bad" | "neutral" | "muted";
  late: boolean;
}

export function dueInfo(dueDate: string, today: string, completed = false): DueInfo {
  if (!dueDate) return { label: "", tone: "muted", late: false };
  if (completed) return { label: formatDay(dueDate), tone: "muted", late: false };
  const diff = dayDiff(dueDate, today);
  if (diff < 0) return { label: `${-diff}d late`, tone: "bad", late: true };
  if (diff === 0) return { label: "Today", tone: "neutral", late: false };
  if (diff === 1) return { label: "Tomorrow", tone: "muted", late: false };
  const withYear = dueDate.slice(0, 4) !== today.slice(0, 4);
  return { label: formatDay(dueDate, withYear), tone: "muted", late: false };
}

export function dueChipClass(info: DueInfo): string {
  if (info.tone === "bad") return "chip-bad";
  if (info.label === "Today") return "chip-accent";
  return "chip-neutral";
}

// isoToLocalInput converts an RFC 3339 timestamp to the value format of a
// datetime-local input in local time.
export function isoToLocalInput(rfc: string): string {
  if (!rfc) return "";
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return "";
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// localInputToISO converts a datetime-local value in local time to RFC 3339 UTC.
export function localInputToISO(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  if (isNaN(d.getTime())) return "";
  return d.toISOString();
}

export function formatTimestamp(rfc: string): string {
  if (!rfc) return "";
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return rfc;
  return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function emptyTaskInput(overrides: Partial<TaskInput> = {}): TaskInput {
  return {
    id: 0,
    title: "",
    descriptionMd: "",
    projectId: 0,
    columnId: 0,
    startDate: "",
    dueDate: "",
    dueTime: "",
    reminderAt: "",
    priority: 0,
    status: "open",
    repeatRule: "none",
    tags: [],
    ...overrides,
  };
}

export function taskToInput(t: Task, overrides: Partial<TaskInput> = {}): TaskInput {
  return {
    id: t.id,
    title: t.title,
    descriptionMd: t.descriptionMd,
    projectId: t.projectId,
    columnId: t.columnId,
    startDate: t.startDate ?? "",
    dueDate: t.dueDate,
    dueTime: t.dueTime,
    reminderAt: t.reminderAt,
    priority: t.priority,
    status: t.status,
    repeatRule: t.repeatRule || "none",
    tags: [...(t.tags ?? [])],
    ...overrides,
  };
}
