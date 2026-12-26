import type { MediaEntry, MediaEntryInput } from "../../bindings/persona/internal/modules/media/models";
import type { IconComponent, Tone } from "./nav";
import {
  BookOpen,
  Clapperboard,
  Film,
  GraduationCap,
  Sparkles,
  Tv,
} from "lucide-svelte";

export type LibrarySection = "read" | "watch" | "learn";

export interface MediaTypeOption {
  value: string;
  label: string;
  section: LibrarySection;
  icon: IconComponent;
  tone: Tone;
  creatorLabel: string;
  unitLabel: string;
}

export const mediaTypeOptions: MediaTypeOption[] = [
  { value: "book", label: "Book", section: "read", icon: BookOpen, tone: "rose", creatorLabel: "Author", unitLabel: "pages" },
  { value: "movie", label: "Movie", section: "watch", icon: Film, tone: "accent", creatorLabel: "Director / Studio", unitLabel: "" },
  { value: "series", label: "Series", section: "watch", icon: Tv, tone: "teal", creatorLabel: "Network / Creator", unitLabel: "episodes" },
  { value: "anime", label: "Anime", section: "watch", icon: Sparkles, tone: "violet", creatorLabel: "Studio", unitLabel: "episodes" },
  { value: "documentary", label: "Documentary", section: "learn", icon: Clapperboard, tone: "warn", creatorLabel: "Director / Studio", unitLabel: "" },
  { value: "learning", label: "Learning", section: "learn", icon: GraduationCap, tone: "ok", creatorLabel: "Author / Provider", unitLabel: "lessons" },
];

export const librarySections: { id: LibrarySection; label: string; short: string; types: string[]; icon: IconComponent }[] = [
  { id: "read", label: "Read", short: "Read", types: ["book"], icon: BookOpen },
  { id: "watch", label: "Watch", short: "Watch", types: ["movie", "series", "anime"], icon: Film },
  { id: "learn", label: "Documentary & Learning", short: "Learn", types: ["documentary", "learning"], icon: GraduationCap },
];

export const libraryStatusOptions = [
  { value: "wishlist", label: "Wishlist", dot: "bg-warn", chip: "chip-warn" },
  { value: "started", label: "Started", dot: "bg-accent", chip: "chip-accent" },
  { value: "completed", label: "Completed", dot: "bg-ok", chip: "chip-ok" },
  { value: "dropped", label: "Dropped", dot: "bg-bad", chip: "chip-bad" },
];

export function mediaTypeMeta(type: string): MediaTypeOption {
  return mediaTypeOptions.find((t) => t.value === type) ?? mediaTypeOptions[0];
}

export function libraryStatusMeta(status: string): { value: string; label: string; dot: string; chip: string } {
  return libraryStatusOptions.find((s) => s.value === status) ?? libraryStatusOptions[0];
}

export function sectionForType(type: string): LibrarySection {
  return mediaTypeMeta(type).section;
}

export function sectionTypes(section: LibrarySection | "all"): string[] {
  if (section === "all") return mediaTypeOptions.map((t) => t.value);
  return librarySections.find((s) => s.id === section)?.types ?? [];
}

export function sectionLabel(section: LibrarySection): string {
  return librarySections.find((s) => s.id === section)?.label ?? section;
}

export function durationLabel(minutes: number): string {
  if (!minutes || minutes <= 0) return "";
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h <= 0) return `${m} min`;
  return m ? `${h}h ${m}m` : `${h}h`;
}

export function progressText(entry: Pick<MediaEntry,
  "mediaType" | "status" | "pagesCurrent" | "pagesTotal" | "currentSeason" | "currentEpisode" | "episodesTotal"
>): string {
  if (entry.status === "completed") return "Completed";
  if (entry.mediaType === "book" || entry.mediaType === "learning") {
    const unit = mediaTypeMeta(entry.mediaType).unitLabel;
    if (entry.pagesTotal > 0) return `${entry.pagesCurrent} / ${entry.pagesTotal} ${unit}`;
    if (entry.pagesCurrent > 0) return `${entry.pagesCurrent} ${unit}`;
    return "";
  }
  if (entry.mediaType === "series" || entry.mediaType === "anime") {
    if (entry.currentSeason > 0 || entry.currentEpisode > 0) {
      const season = Math.max(entry.currentSeason, 1);
      let text = `S${season}`;
      if (entry.currentEpisode > 0) text += ` · E${entry.currentEpisode}`;
      return text;
    }
  }
  return "";
}

export function entryToInput(e: MediaEntry | MediaEntryInput): MediaEntryInput {
  const src = e as MediaEntry;
  return {
    id: src.id ?? 0,
    title: src.title ?? "",
    mediaType: src.mediaType ?? "book",
    status: src.status ?? "wishlist",
    creator: src.creator ?? "",
    year: src.year ?? 0,
    description: src.description ?? "",
    coverUrl: src.coverUrl ?? "",
    genres: [...(src.genres ?? [])],
    rating: src.rating ?? 0,
    favorite: !!src.favorite,
    tags: [...(src.tags ?? [])],
    notesMd: src.notesMd ?? "",
    pagesTotal: src.pagesTotal ?? 0,
    pagesCurrent: src.pagesCurrent ?? 0,
    seasonsTotal: src.seasonsTotal ?? 0,
    episodesTotal: src.episodesTotal ?? 0,
    currentSeason: src.currentSeason ?? 0,
    currentEpisode: src.currentEpisode ?? 0,
    durationMinutes: src.durationMinutes ?? 0,
    dropReason: src.dropReason ?? "",
    source: src.source ?? "",
    sourceId: src.sourceId ?? "",
    sourceUrl: src.sourceUrl ?? "",
  };
}

export function progressSummaryText(e: Pick<MediaEntry, "mediaType" | "status" | "pagesCurrent" | "pagesTotal" | "currentSeason" | "currentEpisode" | "episodesTotal" | "dropReason">): string {
  if (e.status === "dropped") {
    const point = progressText(e);
    const base = point && point !== "Completed" ? `Dropped after ${point}` : "Dropped";
    return e.dropReason ? `${base} · ${e.dropReason}` : base;
  }
  if (e.status === "started") {
    const point = progressText(e);
    return point && point !== "Completed" ? `In progress · ${point}` : "In progress";
  }
  return libraryStatusMeta(e.status).label;
}

export function ratingLabel(rating: number): string {
  if (!rating) return "Not rated";
  return `${rating} / 5`;
}
