import {
  Flame,
  Droplets,
  BookOpen,
  Heart,
  Star,
  Target,
  Sun,
  Moon,
  Coffee,
  Bike,
  Footprints,
  Leaf,
  Music,
  Wallet,
  PenLine,
  BedDouble,
  Apple,
  Dumbbell,
  Brain,
  Trophy,
} from "lucide-svelte";
import type { Habit, HabitInput, HabitLog, HabitSlip, TodayEntry } from "../../bindings/persona/internal/modules/habits/models";
import type { IconComponent } from "./nav";

export const habitColors = [
  "#157f52",
  "#4f46e5",
  "#0f7a7a",
  "#a35f05",
  "#b83a6b",
  "#6d3fc0",
  "#2856b8",
  "#64748b",
];

export const habitIcons: { id: string; label: string; icon: IconComponent }[] = [
  { id: "flame", label: "Flame", icon: Flame },
  { id: "droplets", label: "Droplets", icon: Droplets },
  { id: "book", label: "Book", icon: BookOpen },
  { id: "heart", label: "Heart", icon: Heart },
  { id: "star", label: "Star", icon: Star },
  { id: "target", label: "Target", icon: Target },
  { id: "sun", label: "Sun", icon: Sun },
  { id: "moon", label: "Moon", icon: Moon },
  { id: "coffee", label: "Coffee", icon: Coffee },
  { id: "bike", label: "Bike", icon: Bike },
  { id: "footprints", label: "Footprints", icon: Footprints },
  { id: "leaf", label: "Leaf", icon: Leaf },
  { id: "music", label: "Music", icon: Music },
  { id: "wallet", label: "Wallet", icon: Wallet },
  { id: "pen", label: "Pen", icon: PenLine },
  { id: "bed", label: "Bed", icon: BedDouble },
  { id: "apple", label: "Apple", icon: Apple },
  { id: "dumbbell", label: "Dumbbell", icon: Dumbbell },
  { id: "brain", label: "Brain", icon: Brain },
  { id: "trophy", label: "Trophy", icon: Trophy },
];

export function habitIcon(id: string): IconComponent {
  return habitIcons.find((i) => i.id === id)?.icon ?? Flame;
}

// tint returns the hex color with an alpha suffix, for soft icon tiles.
export function habitTint(hex: string, alpha = "22"): string {
  const clean = (hex || "#157f52").replace("#", "");
  if (clean.length === 3) {
    return "#" + clean.split("").map((c) => c + c).join("") + alpha;
  }
  return "#" + clean.slice(0, 6) + alpha;
}

export const habitKinds = [
  { value: "build", label: "Build", desc: "Build a good habit" },
  { value: "avoid", label: "Quit / Avoid", desc: "Break a bad habit and track harm" },
];

export const slipSeverities = [
  { value: 1, label: "Mild", desc: "A small slip" },
  { value: 2, label: "Low", desc: "Brief and contained" },
  { value: 3, label: "Moderate", desc: "A normal slip" },
  { value: 4, label: "High", desc: "Hard to stop" },
  { value: 5, label: "Severe", desc: "Lost a lot of time" },
];

export function slipSeverityMeta(value: number): { value: number; label: string; desc: string } {
  return slipSeverities.find((s) => s.value === value) ?? slipSeverities[2];
}

export const slipTriggers = [
  "Stress",
  "Boredom",
  "Loneliness",
  "Late night",
  "Phone or internet",
  "Social media",
  "Idle time",
  "Emotional pain",
  "Habit loop",
];

export const targetTypes = [
  { value: "check", label: "Check", desc: "Yes or no once a day" },
  { value: "count", label: "Count", desc: "Daily amount, like 8 glasses" },
  { value: "duration", label: "Duration", desc: "Daily time, like 30 minutes" },
  { value: "weekly", label: "Weekly", desc: "A number of times per week" },
];

export function targetTypeMeta(value: string): { value: string; label: string; desc: string } {
  return targetTypes.find((t) => t.value === value) ?? targetTypes[0];
}

export interface MoodMeta {
  value: number;
  emoji: string;
  label: string;
}

export const moods: MoodMeta[] = [
  { value: 1, emoji: "😞", label: "Rough" },
  { value: 2, emoji: "😕", label: "Low" },
  { value: 3, emoji: "😐", label: "Okay" },
  { value: 4, emoji: "🙂", label: "Good" },
  { value: 5, emoji: "😄", label: "Great" },
];

export function moodMeta(value: number): MoodMeta | null {
  return moods.find((m) => m.value === value) ?? null;
}

export function formatHabitValue(n: number | null | undefined): string {
  const v = Number(n ?? 0);
  if (!Number.isFinite(v)) return "0";
  const r = Math.round(v * 100) / 100;
  return String(r);
}

// slipHarm mirrors the backend harm formula: amount × per-slip + minutes × per-minute.
export function slipHarm(h: Habit, amount: number, durationMin: number): number {
  const a = Number.isFinite(Number(amount)) ? Number(amount) : 0;
  const d = Number.isFinite(Number(durationMin)) ? Number(durationMin) : 0;
  const perSlip = h.kind === "avoid" ? h.harmPerSlip || 0 : 0;
  const perMin = h.kind === "avoid" ? h.harmPerMinute || 0 : 0;
  return Math.round((a * perSlip + d * perMin) * 100) / 100;
}

export function formatPoints(n: number | null | undefined): string {
  return formatHabitValue(n ?? 0);
}

export function formatDuration(minutes: number | null | undefined): string {
  const v = Math.max(0, Math.round(Number(minutes ?? 0)));
  if (v < 60) return `${v}m`;
  const h = Math.floor(v / 60);
  const m = v % 60;
  return m === 0 ? `${h}h` : `${h}h ${m}m`;
}

