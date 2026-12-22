export interface MoodOption {
  value: number;
  emoji: string;
  label: string;
  chip: string;
  cell: string;
}

export const moodOptions: MoodOption[] = [
  { value: 1, emoji: "😞", label: "Rough", chip: "bg-badsoft text-bad", cell: "bg-badsoft text-bad border-bad/30" },
  { value: 2, emoji: "😕", label: "Low", chip: "bg-warnsoft text-warn", cell: "bg-warnsoft text-warn border-warn/30" },
  { value: 3, emoji: "😐", label: "Okay", chip: "bg-surface2 text-ink2", cell: "bg-surface2 text-ink2 border-line" },
  { value: 4, emoji: "🙂", label: "Good", chip: "bg-tealsoft text-teal", cell: "bg-tealsoft text-teal border-teal/30" },
  { value: 5, emoji: "😄", label: "Great", chip: "bg-oksoft text-ok", cell: "bg-oksoft text-ok border-ok/30" },
];

export function moodOption(value: number): MoodOption | undefined {
  return moodOptions.find((m) => m.value === value);
}

export function moodEmoji(value: number): string {
  return moodOption(value)?.emoji ?? "·";
}

export function moodLabel(value: number): string {
  return moodOption(value)?.label ?? "";
}

export function moodChipClass(value: number): string {
  return moodOption(value)?.chip ?? "bg-surface2 text-muted";
}

export function moodCellClass(value: number): string {
  return moodOption(value)?.cell ?? "bg-surface2 text-muted border-line";
}

export function energyLabel(value: number): string {
  switch (value) {
    case 1:
      return "Drained";
    case 2:
      return "Low";
    case 3:
      return "Steady";
    case 4:
      return "Charged";
    case 5:
      return "Energized";
    default:
      return "Not set";
  }
}

export function friendlyJournalDate(dateKey: string, todayKey: string): string {
  if (!dateKey) return "";
  if (dateKey === todayKey) return "Today";
  const [y, m, d] = dateKey.split("-").map(Number);
  if (!y || !m || !d) return dateKey;
  const date = new Date(y, m - 1, d);
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const target = new Date(y, m - 1, d);
  target.setHours(0, 0, 0, 0);
  const diff = Math.round((target.getTime() - today.getTime()) / 86400000);
  if (diff === -1) return "Yesterday";
  return date.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", year: date.getFullYear() !== today.getFullYear() ? "numeric" : undefined });
}
