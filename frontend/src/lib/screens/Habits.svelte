<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ProgressRing from "../components/ProgressRing.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import HabitFormModal from "../components/HabitFormModal.svelte";
  import HabitNoteModal from "../components/HabitNoteModal.svelte";
  import HabitSlipModal from "../components/HabitSlipModal.svelte";
  import HabitUrgeModal from "../components/HabitUrgeModal.svelte";
  import HabitDetail from "./HabitDetail.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitDetail as HabitDetailData, TodayBoard, TodayEntry } from "../../../bindings/persona/internal/modules/habits/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import {
    habitIcon,
    habitTint,
    habitTypeLabel,
    habitTargetText,
    habitValueText,
    habitProgress,
    habitStep,
    dayTargetValue,
    dayState,
    weekDayLabels,
    formatDuration,
    formatPoints,
  } from "../habits";
  import { todayISO, formatDay, formatISODate, addDays, parseISODate } from "../tasks";
  import {
    Flame,
    Plus,
    Pencil,
    Trash2,
    Archive,
    ArchiveRestore,
    RefreshCw,
    Check,
    Minus,
    Clock,
    StickyNote,
    MessageSquarePlus,
    ArrowUpRight,
    ListChecks,
    CheckCircle2,
    ChevronRight,
    TrendingUp,
    Trophy,
    Undo2,
    X,
    ShieldAlert,
    Waves,
  } from "lucide-svelte";

  let mode = $state<"today" | "manage">("today");
  let board = $state<TodayBoard | null>(null);
  let allHabits = $state<Habit[]>([]);
  let details = $state<Record<number, HabitDetailData>>({});
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let today = $state(todayISO());
  let busyIds = $state<Record<number, boolean>>({});

  let showForm = $state(false);
  let editing = $state<Habit | null>(null);
  let deleting = $state<Habit | null>(null);
  let deleteBusy = $state(false);
  let noteModal = $state<{ habit: Habit; date: string; value: number; note: string; mood: number } | null>(null);
  let slipModal = $state<{ habit: Habit; date: string } | null>(null);
  let urgeModal = $state<{ habit: Habit; date: string } | null>(null);

  const entries = $derived(board?.entries ?? []);
  const activeHabits = $derived(allHabits.filter((h) => !h.archivedAt));
  const archivedHabits = $derived(allHabits.filter((h) => h.archivedAt));

  const doneCount = $derived(board?.doneCount ?? 0);
  const totalCount = $derived(board?.total ?? entries.length);
  const remainingCount = $derived(Math.max(0, totalCount - doneCount));
  const completionPct = $derived(totalCount > 0 ? Math.round((doneCount / totalCount) * 100) : 0);
  const avgRate30 = $derived(
    entries.length > 0 ? Math.round(entries.reduce((sum, e) => sum + e.stats.rate30, 0) / entries.length) : 0,
  );
  const todayWeekIndex = $derived((parseISODate(today).getDay() + 6) % 7);
  const prettyDate = $derived.by(() => {
    const d = parseISODate(today);
    if (Number.isNaN(d.getTime())) return today;
    return d.toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric" });
  });
  const heroHeadline = $derived.by(() => {
    if (remainingCount === 0) return totalCount === 1 ? "Today's check-in is complete" : "All check-ins complete";
    return `${doneCount} of ${totalCount} check-ins complete`;
  });
  const heroSubline = $derived.by(() => {
    if (remainingCount === 0) return "Everything on today's list is checked off. Keep the rhythm going.";
    return `${remainingCount} ${remainingCount === 1 ? "habit" : "habits"} left to check in today.`;
  });
  const weekRangeLabel = $derived.by(() => {
    const start = weekStartOf(today);
    const end = addDays(start, 6);
    return `${formatDay(start)} – ${formatDay(end)}`;
  });

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "habits") {
        void load(true);
        if (mode === "manage") void loadDetails();
      }
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    today = todayISO();
    try {
      board = await HabitsService.GetTodayHabits(today);
      allHabits = (await HabitsService.ListHabits(true)) ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) {
        board = null;
        allHabits = [];
      }
    } finally {
      loading = false;
      refreshing = false;
    }
    if (mode === "manage" && !error) void loadDetails();
  }

  async function loadDetails() {
    try {
      const list = (await HabitsService.ListHabits(true)) ?? [];
      const out: Record<number, HabitDetailData> = {};
      await Promise.all(
        list.map(async (h) => {
          try {
            out[h.id] = await HabitsService.GetHabit(h.id, today);
          } catch {
            // keep the card usable without detail stats
          }
        }),
      );
      details = out;
    } catch {
      // keep the previous details
    }
  }

  function setMode(next: "today" | "manage") {
    if (mode === next) return;
    mode = next;
    if (next === "manage") void loadDetails();
  }

  function markBusy(id: number, value: boolean) {
    busyIds = { ...busyIds, [id]: value };
  }

  async function toggleCheck(e: TodayEntry) {
    const h = e.habit;
    if (busyIds[h.id]) return;
    markBusy(h.id, true);
    try {
      if (h.kind === "avoid") {
        const clean = e.logged && e.log.value >= 1 && !e.stats.todaySlipped;
        if (clean) {
          await HabitsService.DeleteHabitLog(h.id, today);
          toasts.success("Check-in removed");
        } else {
          await HabitsService.SetHabitLog({ habitId: h.id, date: today, value: 1, note: e.log?.note ?? "", mood: e.log?.mood ?? 0 });
          toasts.success("Stayed clean");
        }
      } else if (h.targetType === "weekly") {
        const doneToday = e.logged && e.log.value >= 1;
        if (doneToday) await HabitsService.DeleteHabitLog(h.id, today);
        else {
          await HabitsService.SetHabitLog({ habitId: h.id, date: today, value: 1, note: "", mood: 0 });
          toasts.success("Check-in saved");
        }
      } else {
        if (e.done) {
          await HabitsService.DeleteHabitLog(h.id, today);
          toasts.success("Check-in removed");
        } else {
          await HabitsService.SetHabitLog({ habitId: h.id, date: today, value: 1, note: e.log?.note ?? "", mood: e.log?.mood ?? 0 });
          toasts.success("Habit checked in");
        }
      }
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      markBusy(h.id, false);
    }
  }

  function openSlip(e: TodayEntry) {
    slipModal = { habit: e.habit, date: today };
  }

  function openUrge(e: TodayEntry) {
    urgeModal = { habit: e.habit, date: today };
  }

  async function increment(e: TodayEntry, delta: number) {
    const h = e.habit;
    if (busyIds[h.id]) return;
    markBusy(h.id, true);
    try {
      const l = await HabitsService.IncrementHabitLog(h.id, today, delta);
      if (h.kind === "build" && delta > 0 && !e.done && l && l.value >= dayTargetValue(h)) {
        toasts.success(`${h.name} done for today`);
      }
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      markBusy(h.id, false);
    }
  }

  function openNote(e: TodayEntry) {
    noteModal = {
      habit: e.habit,
      date: today,
      value: e.log?.value ?? 0,
      note: e.log?.note ?? "",
      mood: e.log?.mood ?? 0,
    };
  }

  async function toggleArchived(h: Habit) {
    try {
      const want = !h.archivedAt;
      await HabitsService.SetHabitArchived(h.id, want);
      toasts.success(want ? "Habit archived" : "Habit restored");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const name = deleting.name;
      await HabitsService.DeleteHabit(deleting.id);
      deleting = null;
      toasts.success(`"${name}" deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function weekStartOf(date: string): string {
    const d = parseISODate(date);
    const wd = (d.getDay() + 6) % 7;
    d.setDate(d.getDate() - wd);
    return formatISODate(d);
  }

  function heatWeeks(h: Habit, detail: HabitDetailData | undefined): { date: string; state: string }[][] {
    const logs = detail?.logs ?? [];
    const map = new Map(logs.map((l) => [l.date, l]));
    let start = h.startDate;
    for (const l of logs) {
      if (!start || l.date < start) start = l.date;
    }
    const slipDates = h.kind === "avoid" ? new Set((detail?.slips ?? []).map((s) => s.date)) : undefined;
    for (const date of slipDates ?? []) {
      if (!start || date < start) start = date;
    }
    if (!start && h.createdAt) {
      const d = new Date(h.createdAt);
      if (!isNaN(d.getTime())) start = formatISODate(d);
    }
    const ws = weekStartOf(today);
    const cols: { date: string; state: string }[][] = [];
    for (let w = 7; w >= 0; w--) {
      const col: { date: string; state: string }[] = [];
      for (let i = 0; i < 7; i++) {
        const date = addDays(ws, -7 * w + i);
        const state = date > today ? "future" : dayState(h, map.get(date), date, today, start, slipDates);
        col.push({ date, state });
      }
      cols.push(col);
    }
    return cols;
  }

  function miniCellClass(state: string): string {
    if (state === "slipped") return "bg-badsoft border border-bad/40";
    if (state === "missed") return "bg-badsoft/40";
    if (state === "empty" || state === "future") return "bg-surface2";
    return "";
  }

  function miniCellStyle(state: string, color: string): string {
    if (state === "done") return `background:${color}`;
    if (state === "partial") return `background:${habitTint(color, "55")}`;
    return "";
  }

  function archivedDay(rfc: string): string {
    if (!rfc) return "";
    const d = new Date(rfc);
    if (isNaN(d.getTime())) return "";
    return formatDay(formatISODate(d), true);
  }
</script>

{#if app.habitId != null}
  {#key app.habitId}
    <HabitDetail habitId={app.habitId} onBack={() => app.closeHabit()} />
  {/key}
{:else}
  <PageHeader eyebrow="Grow" title="Habits" subtitle="Daily check-ins, targets and streaks.">
    {#snippet actions()}
      <div class="flex rounded-[9px] border border-line bg-surface2/60 p-0.5" role="group" aria-label="Habits view">
        <button
          class="inline-flex h-8 items-center gap-1.5 rounded-[7px] px-3 text-xs font-semibold transition {mode === 'today' ? 'bg-surface text-accent shadow-card' : 'text-muted hover:text-ink'}"
          aria-pressed={mode === "today"}
          onclick={() => setMode("today")}
        >
          <ListChecks size={14} /> Today
        </button>
        <button
          class="inline-flex h-8 items-center gap-1.5 rounded-[7px] px-3 text-xs font-semibold transition {mode === 'manage' ? 'bg-surface text-accent shadow-card' : 'text-muted hover:text-ink'}"
          aria-pressed={mode === "manage"}
          onclick={() => setMode("manage")}
        >
          <Flame size={14} /> Manage
        </button>
      </div>
      <button class="icon-btn" title="Refresh habits" aria-label="Refresh habits" onclick={() => load(true)} disabled={refreshing}>
        <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} />
      </button>
      <button class="btn-accent" onclick={() => (showForm = true)}>
        <Plus size={15} /> New habit
      </button>
    {/snippet}
  </PageHeader>

  {#if mode === "today"}
    {#if loading && !board}
      <div class="space-y-4">
        <div class="card h-[146px] animate-pulse bg-surface2/40"></div>
        <div class="card overflow-hidden">
          <div class="h-[52px] border-b border-line bg-surface2/20"></div>
          {#each Array(3) as _, i (i)}
            <div class="h-[82px] border-b border-line/70 last:border-b-0"></div>
          {/each}
        </div>
      </div>
    {:else if error && !board}
      <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
        <p class="text-[13px] text-ink">Could not load habits: {error}</p>
        <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
      </section>
    {:else if entries.length === 0}
      <section class="card">
        <EmptyState
          icon={Flame}
          title="No habits yet"
          hint="Add daily check-ins, count or duration targets, weekly goals and habits to avoid. Your streaks and week dots show here."
          tone={toneTiles.ok}
        >
          {#snippet action()}
            <button class="btn-accent" onclick={() => (showForm = true)}>
              <Plus size={15} /> New habit
            </button>
          {/snippet}
        </EmptyState>
      </section>
    {:else}
      <div class="space-y-4">
        <!-- Daily progress -->
        <section class="card relative overflow-hidden p-5 sm:p-6">
          <div
            class="pointer-events-none absolute inset-0"
            style="background: radial-gradient(circle at 94% -20%, var(--accent-soft), transparent 44%), radial-gradient(circle at 0% 120%, var(--ok-soft), transparent 40%);"
          ></div>
          <div class="relative flex flex-wrap items-center gap-5 sm:gap-6">
            <ProgressRing
              value={completionPct}
              size={86}
              stroke={7}
              color="var(--ok)"
              label={`${completionPct}%`}
              sublabel="done"
            />
            <div class="min-w-[200px] flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="eyebrow">Today's progress</span>
                <span class="h-1 w-1 rounded-full bg-muted/50"></span>
                <span class="text-[11.5px] font-medium text-muted">{prettyDate}</span>
              </div>
              <h2 class="mt-1.5 text-[20px] font-semibold leading-snug tracking-[-0.02em] text-ink sm:text-[22px]">{heroHeadline}</h2>
              <p class="mt-1 text-[12.5px] leading-relaxed text-muted">{heroSubline}</p>
            </div>
            <div class="grid w-full grid-cols-3 gap-2 sm:w-auto">
              <div class="rounded-xl border border-line bg-surface/80 px-2.5 py-2.5 backdrop-blur-sm sm:px-3">
                <div class="flex items-center gap-2">
                  <span class="hidden h-7 w-7 shrink-0 items-center justify-center rounded-lg sm:flex {toneTiles.ok}"><CheckCircle2 size={14} /></span>
                  <span class="num text-[15px] font-semibold leading-none text-ink">{doneCount} / {totalCount}</span>
                </div>
                <div class="mt-1.5 whitespace-nowrap text-[9.5px] font-semibold uppercase tracking-[0.08em] text-muted sm:mt-1 sm:text-[10px]">Check-ins</div>
              </div>
              <div class="rounded-xl border border-line bg-surface/80 px-2.5 py-2.5 backdrop-blur-sm sm:px-3">
                <div class="flex items-center gap-2">
                  <span class="hidden h-7 w-7 shrink-0 items-center justify-center rounded-lg sm:flex {toneTiles.warn}"><Flame size={14} /></span>
                  <span class="num text-[15px] font-semibold leading-none text-ink">{board?.bestStreak ?? 0}</span>
                </div>
                <div class="mt-1.5 whitespace-nowrap text-[9.5px] font-semibold uppercase tracking-[0.08em] text-muted sm:mt-1 sm:text-[10px]">Best streak</div>
              </div>
              <div class="rounded-xl border border-line bg-surface/80 px-2.5 py-2.5 backdrop-blur-sm sm:px-3">
                <div class="flex items-center gap-2">
                  <span class="hidden h-7 w-7 shrink-0 items-center justify-center rounded-lg sm:flex {toneTiles.info}"><TrendingUp size={14} /></span>
                  <span class="num text-[15px] font-semibold leading-none text-ink">{avgRate30}%</span>
                </div>
                <div class="mt-1.5 whitespace-nowrap text-[9.5px] font-semibold uppercase tracking-[0.08em] text-muted sm:mt-1 sm:text-[10px]">30-day avg</div>
              </div>
            </div>
          </div>
        </section>

        <!-- Today's habit list -->
        <section class="card overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><ListChecks size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Today's habits</h2>
              <span class="chip-neutral num">{entries.length}</span>
            </div>
            <span class="hidden text-[11px] text-muted sm:inline">Select a habit to view its heatmap and history</span>
          </div>

          <div>
            {#each entries as e (e.habit.id)}
              {@const h = e.habit}
              {@const HIcon = habitIcon(h.icon)}
              {@const prog = habitProgress(e)}
              {@const slipped = h.kind === "avoid" && e.stats.todaySlipped}
              {@const clean = h.kind === "avoid" && e.logged && e.log.value >= 1 && !slipped}
              {@const weeklyToday = h.targetType === "weekly" && e.logged && e.log.value >= 1}
              {@const doneToday = h.kind === "avoid" ? clean : h.targetType === "weekly" ? weeklyToday : e.done}
              <article class="group relative border-b border-line/80 transition-colors last:border-b-0 hover:bg-surface2/25">
                <span
                  class="absolute inset-y-3 left-0 w-[3px] rounded-r-full"
                  style="background:{slipped ? 'var(--bad)' : h.color};opacity:{doneToday || slipped ? '0.95' : '0.55'}"
                ></span>
                <div class="flex flex-col gap-4 px-5 py-4 xl:flex-row xl:items-center xl:gap-5">
                  <!-- Identity -->
                  <button
                    type="button"
                    class="flex min-w-0 flex-1 items-center gap-3.5 text-left"
                    title={`Open ${h.name} details`}
                    onclick={() => app.openHabit(h.id)}
                  >
                    <span class="relative flex h-11 w-11 shrink-0 items-center justify-center rounded-xl" style="background:{habitTint(h.color)};color:{h.color}">
                      <HIcon size={20} />
                      {#if doneToday}
                        <span class="absolute -bottom-1 -right-1 flex h-[18px] w-[18px] items-center justify-center rounded-full border-2 border-surface text-white" style="background:{h.color}">
                          <Check size={10} strokeWidth={3} />
                        </span>
                      {:else if slipped}
                        <span class="absolute -bottom-1 -right-1 flex h-[18px] w-[18px] items-center justify-center rounded-full border-2 border-surface bg-bad text-white">
                          <X size={10} strokeWidth={3} />
                        </span>
                      {/if}
                    </span>
                    <span class="min-w-0 flex-1">
                      <span class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                        <span class="inline-flex min-w-0 items-center gap-1">
                          <span class="block max-w-full truncate text-[14.5px] font-semibold tracking-[-0.01em] text-ink transition group-hover:text-accent">{h.name}</span>
                          <ChevronRight size={14} class="shrink-0 text-muted/45 transition group-hover:translate-x-0.5 group-hover:text-accent" />
                        </span>
                        {#if slipped}<span class="chip-bad">Slipped today</span>{/if}
                        {#if slipped && e.stats.slipsToday > 0}
                          <span class="chip-bad num">{e.stats.slipsToday}× · {formatDuration(e.stats.slipMinutesToday)} · {formatPoints(e.stats.harmToday)} pts</span>
                        {/if}
                      </span>
                      <span class="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[11.5px] text-muted">
                        <span class="font-medium text-ink2">{habitTargetText(h)}</span>
                        {#if h.kind === "avoid" && e.stats.totalSlips > 0}
                          <span class="inline-flex items-center gap-1 text-bad/90" title="Total logged harm for this habit"><ShieldAlert size={11} /> {e.stats.totalSlips} slips · {formatPoints(e.stats.totalHarm)} harm pts</span>
                        {/if}
                        {#if h.reminderTime}
                          <span class="inline-flex items-center gap-1"><Clock size={11} /> {h.reminderTime}</span>
                        {/if}
                        {#if e.log?.note}
                          <span class="inline-flex items-center gap-1"><StickyNote size={11} /> Note added</span>
                        {/if}
                      </span>
                    </span>
                  </button>

                  <!-- Check-in controls -->
                  <div class="flex min-h-9 flex-wrap items-center gap-2 xl:w-[286px] xl:shrink-0 xl:justify-start">
                    {#if h.kind === "avoid"}
                      <button
                        type="button"
                        class="inline-flex h-9 items-center gap-1.5 rounded-full border px-3.5 text-xs font-semibold transition active:scale-[0.98] disabled:opacity-50 {clean ? 'border-transparent text-white shadow-card' : 'border-line bg-surface text-ink2 hover:border-ok/50 hover:bg-oksoft/40 hover:text-ok'}"
                        style={clean ? `background:${h.color}` : ""}
                        aria-pressed={clean}
                        title={slipped ? "Remove today's slips in the habit details before marking it clean" : clean ? "Undo stayed clean" : "Mark today as stayed clean"}
                        onclick={() => toggleCheck(e)}
                        disabled={busyIds[h.id] || slipped}
                      >
                        <Check size={14} strokeWidth={2.5} /> Stayed clean
                      </button>
                      <button
                        type="button"
                        class="inline-flex h-9 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition active:scale-[0.98] disabled:opacity-50 {slipped ? 'border-bad/30 bg-badsoft text-bad hover:border-bad/50' : 'border-line bg-surface text-muted hover:border-bad/30 hover:bg-badsoft/50 hover:text-bad'}"
                        title="Log a slip with its time, duration, severity and trigger"
                        onclick={() => openSlip(e)}
                        disabled={busyIds[h.id]}
                      >
                        <ShieldAlert size={13} /> Log slip
                      </button>
                      <button
                        type="button"
                        class="btn-ghost !h-9 !w-9 !px-0"
                        title="Log an urge you resisted"
                        aria-label={`Log an urge you resisted for ${h.name}`}
                        onclick={() => openUrge(e)}
                        disabled={busyIds[h.id]}
                      >
                        <Waves size={15} />
                      </button>
                    {:else if h.targetType === "check"}
                      <button
                        type="button"
                        class="inline-flex h-9 items-center gap-2 rounded-full border px-4 text-xs font-semibold transition active:scale-[0.98] disabled:opacity-50 {e.done ? 'border-transparent text-white shadow-card' : 'border-line bg-surface text-ink2 hover:border-ok/50 hover:bg-oksoft/40 hover:text-ok'}"
                        style={e.done ? `background:${h.color}` : ""}
                        aria-pressed={e.done}
                        onclick={() => toggleCheck(e)}
                        disabled={busyIds[h.id]}
                      >
                        {#if e.done}<CheckCircle2 size={15} /> Done today{:else}<Check size={14} strokeWidth={2.5} /> Check in{/if}
                      </button>
                    {:else if h.targetType === "weekly"}
                      <div class="flex w-full max-w-[260px] items-center gap-3">
                        <div class="min-w-0 flex-1">
                          <div class="flex items-baseline justify-between gap-2">
                            <span class="text-[10.5px] font-medium text-muted">This week</span>
                            <span class="num text-[11.5px] font-semibold text-ink2">{e.stats.thisWeek} / {h.timesPerWeek}</span>
                          </div>
                          <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                            <div class="h-full rounded-full transition-all" style="width:{Math.round(prog * 100)}%;background:{h.color}"></div>
                          </div>
                        </div>
                        <button
                          type="button"
                          class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border transition active:scale-95 disabled:opacity-50 {weeklyToday ? 'border-transparent text-white shadow-card' : 'border-linestrong bg-surface text-muted/55 hover:border-ok hover:bg-oksoft/40 hover:text-ok'}"
                          style={weeklyToday ? `background:${h.color}` : ""}
                          title={weeklyToday ? "Undo today's check-in" : "Check in today"}
                          aria-label={weeklyToday ? "Undo today's check-in" : "Check in today"}
                          aria-pressed={weeklyToday}
                          onclick={() => toggleCheck(e)}
                          disabled={busyIds[h.id]}
                        >
                          <Check size={14} strokeWidth={2.5} />
                        </button>
                      </div>
                    {:else}
                      <div class="w-full max-w-[236px] rounded-xl border border-line bg-surface2/40 p-2">
                        <div class="flex items-center gap-2">
                          <button
                            type="button"
                            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
                            aria-label={`Decrease ${h.name}`}
                            onclick={() => increment(e, -habitStep(h))}
                            disabled={busyIds[h.id] || !e.logged || e.stats.todayValue <= 0}
                          >
                            <Minus size={13} />
                          </button>
                          <div class="min-w-0 flex-1">
                            <div class="flex items-baseline justify-between gap-2">
                              <span class="text-[10px] font-medium text-muted">Today</span>
                              <span class="num truncate text-[11.5px] font-semibold text-ink2">{habitValueText(h, e)}</span>
                            </div>
                            <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                              <div class="h-full rounded-full transition-all" style="width:{Math.round(prog * 100)}%;background:{h.color}"></div>
                            </div>
                          </div>
                          <button
                            type="button"
                            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
                            aria-label={`Add ${h.name}`}
                            onclick={() => increment(e, habitStep(h))}
                            disabled={busyIds[h.id]}
                          >
                            <Plus size={13} />
                          </button>
                        </div>
                      </div>
                    {/if}
                    {#if e.logged}
                      <button
                        type="button"
                        class="btn-ghost !h-9 !w-9 !px-0"
                        title={e.log?.note || e.log?.mood ? "Edit check-in note" : "Add note or mood"}
                        aria-label="Check-in note"
                        onclick={() => openNote(e)}
                      >
                        {#if e.log?.note || e.log?.mood}
                          <StickyNote size={15} class={e.done ? "text-ok" : "text-muted"} />
                        {:else}
                          <MessageSquarePlus size={15} />
                        {/if}
                      </button>
                    {/if}
                  </div>

                  <!-- Streak and week -->
                  <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-3 border-t border-line/70 pt-3 xl:shrink-0 xl:justify-start xl:border-l xl:border-t-0 xl:pl-5 xl:pt-0">
                    <div class="flex items-center gap-2.5">
                      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {e.stats.currentStreak > 0 ? 'bg-oksoft text-ok' : 'bg-surface2 text-muted'}">
                        <Flame size={15} />
                      </span>
                      <div class="leading-none">
                        <div class="num text-[14px] font-semibold {e.stats.currentStreak > 0 ? 'text-ink' : 'text-muted'}">{e.stats.currentStreak}</div>
                        <div class="mt-1 whitespace-nowrap text-[10px] text-muted">streak · best {e.stats.bestStreak}</div>
                      </div>
                    </div>
                    <div class="flex items-end gap-1" title="This week" aria-label={`This week (${weekRangeLabel})`}>
                      {#each e.weekDots ?? [] as filled, i (i)}
                        <div class="flex w-4 flex-col items-center gap-1.5">
                          <span class="text-[8px] font-semibold uppercase leading-none {i === todayWeekIndex ? 'text-ink' : 'text-muted/70'}">{weekDayLabels[i]}</span>
                          <span
                            class="flex h-4 w-4 items-center justify-center rounded-full transition {filled ? 'text-white' : 'border border-line bg-surface'} {i === todayWeekIndex ? 'ring-2 ring-offset-1 ring-offset-surface' : ''}"
                            style={filled
                              ? `background:${h.color};--tw-ring-color:${habitTint(h.color, "66")}`
                              : i === todayWeekIndex
                                ? "--tw-ring-color:var(--line-strong)"
                                : ""}
                          >
                            {#if filled}<Check size={9} strokeWidth={3} />{/if}
                          </span>
                        </div>
                      {/each}
                    </div>
                  </div>
                </div>
              </article>
            {/each}
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line/70 bg-surface2/25 px-5 py-2.5">
            <span class="text-[11px] text-muted">Open any habit for its full check-in history.</span>
            <span class="text-[11px] font-medium text-muted">This week · {weekRangeLabel}</span>
          </div>
        </section>
      </div>
    {/if}
  {:else}
    {#if loading && allHabits.length === 0}
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {#each Array(3) as _, i (i)}
          <div class="card h-[226px] animate-pulse bg-surface2/40"></div>
        {/each}
      </div>
    {:else if error && allHabits.length === 0}
      <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
        <p class="text-[13px] text-ink">Could not load habits: {error}</p>
        <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
      </section>
    {:else if allHabits.length === 0}
      <section class="card">
        <EmptyState
          icon={Flame}
          title="No habits yet"
          hint="Create your first habit to track daily check-ins, streaks and completion rates."
          tone={toneTiles.ok}
        >
          {#snippet action()}
            <button class="btn-accent" onclick={() => (showForm = true)}>
              <Plus size={15} /> New habit
            </button>
          {/snippet}
        </EmptyState>
      </section>
    {:else}
      {#if activeHabits.length === 0}
        <p class="mb-4 rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[12px] text-muted">
          No active habits. Restore an archived habit below or create a new one.
        </p>
      {/if}
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {#each activeHabits as h (h.id)}
          {@const d = details[h.id]}
          {@const HIcon = habitIcon(h.icon)}
          <div class="card group flex cursor-pointer flex-col p-4 transition hover:border-linestrong" role="button" tabindex="0" aria-label={`Open habit ${h.name}`} onclick={() => app.openHabit(h.id)} onkeydown={(e) => { if (e.key === "Enter") app.openHabit(h.id); }}>
            <div class="flex items-start gap-3">
              <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl" style="background:{habitTint(h.color)};color:{h.color}">
                <HIcon size={19} />
              </span>
              <div class="min-w-0 flex-1">
                <h3 class="truncate text-[14.5px] font-semibold tracking-[-0.01em]">{h.name}</h3>
                <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                  <span class={h.kind === "avoid" ? "chip-bad" : "chip-ok"}>{h.kind === "avoid" ? "Quit" : habitTypeLabel(h)}</span>
                  {#if h.kind !== "avoid"}<span class="chip-neutral">{habitTargetText(h)}</span>{/if}
                  {#if h.kind === "avoid" && d}<span class="chip-neutral num">{formatPoints(d.stats.totalHarm)} harm pts</span>{/if}
                  {#if h.reminderTime}<span class="chip-neutral"><Clock size={11} /> {h.reminderTime}</span>{/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit habit" aria-label={`Edit ${h.name}`} onclick={(e) => { e.stopPropagation(); editing = h; }}>
                  <Pencil size={13} />
                </button>
                <button class="btn-ghost !h-8 !w-8 !px-0" title="Archive habit" aria-label={`Archive ${h.name}`} onclick={(e) => { e.stopPropagation(); void toggleArchived(h); }}>
                  <Archive size={13} />
                </button>
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete habit" aria-label={`Delete ${h.name}`} onclick={(e) => { e.stopPropagation(); deleting = h; }}>
                  <Trash2 size={13} />
                </button>
              </div>
            </div>

            <div class="mt-4 grid grid-cols-3 gap-2">
              <div class="rounded-lg border border-line/70 bg-surface2/40 px-2.5 py-2">
                <div class="flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-[0.09em] text-muted">
                  <Flame size={11} class={d && d.stats.currentStreak > 0 ? "text-ok" : ""} /> Streak
                </div>
                <div class="num mt-1.5 text-[18px] font-semibold leading-none {d && d.stats.currentStreak > 0 ? 'text-ok' : 'text-ink'}">{d?.stats.currentStreak ?? 0}</div>
              </div>
              {#if h.kind === "avoid"}
                <div class="rounded-lg border border-line/70 bg-surface2/40 px-2.5 py-2">
                  <div class="flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-[0.09em] text-muted">
                    <ShieldAlert size={11} class="text-bad" /> Harm
                  </div>
                  <div class="num mt-1.5 text-[18px] font-semibold leading-none text-bad">{formatPoints(d?.stats.totalHarm)}</div>
                </div>
                <div class="rounded-lg border border-line/70 bg-surface2/40 px-2.5 py-2">
                  <div class="flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-[0.09em] text-muted">
                    <Waves size={11} class="text-warn" /> Slips
                  </div>
                  <div class="num mt-1.5 text-[18px] font-semibold leading-none text-ink">{d?.stats.totalSlips ?? 0}</div>
                </div>
              {:else}
                <div class="rounded-lg border border-line/70 bg-surface2/40 px-2.5 py-2">
                  <div class="flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-[0.09em] text-muted">
                    <Trophy size={11} class="text-warn" /> Best
                  </div>
                  <div class="num mt-1.5 text-[18px] font-semibold leading-none text-ink">{d?.stats.bestStreak ?? 0}</div>
                </div>
                <div class="rounded-lg border border-line/70 bg-surface2/40 px-2.5 py-2">
                  <div class="flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-[0.09em] text-muted">
                    <TrendingUp size={11} class="text-info" /> 30-day
                  </div>
                  <div class="num mt-1.5 text-[18px] font-semibold leading-none text-ink">{d?.stats.rate30 ?? 0}%</div>
                </div>
              {/if}
            </div>

            <div class="mt-4 flex items-center justify-between gap-3 border-t border-line pt-3">
              <div class="grid grid-flow-col grid-rows-7 gap-[3px]" title="Last 8 weeks" aria-label="Last 8 weeks">
                {#each heatWeeks(h, d) as col, ci (ci)}
                  {#each col as cell (cell.date)}
                    <span
                      class="h-[9px] w-[9px] rounded-[2px] {miniCellClass(cell.state)}"
                      style={miniCellStyle(cell.state, h.color)}
                      title={`${formatDay(cell.date, true)}${cell.state !== "future" && cell.state !== "empty" ? " — " + cell.state : ""}`}
                    ></span>
                  {/each}
                {/each}
              </div>
              <span class="inline-flex items-center gap-1 text-[11px] font-medium text-muted transition group-hover:text-accent">Details <ArrowUpRight size={12} /></span>
            </div>
          </div>
        {/each}
      </div>

      {#if archivedHabits.length > 0}
        <div class="mt-8">
          <h2 class="eyebrow mb-3">Archived · {archivedHabits.length}</h2>
          <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {#each archivedHabits as h (h.id)}
              {@const HIcon = habitIcon(h.icon)}
              <div class="card flex items-center gap-3 p-4 opacity-80 transition hover:opacity-100">
                <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg grayscale" style="background:{habitTint(h.color)};color:{h.color}">
                  <HIcon size={18} />
                </span>
                <div class="min-w-0 flex-1">
                  <button class="block min-h-8 max-w-full truncate py-1 text-left text-[13px] font-semibold hover:text-accent" onclick={() => app.openHabit(h.id)}>{h.name}</button>
                  <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-muted">
                    <span class="chip-neutral">Archived</span>
                    {#if h.archivedAt}<span>on {archivedDay(h.archivedAt)}</span>{/if}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button class="btn-ghost !h-8 !px-2 !text-[11px]" title="Restore habit" aria-label={`Restore ${h.name}`} onclick={() => toggleArchived(h)}>
                    <ArchiveRestore size={13} /> Restore
                  </button>
                  <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete habit" aria-label={`Delete ${h.name}`} onclick={() => (deleting = h)}>
                    <Trash2 size={13} />
                  </button>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    {/if}
  {/if}

  {#if showForm}
    <HabitFormModal onclose={() => (showForm = false)} onsaved={() => void load(true)} />
  {/if}
  {#if editing}
    <HabitFormModal habit={editing} onclose={() => (editing = null)} onsaved={() => void load(true)} />
  {/if}
  {#if deleting}
    <ConfirmDialog
      title="Delete habit"
      message={`Delete "${deleting.name}" and all of its check-ins? This cannot be undone.`}
      confirmLabel="Delete habit"
      busy={deleteBusy}
      onclose={() => (deleting = null)}
      onconfirm={confirmDelete}
    />
  {/if}
  {#if noteModal}
    <HabitNoteModal
      habit={noteModal.habit}
      date={noteModal.date}
      value={noteModal.value}
      note={noteModal.note}
      mood={noteModal.mood}
      onclose={() => (noteModal = null)}
      onsaved={() => void load(true)}
    />
  {/if}
  {#if slipModal}
    <HabitSlipModal
      habit={slipModal.habit}
      date={slipModal.date}
      onclose={() => (slipModal = null)}
      onsaved={() => void load(true)}
    />
  {/if}
  {#if urgeModal}
    <HabitUrgeModal
      habit={urgeModal.habit}
      date={urgeModal.date}
      onclose={() => (urgeModal = null)}
      onsaved={() => void load(true)}
    />
  {/if}
{/if}
