<script lang="ts">
  import { onMount } from "svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import HabitFormModal from "../components/HabitFormModal.svelte";
  import HabitLogModal from "../components/HabitLogModal.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitDetail, HabitLog } from "../../../bindings/persona/internal/modules/habits/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import {
    habitIcon,
    habitTint,
    habitTypeLabel,
    habitTargetText,
    formatHabitValue,
    dayTargetValue,
    dayState,
    moodMeta,
    weekDayLabels,
  } from "../habits";
  import { todayISO, formatDay, formatISODate, parseISODate, addDays } from "../tasks";
  import {
    ArrowLeft,
    Flame,
    Trophy,
    Percent,
    CalendarCheck,
    Pencil,
    Archive,
    ArchiveRestore,
    Trash2,
    Plus,
    ChevronLeft,
    ChevronRight,
    Clock,
    Check,
    RefreshCw,
  } from "lucide-svelte";

  let { habitId, onBack }: { habitId: number; onBack: () => void } = $props();

  let detail = $state<HabitDetail | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let today = $state(todayISO());
  let monthCursor = $state<{ year: number; month: number }>({ year: 0, month: 0 });

  let showEdit = $state(false);
  let archiving = $state(false);
  let confirmDelete = $state(false);
  let deleting = $state(false);
  let logModal = $state<{ date: string; log: HabitLog | null } | null>(null);
  let confirmLog = $state<HabitLog | null>(null);
  let deletingLog = $state(false);

  const habit = $derived(detail?.habit ?? null);
  const stats = $derived(detail?.stats ?? null);
  const logs = $derived(detail?.logs ?? []);
  const Icon = $derived(habitIcon(habit?.icon ?? "flame"));
  const logByDate = $derived.by(() => {
    const map = new Map<string, HabitLog>();
    for (const l of logs) map.set(l.date, l);
    return map;
  });
  const startDate = $derived.by(() => {
    if (!habit) return "";
    let s = habit.startDate;
    for (const l of logs) {
      if (!s || l.date < s) s = l.date;
    }
    if (!s && habit.createdAt) {
      const d = new Date(habit.createdAt);
      if (!isNaN(d.getTime())) s = formatISODate(d);
    }
    return s;
  });

  const currentMonth = $derived.by(() => {
    const d = parseISODate(today);
    return { year: d.getFullYear(), month: d.getMonth() };
  });
  const isCurrentMonth = $derived(monthCursor.year === currentMonth.year && monthCursor.month === currentMonth.month);
  const monthLabel = $derived(new Date(monthCursor.year, monthCursor.month, 1).toLocaleDateString(undefined, { month: "long", year: "numeric" }));

  interface HeatCell {
    date: string;
    day: number;
    state: ReturnType<typeof dayState> | "outside";
  }

  const heatCells = $derived.by<HeatCell[]>(() => {
    if (!habit) return [];
    const first = new Date(monthCursor.year, monthCursor.month, 1);
    const daysInMonth = new Date(monthCursor.year, monthCursor.month + 1, 0).getDate();
    const lead = (first.getDay() + 6) % 7;
    const cells: HeatCell[] = [];
    for (let i = 0; i < lead; i++) cells.push({ date: "", day: 0, state: "outside" });
    for (let d = 1; d <= daysInMonth; d++) {
      const date = formatISODate(new Date(monthCursor.year, monthCursor.month, d));
      cells.push({ date, day: d, state: dayState(habit, logByDate.get(date), date, today, startDate) });
    }
    while (cells.length % 7 !== 0) cells.push({ date: "", day: 0, state: "outside" });
    return cells;
  });

  interface WeekBar {
    start: string;
    label: string;
    value: number;
    target: number;
    pct: number;
    done: boolean;
    current: boolean;
  }

  const weekBars = $derived.by<WeekBar[]>(() => {
    if (!habit) return [];
    const bars: WeekBar[] = [];
    const curWeek = weekStartOf(today);
    const target = dayTargetValue(habit);
    for (let i = 7; i >= 0; i--) {
      const ws = addDays(curWeek, -7 * i);
      const we = addDays(ws, 6);
      let value = 0;
      let slipped = false;
      for (const l of logs) {
        if (l.date < ws || l.date > we) continue;
        if (habit.kind === "avoid") {
          if (l.value < 1) slipped = true;
          else value++;
        } else if (l.value >= target) {
          value++;
        }
      }
      let targetCount: number;
      let done: boolean;
      if (habit.kind === "avoid") {
        targetCount = 7;
        done = !slipped && value >= 7;
      } else if (habit.targetType === "weekly") {
        targetCount = habit.timesPerWeek || 1;
        done = value >= targetCount;
      } else {
        targetCount = 7;
        done = value >= 7;
      }
      const pct = targetCount > 0 ? Math.min(100, Math.round((value / targetCount) * 100)) : 0;
      bars.push({
        start: ws,
        label: formatDay(ws),
        value,
        target: targetCount,
        pct,
        done,
        current: ws === curWeek,
      });
    }
    return bars;
  });

  function weekStartOf(date: string): string {
    const d = parseISODate(date);
    const wd = (d.getDay() + 6) % 7;
    d.setDate(d.getDate() - wd);
    return formatISODate(d);
  }

  function cellTitle(c: HeatCell): string {
    if (c.state === "outside") return "";
    const label = c.state === "done" ? "Done" : c.state === "partial" ? "Partial" : c.state === "slipped" ? "Slipped" : c.state === "missed" ? "Missed" : "No check-in";
    return `${formatDay(c.date, true)} — ${label}`;
  }

  function cellClass(c: HeatCell): string {
    const base = "relative flex aspect-square w-full items-center justify-center rounded-[8px] border text-[11px] font-medium transition";
    const ring = c.date === today ? " ring-2 ring-accent/60 ring-offset-1 ring-offset-surface" : "";
    switch (c.state) {
      case "done":
        return `${base} border-transparent text-white${ring}`;
      case "partial":
        return `${base}${ring}`;
      case "slipped":
        return `${base} border-bad/40 bg-badsoft text-bad${ring}`;
      case "missed":
        return `${base} border-bad/15 bg-badsoft/40 text-bad/70${ring}`;
      case "outside":
        return `${base} border-transparent`;
      default:
        return `${base} border-line bg-surface text-muted/60${ring}`;
    }
  }

  function cellStyle(c: HeatCell): string {
    if (!habit) return "";
    if (c.state === "done") return `background:${habit.color};color:white`;
    if (c.state === "partial") return `background:${habitTint(habit.color, "55")};border-color:${habitTint(habit.color, "99")};color:var(--ink)`;
    return "";
  }

  function logValueText(l: HabitLog): string {
    if (!habit) return "";
    if (habit.kind === "avoid") return l.value >= 1 ? "Stayed clean" : "Slipped";
    if (habit.targetType === "check" || habit.targetType === "weekly") return l.value >= 1 ? "Done" : "Not done";
    const unit = habit.unit || (habit.targetType === "duration" ? "min" : "");
    return `${formatHabitValue(l.value)} / ${formatHabitValue(habit.targetValue)}${unit ? " " + unit : ""}`;
  }

  function logIsSuccess(l: HabitLog): boolean {
    if (!habit) return false;
    if (habit.kind === "avoid") return l.value >= 1;
    return l.value >= dayTargetValue(habit);
  }

  onMount(() => {
    const d = parseISODate(today);
    monthCursor = { year: d.getFullYear(), month: d.getMonth() };
    void load();
    const off = onChanged((e) => {
      if (e.module === "habits") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    today = todayISO();
    try {
      detail = await HabitsService.GetHabit(habitId, today);
    } catch (e) {
      error = errorMessage(e);
      if (!silent) detail = null;
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  function shiftMonth(delta: number) {
    const d = new Date(monthCursor.year, monthCursor.month + delta, 1);
    monthCursor = { year: d.getFullYear(), month: d.getMonth() };
  }

  function openLogFor(date: string, existing: HabitLog | null) {
    if (!habit) return;
    if (habit.archivedAt) {
      toasts.error("Restore the habit before logging.");
      return;
    }
    if (date > today) return;
    logModal = { date, log: existing };
  }

  async function toggleArchived() {
    if (!habit || archiving) return;
    archiving = true;
    try {
      const want = !habit.archivedAt;
      const h = await HabitsService.SetHabitArchived(habit.id, want);
      toasts.success(want ? "Habit archived" : "Habit restored");
      if (detail) detail = { ...detail, habit: h };
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      archiving = false;
    }
  }

  async function deleteHabit() {
    if (!habit || deleting) return;
    deleting = true;
    try {
      const name = habit.name;
      await HabitsService.DeleteHabit(habit.id);
      toasts.success(`"${name}" deleted`);
      confirmDelete = false;
      onBack();
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmDelete = false;
    } finally {
      deleting = false;
    }
  }

  async function deleteLog() {
    if (!confirmLog || !habit || deletingLog) return;
    deletingLog = true;
    try {
      await HabitsService.DeleteHabitLog(habit.id, confirmLog.date);
      toasts.success("Check-in removed");
      confirmLog = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmLog = null;
    } finally {
      deletingLog = false;
    }
  }
</script>

<div class="mb-6">
  <nav class="mb-2 text-[12px] text-muted" aria-label="Breadcrumb">
    <button class="inline-flex min-h-8 min-w-8 -ml-1 items-center rounded px-1 transition hover:text-ink" onclick={onBack}>Habits</button>
    <span class="mx-1.5">/</span>
    <span class="text-ink2">{habit?.name ?? "Habit"}</span>
  </nav>

  {#if loading && !detail}
    <div class="space-y-4">
      <div class="h-14 w-2/3 animate-pulse rounded-lg bg-surface2"></div>
      <div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {#each Array(4) as _, i (i)}
          <div class="card h-24 animate-pulse bg-surface2/40"></div>
        {/each}
      </div>
    </div>
  {:else if error && !detail}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <p class="text-[13px] text-ink">Could not load habit: {error}</p>
      <div class="flex items-center gap-2">
        <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
        <button class="btn-ghost" onclick={onBack}><ArrowLeft size={14} /> All habits</button>
      </div>
    </section>
  {:else if habit && stats}
    <div class="flex flex-col gap-4 min-[900px]:flex-row min-[900px]:flex-wrap min-[900px]:items-start min-[900px]:justify-between">
      <div class="flex min-w-0 items-start gap-3 min-[900px]:flex-1">
        <span class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl" style="background:{habitTint(habit.color)};color:{habit.color}">
          <Icon size={23} />
        </span>
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h1 class="page-title !text-[24px]">{habit.name}</h1>
            <span class={habit.kind === "avoid" ? "chip-bad" : "chip-ok"}>{habit.kind === "avoid" ? "Avoid" : habitTypeLabel(habit)}</span>
            {#if habit.archivedAt}<span class="chip-neutral">Archived</span>{/if}
          </div>
          <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-muted">
            <span class="font-medium text-ink2">{habitTargetText(habit)}</span>
            {#if habit.kind === "build" && habit.targetType === "check"}<span>{habitTargetText(habit)}</span>{/if}
            {#if habit.reminderTime}<span class="inline-flex items-center gap-1"><Clock size={12} /> Reminder at {habit.reminderTime}</span>{/if}
            {#if habit.startDate}<span class="inline-flex items-center gap-1"><CalendarCheck size={12} /> Started {formatDay(habit.startDate, true)}</span>{/if}
          </div>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2 min-[900px]:shrink-0">
        <button class="btn-secondary !h-8 !px-2.5" title="Refresh" aria-label="Refresh" onclick={() => load(true)} disabled={refreshing}>
          <RefreshCw size={13} class={refreshing ? "animate-spin" : ""} />
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => (showEdit = true)}>
          <Pencil size={13} /> Edit
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={toggleArchived} disabled={archiving}>
          {#if habit.archivedAt}<ArchiveRestore size={13} /> Restore{:else}<Archive size={13} /> Archive{/if}
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs !text-bad hover:!border-bad/40 hover:!bg-badsoft" onclick={() => (confirmDelete = true)}>
          <Trash2 size={13} /> Delete
        </button>
      </div>
    </div>

    {#if habit.archivedAt}
      <p class="mt-4 rounded-lg border border-line bg-surface2/60 px-3 py-2 text-[12px] text-ink2">
        This habit is archived. Restore it to log new check-ins.
      </p>
    {/if}

    <!-- KPI row -->
    <section class="mt-5 grid grid-cols-2 gap-4 lg:grid-cols-4">
      <div class="card p-4">
        <div class="flex items-center justify-between">
          <span class="eyebrow">Current streak</span>
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><Flame size={15} /></span>
        </div>
        <div class="num mt-2.5 text-[26px] font-semibold leading-none">{stats.currentStreak}</div>
        <div class="mt-2 text-xs text-muted">{habit.targetType === "weekly" ? (stats.currentStreak === 1 ? "week in a row" : "weeks in a row") : (stats.currentStreak === 1 ? "day in a row" : "days in a row")}</div>
      </div>
      <div class="card p-4">
        <div class="flex items-center justify-between">
          <span class="eyebrow">Best streak</span>
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.warn}"><Trophy size={15} /></span>
        </div>
        <div class="num mt-2.5 text-[26px] font-semibold leading-none">{stats.bestStreak}</div>
        <div class="mt-2 text-xs text-muted">{habit.targetType === "weekly" ? "best weeks run" : "best days run"}</div>
      </div>
      <div class="card p-4">
        <div class="flex items-center justify-between">
          <span class="eyebrow">This week</span>
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.info}"><CalendarCheck size={15} /></span>
        </div>
        <div class="num mt-2.5 text-[26px] font-semibold leading-none">
          {#if habit.targetType === "weekly"}{stats.thisWeek}<span class="text-[16px] font-medium text-muted"> / {stats.weekTarget}</span>{:else}{stats.thisWeek}<span class="text-[16px] font-medium text-muted"> / 7</span>{/if}
        </div>
        <div class="mt-2 text-xs text-muted">
          {#if habit.targetType === "weekly"}days checked in this week{:else}successful days this week{/if}
        </div>
      </div>
      <div class="card p-4">
        <div class="flex items-center justify-between">
          <span class="eyebrow">30-day rate</span>
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.accent}"><Percent size={15} /></span>
        </div>
        <div class="num mt-2.5 text-[26px] font-semibold leading-none">{stats.rate30}%</div>
        <div class="mt-2 text-xs text-muted">{habit.targetType === "weekly" ? "of the last 4 weeks" : "of the last 30 days"}</div>
      </div>
    </section>

    {#if habit.notes}
      <section class="card mt-5 p-5">
        <div class="eyebrow">Notes</div>
        <p class="mt-2 whitespace-pre-wrap text-[13px] leading-relaxed text-ink2">{habit.notes}</p>
      </section>
    {/if}

    <div class="mt-5 grid gap-5 lg:grid-cols-5">
      <div class="space-y-5 lg:col-span-3">
        <!-- Month heatmap -->
        <section class="card">
          <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><CalendarCheck size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">{monthLabel}</h2>
            </div>
            <div class="flex items-center gap-1">
              <button class="btn-ghost !h-8 !w-8 !px-0" title="Previous month" aria-label="Previous month" onclick={() => shiftMonth(-1)}>
                <ChevronLeft size={15} />
              </button>
              <button class="btn-ghost !h-8 !w-8 !px-0" title="Next month" aria-label="Next month" disabled={isCurrentMonth} onclick={() => shiftMonth(1)}>
                <ChevronRight size={15} />
              </button>
            </div>
          </div>
          <div class="p-5">
            <div class="mx-auto w-full max-w-[420px]">
            <div class="grid grid-cols-7 gap-1.5 pb-1.5">
              {#each weekDayLabels as label, i (i)}
                <div class="text-center text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">{label}</div>
              {/each}
            </div>
            <div class="grid grid-cols-7 gap-1.5">
              {#each heatCells as c, i (i)}
                {#if c.state === "outside"}
                  <div class={cellClass(c)}></div>
                {:else if c.date <= today && !habit.archivedAt}
                  <button
                    type="button"
                    class={cellClass(c)}
                    style={cellStyle(c)}
                    title={cellTitle(c)}
                    aria-label={cellTitle(c)}
                    onclick={() => openLogFor(c.date, logByDate.get(c.date) ?? null)}
                  >
                    {c.day}
                  </button>
                {:else}
                  <div class={cellClass(c)} style={cellStyle(c)} title={cellTitle(c)}>
                    {c.day}
                  </div>
                {/if}
              {/each}
            </div>
            </div>
            <div class="mt-4 flex flex-wrap items-center gap-3 text-[11px] text-muted">
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-[3px]" style="background:{habit.color}"></span> Done</span>
              <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-[3px]" style="background:{habitTint(habit.color, '55')}"></span> Partial</span>
              {#if habit.kind === "avoid"}
                <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-[3px] border border-bad/40 bg-badsoft"></span> Slipped</span>
              {:else}
                <span class="inline-flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-[3px] border border-bad/15 bg-badsoft/40"></span> Missed</span>
              {/if}
              <span class="ml-auto">Click a day to log or edit it.</span>
            </div>
          </div>
        </section>

        <!-- Weekly chart -->
        <section class="card">
          <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.info}"><CalendarCheck size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Last 8 weeks</h2>
            </div>
            <span class="text-[11px] text-muted">
              {#if habit.kind === "avoid"}clean days per week{:else if habit.targetType === "weekly"}successful days per week (target {habit.timesPerWeek}){:else}successful days per week{/if}
            </span>
          </div>
          <div class="px-5 pb-4 pt-5">
            <div class="flex h-28 items-end gap-2">
              {#each weekBars as b (b.start)}
                <div class="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1.5" title={`Week of ${formatDay(b.start, true)}: ${b.value} / ${b.target}`}>
                  <span class="num text-[10px] font-medium {b.done ? 'text-ink2' : 'text-muted'}">{b.value}</span>
                  <div class="flex h-[72px] w-full items-end justify-center">
                    <div
                      class="w-full max-w-[30px] rounded-t-[4px] transition-all {b.value === 0 ? 'bg-surface2' : ''}"
                      style="height:{b.value === 0 ? 4 : Math.max(8, b.pct)}%;{b.value > 0 ? `background:${b.done ? habit.color : habitTint(habit.color, '88')};` : ''}"
                    ></div>
                  </div>
                  <span class="truncate text-[10px] {b.current ? 'font-semibold text-ink2' : 'text-muted'}">{b.current ? "This wk" : b.label}</span>
                </div>
              {/each}
            </div>
          </div>
        </section>
      </div>

      <!-- History -->
      <section class="card lg:col-span-2">
        <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.accent}"><Clock size={15} /></span>
            <h2 class="text-sm font-semibold tracking-[-0.01em]">History</h2>
            {#if logs.length > 0}<span class="chip-neutral num">{logs.length}</span>{/if}
          </div>
          <button class="btn-secondary btn-sm" onclick={() => openLogFor(today, logByDate.get(today) ?? null)}>
            <Plus size={13} /> Log a day
          </button>
        </div>
        {#if logs.length === 0}
          <div class="px-5 py-8 text-center text-[13px] text-muted">No check-ins yet. Log today or click a day on the heatmap.</div>
        {:else}
          <div class="max-h-[520px] overflow-y-auto">
            {#each logs as l (l.id)}
              {@const mood = moodMeta(l.mood)}
              <div class="group flex items-start gap-2.5 border-b border-line px-4 py-3 last:border-b-0">
                <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-line {logIsSuccess(l) ? 'bg-oksoft text-ok' : 'bg-surface2 text-muted'}">
                  {#if logIsSuccess(l)}<Check size={13} />{:else}<span class="text-[12px]">–</span>{/if}
                </span>
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <span class="text-[12px] font-semibold text-ink">{formatDay(l.date, true)}</span>
                    <span class="num text-[11px] {logIsSuccess(l) ? 'text-ok' : 'text-muted'}">{logValueText(l)}</span>
                    {#if mood}<span class="text-[13px] leading-none" title={mood.label}>{mood.emoji}</span>{/if}
                  </div>
                  {#if l.note}<p class="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{l.note}</p>{/if}
                </div>
                <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                  <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit check-in" aria-label={`Edit check-in ${l.date}`} onclick={() => openLogFor(l.date, l)}>
                    <Pencil size={12} />
                  </button>
                  <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete check-in" aria-label={`Delete check-in ${l.date}`} onclick={() => (confirmLog = l)}>
                    <Trash2 size={12} />
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </section>
    </div>

    {#if showEdit}
      <HabitFormModal habit={habit} onclose={() => (showEdit = false)} onsaved={() => void load(true)} />
    {/if}
    {#if logModal}
      <HabitLogModal
        habit={habit}
        date={logModal.date}
        log={logModal.log}
        onclose={() => (logModal = null)}
        onsaved={() => void load(true)}
      />
    {/if}
    {#if confirmDelete}
      <ConfirmDialog
        title="Delete habit"
        message={`Delete "${habit.name}" and its ${stats.totalLogs} check-ins? This cannot be undone.`}
        confirmLabel="Delete habit"
        busy={deleting}
        onclose={() => (confirmDelete = false)}
        onconfirm={deleteHabit}
      />
    {/if}
    {#if confirmLog && habit}
      <ConfirmDialog
        title="Delete check-in"
        message={`Remove the check-in for ${formatDay(confirmLog.date, true)}?`}
        confirmLabel="Delete check-in"
        busy={deletingLog}
        onclose={() => (confirmLog = null)}
        onconfirm={deleteLog}
      />
    {/if}
  {/if}
</div>
