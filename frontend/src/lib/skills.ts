import {
  GraduationCap,
  Code,
  Palette,
  Music,
  Languages,
  Briefcase,
  Camera,
  PenTool,
  BookOpen,
  Megaphone,
  Calculator,
  Wrench,
  HeartPulse,
  Sprout,
  Brain,
  Video,
  Mic,
  Globe,
  Rocket,
  Shield,
  Link,
  FileText,
} from "lucide-svelte";
import type { IconComponent } from "./nav";
import type { Skill, SkillInput, SkillCertificate } from "../../bindings/persona/internal/modules/skills/models";
import { formatDay, dayDiff, todayISO } from "./tasks";
import { formatBytes } from "./notes";

export { formatBytes };

export const skillColors = [
  "#6d3fc0",
  "#4f46e5",
  "#0f7a7a",
  "#157f52",
  "#a35f05",
  "#b83a6b",
  "#2856b8",
  "#64748b",
];

export const skillIcons: { id: string; label: string; icon: IconComponent }[] = [
  { id: "graduation-cap", label: "Learning", icon: GraduationCap },
  { id: "code", label: "Code", icon: Code },
  { id: "palette", label: "Design", icon: Palette },
  { id: "music", label: "Music", icon: Music },
  { id: "languages", label: "Language", icon: Languages },
  { id: "briefcase", label: "Business", icon: Briefcase },
  { id: "camera", label: "Photo", icon: Camera },
  { id: "pen-tool", label: "Writing", icon: PenTool },
  { id: "book-open", label: "Reading", icon: BookOpen },
  { id: "megaphone", label: "Marketing", icon: Megaphone },
  { id: "calculator", label: "Math", icon: Calculator },
  { id: "wrench", label: "Making", icon: Wrench },
  { id: "heart-pulse", label: "Wellness", icon: HeartPulse },
  { id: "sprout", label: "Growth", icon: Sprout },
  { id: "brain", label: "Thinking", icon: Brain },
  { id: "video", label: "Video", icon: Video },
  { id: "mic", label: "Speaking", icon: Mic },
  { id: "globe", label: "World", icon: Globe },
  { id: "rocket", label: "Startup", icon: Rocket },
  { id: "shield", label: "Security", icon: Shield },
];

export function skillIcon(id: string): IconComponent {
  return skillIcons.find((i) => i.id === id)?.icon ?? GraduationCap;
}

// tint returns the hex color with an alpha suffix, for soft icon tiles.
export function skillTint(hex: string, alpha = "22"): string {
  const clean = (hex || "#6d3fc0").replace("#", "");
  if (clean.length === 3) {
    return "#" + clean.split("").map((c) => c + c).join("") + alpha;
  }
  return "#" + clean.slice(0, 6) + alpha;
}

export const skillStatuses = [
  { value: "learning", label: "Learning", chip: "chip-info" },
  { value: "practicing", label: "Practicing", chip: "chip-accent" },
  { value: "proficient", label: "Proficient", chip: "chip-ok" },
  { value: "paused", label: "Paused", chip: "chip-neutral" },
  { value: "archived", label: "Archived", chip: "chip-neutral" },
];

export function skillStatusMeta(status: string): { value: string; label: string; chip: string } {
  return skillStatuses.find((s) => s.value === status) ?? skillStatuses[0];
}

export const resourceKinds: { value: string; label: string; icon: IconComponent }[] = [
  { value: "link", label: "Link", icon: Link },
  { value: "book", label: "Book", icon: BookOpen },
  { value: "course", label: "Course", icon: GraduationCap },
  { value: "doc", label: "Doc", icon: FileText },
];

export function resourceKindMeta(kind: string): { value: string; label: string; icon: IconComponent } {
  return resourceKinds.find((k) => k.value === kind) ?? resourceKinds[0];
}

export const resourceStatuses = [
  { value: "planned", label: "Planned", chip: "chip-neutral" },
  { value: "in_progress", label: "In progress", chip: "chip-info" },
  { value: "done", label: "Done", chip: "chip-ok" },
];

export function resourceStatusMeta(status: string): { value: string; label: string; chip: string } {
  return resourceStatuses.find((s) => s.value === status) ?? resourceStatuses[0];
}

