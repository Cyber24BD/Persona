import type {
  CalendarBook,
  Event,
  EventInput,
  EventOccurrence,
} from "../../bindings/persona/internal/modules/schedule/models";
import { addDays, formatDay, formatISODate, parseISODate, todayISO } from "./tasks";
import { categoryKey, categoryMeta, isBirthdayCategory } from "./scheduleCategories";

export type ScheduleView = "month" | "week" | "day" | "agenda" | "plan" | "birthdays";

export const scheduleViews: { id: ScheduleView; label: string }[] = [
  { id: "month", label: "Month" },
  { id: "week", label: "Week" },
  { id: "day", label: "Day" },
  { id: "agenda", label: "Agenda" },
  { id: "plan", label: "Plan" },
  { id: "birthdays", label: "Birthdays" },
];

export const scheduleColors = [
  "#0f7a7a",
  "#4f46e5",
  "#2856b8",
  "#157f52",
  "#a35f05",
  "#b83a6b",
  "#6d3fc0",
  "#64748b",
];

export const calendarColors = scheduleColors;
export const eventColors = scheduleColors;

export const defaultScheduleColor = scheduleColors[0];

// weekdayOrder is Monday-first for grids and labels. JS getDay() is 0=Sun.
export const weekdayOrder = [1, 2, 3, 4, 5, 6, 0];
export const weekdayShort = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
export const weekdayMin = ["M", "T", "W", "T", "F", "S", "S"];

export const weekdayOptions = [
  { value: 1, label: "Mon", short: "M" },
  { value: 2, label: "Tue", short: "T" },
  { value: 3, label: "Wed", short: "W" },
  { value: 4, label: "Thu", short: "T" },
  { value: 5, label: "Fri", short: "F" },
  { value: 6, label: "Sat", short: "S" },
  { value: 0, label: "Sun", short: "S" },
];

export const reminderPresets = [
  { minutes: 0, label: "At time" },
  { minutes: 5, label: "5m" },
  { minutes: 15, label: "15m" },
  { minutes: 30, label: "30m" },
  { minutes: 60, label: "1h" },
  { minutes: 1440, label: "1d" },
];

export function reminderLabel(minutes: number): string {
  const m = Math.max(0, Math.round(minutes));
  if (m === 0) return "At time";
  if (m < 60) return `${m}m before`;
  if (m % 1440 === 0) {
    const d = m / 1440;
    return d === 1 ? "1 day before" : `${d} days before`;
  }
  if (m % 60 === 0) {
    const h = m / 60;
    return h === 1 ? "1 hour before" : `${h} hours before`;
  }
  if (m < 120) return `${m}m before`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return `${h}h ${rem}m before`;
}

export function calendarColorStyle(hex: string, alpha = "22"): string {
  const clean = (hex || defaultScheduleColor).replace("#", "");
  if (clean.length === 3) {
    return "#" + clean.split("").map((c) => c + c).join("") + alpha;
  }
  if (clean.length !== 6) return `rgba(15, 122, 122, ${parseInt(alpha, 16) / 255})`;
  return "#" + clean + alpha;
}

export const tint = calendarColorStyle;

export function occurrenceColor(occ: Pick<EventOccurrence, "color" | "bookColor" | "category">): string {
  if (occ.color) return occ.color;
  const meta = categoryMeta(occ.category);
  if (meta.key !== "general") return meta.color;
  return occ.bookColor || defaultScheduleColor;
}

// --- Local date / time helpers ---

const pad = (n: number) => String(n).padStart(2, "0");

export function dateKeyFromDate(d: Date): string {
  return formatISODate(d);
}

export function rfcDateKey(rfc: string): string {
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return "";
  return formatISODate(d);
}

