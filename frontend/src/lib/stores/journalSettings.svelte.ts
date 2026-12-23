import * as JournalService from "../../../bindings/persona/journalservice";
import type { Settings } from "../../../bindings/persona/internal/modules/journal/models";

export function defaultJournalSettings(): Settings {
  return {
    moodLabels: ["Rough", "Low", "Okay", "Good", "Great"],
    energyLabels: ["Drained", "Low", "Steady", "Charged", "Energized"],
    gratitudeLabel: "Gratitude",
    gratitudePrompt: "Three things I'm grateful for…",
    highlightsLabel: "Highlights",
    highlightsPrompt: "What went well today?",
    challengesLabel: "Challenges & lessons",
    challengesPrompt: "What was hard? What did you learn?",
    reflectionLabel: "Reflection",
    reflectionPrompt: "Write freely in Markdown… What mattered today? What do you want to carry into tomorrow?",
    reflectionPrompts: [
      "What mattered most today?",
      "What energized or drained me?",
      "What would I do differently?",
      "One small win to remember",
      "What am I carrying into tomorrow?",
    ],
    showEnergy: true,
    showChallenges: true,
    autosave: true,
    autosaveSeconds: 3,
    reminderEnabled: false,
    reminderTime: "20:00",
  };
}

export function cloneJournalSettings(s: Settings): Settings {
  const def = defaultJournalSettings();
  return {
    ...def,
    ...s,
    moodLabels: [...(s.moodLabels?.length === 5 ? s.moodLabels : def.moodLabels)],
    energyLabels: [...(s.energyLabels?.length === 5 ? s.energyLabels : def.energyLabels)],
    reflectionPrompts: [...((s.reflectionPrompts ?? []).length > 0 ? s.reflectionPrompts! : def.reflectionPrompts!)],
  };
}

class JournalSettingsStore {
  settings = $state<Settings>(defaultJournalSettings());
  loaded = $state(false);
  loading = $state(false);

  async load(force = false) {
    if (this.loading) return;
    if (this.loaded && !force) return;
    this.loading = true;
    try {
      const res = await JournalService.GetSettings();
      this.settings = cloneJournalSettings(res ?? defaultJournalSettings());
      this.loaded = true;
    } catch {
      // keep defaults when settings cannot be loaded
    } finally {
      this.loading = false;
    }
  }

  async save(next: Settings): Promise<Settings> {
    const payload = cloneJournalSettings(next);
    const saved = await JournalService.SaveSettings(payload);
    this.settings = cloneJournalSettings(saved ?? payload);
    this.loaded = true;
    return this.settings;
  }
}

export const journalSettings = new JournalSettingsStore();
