import type { IconComponent } from "./nav";
import {
  Briefcase,
  Cake,
  GraduationCap,
  HeartPulse,
  Plane,
  Tag,
  User,
  Users,
  Wallet,
} from "lucide-svelte";

export interface ScheduleCategoryMeta {
  name: string;
  key: string;
  color: string;
  icon: IconComponent;
  preset: boolean;
}

const customPalette = [
  "#4f46e5",
  "#0f7a7a",
  "#157f52",
  "#a35f05",
  "#b83a6b",
  "#6d3fc0",
  "#2856b8",
  "#64748b",
];

function preset(name: string, color: string, icon: IconComponent): ScheduleCategoryMeta {
  return { name, key: name.toLowerCase(), color, icon, preset: true };
}

// Presets are intentionally small and opinionated. Custom categories are
// supported too, so the picker never becomes a hard-coded wall of choices.
export const CATEGORY_PRESETS: ScheduleCategoryMeta[] = [
  preset("Birthday", "#c43d7a", Cake),
  preset("Work", "#4f46e5", Briefcase),
  preset("Personal", "#0f7a7a", User),
  preset("Family", "#a35f05", Users),
  preset("Health", "#157f52", HeartPulse),
  preset("Study", "#2856b8", GraduationCap),
  preset("Finance", "#6d3fc0", Wallet),
  preset("Travel", "#b83a6b", Plane),
  preset("General", "#64748b", Tag),
];

const presetByKey = new Map(CATEGORY_PRESETS.map((p) => [p.key, p]));

export function normalizeCategoryName(raw: string | null | undefined): string {
  const name = (raw ?? "").trim().replace(/\s+/g, " ");
  if (!name) return "General";
  const found = presetByKey.get(name.toLowerCase());
  if (found) return found.name;
  return [...name].slice(0, 60).join("");
}

export function categoryKey(raw: string | null | undefined): string {
  return normalizeCategoryName(raw).toLowerCase();
}

function hashString(value: string): number {
  let hash = 0;
  for (let i = 0; i < value.length; i++) {
    hash = (hash * 31 + value.charCodeAt(i)) >>> 0;
  }
  return hash;
}

export function categoryMeta(raw: string | null | undefined): ScheduleCategoryMeta {
  const name = normalizeCategoryName(raw);
  const key = name.toLowerCase();
  const found = presetByKey.get(key);
  if (found) return found;
  const color = customPalette[hashString(key) % customPalette.length];
  return { name, key, color, icon: Tag, preset: false };
}

export function compareCategoryNames(a: string, b: string): number {
  const ma = categoryMeta(a);
  const mb = categoryMeta(b);
  if (ma.key === mb.key) return 0;
  if (ma.key === "general") return 1;
  if (mb.key === "general") return -1;
  const ia = CATEGORY_PRESETS.findIndex((p) => p.key === ma.key);
  const ib = CATEGORY_PRESETS.findIndex((p) => p.key === mb.key);
  if (ia >= 0 && ib >= 0) return ia - ib;
  if (ia >= 0) return -1;
  if (ib >= 0) return 1;
  return ma.name.localeCompare(mb.name);
}

export function isBirthdayCategory(raw: string | null | undefined): boolean {
  return categoryKey(raw) === "birthday";
}
