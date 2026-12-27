import {
  Sunrise,
  FileClock,
  FolderKanban,
  ListChecks,
  Target,
  CalendarDays,
  CalendarClock,
  Timer,
  Presentation,
  Flame,
  GraduationCap,
  LibraryBig,
  Briefcase,
  Wallet,
  Bookmark,
  NotebookPen,
  BookOpen,
  Sparkles,
  Bot,
  Plug,
  ChartColumn,
  CloudUpload,
  Settings as SettingsIcon,
  Trash2,
} from "lucide-svelte";

export type ScreenId =
  | "today"
  | "updates"
  | "projects"
  | "todos"
  | "goals"
  | "planner"
  | "focus"
  | "schedule"
  | "whiteboards"
  | "habits"
  | "journal"
  | "skills"
  | "library"
  | "money"
  | "business"
  | "notes"
  | "bookmarks"
  | "ai"
  | "automations"
  | "mcp"
  | "analysis"
  | "backup"
  | "settings"
  | "cleardata";

export type Tone = "accent" | "info" | "ok" | "violet" | "warn" | "rose" | "teal" | "muted";

// lucide-svelte v1 icon components do not match Svelte's default Component type.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type IconComponent = any;

export interface NavItem {
  id: ScreenId;
  label: string;
  icon: IconComponent;
  section: string;
  eyebrow: string;
  title: string;
  subtitle: string;
  tone: Tone;
  milestone: string;
  ready: boolean;
  coming: string[];
}

export interface NavGroup {
  section: string;
  items: NavItem[];
}