export function formatClock(clock: string): string {
  const match = /^(\d{1,2}):(\d{2})/.exec(clock || "");
  if (!match) return "";
  let hour = Number(match[1]);
  const minute = match[2];
  const suffix = hour >= 12 ? "PM" : "AM";
  hour = hour % 12 || 12;
  return `${hour}:${minute} ${suffix}`;
}

// cleanSince starts at the last slip (local date + time, or midnight when the
// time is unknown) or at the habit's start when there have been no slips.
export function cleanSince(h: Habit, slips: HabitSlip[]): Date {
  if (slips.length > 0) {
    let top = slips[0];
    for (const sl of slips) {
      if (sl.date > top.date || (sl.date === top.date && sl.time > top.time)) top = sl;
    }
    const clock = top.time || "00:00";
    const d = new Date(`${top.date}T${clock}:00`);
    if (!Number.isNaN(d.getTime())) return d;
  }
  let start = h.startDate;
  if (!start && slips.length === 0) {
    const created = new Date(h.createdAt);
    if (!Number.isNaN(created.getTime())) start = `${created.getFullYear()}-${String(created.getMonth() + 1).padStart(2, "0")}-${String(created.getDate()).padStart(2, "0")}`;
  }
  const d = new Date(`${start || "1970-01-01"}T00:00:00`);
  return Number.isNaN(d.getTime()) ? new Date() : d;
}

export function habitTypeLabel(h: Habit): string {
  if (h.kind === "avoid") return "Avoid";
  return targetTypeMeta(h.targetType).label;
}

export function habitTargetText(h: Habit): string {
  if (h.kind === "avoid") return "Quit habit";
  switch (h.targetType) {
    case "check":
      return "Once a day";
    case "count": {
      const unit = h.unit || "times";
      return `${formatHabitValue(h.targetValue)} ${unit}`;
    }
    case "duration":
      return `${formatHabitValue(h.targetValue)} min`;
    case "weekly":
      return `${h.timesPerWeek}× per week`;
    default:
      return "Once a day";
  }
}

// dayTargetValue is the logged value that marks a successful day.
export function dayTargetValue(h: Habit): number {
  if (h.targetType === "count" || h.targetType === "duration") {
    return h.targetValue > 0 ? h.targetValue : 1;
  }
  return 1;
}

export function habitStep(h: Habit): number {
  return h.targetType === "duration" ? 5 : 1;
}

export function habitProgress(entry: TodayEntry): number {
  const h = entry.habit;
  if (h.kind === "avoid") return entry.done ? 1 : 0;
  if (h.targetType === "weekly") {
    return h.timesPerWeek > 0 ? Math.min(1, entry.stats.thisWeek / h.timesPerWeek) : 0;
  }
  const target = dayTargetValue(h);
  return Math.min(1, (entry.stats.todayValue || 0) / target);
}

export function habitValueText(h: Habit, entry: TodayEntry): string {
  if (h.kind === "avoid") return "";
  if (h.targetType === "check") return "Done";
  if (h.targetType === "weekly") return `${entry.stats.thisWeek} / ${h.timesPerWeek} this week`;
  const unit = h.unit || (h.targetType === "duration" ? "min" : "");
  const suffix = unit ? ` ${unit}` : "";
  if (h.targetType === "duration") {
    return `${formatHabitValue(entry.stats.todayValue)} / ${formatHabitValue(h.targetValue)} min`;
  }
  return `${formatHabitValue(entry.stats.todayValue)} / ${formatHabitValue(h.targetValue)}${suffix}`;
}

export const weekDayLabels = ["M", "T", "W", "T", "F", "S", "S"];

export function emptyHabitInput(overrides: Partial<HabitInput> = {}): HabitInput {
  return {
    id: 0,
    name: "",
    icon: "flame",
    color: habitColors[0],
    kind: "build",
    targetType: "check",
    unit: "",
    targetValue: 1,
    timesPerWeek: 3,
    reminderTime: "",
    startDate: "",
    notes: "",
    quitReason: "",
    harmPerSlip: 1,
    harmPerMinute: 0,
    ...overrides,
  };
}

export function habitToInput(h: Habit): HabitInput {
  return {
    id: h.id,
    name: h.name,
    icon: h.icon,
    color: h.color,
    kind: h.kind,
    targetType: h.targetType,
    unit: h.unit,
    targetValue: h.targetValue,
    timesPerWeek: h.timesPerWeek,
    reminderTime: h.reminderTime,
    startDate: h.startDate,
    notes: h.notes,
    quitReason: h.quitReason ?? "",
    harmPerSlip: h.harmPerSlip ?? 1,
    harmPerMinute: h.harmPerMinute ?? 0,
  };
}

export type DayState = "done" | "partial" | "slipped" | "missed" | "empty";

// dayState classifies one date for the month heatmap. slipDates marks days
// with logged slips for avoid habits.
export function dayState(h: Habit, log: HabitLog | undefined, date: string, today: string, start: string, slipDates?: Set<string>): DayState {
  if (date > today) return "empty";
  if (start && date < start) return "empty";
  if (h.kind === "avoid") {
    if (slipDates?.has(date)) return "slipped";
    if (!log) return "empty";
    return log.value >= 1 ? "done" : "slipped";
  }
  const target = dayTargetValue(h);
  if (!log) return date === today ? "empty" : "missed";
  if (log.value >= target) return "done";
  if (log.value > 0) return "partial";
  return date === today ? "empty" : "missed";
}
