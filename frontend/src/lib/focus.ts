import type { FocusSession, SessionInput } from "../../bindings/persona/internal/modules/focus/models";

export const focusPresets = [25, 50, 90];
export const focusBreakPresets = [0, 5, 10, 15];

export function emptySessionInput(overrides: Partial<SessionInput> = {}): SessionInput {
  return {
    label: "",
    taskId: 0,
    projectId: 0,
    plannerBlockId: 0,
    habitId: 0,
    plannedMin: 0,
    breakMin: 0,
    ...overrides,
  };
}

export function plannedSeconds(s: FocusSession | null | undefined): number {
  return Math.max(1, Math.round((s?.plannedMin || 25) * 60));
}

/** Elapsed focus seconds including the current running segment, capped at the planned duration. */
export function sessionElapsed(s: FocusSession | null | undefined, nowMs: number): number {
  if (!s) return 0;
  let elapsed = Math.max(0, Math.floor(s.focusSeconds || 0));
  if (s.state === "running") {
    const started = Date.parse(s.startedAt);
    if (!Number.isNaN(started)) {
      elapsed += Math.max(0, Math.floor((nowMs - started) / 1000));
    }
  }
  return Math.min(plannedSeconds(s), elapsed);
}

export function sessionRemaining(s: FocusSession | null | undefined, nowMs: number): number {
  if (!s) return 0;
  return Math.max(0, plannedSeconds(s) - sessionElapsed(s, nowMs));
}

export function sessionProgress(s: FocusSession | null | undefined, nowMs: number): number {
  if (!s) return 0;
  const total = plannedSeconds(s);
  if (total <= 0) return 0;
  return Math.max(0, Math.min(100, (sessionElapsed(s, nowMs) / total) * 100));
}

export function formatClock(totalSeconds: number): string {
  const s = Math.max(0, Math.ceil(Math.abs(Number(totalSeconds) || 0)));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (h > 0) return `${h}:${pad(m)}:${pad(sec)}`;
  return `${pad(m)}:${pad(sec)}`;
}

export function focusSecondsToMinutes(seconds: number | null | undefined): number {
  const s = Math.max(0, Math.floor(Number(seconds) || 0));
  if (s <= 0) return 0;
  return Math.max(1, Math.ceil(s / 60));
}

export function formatFocusMinutes(minutes: number | null | undefined): string {
  const m = Math.max(0, Math.round(Number(minutes) || 0));
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem === 0 ? `${h}h` : `${h}h ${rem}m`;
}

export function sessionTitle(s: FocusSession | null | undefined): string {
  const label = (s?.label ?? "").trim();
  return label || "Focus session";
}

export function stateLabel(state: string): string {
  switch (state) {
    case "running":
      return "Focusing";
    case "paused":
      return "Paused";
    case "completed":
      return "Completed";
    case "cancelled":
      return "Cancelled";
    default:
      return state || "Session";
  }
}

export function stateChip(state: string): string {
  switch (state) {
    case "running":
      return "chip-accent";
    case "paused":
      return "chip-warn";
    case "completed":
      return "chip-ok";
    case "cancelled":
      return "chip-neutral";
    default:
      return "chip-neutral";
  }
}

export function formatSessionDate(rfc: string | null | undefined): string {
  if (!rfc) return "";
  const d = new Date(rfc);
  if (Number.isNaN(d.getTime())) return rfc;
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function formatSessionClock(rfc: string | null | undefined): string {
  if (!rfc) return "";
  const d = new Date(rfc);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
}

export function formatSessionDayTime(rfc: string | null | undefined): string {
  const d = formatSessionDate(rfc);
  const t = formatSessionClock(rfc);
  if (d && t) return `${d} · ${t}`;
  return d || t;
}

/** Break input for the backend: 0 in the UI means no break, which is sent as -1. */
export function breakInputValue(minutes: number): number {
  const m = Math.round(Number(minutes) || 0);
  return m <= 0 ? -1 : Math.min(120, m);
}
