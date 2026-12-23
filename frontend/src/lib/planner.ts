import type { Block, BlockInput } from "../../bindings/persona/internal/modules/planner/models";

export interface PlannerKind {
  value: string;
  label: string;
  color: string;
  hint: string;
}

export const plannerKinds: PlannerKind[] = [
  { value: "focus", label: "Deep focus", color: "#4f46e5", hint: "Protected attention for hard work" },
  { value: "task", label: "Task work", color: "#2856b8", hint: "Time linked to a specific todo" },
  { value: "admin", label: "Admin", color: "#0f7a7a", hint: "Email, planning, errands and ops" },
  { value: "personal", label: "Personal", color: "#b83a6b", hint: "Health, family and rest" },
  { value: "break", label: "Break", color: "#a35f05", hint: "Recovery between blocks" },
  { value: "block", label: "Time block", color: "#6d3fc0", hint: "Anything else" },
];

export const plannerColors = plannerKinds.map((k) => k.color);

export function kindMeta(kind: string): PlannerKind {
  return plannerKinds.find((k) => k.value === kind) ?? plannerKinds[plannerKinds.length - 1];
}

const pad = (n: number) => String(n).padStart(2, "0");

export function clampMinutes(min: number): number {
  return Math.max(0, Math.min(1440, Math.round(min)));
}

export function snapMinutes(min: number, step = 15): number {
  return Math.round(min / step) * step;
}

export function minutesToTime(min: number): string {
  const m = clampMinutes(min);
  return `${pad(Math.floor(m / 60))}:${pad(m % 60)}`;
}

export function timeToMinutes(value: string): number {
  const match = /^(\d{1,2}):(\d{2})$/.exec((value ?? "").trim());
  if (!match) return 0;
  const h = Number(match[1]);
  const m = Number(match[2]);
  if (h < 0 || h > 23 || m < 0 || m > 59) return 0;
  return h * 60 + m;
}

export function formatMinuteRange(startMin: number, endMin: number): string {
  return `${minutesToTime(startMin)} – ${minutesToTime(endMin)}`;
}

export function formatDurationMin(min: number): string {
  const m = Math.max(0, Math.round(min));
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem === 0 ? `${h}h` : `${h}h ${rem}m`;
}

export function formatHourLabel(hour: number): string {
  const h = ((hour % 24) + 24) % 24;
  if (h === 0) return "12 AM";
  if (h === 12) return "12 PM";
  return h < 12 ? `${h} AM` : `${h - 12} PM`;
}

export function blockToInput(b: Block, overrides: Partial<BlockInput> = {}): BlockInput {
  return {
    id: b.id,
    date: b.date,
    startMin: b.startMin,
    endMin: b.endMin,
    title: b.title ?? "",
    notesMd: b.notesMd ?? "",
    kind: b.kind || "block",
    color: b.color || kindMeta(b.kind).color,
    taskId: b.taskId ?? 0,
    done: Boolean(b.done),
    ...overrides,
  };
}

export function emptyBlockInput(overrides: Partial<BlockInput> = {}): BlockInput {
  return {
    id: 0,
    date: "",
    startMin: 9 * 60,
    endMin: 10 * 60,
    title: "",
    notesMd: "",
    kind: "focus",
    color: "#4f46e5",
    taskId: 0,
    done: false,
    ...overrides,
  };
}

// nextFreeSlot returns the first stretch of `duration` minutes that does not
// overlap an existing block, starting at or after `preferred`.
export function nextFreeSlot(blocks: Block[], preferred: number, duration = 60): { startMin: number; endMin: number } | null {
  const dur = Math.max(5, Math.min(duration, 1440));
  const sorted = [...blocks].sort((a, b) => a.startMin - b.startMin);
  let start = Math.max(0, snapMinutes(preferred, 15));
  for (const b of sorted) {
    if (start + dur <= b.startMin) break;
    if (start < b.endMin && start + dur > b.startMin) {
      const snapped = Math.ceil(b.endMin / 15) * 15;
      start = snapped > b.endMin ? snapped : b.endMin;
      if (start + dur > 1440) start = b.endMin;
    }
  }
  if (start < 0) start = 0;
  if (start + dur > 1440) {
    // Try early morning fallback before giving up.
    let fallback = 0;
    for (const b of sorted) {
      if (fallback + dur <= b.startMin) break;
      if (fallback < b.endMin && fallback + dur > b.startMin) {
        const snapped = Math.ceil(b.endMin / 15) * 15;
        fallback = snapped > b.endMin ? snapped : b.endMin;
      }
    }
    if (fallback + dur <= 1440 && fallback < start) {
      return { startMin: fallback, endMin: fallback + dur };
    }
    return null;
  }
  return { startMin: start, endMin: start + dur };
}

export function blockEndLabel(b: Block): string {
  return minutesToTime(b.endMin);
}

export function blockTone(hex: string, alpha: string): string {
  const clean = (hex || "#4f46e5").replace("#", "");
  if (clean.length === 3) {
    return "#" + clean.split("").map((c) => c + c).join("") + alpha;
  }
  if (clean.length === 6) return "#" + clean + alpha;
  return "#4f46e5" + alpha;
}
