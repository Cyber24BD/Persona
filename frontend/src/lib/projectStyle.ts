import {
  Folder,
  Briefcase,
  CodeXml,
  Palette,
  BookOpen,
  Rocket,
  Globe,
  Heart,
  Star,
  Flag,
  Layers,
  Target,
} from "lucide-svelte";
import type { IconComponent } from "./nav";

export const projectColors = [
  "#4f46e5",
  "#2856b8",
  "#0f7a7a",
  "#157f52",
  "#a35f05",
  "#b83a6b",
  "#6d3fc0",
  "#64748b",
];

export const projectIcons: { id: string; label: string; icon: IconComponent }[] = [
  { id: "folder", label: "Folder", icon: Folder },
  { id: "briefcase", label: "Briefcase", icon: Briefcase },
  { id: "code", label: "Code", icon: CodeXml },
  { id: "palette", label: "Palette", icon: Palette },
  { id: "book", label: "Book", icon: BookOpen },
  { id: "rocket", label: "Rocket", icon: Rocket },
  { id: "globe", label: "Globe", icon: Globe },
  { id: "heart", label: "Heart", icon: Heart },
  { id: "star", label: "Star", icon: Star },
  { id: "flag", label: "Flag", icon: Flag },
  { id: "layers", label: "Layers", icon: Layers },
  { id: "target", label: "Target", icon: Target },
];

export function projectIcon(id: string): IconComponent {
  return projectIcons.find((i) => i.id === id)?.icon ?? Folder;
}

// tint returns the hex color with an alpha suffix, for soft icon tiles.
export function tint(hex: string, alpha = "22"): string {
  const clean = (hex || "#4f46e5").replace("#", "");
  if (clean.length === 3) {
    return "#" + clean.split("").map((c) => c + c).join("") + alpha;
  }
  return "#" + clean.slice(0, 6) + alpha;
}

export const projectStatuses = [
  { value: "active", label: "Active", chip: "chip-accent" },
  { value: "paused", label: "Paused", chip: "chip-warn" },
  { value: "completed", label: "Completed", chip: "chip-ok" },
  { value: "archived", label: "Archived", chip: "chip-neutral" },
];

export function projectStatusMeta(status: string): { value: string; label: string; chip: string } {
  return projectStatuses.find((s) => s.value === status) ?? projectStatuses[0];
}
