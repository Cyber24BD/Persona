<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import StatCard from "../components/StatCard.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProjectTagInput from "../components/ProjectTagInput.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import * as JournalService from "../../../bindings/persona/journalservice";
  import type { Entry, Summary } from "../../../bindings/persona/internal/modules/journal/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { todayISO, addDays, parseISODate } from "../tasks";
  import {
    moodOptions,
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
    preview = false;
    savedAt = formatSavedTime(e.updatedAt);
  }

  function resetEditor(date: string) {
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
    preview = false;
    savedAt = "";
    dirty = false;
  }

  function formatSavedTime(iso: string): string {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return "";
    return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  }

  function markDirty() {
    dirty = true;
  }

  function setMood(value: number) {
    mood = mood === value ? 0 : value;
    markDirty();
  }

  function setEnergy(value: number) {
    energy = energy === value ? 0 : value;
    markDirty();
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

  onMount(() => {
    today = todayISO();
    selectedDate = today;
    monthCursor = today.slice(0, 7);
    loading = true;
    void Promise.all([loadSummary(), loadEntries(), loadMonth()]).finally(() => (loading = false));
    void loadEditor(today, true);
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

<PageHeader
  eyebrow="Grow"
  title="Journal"
  subtitle="A calm daily check-in: mood, energy, gratitude, highlights and reflection. One entry per day, all stored locally."
>
  {#snippet actions()}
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
        {#if summary?.averageMood}Out of 5 · {moodLabel(Math.round(summary.averageMood))}{:else}Pick a mood to start tracking{/if}
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Average energy" icon={Zap} value={summary?.averageEnergy ? summary.averageEnergy.toFixed(1) : "–"} tone="teal">
      {#snippet sub()}
        {#if summary?.averageEnergy}{energyLabel(Math.round(summary.averageEnergy))}{:else}No energy ratings yet{/if}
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
            <div class="flex items-center gap-2">
              <h2 class="truncate text-[14px] font-semibold tracking-[-0.01em] text-ink">{selectedLabel}</h2>
              {#if dirty}<span class="chip-warn">Unsaved</span>{:else if savedAt}<span class="chip-ok"><Check size={10} /> Saved {savedAt}</span>{/if}
            </div>
            <p class="truncate text-[11px] text-muted">
              {entryId > 0 ? "Editing this day's entry" : "New daily entry"} · {selectedDate}
            </p>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <button class="icon-btn !h-8 !w-8" aria-label="Previous day" onclick={() => stepDay(-1)}><ChevronLeft size={15} /></button>
          <button class="icon-btn !h-8 !w-8" aria-label="Next day" onclick={() => stepDay(1)} disabled={selectedDate >= today}><ChevronRight size={15} /></button>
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

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="label !mb-0">Mood</span>
                {#if mood > 0}<span class="chip {moodChipClass(mood)}">{moodEmoji(mood)} {moodLabel(mood)}</span>{/if}
              </div>
              <div class="grid grid-cols-5 gap-1.5" role="group" aria-label="Mood">
                {#each moodOptions as m (m.value)}
                  <button
                    type="button"
                    class="flex min-h-[52px] flex-col items-center justify-center gap-0.5 rounded-[9px] border px-1 py-1.5 text-center transition
                      {mood === m.value ? 'border-accent bg-accentsoft text-ink ring-2 ring-accent/15' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                    aria-pressed={mood === m.value}
                    aria-label={`Mood ${m.value}: ${m.label}`}
                    onclick={() => setMood(m.value)}
                  >
                    <span class="text-[18px] leading-none" aria-hidden="true">{m.emoji}</span>
                    <span class="text-[9.5px] font-medium leading-tight">{m.label}</span>
                  </button>
                {/each}
              </div>
            </div>

            <div>
              <div class="mb-1.5 flex items-center justify-between">
                <span class="label !mb-0">Energy</span>
                {#if energy > 0}<span class="chip chip-teal">{energy}/5 · {energyLabel(energy)}</span>{/if}
              </div>
              <div class="grid grid-cols-5 gap-1.5" role="group" aria-label="Energy">
                {#each [1, 2, 3, 4, 5] as v (v)}
                  <button
                    type="button"
                    class="flex min-h-[52px] flex-col items-center justify-center gap-0.5 rounded-[9px] border px-1 py-1.5 text-center transition
                      {energy === v ? 'border-teal bg-tealsoft text-teal ring-2 ring-teal/15' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                    aria-pressed={energy === v}
                    aria-label={`Energy ${v}: ${energyLabel(v)}`}
                    onclick={() => setEnergy(v)}
                  >
                    <span class="flex items-end gap-[2px]" aria-hidden="true">
                      {#each [1, 2, 3, 4, 5] as bar (bar)}
                        <span class="w-[3px] rounded-full {bar <= v ? 'bg-teal' : 'bg-line'}" style="height: {4 + bar * 4}px"></span>
                      {/each}
                    </span>
                    <span class="text-[9.5px] font-medium leading-tight">{v}</span>
                  </button>
                {/each}
              </div>
            </div>
          </div>

          <div class="grid gap-4 sm:grid-cols-2">
            <div>
              <label class="label" for="journal-gratitude">Gratitude</label>
              <textarea
                id="journal-gratitude"
                class="input min-h-[86px] resize-y leading-relaxed"
                bind:value={gratitude}
                oninput={markDirty}
                placeholder="Three things I'm grateful for…"
              ></textarea>
            </div>
            <div>
              <label class="label" for="journal-highlights">Highlights</label>
              <textarea
                id="journal-highlights"
                class="input min-h-[86px] resize-y leading-relaxed"
                bind:value={highlights}
                oninput={markDirty}
                placeholder="What went well today?"
              ></textarea>
            </div>
          </div>

          <div>
            <label class="label" for="journal-challenges">Challenges & lessons</label>
            <textarea
              id="journal-challenges"
              class="input min-h-[70px] resize-y leading-relaxed"
              bind:value={challenges}
              oninput={markDirty}
              placeholder="What was hard? What did you learn?"
            ></textarea>
          </div>

          <div>
            <div class="mb-1.5 flex items-center justify-between">
              <span class="label !mb-0">Reflection</span>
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
                placeholder="Write freely in Markdown… What mattered today? What do you want to carry into tomorrow?"
                aria-label="Reflection in Markdown"
              ></textarea>
            {/if}
            <div class="mt-1 flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted">
              <span>Markdown supported · plain text stays on this device</span>
              <span>{wordCount()} words</span>
            </div>
          </div>

          <div>
            <span class="label">Tags</span>
            <ProjectTagInput bind:tags id="journal-tags" placeholder="Add a tag and press Enter… (calm, work, gratitude)" />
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
                aria-label={`${cell.date}${cellEntry ? ` · ${cellEntry.title || moodLabel(cellEntry.mood)}` : ""}`}
                aria-pressed={cell.date === selectedDate}
                title={cellEntry ? `${cellEntry.title || "Journal entry"}${cellEntry.mood ? " · " + moodLabel(cellEntry.mood) : ""}` : cell.date}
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
            {#each moodOptions as m (m.value)}
              {@const count = summary.moodCounts?.find((c) => c.mood === m.value)?.count ?? 0}
              {@const max = Math.max(...(summary.moodCounts ?? []).map((c) => c.count), 1)}
              <div class="flex items-center gap-2 text-[11px]">
                <span class="w-16 shrink-0 text-muted">{m.emoji} {m.label}</span>
                <div class="h-2 min-w-0 flex-1 overflow-hidden rounded-full bg-surface2">
                  <div class="h-full rounded-full bg-accent/60" style="width: {Math.round((count / max) * 100)}%"></div>
                </div>
                <span class="w-5 shrink-0 text-right tabular-nums text-muted">{count}</span>
              </div>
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
          {#each moodOptions as m (m.value)}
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
                  {#if e.mood > 0}<span class="chip {moodChipClass(e.mood)}">{moodEmoji(e.mood)} {moodLabel(e.mood)}</span>{/if}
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

{#if deleteTarget}
  <ConfirmDialog
    title="Delete journal entry?"
    message={`This removes the entry for ${friendlyJournalDate(deleteTarget.date, today)} (${deleteTarget.title || "untitled"}). This cannot be undone.`}
    confirmLabel="Delete entry"
    busy={deleting}
    onconfirm={confirmDelete}
    onclose={() => (deleteTarget = null)}
  />
{/if}
