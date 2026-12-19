<script lang="ts">
  import { onMount } from "svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import HabitFormModal from "../components/HabitFormModal.svelte";
  import HabitLogModal from "../components/HabitLogModal.svelte";
  import HabitSlipModal from "../components/HabitSlipModal.svelte";
  import HabitUrgeModal from "../components/HabitUrgeModal.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitDetail, HabitLog, HabitSlip, HabitUrge, HarmAnalysis } from "../../../bindings/persona/internal/modules/habits/models";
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
    formatDuration,
    formatPoints,
    formatClock,
    slipSeverityMeta,
    cleanSince,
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
    ShieldAlert,
    ShieldCheck,
    Waves,
    HeartPulse,
    Timer,
    TrendingDown,
    TrendingUp,
    TriangleAlert,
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
  let slipModal = $state<{ date: string; slip: HabitSlip | null } | null>(null);
  let confirmSlip = $state<HabitSlip | null>(null);
  let deletingSlip = $state(false);
  let urgeModal = $state<{ date: string } | null>(null);
  let confirmUrge = $state<HabitUrge | null>(null);
  let deletingUrge = $state(false);
  let nowMs = $state(Date.now());
  let cleanBusy = $state(false);

  const habit = $derived(detail?.habit ?? null);
  const stats = $derived(detail?.stats ?? null);
  const logs = $derived(detail?.logs ?? []);
  const slips = $derived(detail?.slips ?? []);
  const urges = $derived(detail?.urges ?? []);
  const analysis = $derived(detail?.analysis ?? null);
  const Icon = $derived(habitIcon(habit?.icon ?? "flame"));
  const logByDate = $derived.by(() => {
    const map = new Map<string, HabitLog>();
    for (const l of logs) map.set(l.date, l);
    return map;
  });
  const slipDates = $derived.by(() => new Set(slips.map((s) => s.date)));
  const slipDayTotals = $derived.by(() => {
    const map = new Map<string, { count: number; minutes: number; harm: number }>();
    for (const s of slips) {
      const cur = map.get(s.date) ?? { count: 0, minutes: 0, harm: 0 };
      cur.count++;
      cur.minutes += s.durationMin || 0;
      cur.harm += s.harm || 0;
      map.set(s.date, cur);
    }
    return map;
  });
  const startDate = $derived.by(() => {
    if (!habit) return "";
    let s = habit.startDate;
    for (const l of logs) {
      if (!s || l.date < s) s = l.date;
    }
    for (const sl of slips) {
      if (!s || sl.date < s) s = sl.date;
    }
    if (!s && habit.createdAt) {
      const d = new Date(habit.createdAt);
      if (!isNaN(d.getTime())) s = formatISODate(d);
    }
    return s;
  });

  const cleanStart = $derived(habit && habit.kind === "avoid" ? cleanSince(habit, slips) : new Date());
  const cleanElapsed = $derived.by(() => {
    const secs = Math.max(0, Math.floor((nowMs - cleanStart.getTime()) / 1000));
    const days = Math.floor(secs / 86400);
    const hours = Math.floor((secs % 86400) / 3600);
    const minutes = Math.floor((secs % 3600) / 60);
    const seconds = secs % 60;
    return { days, hours, minutes, seconds };
  });
  const maxDailyHarm = $derived(
    Math.max(1, ...((analysis?.daily ?? []).map((d) => d.harm ?? 0))),
  );
  const maxBucketSlips = $derived(
    Math.max(1, ...((analysis?.timeBuckets ?? []).map((b) => b.slips ?? 0))),
  );
  const maxTriggerHarm = $derived(
    Math.max(1, ...((analysis?.topTriggers ?? []).map((t) => t.harm ?? 0))),
  );
  const harmTrend = $derived(byTrend(analysis));

  function byTrend(a: HarmAnalysis | null): { text: string; down: boolean; flat: boolean } {
    if (!a) return { text: "", down: false, flat: true };
    if (a.harmPrev30 <= 0 && a.harm30 <= 0) return { text: "No slips in the last 60 days", down: false, flat: true };
    if (a.harmPrev30 <= 0) return { text: "New slips in the last 30 days", down: false, flat: false };
    const change = Math.round(((a.harm30 - a.harmPrev30) / a.harmPrev30) * 100);
    if (change === 0) return { text: "Same harm as the previous 30 days", down: false, flat: true };
    return change < 0
      ? { text: `${Math.abs(change)}% less harm than the previous 30 days`, down: true, flat: false }
      : { text: `${change}% more harm than the previous 30 days`, down: false, flat: false };
  }

  function pad2(n: number): string {
    return String(n).padStart(2, "0");
  }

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
      cells.push({ date, day: d, state: dayState(habit, logByDate.get(date), date, today, startDate, slipDates) });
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
      if (habit.kind === "avoid") {
        // Clean days in the week: every elapsed day without a logged slip.
        for (let d = ws; d <= we && d <= today; d = addDays(d, 1)) {
          if (startDate && d < startDate) continue;
          const legacy = logByDate.get(d);
          if (slipDates.has(d) || (legacy && legacy.value < 1)) slipped = true;
          else value++;
        }
      } else {
        for (const l of logs) {
          if (l.date < ws || l.date > we) continue;
          if (l.value >= target) value++;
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
    if (c.state === "slipped" && habit?.kind === "avoid") {
      const day = slipDayTotals.get(c.date);
      if (day) {
        return `${formatDay(c.date, true)} — ${day.count} ${day.count === 1 ? "slip" : "slips"} · ${formatDuration(day.minutes)} · ${formatPoints(day.harm)} harm pts`;
      }
      return `${formatDay(c.date, true)} — Slipped`;
    }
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
    const timer = setInterval(() => {
      nowMs = Date.now();
    }, 1000);
    return () => {
      off();
      clearInterval(timer);
    };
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

  function openSlipFor(date: string, existing: HabitSlip | null = null) {
    if (!habit) return;
    if (habit.archivedAt) {
      toasts.error("Restore the habit before logging slips.");
      return;
    }
    if (date > today) return;
    slipModal = { date, slip: existing };
  }

  function openUrgeFor(date: string) {
    if (!habit) return;
    if (habit.archivedAt) {
      toasts.error("Restore the habit before logging urges.");
      return;
    }
    if (date > today) return;
    urgeModal = { date };
  }

  async function toggleTodayClean() {
    if (!habit || !stats || cleanBusy) return;
    if (habit.archivedAt) {
      toasts.error("Restore the habit before checking in.");
      return;
    }
    if (stats.todaySlipped) {
      toasts.error("Remove today's slips before marking it clean.");
      return;
    }
    cleanBusy = true;
    try {
      if (stats.todayDone) {
        await HabitsService.DeleteHabitLog(habit.id, today);
        toasts.success("Check-in removed");
      } else {
        const existing = logByDate.get(today);
        await HabitsService.SetHabitLog({ habitId: habit.id, date: today, value: 1, note: existing?.note ?? "", mood: existing?.mood ?? 0 });
        toasts.success("Stayed clean");
      }
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      cleanBusy = false;
    }
  }

  async function deleteSlip() {
    if (!confirmSlip || deletingSlip) return;
    deletingSlip = true;
    try {
      await HabitsService.DeleteHabitSlip(confirmSlip.id);
      toasts.success("Slip removed");
      confirmSlip = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmSlip = null;
    } finally {
      deletingSlip = false;
    }
  }

  async function deleteUrge() {
    if (!confirmUrge || deletingUrge) return;
    deletingUrge = true;
    try {
      await HabitsService.DeleteHabitUrge(confirmUrge.id);
      toasts.success("Urge entry removed");
      confirmUrge = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmUrge = null;
    } finally {
      deletingUrge = false;
    }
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

    {#if habit.kind === "avoid" && analysis}
      <!-- Quit hero -->
      <section class="relative mt-5 overflow-hidden rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6">
        <div
          class="pointer-events-none absolute inset-0"
          style="background: radial-gradient(circle at 96% -30%, var(--bad-soft), transparent 46%), radial-gradient(circle at -5% 120%, var(--ok-soft), transparent 42%);"
        ></div>
        <div class="relative flex flex-col gap-5 xl:flex-row xl:items-start xl:justify-between">
          <div class="min-w-0 xl:flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-oksoft text-ok"><ShieldCheck size={16} /></span>
              <span class="eyebrow">Clean streak</span>
              {#if stats.todaySlipped}<span class="chip-bad">Slipped today</span>{/if}
              {#if habit.archivedAt}<span class="chip-neutral">Archived</span>{/if}
            </div>
            <div class="mt-2.5 flex flex-wrap items-baseline gap-x-2.5 gap-y-1.5">
              <span class="num text-[36px] font-semibold leading-none tracking-[-0.02em] text-ink sm:text-[42px]">{cleanElapsed.days}</span>
              <span class="text-[14px] font-medium text-muted">{cleanElapsed.days === 1 ? "day clean" : "days clean"}</span>
              <span class="num rounded-full border border-line bg-surface/80 px-2.5 py-1 text-[12px] font-semibold text-ink2 backdrop-blur-sm">
                {pad2(cleanElapsed.hours)}:{pad2(cleanElapsed.minutes)}:{pad2(cleanElapsed.seconds)}
              </span>
            </div>
            <p class="mt-2 text-[12px] leading-relaxed text-muted">
              {#if stats.lastSlipDate}
                Last slip {formatDay(stats.lastSlipDate, true)}{#if stats.lastSlipTime} at {formatClock(stats.lastSlipTime)}{/if}.
              {:else}
                No slips logged yet — counting from {startDate ? formatDay(startDate, true) : "today"}.
              {/if}
              {#if cleanElapsed.days < stats.bestStreak} Your best clean run is {stats.bestStreak} days — you can beat it.{/if}
            </p>
            {#if habit.quitReason}
              <div class="mt-3 rounded-xl border border-line bg-surface/80 px-3.5 py-2.5 backdrop-blur-sm">
                <div class="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.09em] text-muted"><HeartPulse size={12} class="text-bad" /> Why you are quitting</div>
                <p class="mt-1 whitespace-pre-wrap text-[12.5px] leading-relaxed text-ink2">{habit.quitReason}</p>
              </div>
            {/if}
          </div>
          <div class="flex flex-col gap-2.5 xl:items-end">
            <div class="flex flex-wrap items-center gap-2">
              <button class="btn-accent" onclick={() => openSlipFor(today)} disabled={!!habit.archivedAt}><ShieldAlert size={14} /> Log a slip</button>
              <button class="btn-secondary" onclick={() => openUrgeFor(today)} disabled={!!habit.archivedAt}><Waves size={14} /> Urge surfed</button>
              <button
                class="btn-secondary"
                onclick={toggleTodayClean}
                disabled={!!habit.archivedAt || stats.todaySlipped || cleanBusy}
                title={stats.todaySlipped ? "Remove today's slips first" : stats.todayDone ? "Undo today's clean check-in" : "Mark today as stayed clean"}
              >
                {#if stats.todayDone}<Check size={14} /> Clean today{:else}<ShieldCheck size={14} /> Mark clean today{/if}
              </button>
            </div>
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-muted xl:justify-end">
              <span class="inline-flex items-center gap-1"><Waves size={12} class="text-ok" /> {stats.urgesTotal} {stats.urgesTotal === 1 ? "urge" : "urges"} resisted</span>
              {#if stats.urgesToday > 0}<span class="chip-ok num">{stats.urgesToday} today</span>{/if}
              {#if stats.slipsToday > 0}
                <span class="inline-flex items-center gap-1 text-bad"><ShieldAlert size={12} /> {stats.slipsToday}× today · {formatDuration(stats.slipMinutesToday)} · {formatPoints(stats.harmToday)} pts</span>
              {/if}
            </div>
          </div>
        </div>
      </section>
    {/if}

    <!-- KPI row -->
    <section class="mt-5 grid grid-cols-2 gap-4 lg:grid-cols-4">
      {#if habit.kind === "avoid" && analysis}
        <div class="card p-4">
          <div class="flex items-center justify-between">
            <span class="eyebrow">Clean streak</span>
            <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><Flame size={15} /></span>
          </div>
          <div class="num mt-2.5 text-[26px] font-semibold leading-none">{stats.currentStreak}</div>
          <div class="mt-2 text-xs text-muted">{stats.currentStreak === 1 ? "day clean in a row" : "days clean in a row"} · best {stats.bestStreak}</div>
        </div>
        <div class="card p-4">
          <div class="flex items-center justify-between">
            <span class="eyebrow">Slips logged</span>
            <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.warn}"><Waves size={15} /></span>
          </div>
          <div class="num mt-2.5 text-[26px] font-semibold leading-none">{analysis.totalSlips}</div>
          <div class="mt-2 text-xs text-muted">{analysis.slipsToday} today · {analysis.slips30} in the last 30 days</div>
        </div>
        <div class="card p-4">
          <div class="flex items-center justify-between">
            <span class="eyebrow">Harm score</span>
            <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-badsoft text-bad"><ShieldAlert size={15} /></span>
          </div>
          <div class="num mt-2.5 text-[26px] font-semibold leading-none text-bad">{formatPoints(analysis.totalHarm)}<span class="ml-1 text-[12px] font-medium text-muted">pts</span></div>
          <div class="mt-2 text-xs text-muted">+{formatPoints(analysis.harmToday)} today · {formatPoints(analysis.harm30)} in the last 30 days</div>
        </div>
        <div class="card p-4">
          <div class="flex items-center justify-between">
            <span class="eyebrow">30-day clean rate</span>
            <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.accent}"><Percent size={15} /></span>
          </div>
          <div class="num mt-2.5 text-[26px] font-semibold leading-none">{stats.rate30}%</div>
          <div class="mt-2 text-xs text-muted">{analysis.cleanDays} of {analysis.elapsedDays} days clean overall</div>
        </div>
      {:else}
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
      {/if}
    </section>

    {#if habit.kind === "avoid" && analysis}
      <!-- Harm analysis -->
      <section class="card mt-5 overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-5 py-3.5">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-badsoft text-bad"><ShieldAlert size={15} /></span>
            <div>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Harm analysis</h2>
              <p class="text-[11px] text-muted">How often, how long, when it happens and what sets it off</p>
            </div>
          </div>
          <span class="text-[11px] text-muted">Harm score = times × {formatHabitValue(habit.harmPerSlip)} per slip + minutes × {formatHabitValue(habit.harmPerMinute)} per minute</span>
        </div>
        <div class="space-y-5 p-5">
          <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <div class="rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Total harm</div>
              <div class="num mt-1 text-[22px] font-semibold leading-none text-bad">{formatPoints(analysis.totalHarm)} <span class="text-[11px] font-medium text-muted">pts</span></div>
              <div class="mt-1.5 text-[11px] text-muted">{analysis.totalSlips} {analysis.totalSlips === 1 ? "slip" : "slips"} · {formatDuration(analysis.totalMinutes)}</div>
            </div>
            <div class="rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Today</div>
              <div class="num mt-1 text-[22px] font-semibold leading-none text-ink">{formatPoints(analysis.harmToday)} <span class="text-[11px] font-medium text-muted">pts</span></div>
              <div class="mt-1.5 text-[11px] text-muted">{analysis.slipsToday} {analysis.slipsToday === 1 ? "slip" : "slips"} · {formatDuration(analysis.minutesToday)}</div>
            </div>
            <div class="rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Last 30 days</div>
              <div class="num mt-1 text-[22px] font-semibold leading-none text-ink">{formatPoints(analysis.harm30)} <span class="text-[11px] font-medium text-muted">pts</span></div>
              <div class="mt-1.5 flex items-center gap-1 text-[11px] {harmTrend.down ? 'text-ok' : harmTrend.flat ? 'text-muted' : 'text-bad'}">
                {#if harmTrend.down}<TrendingDown size={12} />{:else if !harmTrend.flat}<TrendingUp size={12} />{/if}
                <span>{harmTrend.text}</span>
              </div>
            </div>
            <div class="rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Average slip</div>
              <div class="num mt-1 text-[22px] font-semibold leading-none text-ink">{formatDuration(analysis.avgSlipMinutes)} <span class="text-[11px] font-medium text-muted">avg</span></div>
              <div class="mt-1.5 text-[11px] text-muted">severity {analysis.avgSeverity}/5 · {analysis.avgSlipsPerWeek} slips/week</div>
            </div>
          </div>

          <div>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h3 class="text-[12.5px] font-semibold text-ink">Daily harm · last 30 days</h3>
              <span class="text-[11px] text-muted">Bar height shows harm points; hover a bar for details</span>
            </div>
            <div class="mt-2.5 flex h-28 items-end gap-[3px] rounded-xl border border-line bg-surface2/30 px-3 pb-2 pt-3">
              {#each analysis.daily ?? [] as d (d.date)}
                <div
                  class="group flex h-full min-w-0 flex-1 flex-col items-center justify-end"
                  title={`${formatDay(d.date, true)} — ${d.slips} ${d.slips === 1 ? "slip" : "slips"} · ${formatDuration(d.minutes)} · ${formatPoints(d.harm)} pts`}
                >
                  <div
                    class="w-full rounded-t-[3px] transition-all {d.harm > 0 ? 'bg-bad/80' : 'bg-surface2'} {d.date === today ? 'ring-1 ring-accent/60' : ''}"
                    style="height:{d.harm > 0 ? Math.max(6, Math.round((d.harm / maxDailyHarm) * 100)) : 2}%"
                  ></div>
                </div>
              {/each}
            </div>
            <div class="mt-1 flex justify-between text-[10px] text-muted">
              <span>{formatDay(analysis.daily?.[0]?.date ?? today, true)}</span>
              <span>Today</span>
            </div>
          </div>

          <div class="grid gap-5 lg:grid-cols-2">
            <div>
              <h3 class="text-[12.5px] font-semibold text-ink">High-risk times of day</h3>
              {#if analysis.totalSlips === 0}
                <p class="mt-2 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[12px] text-muted">No slips logged yet. When one happens, log the time to see your pattern.</p>
              {:else}
                <div class="mt-3 space-y-2.5">
                  {#each analysis.timeBuckets ?? [] as b (b.key)}
                    <div>
                      <div class="flex items-baseline justify-between gap-2 text-[11.5px]">
                        <span class="font-medium text-ink2">{b.label}</span>
                        <span class="num text-muted">{b.slips} {b.slips === 1 ? "slip" : "slips"} · {formatPoints(b.harm)} pts</span>
                      </div>
                      <div class="mt-1 h-2 overflow-hidden rounded-full bg-surface2">
                        <div
                          class="h-full rounded-full transition-all {b.slips > 0 ? 'bg-warn' : ''}"
                          style="width:{b.slips > 0 ? Math.max(5, Math.round((b.slips / maxBucketSlips) * 100)) : 0}%"
                        ></div>
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
            <div>
              <h3 class="text-[12.5px] font-semibold text-ink">Triggers ranked by harm</h3>
              {#if (analysis.topTriggers ?? []).length === 0}
                <p class="mt-2 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[12px] text-muted">No triggers recorded yet. Tag what set off each slip.</p>
              {:else}
                <div class="mt-3 space-y-2.5">
                  {#each analysis.topTriggers ?? [] as t (t.trigger)}
                    <div>
                      <div class="flex items-baseline justify-between gap-2 text-[11.5px]">
                        <span class="min-w-0 truncate font-medium text-ink2">{t.trigger}</span>
                        <span class="num shrink-0 text-muted">{t.slips}× · {formatPoints(t.harm)} pts · {t.share}%</span>
                      </div>
                      <div class="mt-1 h-2 overflow-hidden rounded-full bg-surface2">
                        <div class="h-full rounded-full bg-bad/80" style="width:{Math.max(5, Math.round((t.harm / maxTriggerHarm) * 100))}%"></div>
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </div>

          <div class="grid gap-3 sm:grid-cols-3">
            <div class="flex items-start gap-2.5 rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-badsoft text-bad"><TriangleAlert size={14} /></span>
              <div class="min-w-0">
                <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Heaviest day</div>
                {#if analysis.worstDay}
                  <div class="mt-1 text-[12.5px] font-semibold text-ink">{formatDay(analysis.worstDay, true)}</div>
                  <div class="mt-0.5 text-[11px] text-muted">{analysis.worstDaySlips} {analysis.worstDaySlips === 1 ? "slip" : "slips"} · {formatPoints(analysis.worstDayHarm)} harm pts</div>
                {:else}
                  <div class="mt-1 text-[12px] text-muted">No slips logged yet</div>
                {/if}
              </div>
            </div>
            <div class="flex items-start gap-2.5 rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {toneTiles.warn}"><Timer size={14} /></span>
              <div class="min-w-0">
                <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Time lost</div>
                <div class="mt-1 text-[12.5px] font-semibold text-ink">{formatDuration(analysis.totalMinutes)} across {analysis.totalSlips} {analysis.totalSlips === 1 ? "slip" : "slips"}</div>
                <div class="mt-0.5 text-[11px] text-muted">{formatDuration(analysis.totalMinutes)} total · {formatDuration(analysis.minutes30)} in the last 30 days</div>
              </div>
            </div>
            <div class="flex items-start gap-2.5 rounded-xl border border-line bg-surface2/40 px-3.5 py-3">
              <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {toneTiles.ok}"><ShieldCheck size={14} /></span>
              <div class="min-w-0">
                <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Clean days</div>
                <div class="mt-1 text-[12.5px] font-semibold text-ink">{analysis.cleanDays} of {analysis.elapsedDays} days · {analysis.cleanRate}%</div>
                <div class="mt-0.5 text-[11px] text-muted">{analysis.slipDays} {analysis.slipDays === 1 ? "day" : "days"} with a slip</div>
              </div>
            </div>
          </div>

          <div>
            <h3 class="text-[12.5px] font-semibold text-ink">Clean milestones</h3>
            <div class="mt-2.5 flex flex-wrap gap-1.5">
              {#each analysis.milestones ?? [] as m (m.days)}
                <span
                  class="inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] font-medium {m.reached ? 'border-ok/35 bg-oksoft text-ok' : 'border-line bg-surface text-muted'}"
                  title={m.reached ? `${m.label} milestone reached` : `${m.progress}% of the way from your current streak`}
                >
                  {#if m.reached}<Trophy size={11} />{/if}{m.label}{#if !m.reached && m.progress > 0}<span class="num opacity-80">· {m.progress}%</span>{/if}
                </span>
              {/each}
            </div>
          </div>
        </div>
      </section>
    {/if}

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

    {#if habit.kind === "avoid"}
      <!-- Slip history + resisted urges -->
      <div class="mt-5 grid gap-5 lg:grid-cols-5">
        <section class="card lg:col-span-3">
          <div class="flex items-center justify-between gap-2 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-badsoft text-bad"><ShieldAlert size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Slip history</h2>
              {#if slips.length > 0}<span class="chip-neutral num">{slips.length}</span>{/if}
            </div>
            <button class="btn-secondary btn-sm" onclick={() => openSlipFor(today)} disabled={!!habit.archivedAt}>
              <Plus size={13} /> Log a slip
            </button>
          </div>
          {#if slips.length === 0}
            <div class="px-5 py-8 text-center text-[13px] text-muted">No slips logged. That is the goal — keep it clean.</div>
          {:else}
            <div class="max-h-[560px] overflow-y-auto">
              {#each slips as sl (sl.id)}
                {@const sev = slipSeverityMeta(sl.severity)}
                {@const before = moodMeta(sl.moodBefore)}
                {@const after = moodMeta(sl.moodAfter)}
                <div class="group flex items-start gap-2.5 border-b border-line px-4 py-3 last:border-b-0">
                  <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-bad/25 bg-badsoft text-bad"><ShieldAlert size={13} /></span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                      <span class="text-[12px] font-semibold text-ink">{formatDay(sl.date, true)}</span>
                      {#if sl.time}<span class="inline-flex items-center gap-1 text-[11px] text-muted"><Clock size={11} /> {formatClock(sl.time)}</span>{/if}
                      <span class="chip-bad num">{sl.amount}×</span>
                      {#if sl.durationMin > 0}<span class="inline-flex items-center gap-1 text-[11px] text-ink2"><Timer size={11} /> {formatDuration(sl.durationMin)}</span>{/if}
                      <span class="num text-[11px] font-semibold text-bad">{formatPoints(sl.harm)} pts</span>
                    </div>
                    <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                      <span>Severity {sl.severity}/5 · {sev.label}</span>
                      {#if sl.trigger}<span class="chip-neutral">{sl.trigger}</span>{/if}
                      {#if before}<span title={`Mood before: ${before.label}`}>{before.emoji} before</span>{/if}
                      {#if after}<span title={`Mood after: ${after.label}`}>{after.emoji} after</span>{/if}
                    </div>
                    {#if sl.note}<p class="mt-1.5 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{sl.note}</p>{/if}
                  </div>
                  <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                    {#if !habit.archivedAt}
                      <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit slip" aria-label={`Edit slip ${sl.date}`} onclick={() => openSlipFor(sl.date, sl)}>
                        <Pencil size={12} />
                      </button>
                    {/if}
                    <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete slip" aria-label={`Delete slip ${sl.date}`} onclick={() => (confirmSlip = sl)}>
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </section>

        <section class="card lg:col-span-2">
          <div class="flex items-center justify-between gap-2 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><Waves size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Urges resisted</h2>
              {#if urges.length > 0}<span class="chip-neutral num">{urges.length}</span>{/if}
            </div>
            <button class="btn-secondary btn-sm" onclick={() => openUrgeFor(today)} disabled={!!habit.archivedAt}>
              <Plus size={13} /> Log urge
            </button>
          </div>
          {#if urges.length === 0}
            <div class="px-5 py-8 text-center text-[13px] text-muted">No urges logged yet. Record each urge you surfed to see what you beat.</div>
          {:else}
            <div class="max-h-[560px] overflow-y-auto">
              {#each urges as u (u.id)}
                <div class="group flex items-start gap-2.5 border-b border-line px-4 py-3 last:border-b-0">
                  <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-oksoft text-ok"><ShieldCheck size={13} /></span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                      <span class="text-[12px] font-semibold text-ink">{formatDay(u.date, true)}</span>
                      {#if u.time}<span class="inline-flex items-center gap-1 text-[11px] text-muted"><Clock size={11} /> {formatClock(u.time)}</span>{/if}
                      <span class="chip-ok">Resisted</span>
                      <span class="text-[11px] text-muted">intensity {u.intensity}/5</span>
                    </div>
                    {#if u.trigger}<div class="mt-1"><span class="chip-neutral">{u.trigger}</span></div>{/if}
                    {#if u.note}<p class="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{u.note}</p>{/if}
                  </div>
                  <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                    <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete urge" aria-label={`Delete urge ${u.date}`} onclick={() => (confirmUrge = u)}>
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </section>
      </div>
    {/if}

    {#if showEdit}
      <HabitFormModal habit={habit} onclose={() => (showEdit = false)} onsaved={() => void load(true)} />
    {/if}
    {#if slipModal}
      <HabitSlipModal
        habit={habit}
        date={slipModal.date}
        slip={slipModal.slip}
        onclose={() => (slipModal = null)}
        onsaved={() => void load(true)}
      />
    {/if}
    {#if urgeModal}
      <HabitUrgeModal
        habit={habit}
        date={urgeModal.date}
        onclose={() => (urgeModal = null)}
        onsaved={() => void load(true)}
      />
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
    {#if confirmSlip}
      <ConfirmDialog
        title="Delete slip"
        message={`Remove the slip from ${formatDay(confirmSlip.date, true)}? This lowers your harm score and can change your clean streak.`}
        confirmLabel="Delete slip"
        busy={deletingSlip}
        onclose={() => (confirmSlip = null)}
        onconfirm={deleteSlip}
      />
    {/if}
    {#if confirmUrge}
      <ConfirmDialog
        title="Delete urge entry"
        message={`Remove the resisted urge from ${formatDay(confirmUrge.date, true)}?`}
        confirmLabel="Delete urge"
        busy={deletingUrge}
        onclose={() => (confirmUrge = null)}
        onconfirm={deleteUrge}
      />
    {/if}
  {/if}
</div>
