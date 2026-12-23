<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import StatCard from "../components/StatCard.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import Modal from "../components/Modal.svelte";
  import ProjectTagInput from "../components/ProjectTagInput.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import VoiceRecorder from "../components/VoiceRecorder.svelte";
  import AudioMemoPlayer from "../components/AudioMemoPlayer.svelte";
  import * as JournalService from "../../../bindings/persona/journalservice";
  import type { Attachment, Entry, Settings, Summary } from "../../../bindings/persona/internal/modules/journal/models";
  import type { AudioPayload } from "../voice";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { todayISO, addDays, parseISODate } from "../tasks";
  import { journalSettings, cloneJournalSettings, defaultJournalSettings } from "../stores/journalSettings.svelte";
  import {
    moodOptions as defaultMoodOptions,
    moodEmoji,
    moodLabel,
    moodChipClass,
    moodCellClass,
    energyLabel,
    friendlyJournalDate,
  } from "../journal";
  import {
    BookOpen,
    Flame,
    Smile,
    Zap,
    ChevronLeft,
    ChevronRight,
    Save,
    Trash2,
    Search,
    Pencil,
    Eye,
    CalendarDays,
    Check,
    RefreshCw,
    Sparkles,
    Download,
    Settings2,
    Shuffle,
    RotateCcw,
    Bell,
    Mic,
  } from "lucide-svelte";

  let today = $state(todayISO());
  let selectedDate = $state(todayISO());
  let monthCursor = $state(todayISO().slice(0, 7));
  let entryId = $state(0);
  let title = $state("");
  let mood = $state(0);
  let energy = $state(0);
  let gratitude = $state("");
  let highlights = $state("");
  let challenges = $state("");
  let reflectionMd = $state("");
  let tags = $state<string[]>([]);
  let preview = $state(false);
  let dirty = $state(false);
  let savedAt = $state("");

  let summary = $state<Summary | null>(null);
  let entries = $state<Entry[]>([]);
  let monthEntries = $state<Entry[]>([]);
  let loading = $state(true);
  let editorLoading = $state(false);
  let saving = $state(false);
  let refreshing = $state(false);
  let error = $state("");
  let listError = $state("");

  let search = $state("");
  let filterMood = $state(0);
  let deleteTarget = $state<Entry | null>(null);
  let deleting = $state(false);
  let exporting = $state(false);
  let changeTick = $state(0);
  let promptIndex = $state(0);
  let settingsOpen = $state(false);
  let settingsDraft = $state<Settings>(cloneJournalSettings(journalSettings.settings));
  let promptsDraft = $state("");
  let settingsBusy = $state(false);
  let settingsError = $state("");
  let attachments = $state<Attachment[]>([]);
  let deletingAttachment = $state<Attachment | null>(null);
  let deleteAttachmentBusy = $state(false);
  let memoRecorder = $state<any>();
  let memoVoiceActive = $state(false);

  async function exportMarkdown() {
    if (exporting) return;
    exporting = true;
    try {
      const res = await JournalService.ExportMarkdown();
      toasts.success(`Exported ${res.count} journal entr${res.count === 1 ? "y" : "ies"} to exports/${res.fileName}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      exporting = false;
    }
  }

  const weekdays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

  const monthLabel = $derived.by(() => {
    const [y, m] = monthCursor.split("-").map(Number);
    if (!y || !m) return monthCursor;
    return new Date(y, m - 1, 1).toLocaleDateString(undefined, { month: "long", year: "numeric" });
  });

  const monthMap = $derived.by(() => {
    const map = new Map<string, Entry>();
    for (const e of monthEntries) map.set(e.date, e);
    return map;
  });

  const calendarCells = $derived.by(() => {
    const [y, m] = monthCursor.split("-").map(Number);
    if (!y || !m) return [];
    const first = new Date(y, m - 1, 1);
    const daysInMonth = new Date(y, m, 0).getDate();
    const offset = (first.getDay() + 6) % 7; // Monday-first
    const cells: { key: string; date: string; day: number; isToday: boolean; isFuture: boolean; entry?: Entry }[] = [];
    for (let i = 0; i < offset; i++) cells.push({ key: `blank-${i}`, date: "", day: 0, isToday: false, isFuture: false });
    for (let d = 1; d <= daysInMonth; d++) {
      const key = `${y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
      cells.push({
        key,
        date: key,
        day: d,
        isToday: key === today,
        isFuture: key > today,
        entry: monthMap.get(key),
      });
    }
    return cells;
  });

  const monthProgress = $derived(
    summary && summary.daysThisMonth > 0 ? Math.min(100, Math.round((summary.writtenThisMonth / summary.daysThisMonth) * 100)) : 0,
  );

  const selectedLabel = $derived(friendlyJournalDate(selectedDate, today));
  const settings = $derived(journalSettings.settings);
  const moodChoices = $derived(
    defaultMoodOptions.map((m, i) => ({
      ...m,
      label: settings.moodLabels?.[i]?.trim() || m.label,
    })),
  );
  const reflectionPrompts = $derived((settings.reflectionPrompts ?? []).filter((p) => p && p.trim() !== ""));
  const currentPrompt = $derived.by(() => {
    if (reflectionPrompts.length === 0) return "";
    return reflectionPrompts[promptIndex % reflectionPrompts.length];
  });
  const completion = $derived.by(() => {
    const parts = [
      title.trim() !== "",
      mood > 0,
      !settings.showEnergy || energy > 0,
      gratitude.trim() !== "",
      highlights.trim() !== "",
      !settings.showChallenges || challenges.trim() !== "",
      reflectionMd.trim() !== "",
      tags.length > 0,
    ];
    return Math.round((parts.filter(Boolean).length / parts.length) * 100);
  });

  function moodLabelText(value: number): string {
    return settings.moodLabels?.[value - 1]?.trim() || moodLabel(value);
  }

  function energyLabelText(value: number): string {
    return settings.energyLabels?.[value - 1]?.trim() || energyLabel(value);
  }

  function hasContent(): boolean {
    return (
      title.trim() !== "" ||
      mood > 0 ||
      energy > 0 ||
      gratitude.trim() !== "" ||
      highlights.trim() !== "" ||
      challenges.trim() !== "" ||
      reflectionMd.trim() !== "" ||
      tags.length > 0
    );
  }

  function applyEntry(e: Entry) {
    entryId = e.id;
    selectedDate = e.date;
    title = e.title ?? "";
    mood = e.mood ?? 0;
    energy = e.energy ?? 0;
    gratitude = e.gratitude ?? "";
    highlights = e.highlights ?? "";
    challenges = e.challenges ?? "";
    reflectionMd = e.reflectionMd ?? "";
    tags = [...(e.tags ?? [])];
    attachments = [...(e.attachments ?? [])];
    preview = false;
    savedAt = formatSavedTime(e.updatedAt);
  }

  function resetEditor(date: string) {
    memoRecorder?.cancel();
    memoVoiceActive = false;
    entryId = 0;
    selectedDate = date;
    title = "";
    mood = 0;
    energy = 0;
    gratitude = "";
    highlights = "";
    challenges = "";
    reflectionMd = "";
    tags = [];
    attachments = [];
    preview = false;
    savedAt = "";
    dirty = false;
  }

  // Audio memos belong to a saved entry, never to an unsaved draft. Recording
  // is disabled for empty new entries; if the entry has content it is saved
  // first automatically.
  async function ensureEntrySaved(): Promise<number> {
    if (entryId > 0) return entryId;
    if (!hasContent()) {
      error = "Write something or pick a mood before attaching an audio memo.";
      toasts.error(error);
      return 0;
    }
    const ok = await save(true);
    return ok ? entryId : 0;
  }

  function setMemoVoiceActive(active: boolean) {
    memoVoiceActive = active;
  }

  function loadJournalAttachment(id: number) {
    return JournalService.GetAttachmentData(id);
  }

  async function handleAudioMemo(payload: AudioPayload) {
    error = "";    try {
      const id = await ensureEntrySaved();
      if (!id) {
        if (!error) error = "Could not save the entry before attaching the audio memo.";
        return;
      }
      const added = await JournalService.AddAttachment(id, payload.fileName, payload.mime, payload.base64);
      attachments = [...attachments, added];
      toasts.success("Audio memo attached");
      try {
        attachments = (await JournalService.ListAttachments(id)) ?? [];
      } catch {
        // Keep the locally appended attachment if the list refresh fails.
      }
      void refresh(true);
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    }
  }

  async function confirmDeleteAttachment() {
    if (!deletingAttachment || deleteAttachmentBusy) return;
    const att = deletingAttachment;
    deleteAttachmentBusy = true;
    try {
      await JournalService.DeleteAttachment(att.id);
      attachments = attachments.filter((a) => a.id !== att.id);
      deletingAttachment = null;
      toasts.success("Audio memo removed");
      if (entryId > 0) {
        try {
          attachments = (await JournalService.ListAttachments(entryId)) ?? [];
        } catch {
          // Keep the locally filtered list.
        }
        void refresh(true);
      }
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteAttachmentBusy = false;
    }
  }

  function formatSavedTime(iso: string): string {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return "";
    return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  }

  function markDirty() {
    dirty = true;
    changeTick++;
  }

  function setMood(value: number) {
    mood = mood === value ? 0 : value;
    markDirty();
  }

  function setEnergy(value: number) {
    energy = energy === value ? 0 : value;
    markDirty();
  }

  function toggleMoodFilter(value: number) {
    filterMood = filterMood === value ? 0 : value;
  }

  function shufflePrompt() {
    if (reflectionPrompts.length < 2) return;
    promptIndex = (promptIndex + 1) % reflectionPrompts.length;
  }

  function insertPrompt() {
    if (!currentPrompt) return;
    const base = reflectionMd.trim();
    reflectionMd = (base ? base.replace(/\s+$/, "") + "\n\n" : "") + "> " + currentPrompt + "\n\n";
    markDirty();
  }

  function openSettings() {
    settingsDraft = cloneJournalSettings(settings);
    promptsDraft = (settingsDraft.reflectionPrompts ?? []).join("\n");
    settingsError = "";
    settingsOpen = true;
  }

  function resetSettingsDraft() {
    settingsDraft = defaultJournalSettings();
    promptsDraft = (settingsDraft.reflectionPrompts ?? []).join("\n");
    settingsError = "";
  }

  async function saveSettingsModal(e?: Event) {
    e?.preventDefault();
    if (settingsBusy) return;
    settingsBusy = true;
    settingsError = "";
    try {
      const payload = cloneJournalSettings(settingsDraft);
      payload.reflectionPrompts = promptsDraft
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean);
      await journalSettings.save(payload);
      settingsOpen = false;
      toasts.success("Journal settings saved");
    } catch (err) {
      settingsError = errorMessage(err);
    } finally {
      settingsBusy = false;
    }
  }

  function onJournalKeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
      e.preventDefault();
      void save();
      return;
    }
    if (e.altKey && e.key === "ArrowLeft") {
      e.preventDefault();
      stepDay(-1);
    } else if (e.altKey && e.key === "ArrowRight") {
      e.preventDefault();
      stepDay(1);
    }
  }

  async function loadEntries() {
    listError = "";
    try {
      entries = (await JournalService.ListEntries({ from: "", to: "", search: search.trim(), tag: "", mood: filterMood, limit: 60 })) ?? [];
    } catch (e) {
      listError = errorMessage(e);
    }
  }

  async function loadMonth() {
    try {
      const [y, m] = monthCursor.split("-").map(Number);
      if (!y || !m) {
        monthEntries = [];
        return;
      }
      const last = new Date(y, m, 0).getDate();
      const from = `${monthCursor}-01`;
      const to = `${monthCursor}-${String(last).padStart(2, "0")}`;
      monthEntries = (await JournalService.ListEntries({ from, to, search: "", tag: "", mood: 0, limit: 500 })) ?? [];
    } catch {
      monthEntries = [];
    }
  }

  async function loadSummary() {
    try {
      summary = await JournalService.Summary(today);
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function refresh(silent = false) {
    if (!silent) refreshing = true;
    await Promise.all([loadSummary(), loadEntries(), loadMonth()]);
    if (!silent) refreshing = false;
  }

  async function loadEditor(date: string, skipDirtyCheck = false) {
    if (!skipDirtyCheck && dirty && hasContent()) {
      const ok = await save(true);
      if (!ok) return;
    }
    editorLoading = true;
    error = "";
    try {
      const e = await JournalService.GetEntryByDate(date);
      applyEntry(e);
      dirty = false;
    } catch (e) {
      const msg = errorMessage(e);
      if (msg.toLowerCase().includes("not found")) {
        resetEditor(date);
      } else {
        error = msg;
        resetEditor(date);
      }
    } finally {
      editorLoading = false;
    }
  }

  async function selectDate(date: string) {
    if (!date || date > today) return;
    if (memoVoiceActive) {
      memoRecorder?.cancel();
      memoVoiceActive = false;
    }
    await loadEditor(date);
    monthCursor = date.slice(0, 7);
    await loadMonth();
  }

  function stepDay(delta: number) {
    const next = addDays(selectedDate, delta);
    if (next > today) return;
    void selectDate(next);
  }

  function goToday() {
    void selectDate(today);
  }

  function changeMonth(delta: number) {
    const [y, m] = monthCursor.split("-").map(Number);
    const d = new Date(y, m - 1 + delta, 1);
    monthCursor = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    void loadMonth();
  }

  async function save(silent = false): Promise<boolean> {
    if (saving) return false;
    error = "";
    if (!hasContent()) {
      if (!silent) {
        error = "Write something or pick a mood before saving.";
        toasts.error(error);
      }
      return false;
    }
    saving = true;
    try {
      const saved = await JournalService.SaveEntry({
        id: entryId,
        date: selectedDate,
        title: title.trim(),
        mood,
        energy,
        gratitude: gratitude.trim(),
        highlights: highlights.trim(),
        challenges: challenges.trim(),
        reflectionMd: reflectionMd.trim(),
        tags: [...tags],
      });
      applyEntry(saved);
      dirty = false;
      if (!silent) toasts.success(`Journal saved for ${friendlyJournalDate(saved.date, today).toLowerCase()}`);
      await refresh(true);
      return true;
    } catch (e) {
      error = errorMessage(e);
      if (!silent) toasts.error(error);
      return false;
    } finally {
      saving = false;
    }
  }

  function openDelete(e: Entry) {
    deleteTarget = e;
  }

  function deleteCurrent() {
    if (entryId <= 0) return;
    deleteTarget = {
      id: entryId,
      date: selectedDate,
      title,
      mood,
      energy,
      gratitude,
      highlights,
      challenges,
      reflectionMd,
      tags: [...tags],
      attachments: [...attachments],
      wordCount: 0,
      excerpt: "",
      createdAt: "",
      updatedAt: "",
    };
  }

  async function confirmDelete() {
    const target = deleteTarget;
    if (!target || deleting) return;
    deleting = true;
    try {
      await JournalService.DeleteEntry(target.id);
      toasts.success("Journal entry deleted");
      deleteTarget = null;
      if (selectedDate === target.date) {
        resetEditor(selectedDate);
        await loadEditor(selectedDate, true);
      }
      await refresh(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleting = false;
    }
  }

  function openEntry(e: Entry) {
    const date = e.date;
    if (date === selectedDate) {
      applyEntry(e);
      dirty = false;
      return;
    }
    void selectDate(date);
  }

  function wordCount(): number {
    const text = [title, gratitude, highlights, challenges, reflectionMd].join(" ").trim();
    return text ? text.split(/\s+/).length : 0;
  }

  let searchReady = false;
  $effect(() => {
    const q = search;
    const m = filterMood;
    if (!searchReady) {
      searchReady = true;
      void q;
      void m;
      return;
    }
    const handle = setTimeout(() => {
      void loadEntries();
    }, 220);
    return () => clearTimeout(handle);
  });

  // Debounced autosave respects Journal settings; switching days still saves
  // pending edits before loading the next entry.
  $effect(() => {
    const tick = changeTick;
    const auto = settings.autosave;
    const delaySec = settings.autosaveSeconds;
    if (!tick || !dirty || !auto || saving || !hasContent()) return;
    const handle = setTimeout(() => {
      void save(true);
    }, Math.max(1, Math.min(30, delaySec || 3)) * 1000);
    return () => clearTimeout(handle);
  });

  onMount(() => {
    today = todayISO();
    selectedDate = today;
    monthCursor = today.slice(0, 7);
    loading = true;
    void Promise.all([loadSummary(), loadEntries(), loadMonth()]).finally(() => (loading = false));
    void loadEditor(today, true);
    void journalSettings.load();
    const offChanged = onChanged((e) => {
      if (e.module !== "journal") return;
      void refresh(true);
      if (!dirty && !saving) void loadEditor(selectedDate, true);
    });
    return () => {
      offChanged();
    };
  });
</script>

<svelte:window onkeydown={onJournalKeydown} />

<PageHeader
  eyebrow="Grow"
  title="Journal"
  subtitle={settings ? "A calm daily check-in shaped your way: mood, energy, gratitude, highlights and reflection. One entry per day, all stored locally." : "A calm daily check-in: mood, energy, gratitude, highlights and reflection. One entry per day, all stored locally."}
>
  {#snippet actions()}
    {#if settings.reminderEnabled}
      <span class="chip-accent hidden sm:inline-flex" title="Daily journal reminder"><Bell size={11} /> {settings.reminderTime}</span>
    {/if}
    <button class="btn-secondary" onclick={openSettings} title="Customize labels, prompts, fields, autosave and reminders">
      <Settings2 size={15} /> Settings
    </button>
    <button class="btn-secondary" onclick={() => void refresh()} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-secondary" onclick={() => void exportMarkdown()} disabled={exporting} title="Export all journal entries as Markdown">
      <Download size={15} /> {exporting ? "Exporting…" : "Export .md"}
    </button>
    <button class="btn-accent" onclick={goToday} disabled={selectedDate === today && !dirty}>
      <CalendarDays size={15} /> Today
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-5">
  <!-- Stats -->
  <section class="grid grid-cols-2 gap-4 lg:grid-cols-4">
    <StatCard eyebrow="Entries written" icon={BookOpen} value={summary?.total ?? 0} tone="rose">
      {#snippet sub()}
        {summary?.writtenThisMonth ?? 0} this month · {monthProgress}% of days
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Current streak" icon={Flame} value={summary?.currentStreak ?? 0} tone="warn">
      {#snippet sub()}
        Best {summary?.bestStreak ?? 0} days{summary?.todayWritten ? " · today written" : " · today is open"}
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Average mood" icon={Smile} value={summary?.averageMood ? summary.averageMood.toFixed(1) : "–"} tone="ok">
      {#snippet sub()}
        {#if summary?.averageMood}Out of 5 · {moodLabelText(Math.round(summary.averageMood))}{:else}Pick a mood to start tracking{/if}
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Average energy" icon={Zap} value={summary?.averageEnergy ? summary.averageEnergy.toFixed(1) : "–"} tone="teal">
      {#snippet sub()}
        {#if summary?.averageEnergy}{energyLabelText(Math.round(summary.averageEnergy))}{:else}No energy ratings yet{/if}
      {/snippet}
    </StatCard>
  </section>

  <div class="grid gap-5 lg:grid-cols-5">
    <!-- Editor -->
    <section class="card min-w-0 lg:col-span-3">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3 sm:px-5">
        <div class="flex min-w-0 items-center gap-2">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-rosesoft text-rose"><BookOpen size={16} /></span>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="truncate text-[14px] font-semibold tracking-[-0.01em] text-ink">{selectedLabel}</h2>
              {#if dirty}<span class="chip-warn">{settings.autosave ? "Unsaved · autosaving…" : "Unsaved"}</span>{:else if savedAt}<span class="chip-ok"><Check size={10} /> Saved {savedAt}</span>{/if}
            </div>
            <p class="truncate text-[11px] text-muted">
              {entryId > 0 ? "Editing this day's entry" : "New daily entry"} · {selectedDate} · Ctrl+S saves · Alt+←/→ changes day
            </p>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <div
            class="relative grid h-9 w-9 place-items-center rounded-full"
            style={`background: conic-gradient(var(--accent) ${completion}%, var(--surface-2) 0)`}
            title={`${completion}% complete`}
            aria-label={`Entry ${completion}% complete`}
          >
            <span class="grid h-7 w-7 place-items-center rounded-full bg-surface text-[9.5px] font-semibold tabular-nums text-ink">{completion}%</span>
          </div>
          <button class="icon-btn !h-8 !w-8" aria-label="Previous day" title="Previous day (Alt+←)" onclick={() => stepDay(-1)}><ChevronLeft size={15} /></button>
          <button class="icon-btn !h-8 !w-8" aria-label="Next day" title="Next day (Alt+→)" onclick={() => stepDay(1)} disabled={selectedDate >= today}><ChevronRight size={15} /></button>
        </div>
      </div>

      {#if editorLoading}
        <div class="space-y-3 p-5">
          <div class="h-9 w-full animate-pulse rounded bg-surface2"></div>
          <div class="h-24 w-full animate-pulse rounded bg-surface2"></div>
          <div class="h-32 w-full animate-pulse rounded bg-surface2"></div>
        </div>
      {:else}
        <div class="space-y-4 p-4 sm:p-5">
          {#if error}
            <div class="rounded-[9px] border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</div>
          {/if}

          <div>
            <label class="label" for="journal-title">Title</label>
            <input
              id="journal-title"
              class="input"
              bind:value={title}
              oninput={markDirty}
              maxlength="200"
              placeholder="Give today a title (optional)…"
            />
          </div>

          <div class="grid gap-4 {settings.showEnergy ? 'sm:grid-cols-2' : ''}">
            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="label !mb-0">Mood</span>
                {#if mood > 0}<span class="chip {moodChipClass(mood)}">{moodEmoji(mood)} {moodLabelText(mood)}</span>{/if}
              </div>
              <div class="grid grid-cols-5 gap-1.5" role="group" aria-label="Mood">
                {#each moodChoices as m (m.value)}
                  <button
                    type="button"
                    class="flex min-h-[52px] flex-col items-center justify-center gap-0.5 rounded-[9px] border px-1 py-1.5 text-center transition active:scale-95
                      {mood === m.value ? 'border-accent bg-accentsoft text-ink ring-2 ring-accent/15' : 'border-line bg-surface text-muted hover:-translate-y-0.5 hover:border-linestrong hover:text-ink'}"
                    aria-pressed={mood === m.value}
                    aria-label={`Mood ${m.value}: ${m.label}`}
                    title={m.label}
                    onclick={() => setMood(m.value)}
                  >
                    <span class="text-[18px] leading-none {mood === m.value ? 'scale-110' : ''} transition-transform" aria-hidden="true">{m.emoji}</span>
                    <span class="max-w-full truncate text-[9.5px] font-medium leading-tight">{m.label}</span>
                  </button>
                {/each}
              </div>
            </div>

            {#if settings.showEnergy}
            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="label !mb-0">Energy</span>
                {#if energy > 0}<span class="chip chip-teal">{energy}/5 · {energyLabelText(energy)}</span>{/if}
              </div>
              <div class="grid grid-cols-5 gap-1.5" role="group" aria-label="Energy">
                {#each [1, 2, 3, 4, 5] as v (v)}
                  <button
                    type="button"
                    class="flex min-h-[52px] flex-col items-center justify-center gap-0.5 rounded-[9px] border px-1 py-1.5 text-center transition active:scale-95
                      {energy === v ? 'border-teal bg-tealsoft text-teal ring-2 ring-teal/15' : 'border-line bg-surface text-muted hover:-translate-y-0.5 hover:border-linestrong hover:text-ink'}"
                    aria-pressed={energy === v}
                    aria-label={`Energy ${v}: ${energyLabelText(v)}`}
                    title={energyLabelText(v)}
                    onclick={() => setEnergy(v)}
                  >
                    <span class="flex items-end gap-[2px]" aria-hidden="true">
                      {#each [1, 2, 3, 4, 5] as bar (bar)}
                        <span class="w-[3px] rounded-full transition-colors {bar <= v ? 'bg-teal' : 'bg-line'}" style="height: {4 + bar * 4}px"></span>
                      {/each}
                    </span>
                    <span class="text-[9.5px] font-medium leading-tight">{v}</span>
                  </button>
                {/each}
              </div>
            </div>
            {/if}
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="label" for="journal-gratitude">{settings.gratitudeLabel}</label>
              <textarea
                id="journal-gratitude"
                class="input min-h-[86px] resize-y leading-relaxed"
                bind:value={gratitude}
                oninput={markDirty}
                placeholder={settings.gratitudePrompt}
              ></textarea>
            </div>
            <div>
              <label class="label" for="journal-highlights">{settings.highlightsLabel}</label>
              <textarea
                id="journal-highlights"
                class="input min-h-[86px] resize-y leading-relaxed"
                bind:value={highlights}
                oninput={markDirty}
                placeholder={settings.highlightsPrompt}
              ></textarea>
            </div>
          </div>

          {#if settings.showChallenges}
          <div>
            <label class="label" for="journal-challenges">{settings.challengesLabel}</label>
            <textarea
              id="journal-challenges"
              class="input min-h-[70px] resize-y leading-relaxed"
              bind:value={challenges}
              oninput={markDirty}
              placeholder={settings.challengesPrompt}
            ></textarea>
          </div>
          {/if}

          <div>
            <div class="mb-1.5 flex items-center justify-between">
              <span class="label !mb-0">{settings.reflectionLabel}</span>
              <div class="flex items-center gap-1 rounded-[7px] border border-line bg-surface2/60 p-0.5">
                <button
                  type="button"
                  class="inline-flex h-7 items-center gap-1 rounded-[5px] px-2 text-[11px] font-medium transition {preview ? 'text-muted hover:text-ink' : 'bg-surface text-ink shadow-sm'}"
                  onclick={() => (preview = false)}
                  aria-pressed={!preview}
                >
                  <Pencil size={11} /> Write
                </button>
                <button
                  type="button"
                  class="inline-flex h-7 items-center gap-1 rounded-[5px] px-2 text-[11px] font-medium transition {preview ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
                  onclick={() => (preview = true)}
                  aria-pressed={preview}
                >
                  <Eye size={11} /> Preview
                </button>
              </div>
            </div>
            {#if currentPrompt}
              <div class="mb-2 flex flex-wrap items-center gap-2 rounded-[9px] border border-line bg-surface2/40 px-2.5 py-2">
                <Sparkles size={12} class="shrink-0 text-accent" />
                <span class="min-w-0 flex-1 truncate text-[11.5px] text-ink2" title={currentPrompt}>{currentPrompt}</span>
                <div class="flex shrink-0 items-center gap-1">
                  <button type="button" class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={shufflePrompt} title="Show another reflection prompt" aria-label="Shuffle reflection prompt">
                    <Shuffle size={11} /> Shuffle
                  </button>
                  <button type="button" class="btn-secondary !h-7 !px-2 !text-[11px]" onclick={insertPrompt} title="Insert this prompt as a Markdown quote">
                    Insert
                  </button>
                </div>
              </div>
            {/if}
            {#if preview}
              <div class="min-h-[130px] rounded-[8px] border border-line bg-surface px-3.5 py-3 text-sm text-ink">
                {#if reflectionMd.trim()}
                  <MarkdownView content={reflectionMd} />
                {:else}
                  <p class="text-[13px] text-muted">Nothing to preview yet. Write a reflection in Markdown, then preview it here.</p>
                {/if}
              </div>
            {:else}
              <textarea
                class="input min-h-[140px] resize-y font-sans leading-relaxed"
                bind:value={reflectionMd}
                oninput={markDirty}
                placeholder={settings.reflectionPrompt}
                aria-label="Reflection in Markdown"
              ></textarea>
            {/if}
            <div class="mt-1 flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted">
              <span>Markdown supported · {settings.autosave ? `autosave after ${settings.autosaveSeconds}s` : "manual save"} · Ctrl+S saves</span>
              <span>{wordCount()} words</span>
            </div>
          </div>

          <div>
            <span class="label">Tags</span>
            <ProjectTagInput bind:tags id="journal-tags" placeholder="Add a tag and press Enter… (calm, work, gratitude)" />
          </div>

          <div>
            <div class="mb-1.5 flex items-center justify-between gap-2">
              <span class="label !mb-0 inline-flex items-center gap-1.5"><Mic size={12} class="text-rose" /> Audio memos</span>
              {#if attachments.length > 0}<span class="chip-neutral">{attachments.length}</span>{/if}
            </div>
            <div class="rounded-[9px] border border-line bg-surface2/30 p-2.5">
              <VoiceRecorder
                transcribe={false}
                prefix="journal-memo"
                bind:this={memoRecorder}
                disabled={editorLoading || saving || (!hasContent() && entryId <= 0)}
                onAudio={handleAudioMemo}
                onActiveChange={setMemoVoiceActive}
              />
              {#if !hasContent() && entryId <= 0}
                <p class="mt-1.5 text-[11px] leading-snug text-muted">Save the entry first (write something or pick a mood) to attach audio memos.</p>
              {:else if entryId <= 0}
                <p class="mt-1.5 text-[11px] leading-snug text-muted">The entry is saved automatically before the audio memo is attached.</p>
              {:else}
                <p class="mt-1.5 text-[11px] leading-snug text-muted">Record or upload an audio memo (up to 25 MB) and it is stored with this day's entry.</p>
              {/if}
              {#if attachments.length > 0}
                <div class="mt-2 flex flex-col gap-1.5">
                  {#each attachments as att (att.id)}
                    <AudioMemoPlayer
                      id={att.id}
                      fileName={att.fileName}
                      mime={att.mime}
                      sizeBytes={att.sizeBytes}
                      pending={att.pending}
                      load={loadJournalAttachment}
                      onDelete={() => (deletingAttachment = att)}
                      deleting={deleteAttachmentBusy}
                    />
                  {/each}
                </div>
              {/if}
            </div>
          </div>
        </div>
      {/if}

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-surface2/30 px-4 py-3 sm:px-5">
        <div class="flex items-center gap-2 text-[11px] text-muted">
          {#if entryId > 0}
            <button class="btn-danger btn-sm" onclick={deleteCurrent}><Trash2 size={13} /> Delete</button>
          {:else}
            <span class="inline-flex items-center gap-1.5"><Sparkles size={12} class="text-accent" /> New entry for {selectedLabel.toLowerCase()}</span>
          {/if}
        </div>
        <button class="btn-accent" onclick={() => void save()} disabled={saving || !hasContent()}>
          <Save size={15} /> {saving ? "Saving…" : "Save entry"}
        </button>
      </div>
    </section>

    <!-- Calendar -->
    <section class="card min-w-0 self-start lg:col-span-2">
      <div class="flex items-center justify-between border-b border-line px-4 py-3">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-accentsoft text-accent"><CalendarDays size={14} /></span>
          <h2 class="text-[13px] font-semibold text-ink">{monthLabel}</h2>
        </div>
        <div class="flex items-center gap-1">
          <button class="icon-btn !h-8 !w-8" aria-label="Previous month" onclick={() => changeMonth(-1)}><ChevronLeft size={15} /></button>
          <button class="icon-btn !h-8 !w-8" aria-label="Next month" onclick={() => changeMonth(1)}><ChevronRight size={15} /></button>
        </div>
      </div>
      <div class="p-3 sm:p-4">
        <div class="grid grid-cols-7 gap-1 text-center">
          {#each weekdays as day (day)}
            <div class="pb-1 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">{day.slice(0, 1)}</div>
          {/each}
          {#each calendarCells as cell (cell.key)}
            {#if !cell.date}
              <div class="aspect-square"></div>
            {:else}
              {@const cellEntry = cell.entry}
              <button
                type="button"
                class="relative flex aspect-square min-h-9 flex-col items-center justify-center rounded-[8px] border text-[12px] font-medium transition
                  {cell.date === selectedDate ? 'border-accent ring-2 ring-accent/20' : 'border-transparent hover:border-line'}
                  {cell.isFuture ? 'cursor-default text-muted/40' : cellEntry ? moodCellClass(cellEntry.mood || 0) : 'text-ink2 hover:bg-surface2'}
                  {cell.isToday && cell.date !== selectedDate ? 'border-teal/50' : ''}"
                disabled={cell.isFuture}
                aria-label={`${cell.date}${cellEntry ? ` · ${cellEntry.title || moodLabelText(cellEntry.mood)}` : ""}`}
                aria-pressed={cell.date === selectedDate}
                title={cellEntry ? `${cellEntry.title || "Journal entry"}${cellEntry.mood ? " · " + moodLabelText(cellEntry.mood) : ""}` : cell.date}
                onclick={() => selectDate(cell.date)}
              >
                <span>{cell.day}</span>
                {#if cellEntry}
                  <span class="absolute bottom-1 h-1 w-1 rounded-full {cellEntry.mood >= 4 ? 'bg-ok' : cellEntry.mood === 1 || cellEntry.mood === 2 ? 'bg-warn' : 'bg-accent/70'}"></span>
                {/if}
              </button>
            {/if}
          {/each}
        </div>
        <div class="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line pt-3 text-[10.5px] text-muted">
          <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full bg-ok"></span>Good mood</span>
          <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full bg-warn"></span>Low mood</span>
          <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full bg-accent/70"></span>Entry</span>
        </div>
      </div>
      {#if summary && (summary.moodCounts?.length ?? 0) > 0}
        <div class="border-t border-line px-4 py-3">
          <div class="mb-2 text-[10px] font-semibold uppercase tracking-[0.14em] text-muted">Mood distribution</div>
          <div class="space-y-1.5">
            {#each moodChoices as m (m.value)}
              {@const count = summary.moodCounts?.find((c) => c.mood === m.value)?.count ?? 0}
              {@const max = Math.max(...(summary.moodCounts ?? []).map((c) => c.count), 1)}
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-md px-1 py-0.5 text-[11px] transition hover:bg-surface2
                  {filterMood === m.value ? 'bg-accentsoft' : ''}"
                aria-pressed={filterMood === m.value}
                title={`${filterMood === m.value ? "Clear mood filter" : "Filter entries by"} ${m.label}`}
                onclick={() => toggleMoodFilter(m.value)}
              >
                <span class="w-16 shrink-0 truncate text-left text-muted">{m.emoji} {m.label}</span>
                <div class="h-2 min-w-0 flex-1 overflow-hidden rounded-full bg-surface2">
                  <div class="h-full rounded-full {filterMood === m.value ? 'bg-accent' : 'bg-accent/60'}" style="width: {Math.round((count / max) * 100)}%"></div>
                </div>
                <span class="w-5 shrink-0 text-right tabular-nums text-muted">{count}</span>
              </button>
            {/each}
          </div>
        </div>
      {/if}
    </section>
  </div>

  <!-- Recent entries -->
  <section class="card">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3 sm:px-5">
      <div class="flex items-center gap-2">
        <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-rosesoft text-rose"><BookOpen size={14} /></span>
        <h2 class="text-[13px] font-semibold text-ink">Entries</h2>
        <span class="chip-neutral">{entries.length}{entries.length === 60 ? "+" : ""}</span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative">
          <Search size={13} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
          <input
            class="input !h-8 !w-[180px] !py-1 !pl-8 text-xs sm:!w-[220px]"
            bind:value={search}
            placeholder="Search entries…"
            aria-label="Search journal entries"
          />
        </div>
        <select class="input !h-8 !w-[130px] !py-1 text-xs" bind:value={filterMood} aria-label="Filter by mood">
          <option value={0}>All moods</option>
          {#each moodChoices as m (m.value)}
            <option value={m.value}>{m.emoji} {m.label}</option>
          {/each}
        </select>
      </div>
    </div>

    {#if listError}
      <div class="p-4 text-[13px] text-bad">{listError}</div>
    {:else if loading}
      <div class="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-3 sm:p-5">
        {#each Array(6) as _, i (i)}
          <div class="h-32 animate-pulse rounded-[10px] bg-surface2"></div>
        {/each}
      </div>
    {:else if entries.length === 0}
      <div class="p-4 sm:p-5">
        <EmptyState
          icon={BookOpen}
          title={search.trim() || filterMood > 0 ? "No matching entries" : "Your journal starts today"}
          hint={search.trim() || filterMood > 0 ? "Try a different search or clear the mood filter." : "Pick a mood, write a highlight and save your first daily entry. It takes under a minute."}
          tone="bg-rosesoft text-rose"
        >
          {#snippet action()}
            {#if search.trim() || filterMood > 0}
              <button class="btn-secondary btn-sm" onclick={() => { search = ""; filterMood = 0; }}>Clear filters</button>
            {:else}
              <button class="btn-accent btn-sm" onclick={goToday}><Pencil size={13} /> Write today's entry</button>
            {/if}
          {/snippet}
        </EmptyState>
      </div>
    {:else}
      <div class="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-3 sm:p-5">
        {#each entries as e (e.id)}
          <article
            class="group flex min-w-0 flex-col rounded-[10px] border p-3.5 transition
              {e.date === selectedDate ? 'border-accent/50 bg-accentsoft/30' : 'border-line bg-surface hover:border-linestrong hover:bg-surface2/30'}"
          >
            <div class="flex items-start justify-between gap-2">
              <button class="min-w-0 text-left" onclick={() => openEntry(e)}>
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="chip-neutral">{friendlyJournalDate(e.date, today)}</span>
                  {#if e.mood > 0}<span class="chip {moodChipClass(e.mood)}">{moodEmoji(e.mood)} {moodLabelText(e.mood)}</span>{/if}
                  {#if e.energy > 0}<span class="chip chip-teal"><Zap size={10} /> {e.energy}/5</span>{/if}
                </div>
                <h3 class="mt-2 line-clamp-1 text-[13px] font-semibold text-ink">{e.title || "Untitled day"}</h3>
              </button>
              <button class="btn-ghost !h-7 !w-7 shrink-0 !px-0 text-muted opacity-70 hover:text-bad sm:opacity-0 sm:group-hover:opacity-100" aria-label={`Delete entry ${e.date}`} onclick={() => openDelete(e)}>
                <Trash2 size={13} />
              </button>
            </div>
            {#if e.excerpt}
              <p class="mt-1.5 line-clamp-2 text-[12px] leading-relaxed text-muted">{e.excerpt}</p>
            {/if}
            {#if (e.tags ?? []).length > 0}
              <div class="mt-2 flex flex-wrap gap-1">
                {#each e.tags ?? [] as t (t)}
                  <span class="chip-neutral">#{t}</span>
                {/each}
              </div>
            {/if}
            <div class="mt-auto flex items-center justify-between gap-2 pt-3 text-[10.5px] text-muted">
              <span>{e.wordCount} words</span>
              <button class="inline-flex items-center gap-1 font-medium text-ink2 hover:text-ink" onclick={() => openEntry(e)}>
                Open <ChevronRight size={11} />
              </button>
            </div>
          </article>
        {/each}
      </div>
    {/if}
  </section>
</div>

{#if settingsOpen}
  <Modal
    title="Journal settings"
    subtitle="Shape the daily check-in around how you think: labels, prompts, visible sections and autosave."
    onclose={settingsBusy ? () => {} : () => (settingsOpen = false)}
    wide
  >
    <form class="space-y-4" onsubmit={saveSettingsModal}>
      {#if settingsError}
        <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{settingsError}</div>
      {/if}

      <div>
        <div class="label">Mood scale labels (1 → 5)</div>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
          {#each [0, 1, 2, 3, 4] as i (i)}
            <div>
              <label class="mb-1 block text-[10px] uppercase tracking-[0.08em] text-muted" for={`mood-label-${i}`}>Level {i + 1}</label>
              <input id={`mood-label-${i}`} class="input !h-9 text-xs" maxlength="30" bind:value={settingsDraft.moodLabels[i]} aria-label={`Mood ${i + 1} label`} />
            </div>
          {/each}
        </div>
      </div>

      <div>
        <div class="label">Energy scale labels (1 → 5)</div>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
          {#each [0, 1, 2, 3, 4] as i (i)}
            <div>
              <label class="mb-1 block text-[10px] uppercase tracking-[0.08em] text-muted" for={`energy-label-${i}`}>Level {i + 1}</label>
              <input class="input !h-9 text-xs" maxlength="30" bind:value={settingsDraft.energyLabels[i]} aria-label={`Energy ${i + 1} label`} />
            </div>
          {/each}
        </div>
      </div>

      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="set-grat-label">Gratitude section label</label>
          <input id="set-grat-label" class="input !h-9 text-xs" maxlength="60" bind:value={settingsDraft.gratitudeLabel} />
        </div>
        <div>
          <label class="label" for="set-grat-prompt">Gratitude placeholder</label>
          <input id="set-grat-prompt" class="input !h-9 text-xs" maxlength="200" bind:value={settingsDraft.gratitudePrompt} />
        </div>
        <div>
          <label class="label" for="set-high-label">Highlights section label</label>
          <input id="set-high-label" class="input !h-9 text-xs" maxlength="60" bind:value={settingsDraft.highlightsLabel} />
        </div>
        <div>
          <label class="label" for="set-high-prompt">Highlights placeholder</label>
          <input id="set-high-prompt" class="input !h-9 text-xs" maxlength="200" bind:value={settingsDraft.highlightsPrompt} />
        </div>
        <div>
          <label class="label" for="set-chal-label">Challenges section label</label>
          <input id="set-chal-label" class="input !h-9 text-xs" maxlength="60" bind:value={settingsDraft.challengesLabel} />
        </div>
        <div>
          <label class="label" for="set-chal-prompt">Challenges placeholder</label>
          <input id="set-chal-prompt" class="input !h-9 text-xs" maxlength="200" bind:value={settingsDraft.challengesPrompt} />
        </div>
        <div>
          <label class="label" for="set-refl-label">Reflection section label</label>
          <input id="set-refl-label" class="input !h-9 text-xs" maxlength="60" bind:value={settingsDraft.reflectionLabel} />
        </div>
        <div>
          <label class="label" for="set-refl-prompt">Reflection placeholder</label>
          <input id="set-refl-prompt" class="input !h-9 text-xs" maxlength="300" bind:value={settingsDraft.reflectionPrompt} />
        </div>
      </div>

      <div>
        <label class="label" for="set-prompts">Reflection prompt library (one per line)</label>
        <textarea id="set-prompts" class="input min-h-[110px] resize-y text-xs leading-relaxed" rows="5" bind:value={promptsDraft} placeholder="What mattered most today?&#10;One small win to remember"></textarea>
        <p class="mt-1 text-[11px] text-muted">These prompts power the Shuffle and Insert buttons above the reflection editor. One to 20 prompts.</p>
      </div>

      <div class="grid gap-3 rounded-lg border border-line bg-surface2/40 p-3 sm:grid-cols-2">
        <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
          <input type="checkbox" bind:checked={settingsDraft.showEnergy} /> Show energy picker
        </label>
        <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
          <input type="checkbox" bind:checked={settingsDraft.showChallenges} /> Show challenges &amp; lessons
        </label>
        <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
          <input type="checkbox" bind:checked={settingsDraft.autosave} /> Autosave while typing
        </label>
        <div class="flex items-center gap-2">
          <label class="text-[12.5px] text-ink2" for="set-autosave-sec">Autosave delay</label>
          <input id="set-autosave-sec" type="number" min="1" max="30" class="input !h-8 !w-20 !py-1 text-center text-xs" bind:value={settingsDraft.autosaveSeconds} disabled={!settingsDraft.autosave} />
          <span class="text-[11px] text-muted">seconds (1–30)</span>
        </div>
      </div>

      <div class="rounded-lg border border-line bg-surface2/40 p-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] font-medium text-ink">
            <input type="checkbox" bind:checked={settingsDraft.reminderEnabled} /> Daily journal reminder
          </label>
          <div class="flex items-center gap-2">
            <label class="text-[11.5px] text-muted" for="set-reminder-time">Remind at</label>
            <input
              id="set-reminder-time"
              type="time"
              class="input !h-8 !w-auto !px-2.5 !py-1 text-xs"
              aria-label="Journal reminder time"
              bind:value={settingsDraft.reminderTime}
              disabled={!settingsDraft.reminderEnabled}
            />
          </div>
        </div>
        <p class="mt-1.5 text-[11px] leading-relaxed text-muted">
          Sends one notification when the time passes and today's entry is still empty. Skipped on days you already wrote. Delivered while Persona is running.
        </p>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
        <button type="button" class="btn-ghost !h-8 !px-2 !text-[11.5px]" onclick={resetSettingsDraft} disabled={settingsBusy}>
          <RotateCcw size={12} /> Reset to defaults
        </button>
        <div class="flex items-center gap-2">
          <button type="button" class="btn-secondary" onclick={() => (settingsOpen = false)} disabled={settingsBusy}>Cancel</button>
          <button type="submit" class="btn-accent" disabled={settingsBusy}>
            <Save size={14} /> {settingsBusy ? "Saving…" : "Save settings"}
          </button>
        </div>
      </div>
    </form>
  </Modal>
{/if}

{#if deleteTarget}
  <ConfirmDialog
    title="Delete journal entry?"
    message={`This removes the entry for ${friendlyJournalDate(deleteTarget.date, today)} (${deleteTarget.title || "untitled"}) and its audio memos. This cannot be undone.`}
    confirmLabel="Delete entry"
    busy={deleting}
    onconfirm={confirmDelete}
    onclose={() => (deleteTarget = null)}
  />
{/if}

{#if deletingAttachment}
  <ConfirmDialog
    title="Remove audio memo?"
    message={`Remove "${deletingAttachment.fileName}" from this journal entry? The stored audio file will be deleted.`}
    confirmLabel="Remove memo"
    busy={deleteAttachmentBusy}
    onconfirm={() => void confirmDeleteAttachment()}
    onclose={() => {
      if (!deleteAttachmentBusy) deletingAttachment = null;
    }}
  />
{/if}