export function emptySkillInput(overrides: Partial<SkillInput> = {}): SkillInput {
  return {
    id: 0,
    name: "",
    category: "General",
    descriptionMd: "",
    color: skillColors[0],
    icon: "graduation-cap",
    status: "learning",
    progress: 0,
    level: 0,
    startDate: "",
    targetDate: "",
    tags: [],
    ...overrides,
  };
}

export function skillToInput(s: Skill): SkillInput {
  return {
    id: s.id,
    name: s.name,
    category: s.category,
    descriptionMd: s.descriptionMd,
    color: s.color,
    icon: s.icon,
    status: s.status,
    progress: s.progress,
    level: s.level,
    startDate: s.startDate,
    targetDate: s.targetDate,
    tags: s.tags ?? [],
  };
}

export function parseSkillTags(raw: string): string[] {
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

// relativeDayLabel turns a YYYY-MM-DD date into "today", "yesterday", "3 days ago".
export function relativeDayLabel(date: string): string {
  if (!date) return "";
  const d = new Date(date + "T00:00:00");
  const today = new Date();
  const a = new Date(today.getFullYear(), today.getMonth(), today.getDate());
  const b = new Date(d.getFullYear(), d.getMonth(), d.getDate());
  if (isNaN(a.getTime()) || isNaN(b.getTime())) return date;
  const diff = Math.round((a.getTime() - b.getTime()) / 86400000);
  if (diff === 0) return "today";
  if (diff === 1) return "yesterday";
  if (diff > 1 && diff < 14) return `${diff} days ago`;
  return formatDay(date, true);
}

// lastLoggedLabel summarizes the most recent practice log for a skill card.
export function lastLoggedLabel(s: Skill): string {
  if (!s.lastLogDate) return "No practice logged yet";
  const rel = relativeDayLabel(s.lastLogDate);
  if (s.lastLogMinutes > 0) return `${rel} · ${s.lastLogMinutes} min`;
  return rel;
}

export function lastLoggedCompact(s: Skill): string {
  if (!s.lastLogDate) return "No logs yet";
  return relativeDayLabel(s.lastLogDate);
}

// certificateExpiryText describes a certificate's validity relative to today.
export function certificateValidity(cert: Pick<SkillCertificate, "expiresOn" | "expired" | "expiringSoon">): {
  label: string;
  tone: "bad" | "warn" | "ok";
} {
  if (!cert.expiresOn) return { label: "No expiry", tone: "ok" };
  if (cert.expired) return { label: `Expired ${formatDay(cert.expiresOn, true)}`, tone: "bad" };
  if (cert.expiringSoon) return { label: `Expires ${formatDay(cert.expiresOn, true)}`, tone: "warn" };
  return { label: `Valid until ${formatDay(cert.expiresOn, true)}`, tone: "ok" };
}

// formatMinutes renders practice minutes as "45 min", "2h" or "2h 15m".
export function formatMinutes(total: number | null | undefined): string {
  const m = Math.max(0, Math.round(Number(total) || 0));
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem ? `${h}h ${rem}m` : `${h}h`;
}

// targetDateInfo summarizes a skill's target date relative to today.
export function targetDateInfo(
  targetDate: string,
  progress: number,
): { label: string; tone: "ok" | "warn" | "bad" | "muted"; hint: string } {
  if (!targetDate) return { label: "", tone: "muted", hint: "" };
  const today = todayISO();
  const diff = dayDiff(targetDate, today);
  const dateLabel = formatDay(targetDate, targetDate.slice(0, 4) !== today.slice(0, 4));
  if (progress >= 100) return { label: dateLabel, tone: "ok", hint: "Target reached" };
  if (diff < 0) return { label: dateLabel, tone: "bad", hint: `${-diff}d past target` };
  if (diff === 0) return { label: "Today", tone: "warn", hint: "Target is today" };
  if (diff === 1) return { label: dateLabel, tone: "warn", hint: "1 day left" };
  if (diff <= 14) return { label: dateLabel, tone: "warn", hint: `${diff} days left` };
  return { label: dateLabel, tone: "muted", hint: `${diff} days left` };
}
