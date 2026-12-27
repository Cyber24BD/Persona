import * as AppService from "../../../bindings/persona/appservice";
import type { Status } from "../../../bindings/persona/models";
import type { ScreenId } from "../nav";
import { errorMessage } from "../format";

class AppState {
  screen = $state<ScreenId>("today");
  dark = $state(false);
  paletteOpen = $state(false);
  status = $state<Status | null>(null);
  statusLoading = $state(false);
  statusError = $state("");
  // The open project detail, or null for the projects list.
  projectId = $state<number | null>(null);
  // Optional tag filter to apply when opening the projects list.
  projectListTag = $state<string | null>(null);
  // The open habit detail, or null for the habits list.
  habitId = $state<number | null>(null);
  // The open skill detail, or null for the skills list.
  skillId = $state<number | null>(null);
  // The open whiteboard editor, or null for the whiteboards library.
  whiteboardId = $state<number | null>(null);
  // Optional starting date / new-event intent passed to the Schedule screen.
  scheduleAnchor = $state<string | null>(null);
  scheduleNew = $state(false);
  // The quick-action AI drawer (Ctrl+J).
  aiDrawerOpen = $state(false);
  // The universal Quick Capture bar (Ctrl+Shift+Space).
  quickCaptureOpen = $state(false);
  quickCaptureDraft = $state("");
  quickCaptureSource = $state<"quick" | "share" | "widget">("quick");
  quickCaptureNonce = $state(0);

  openQuickCapture(draft = "", source: "quick" | "share" | "widget" = "quick") {
    this.paletteOpen = false;
    this.quickCaptureDraft = draft;
    this.quickCaptureSource = source;
    this.quickCaptureNonce++;
    this.quickCaptureOpen = true;
  }

  navigate(id: ScreenId) {
    if (id === "projects") this.projectId = null;
    if (id === "habits") this.habitId = null;
    if (id === "skills") this.skillId = null;
    this.whiteboardId = null;
    if (id === "schedule") {
      this.scheduleAnchor = null;
      this.scheduleNew = false;
    }
    this.screen = id;
    this.paletteOpen = false;
    this.quickCaptureOpen = false;
  }

  openSchedule(dateKey?: string, newEvent = false) {
    this.screen = "schedule";
    this.scheduleAnchor = dateKey ?? null;
    this.scheduleNew = newEvent;
    this.whiteboardId = null;
    this.paletteOpen = false;
  }

  openProject(id: number) {
    this.screen = "projects";
    this.projectId = id;
    this.projectListTag = null;
    this.whiteboardId = null;
    this.paletteOpen = false;
  }

  openProjectsWithTag(tag: string) {
    this.screen = "projects";
    this.projectId = null;
    this.projectListTag = tag;
    this.whiteboardId = null;
    this.paletteOpen = false;
  }

  closeProject() {
    this.projectId = null;
  }

  openHabit(id: number) {
    this.screen = "habits";
    this.habitId = id;
    this.paletteOpen = false;
  }

  closeHabit() {
    this.habitId = null;
  }

  toggleAiDrawer() {
    this.aiDrawerOpen = !this.aiDrawerOpen;
  }

  openSkill(id: number) {
    this.screen = "skills";
    this.skillId = id;
    this.whiteboardId = null;
    this.paletteOpen = false;
  }

  closeSkill() {
    this.skillId = null;
  }

  openWhiteboard(id: number) {
    this.screen = "whiteboards";
    this.whiteboardId = id;
    this.paletteOpen = false;
  }

  closeWhiteboard() {
    this.whiteboardId = null;
  }

  applyTheme(isDark: boolean) {
    this.dark = isDark;
    document.documentElement.classList.toggle("dark", isDark);
    try {
      localStorage.setItem("persona-theme", isDark ? "dark" : "light");
    } catch {
      // ignore storage failures
    }
    // Keep Android status/navigation bars and the root backdrop matched to the
    // app's own theme (independent of the phone's system dark mode).
    try {
      const nativeTheme = (window as unknown as { personaTheme?: { set?: (dark: boolean) => void } }).personaTheme;
      nativeTheme?.set?.(isDark);
    } catch {
      // ignore on non-Android hosts
    }
  }

  toggleTheme() {
    this.applyTheme(!this.dark);
  }

  async loadStatus() {
    this.statusLoading = true;
    this.statusError = "";
    try {
      this.status = await AppService.GetStatus();
    } catch (e) {
      this.statusError = errorMessage(e);
    } finally {
      this.statusLoading = false;
    }
  }
}

export const app = new AppState();