export function rfcTimeValue(rfc: string): string {
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return "09:00";
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function localDateTimeToISO(dateKey: string, timeValue: string): string {
  if (!dateKey) return "";
  const [y, m, d] = dateKey.split("-").map(Number);
  const [hh, mm] = (timeValue || "00:00").split(":").map(Number);
  const date = new Date(y || 1970, (m || 1) - 1, d || 1, hh || 0, mm || 0, 0, 0);
  if (isNaN(date.getTime())) return "";
  return date.toISOString();
}

export function localDayStartISO(dateKey: string): string {
  return localDateTimeToISO(dateKey, "00:00");
}

export function dayOfWeek(dateKey: string): number {
  return parseISODate(dateKey).getDay();
}

// startOfWeekKey returns the Monday on or before dateKey.
export function startOfWeekKey(dateKey: string): string {
  const d = parseISODate(dateKey);
  const offset = (d.getDay() + 6) % 7;
  return addDays(dateKey, -offset);
}

export interface DateRange {
  start: string; // inclusive YYYY-MM-DD local
  end: string; // exclusive YYYY-MM-DD local
}

export function weekRange(anchor: string): DateRange {
  const start = startOfWeekKey(anchor);
  return { start, end: addDays(start, 7) };
}

export function dayRange(anchor: string): DateRange {
  return { start: anchor, end: addDays(anchor, 1) };
}

export function agendaRange(today = todayISO()): DateRange {
  return { start: today, end: addDays(today, 14) };
}

export function monthGridDays(anchor: string): string[] {
  const d = parseISODate(anchor);
  const first = formatISODate(new Date(d.getFullYear(), d.getMonth(), 1));
  const start = startOfWeekKey(first);
  return Array.from({ length: 42 }, (_, i) => addDays(start, i));
}

export function monthGridRange(anchor: string): DateRange {
  const days = monthGridDays(anchor);
  return { start: days[0], end: addDays(days[days.length - 1], 1) };
}

export function anchorDateKey(anchor: string): string {
  return anchor;
}

export function shiftAnchor(anchor: string, view: ScheduleView, dir: number): string {
  if (view === "month") {
    const d = parseISODate(anchor);
    const target = new Date(d.getFullYear(), d.getMonth() + dir, 1);
    return formatISODate(target);
  }
  if (view === "week") return addDays(anchor, dir * 7);
  if (view === "agenda") return addDays(anchor, dir * 14);
  if (view === "plan") return addDays(anchor, dir * 30);
  if (view === "birthdays") return addDays(anchor, dir * 365);
  return addDays(anchor, dir);
}

export function rangeForView(view: ScheduleView, anchor: string): DateRange {
  if (view === "month") return monthGridRange(anchor);
  if (view === "week") return weekRange(anchor);
  if (view === "agenda") return agendaRange(anchor);
  if (view === "plan") return { start: anchor, end: addDays(anchor, 30) };
  if (view === "birthdays") return { start: anchor, end: addDays(anchor, 366) };
  return dayRange(anchor);
}

// --- Display formatting ---

export function formatMonthYear(anchor: string): string {
  const d = parseISODate(anchor);
  if (isNaN(d.getTime())) return anchor;
  return d.toLocaleDateString(undefined, { month: "long", year: "numeric" });
}

export function formatWeekTitle(weekStart: string): string {
  const start = parseISODate(weekStart);
  const end = parseISODate(addDays(weekStart, 6));
  if (isNaN(start.getTime()) || isNaN(end.getTime())) return weekStart;
  const sameMonth = start.getMonth() === end.getMonth();
  const sameYear = start.getFullYear() === end.getFullYear();
  if (sameMonth) {
    return `${start.toLocaleDateString(undefined, { month: "short" })} ${start.getDate()} – ${end.getDate()}, ${end.getFullYear()}`;
  }
  if (sameYear) {
    return `${start.toLocaleDateString(undefined, { month: "short", day: "numeric" })} – ${end.toLocaleDateString(undefined, { month: "short", day: "numeric" })}, ${end.getFullYear()}`;
  }
  return `${start.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" })} – ${end.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" })}`;
}

export function formatDayLong(dateKey: string): string {
  const d = parseISODate(dateKey);
  if (isNaN(d.getTime())) return dateKey;
  return d.toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric", year: "numeric" });
}

export function formatTimeShort(rfc: string): string {
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return "";
  return d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

export function formatHourLabel(hour: number): string {
  const d = new Date(2020, 0, 1, hour, 0, 0, 0);
  return d.toLocaleTimeString(undefined, { hour: "numeric" });
}

export function occurrenceTimeLabel(occ: Pick<EventOccurrence, "startAt" | "endAt" | "allDay">): string {
  if (occ.allDay) return "All-day";
  return formatTimeShort(occ.startAt);
}

export function occurrenceTimeRange(occ: Pick<EventOccurrence, "startAt" | "endAt" | "allDay">): string {
  if (occ.allDay) return "All day";
  const start = new Date(occ.startAt);
  const end = new Date(occ.endAt);
  if (isNaN(start.getTime()) || isNaN(end.getTime())) return "";
  const sameDay = formatISODate(start) === formatISODate(end);
  if (sameDay) return `${formatTimeShort(occ.startAt)} – ${formatTimeShort(occ.endAt)}`;
  return `${formatDay(formatISODate(start))} ${formatTimeShort(occ.startAt)} – ${formatDay(formatISODate(end))} ${formatTimeShort(occ.endAt)}`;
}

export function occurrenceDayLabel(occ: Pick<EventOccurrence, "startAt" | "endAt" | "allDay">, today = todayISO()): string {
  const startKey = rfcDateKey(occ.startAt);
  const endKeyExclusive = rfcDateKey(occ.endAt);
  const year = startKey.slice(0, 4) !== today.slice(0, 4);
  if (occ.allDay) {
    let lastKey = addDays(endKeyExclusive || startKey, -1);
    if (lastKey < startKey) lastKey = startKey;
    if (lastKey === startKey) return formatDay(startKey, year);
    const lastYear = lastKey.slice(0, 4) !== today.slice(0, 4);
    return `${formatDay(startKey, year)} – ${formatDay(lastKey, lastYear)}`;
  }
  if (startKey === endKeyExclusive) return formatDay(startKey, year);
  return `${formatDay(startKey, year)} – ${formatDay(endKeyExclusive, lastKeyYear(endKeyExclusive, today))}`;
}

function lastKeyYear(dateKey: string, today: string): boolean {
  return dateKey.slice(0, 4) !== today.slice(0, 4);
}

export function occurrenceWhenLong(occ: Pick<EventOccurrence, "startAt" | "endAt" | "allDay">, today = todayISO()): string {
  if (occ.allDay) {
    const startKey = rfcDateKey(occ.startAt);
    const endKey = rfcDateKey(occ.endAt);
    let lastKey = addDays(endKey || startKey, -1);
    if (lastKey < startKey) lastKey = startKey;
    if (lastKey === startKey) return `All day · ${formatDayLong(startKey)}`;
    const sameYear = startKey.slice(0, 4) === lastKey.slice(0, 4);
    return `All day · ${formatDay(startKey, lastKeyYear(startKey, today))} – ${formatDay(lastKey, lastKeyYear(lastKey, today))}${sameYear ? "" : ""}`;
  }
  const startKey = rfcDateKey(occ.startAt);
  const endKey = rfcDateKey(occ.endAt);
  if (startKey === endKey) {
    return `${formatDayLong(startKey)} · ${occurrenceTimeRange(occ)}`;
  }
  return `${occurrenceDayLabel(occ, today)} · ${occurrenceTimeRange(occ)}`;
}

export function syncTimeLabel(rfc: string): string {
  if (!rfc) return "Never synced";
  const d = new Date(rfc);
  if (isNaN(d.getTime())) return rfc;
  const now = new Date();
  const sameDay = formatISODate(d) === formatISODate(now);
  if (sameDay) return `Synced ${formatTimeShort(rfc)}`;
  return `Synced ${formatDay(formatISODate(d), d.getFullYear() !== now.getFullYear())}`;
}

// --- Repeat rules ---

export interface ParsedRepeat {
  freq: "none" | "daily" | "weekly" | "monthly" | "yearly";
  interval: number;
  weekdays: number[];
  count: number;
  hasCount: boolean;
}

const dayCodeToJs: Record<string, number> = { SU: 0, MO: 1, TU: 2, WE: 3, TH: 4, FR: 5, SA: 6 };
const jsToDayCode: Record<number, string> = { 0: "SU", 1: "MO", 2: "TU", 3: "WE", 4: "TH", 5: "FR", 6: "SA" };

export function parseRRule(rrule: string, rruleUntil = ""): ParsedRepeat {
  const out: ParsedRepeat = { freq: "none", interval: 1, weekdays: [], count: 0, hasCount: false };
  const raw = (rrule || "").trim();
  if (!raw) return out;
  for (const part of raw.split(";")) {
    const idx = part.indexOf("=");
    if (idx < 0) continue;
    const key = part.slice(0, idx).trim().toUpperCase();
    const val = part.slice(idx + 1).trim();
    if (key === "FREQ") {
      const f = val.toLowerCase();
      if (f === "daily" || f === "weekly" || f === "monthly" || f === "yearly") out.freq = f;
    } else if (key === "INTERVAL") {
      const n = Number(val);
      if (Number.isFinite(n) && n > 0) out.interval = Math.round(n);
    } else if (key === "BYDAY") {
      for (const codeRaw of val.split(",")) {
        let code = codeRaw.trim().toUpperCase();
        while (code.length > 2) code = code.slice(1);
        const js = dayCodeToJs[code];
        if (js !== undefined && !out.weekdays.includes(js)) out.weekdays.push(js);
      }
    } else if (key === "COUNT") {
      const n = Number(val);
      if (Number.isFinite(n) && n > 0) {
        out.count = Math.round(n);
        out.hasCount = true;
      }
    }
  }
  if (out.freq === "weekly" && out.weekdays.length === 0) {
    // Derived from the event start day by the caller when needed.
  }
  void rruleUntil;
  return out;
}

export function buildRepeatRule(
  freq: string,
  interval: number,
  weekdays: number[],
  ends: "never" | "on" | "count",
  until: string,
  count: number,
): { rrule: string; rruleUntil: string } {
  if (!freq || freq === "none") return { rrule: "", rruleUntil: "" };
  const f = freq.toUpperCase();
  const every = Math.max(1, Math.round(Number(interval) || 1));
  const parts = [`FREQ=${f}`, `INTERVAL=${every}`];
  if (freq === "weekly") {
    const days = weekdayOrder.filter((d) => weekdays.includes(d)).map((d) => jsToDayCode[d]);
    if (days.length > 0) parts.push(`BYDAY=${days.join(",")}`);
  }
  if (ends === "count") {
    const n = Math.max(1, Math.round(Number(count) || 1));
    parts.push(`COUNT=${n}`);
  }
  return {
    rrule: parts.join(";"),
    rruleUntil: ends === "on" && until ? until : "",
  };
}

export function repeatSummary(rrule: string, rruleUntil = "", allDay = false): string {
  const p = parseRRule(rrule, rruleUntil);
  if (p.freq === "none") return "Does not repeat";
  const n = p.interval;
  let base = "";
  if (p.freq === "daily") {
    base = n === 1 ? "Repeats daily" : `Repeats every ${n} days`;
  } else if (p.freq === "weekly") {
    const names = weekdayOrder
      .filter((d) => p.weekdays.includes(d))
      .map((d) => weekdayShort[(d + 6) % 7]);
    const every = n === 1 ? "Repeats weekly" : `Repeats every ${n} weeks`;
    base = names.length ? `${every} on ${names.join(", ")}` : every;
  } else if (p.freq === "yearly") {
    base = n === 1 ? "Repeats yearly" : `Repeats every ${n} years`;
  } else {
    base = n === 1 ? "Repeats monthly" : `Repeats every ${n} months`;
  }
  if (p.hasCount) base += ` · ${p.count} time${p.count === 1 ? "" : "s"}`;
  if (rruleUntil) {
    const year = rruleUntil.slice(0, 4) !== todayISO().slice(0, 4);
    base += ` · until ${formatDay(rruleUntil, year)}`;
  }
  void allDay;
  return base;
}

// --- Occurrence helpers ---

export function overlapsDay(occ: Pick<EventOccurrence, "startAt" | "endAt">, dayKey: string): boolean {
  const dayStart = parseISODate(dayKey).getTime();
  const dayEnd = parseISODate(addDays(dayKey, 1)).getTime();
  const start = new Date(occ.startAt).getTime();
  const end = new Date(occ.endAt).getTime();
  if (isNaN(start) || isNaN(end)) return false;
  return start < dayEnd && end > dayStart;
}

export function occurrencesOnDay(occurrences: EventOccurrence[], dayKey: string): EventOccurrence[] {
  return occurrences
    .filter((o) => overlapsDay(o, dayKey))
    .sort((a, b) => {
      if (a.allDay !== b.allDay) return a.allDay ? -1 : 1;
      const ta = new Date(a.startAt).getTime();
      const tb = new Date(b.startAt).getTime();
      if (ta !== tb) return ta - tb;
      return a.title.localeCompare(b.title);
    });
}

// nextOccurrencePerEvent picks the first occurrence for each stored event from
// a sorted occurrence list. Used by birthdays so a yearly series appears once.
export function nextOccurrencePerEvent(occurrences: EventOccurrence[]): EventOccurrence[] {
  const seen = new Set<number>();
  const out: EventOccurrence[] = [];
  for (const occ of occurrences) {
    if (seen.has(occ.eventId)) continue;
    seen.add(occ.eventId);
    out.push(occ);
  }
  return out;
}

export function categoryOccurrences(
  occurrences: EventOccurrence[],
  category: string,
): EventOccurrence[] {
  const key = categoryKey(category);
  if (!key) return occurrences;
  return occurrences.filter((o) => categoryKey(o.category) === key);
}

export function birthdayOccurrences(occurrences: EventOccurrence[]): EventOccurrence[] {
  return nextOccurrencePerEvent(occurrences.filter((o) => isBirthdayCategory(o.category)));
}

export function groupOccurrencesByDay(occurrences: EventOccurrence[]): Record<string, EventOccurrence[]> {
  const out: Record<string, EventOccurrence[]> = {};
  for (const occ of occurrences) {
    const start = new Date(occ.startAt).getTime();
    const end = new Date(occ.endAt).getTime();
    if (isNaN(start) || isNaN(end) || end <= start) continue;
    let key = rfcDateKey(occ.startAt);
    let steps = 0;
    while (key && steps < 366) {
      const dayStart = parseISODate(key).getTime();
      const dayEnd = parseISODate(addDays(key, 1)).getTime();
      if (dayStart >= end) break;
      if (start < dayEnd && end > dayStart) {
        (out[key] ??= []).push(occ);
      }
      key = addDays(key, 1);
      steps++;
    }
  }
  for (const key of Object.keys(out)) {
    out[key].sort((a, b) => {
      if (a.allDay !== b.allDay) return a.allDay ? -1 : 1;
      const ta = new Date(a.startAt).getTime();
      const tb = new Date(b.startAt).getTime();
      if (ta !== tb) return ta - tb;
      return a.title.localeCompare(b.title);
    });
  }
  return out;
}

export interface PositionedOccurrence {
  occ: EventOccurrence;
  col: number;
  cols: number;
  startMin: number;
  endMin: number;
}

// layoutDayTimed positions timed events in a day column using simple greedy
// column packing per overlapping cluster.
export function layoutDayTimed(occurrences: EventOccurrence[], dayKey: string): PositionedOccurrence[] {
  const dayStart = parseISODate(dayKey).getTime();
  const dayEnd = parseISODate(addDays(dayKey, 1)).getTime();
  const raw = occurrences
    .filter((o) => !o.allDay && overlapsDay(o, dayKey))
    .map((occ) => {
      const s = new Date(occ.startAt).getTime();
      const e = new Date(occ.endAt).getTime();
      const startMin = Math.max(0, Math.min(1440, (s - dayStart) / 60000));
      let endMin = Math.max(0, Math.min(1440, (Math.min(e, dayEnd) - dayStart) / 60000));
      if (!Number.isFinite(endMin) || endMin <= startMin) endMin = Math.min(1440, startMin + 15);
      return { occ, startMin, endMin };
    })
    .sort((a, b) => a.startMin - b.startMin || a.endMin - b.endMin || a.occ.title.localeCompare(b.occ.title));

  const result: PositionedOccurrence[] = [];
  let cluster: { occ: EventOccurrence; startMin: number; endMin: number; col: number }[] = [];
  let clusterEnd = -1;

  const flush = () => {
    if (!cluster.length) return;
    const cols = Math.max(...cluster.map((c) => c.col)) + 1;
    for (const c of cluster) {
      result.push({ occ: c.occ, startMin: c.startMin, endMin: c.endMin, col: c.col, cols });
    }
    cluster = [];
    clusterEnd = -1;
  };

  for (const item of raw) {
    if (cluster.length > 0 && item.startMin >= clusterEnd) flush();
    const usedCols = new Map<number, number>();
    for (const existing of cluster) {
      usedCols.set(existing.col, Math.max(usedCols.get(existing.col) ?? 0, existing.endMin));
    }
    let col = 0;
    while (true) {
      const end = usedCols.get(col);
      if (end === undefined || end <= item.startMin) break;
      col++;
    }
    cluster.push({ ...item, col });
    clusterEnd = Math.max(clusterEnd, item.endMin);
  }
  flush();
  return result;
}

export function icsLastError(book: CalendarBook): string {
  return book.subscription?.lastError ?? "";
}

// --- Event form helpers ---

export function emptyEventInput(overrides: Partial<EventInput> = {}): EventInput {
  return {
    id: 0,
    bookId: 0,
    title: "",
    description: "",
    location: "",
    category: "General",
    startAt: "",
    endAt: "",
    allDay: false,
    color: "",
    rrule: "",
    rruleUntil: "",
    reminderMinutes: [],
    links: [],
    ...overrides,
  };
}

export function eventToInput(ev: Event, overrides: Partial<EventInput> = {}): EventInput {
  return {
    id: ev.id,
    bookId: ev.bookId,
    title: ev.title,
    description: ev.description,
    location: ev.location,
    category: ev.category || "General",
    startAt: ev.startAt,
    endAt: ev.endAt,
    allDay: ev.allDay,
    color: ev.color ?? "",
    rrule: ev.rrule ?? "",
    rruleUntil: ev.rruleUntil ?? "",
    reminderMinutes: [...(ev.reminderMinutes ?? [])],
    links: (ev.links ?? []).map((l) => ({ module: l.module, entityId: l.entityId })),
    ...overrides,
  };
}

export const linkModuleLabels: Record<string, string> = {
  projects: "Project",
  todos: "Task",
  notes: "Note",
  skills: "Skill",
  business: "Client",
};

export function linkModuleLabel(module: string): string {
  return linkModuleLabels[module] ?? module;
}

export function allDayBounds(startAt: string, endAt: string): { startDate: string; endDate: string } {
  const startDate = rfcDateKey(startAt);
  let endDate = rfcDateKey(endAt);
  if (!endDate) endDate = startDate;
  else endDate = addDays(endDate, -1);
  if (endDate < startDate) endDate = startDate;
  return { startDate, endDate };
}

export function monthDayNumber(dateKey: string): number {
  return parseISODate(dateKey).getDate();
}

export function isSameMonth(dateKey: string, anchor: string): boolean {
  return dateKey.slice(0, 7) === anchor.slice(0, 7);
}

export function isToday(dateKey: string, today = todayISO()): boolean {
  return dateKey === today;
}

export function formatEventTimeCompact(occ: Pick<EventOccurrence, "startAt" | "endAt" | "allDay">): string {
  if (occ.allDay) return "";
  const start = new Date(occ.startAt);
  const end = new Date(occ.endAt);
  if (isNaN(start.getTime()) || isNaN(end.getTime())) return "";
  const sameDay = formatISODate(start) === formatISODate(end);
  const fmt = (d: Date) => d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
  if (!sameDay) return fmt(start);
  return `${fmt(start)} – ${fmt(end)}`;
}

export function defaultEventDates(dateKey: string, hour = 9, allDay = false): { startAt: string; endAt: string } {
  if (allDay) return { startAt: dateKey, endAt: dateKey };
  const start = localDateTimeToISO(dateKey, `${pad(hour)}:00`);
  const end = localDateTimeToISO(dateKey, `${pad(Math.min(23, hour + 1))}:00`);
  if (hour >= 23) {
    return { startAt: start, endAt: localDateTimeToISO(addDays(dateKey, 1), "00:00") };
  }
  return { startAt: start, endAt: end };
}