export const navGroups: NavGroup[] = [
  {
    section: "Overview",
    items: [
      {
        id: "today",
        label: "Today",
        icon: Sunrise,
        section: "Overview",
        eyebrow: "Overview",
        title: "Today",
        subtitle: "What to do now: tasks, habits, schedule and progress.",
        tone: "accent",
        milestone: "M1",
        ready: true,
        coming: [],
      },
      {
        id: "updates",
        label: "Updates",
        icon: FileClock,
        section: "Overview",
        eyebrow: "Overview",
        title: "Updates",
        subtitle: "Your daily and weekly progress reports.",
        tone: "ok",
        milestone: "M10",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "Plan",
    items: [
      {
        id: "projects",
        label: "Projects",
        icon: FolderKanban,
        section: "Plan",
        eyebrow: "Plan",
        title: "Projects & Kanban",
        subtitle: "Boards, cards and progress for your work.",
        tone: "accent",
        milestone: "M2",
        ready: true,
        coming: [],
      },
      {
        id: "todos",
        label: "Todos",
        icon: ListChecks,
        section: "Plan",
        eyebrow: "Plan",
        title: "Todos",
        subtitle: "Everything to do, with or without a project.",
        tone: "info",
        milestone: "M2",
        ready: true,
        coming: [],
      },
      {
        id: "goals",
        label: "Goals",
        icon: Target,
        section: "Plan",
        eyebrow: "Plan",
        title: "Goals",
        subtitle: "Outcomes, milestones and progress across projects, habits and life.",
        tone: "violet",
        milestone: "M20",
        ready: true,
        coming: [],
      },
      {
        id: "planner",
        label: "Planner",
        icon: CalendarClock,
        section: "Plan",
        eyebrow: "Plan",
        title: "Daily Planner",
        subtitle: "Time-block your day around tasks, focus and recovery.",
        tone: "accent",
        milestone: "M32",
        ready: true,
        coming: [],
      },
      {
        id: "focus",
        label: "Focus",
        icon: Timer,
        section: "Plan",
        eyebrow: "Plan",
        title: "Focus",
        subtitle: "Pomodoro focus sessions, breaks, history and automatic time logging.",
        tone: "violet",
        milestone: "M36",
        ready: true,
        coming: [],
      },
      {
        id: "schedule",
        label: "Schedule",
        icon: CalendarDays,
        section: "Plan",
        eyebrow: "Plan",
        title: "Schedule",
        subtitle: "Calendar books, events and read-only ICS subscriptions.",
        tone: "teal",
        milestone: "M6",
        ready: true,
        coming: [],
      },
      {
        id: "whiteboards",
        label: "Whiteboards",
        icon: Presentation,
        section: "Plan",
        eyebrow: "Plan",
        title: "Whiteboards",
        subtitle: "A professional planning canvas with linked cards, templates and connectors.",
        tone: "violet",
        milestone: "M13",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "Grow",
    items: [
      {
        id: "habits",
        label: "Habits",
        icon: Flame,
        section: "Grow",
        eyebrow: "Grow",
        title: "Habits",
        subtitle: "Daily check-ins, targets and streaks.",
        tone: "ok",
        milestone: "M3",
        ready: true,
        coming: [],
      },
      {
        id: "journal",
        label: "Journal",
        icon: BookOpen,
        section: "Grow",
        eyebrow: "Grow",
        title: "Journal",
        subtitle: "Daily mood, energy, gratitude, highlights and reflection.",
        tone: "rose",
        milestone: "M15",
        ready: true,
        coming: [],
      },
      {
        id: "skills",
        label: "Skills",
        icon: GraduationCap,
        section: "Grow",
        eyebrow: "Grow",
        title: "Skills",
        subtitle: "What you are learning, with proof of progress.",
        tone: "violet",
        milestone: "M5",
        ready: true,
        coming: [],
      },
      {
        id: "library",
        label: "Library",
        icon: LibraryBig,
        section: "Grow",
        eyebrow: "Grow",
        title: "Library",
        subtitle: "Books, movies, series, anime, documentaries and learning you want, started, finished or dropped.",
        tone: "teal",
        milestone: "M39",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "Money",
    items: [
      {
        id: "money",
        label: "Money",
        icon: Wallet,
        section: "Money",
        eyebrow: "Personal finance",
        title: "Money",
        subtitle: "Income, expenses, flexible budgets, plans, subscriptions and multi-currency wallets.",
        tone: "ok",
        milestone: "M40",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "Work",
    items: [
      {
        id: "business",
        label: "Business",
        icon: Briefcase,
        section: "Work",
        eyebrow: "Work",
        title: "Business",
        subtitle: "Clients, deals, invoices, money and time.",
        tone: "warn",
        milestone: "M7",
        ready: true,
        coming: [],
      },
      {
        id: "bookmarks",
        label: "Bookmarks",
        icon: Bookmark,
        section: "Work",
        eyebrow: "Work",
        title: "Bookmarks",
        subtitle: "Saved links, reading queue, highlights, offline text and link health.",
        tone: "teal",
        milestone: "M38",
        ready: true,
        coming: [],
      },
      {
        id: "notes",
        label: "Notes",
        icon: NotebookPen,
        section: "Work",
        eyebrow: "Work",
        title: "Notes & Brainstorm",
        subtitle: "Notes, ideas and brainstorm boards.",
        tone: "rose",
        milestone: "M4",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "Intelligence",
    items: [
      {
        id: "ai",
        label: "AI Chat",
        icon: Sparkles,
        section: "Intelligence",
        eyebrow: "Intelligence",
        title: "AI Chat",
        subtitle: "Ask Persona to do anything. Changes wait for your OK.",
        tone: "accent",
        milestone: "M8",
        ready: true,
        coming: [],
      },
      {
        id: "automations",
        label: "Automations",
        icon: Bot,
        section: "Intelligence",
        eyebrow: "Intelligence",
        title: "Automations",
        subtitle: "Scheduled AI jobs that run on their own and deliver results to you.",
        tone: "violet",
        milestone: "M35",
        ready: true,
        coming: [],
      },
      {
        id: "mcp",
        label: "MCP & Tools",
        icon: Plug,
        section: "Intelligence",
        eyebrow: "Intelligence",
        title: "MCP & Tools",
        subtitle: "Connect Persona to outside AI tools, and use outside tools inside Persona.",
        tone: "violet",
        milestone: "M9",
        ready: true,
        coming: [],
      },
      {
        id: "analysis",
        label: "Analysis",
        icon: ChartColumn,
        section: "Intelligence",
        eyebrow: "Intelligence",
        title: "Analysis",
        subtitle: "How your habits, tasks, skills, money and time are going.",
        tone: "info",
        milestone: "M10",
        ready: true,
        coming: [],
      },
    ],
  },
  {
    section: "System",
    items: [
      {
        id: "backup",
        label: "Backup & Data",
        icon: CloudUpload,
        section: "System",
        eyebrow: "System",
        title: "Backup & Data",
        subtitle: "Back up everything to one zip file in a folder you choose.",
        tone: "teal",
        milestone: "M11",
        ready: true,
        coming: [],
      },
      {
        id: "settings",
        label: "Settings",
        icon: SettingsIcon,
        section: "System",
        eyebrow: "System",
        title: "Settings",
        subtitle: "Profile, AI providers, MCP, backup, notifications and data.",
        tone: "muted",
        milestone: "M12",
        ready: true,
        coming: [],
      },
    ],
  },
];

// Screens that are reachable from another screen but are not shown in the
// sidebar, mobile drawer or bottom tabs.
export const extraScreens: NavItem[] = [
  {
    id: "cleardata",
    label: "Clear all data",
    icon: Trash2,
    section: "System",
    eyebrow: "Settings",
    title: "Clear all data",
    subtitle: "Choose what to delete from this device. This cannot be undone.",
    tone: "rose",
    milestone: "M12",
    ready: true,
    coming: [],
  },
];

export const allScreens: NavItem[] = [...navGroups.flatMap((g) => g.items), ...extraScreens];

export function screenById(id: ScreenId): NavItem {
  return allScreens.find((s) => s.id === id) ?? allScreens[0];
}

export const toneTiles: Record<Tone, string> = {
  accent: "bg-accentsoft text-accent",
  info: "bg-infosoft text-info",
  ok: "bg-oksoft text-ok",
  violet: "bg-violetsoft text-violet",
  warn: "bg-warnsoft text-warn",
  rose: "bg-rosesoft text-rose",
  teal: "bg-tealsoft text-teal",
  muted: "bg-surface2 text-muted",
};
