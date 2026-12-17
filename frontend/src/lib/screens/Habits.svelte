<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import HabitFormModal from "../components/HabitFormModal.svelte";
  import HabitNoteModal from "../components/HabitNoteModal.svelte";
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

  const entries = $derived(board?.entries ?? []);
  const activeHabits = $derived(allHabits.filter((h) => !h.archivedAt));
  const archivedHabits = $derived(allHabits.filter((h) => h.archivedAt));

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
        const clean = e.logged && e.log.value >= 1;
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

  async function markSlipped(e: TodayEntry) {
    const h = e.habit;
    if (busyIds[h.id]) return;
    markBusy(h.id, true);
    try {
      if (e.stats.todaySlipped) {
        await HabitsService.DeleteHabitLog(h.id, today);
        toasts.success("Slip removed");
      } else {
        await HabitsService.SetHabitLog({ habitId: h.id, date: today, value: 0, note: "", mood: 0 });
        toasts.info("Slip logged");
      }
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      markBusy(h.id, false);
    }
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
        const state = date > today ? "future" : dayState(h, map.get(date), date, today, start);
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
      <div class="flex rounded-[7px] border border-line bg-surface p-0.5" role="group" aria-label="Habits view">
        <button
          class="inline-flex h-8 items-center gap-1.5 rounded-[5px] px-3 text-xs font-medium transition {mode === 'today' ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
          aria-pressed={mode === "today"}
          onclick={() => setMode("today")}
        >
          <ListChecks size={14} /> Today
        </button>
        <button
          class="inline-flex h-8 items-center gap-1.5 rounded-[5px] px-3 text-xs font-medium transition {mode === 'manage' ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
          aria-pressed={mode === "manage"}
          onclick={() => setMode("manage")}
        >
          <Flame size={14} /> Manage
        </button>
      </div>
      <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
        <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
      </button>
      <button class="btn-accent" onclick={() => (showForm = true)}>
        <Plus size={15} /> New habit
      </button>
    {/snippet}
  </PageHeader>

  {#if mode === "today"}
    {#if loading && !board}
      <div class="space-y-3">
        {#each Array(4) as _, i (i)}
          <div class="card h-[78px] animate-pulse bg-surface2/40"></div>
        {/each}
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
      <div class="space-y-3">
        {#each entries as e (e.habit.id)}
          {@const h = e.habit}
          {@const HIcon = habitIcon(h.icon)}
          {@const prog = habitProgress(e)}
          {@const slipped = h.kind === "avoid" && e.stats.todaySlipped}
          {@const clean = h.kind === "avoid" && e.logged && e.log.value >= 1}
          {@const weeklyToday = h.targetType === "weekly" && e.logged && e.log.value >= 1}
          <div class="card flex flex-wrap items-center gap-x-4 gap-y-3 p-4 {slipped ? 'border-bad/30' : ''}">
            <div class="flex min-w-[210px] flex-1 items-center gap-3">
              <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl" style="background:{habitTint(h.color)};color:{h.color}">
                <HIcon size={19} />
              </span>
              <div class="min-w-0">
                <button
                  class="block max-w-full truncate text-left text-[14px] font-semibold tracking-[-0.01em] transition hover:text-accent {slipped ? 'text-ink underline decoration-bad decoration-2 underline-offset-4' : 'text-ink'}"
                  onclick={() => app.openHabit(h.id)}
                >
                  {h.name}
                </button>
                <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                  <span>{habitTargetText(h)}</span>
                  {#if h.reminderTime}<span class="inline-flex items-center gap-1"><Clock size={11} /> {h.reminderTime}</span>{/if}
                  {#if slipped}<span class="chip-bad">Slipped</span>{/if}
                </div>
              </div>
            </div>

            <div class="flex shrink-0 items-center gap-2">
              {#if h.kind === "avoid"}
                <button
                  class="inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition {clean ? 'border-transparent text-white' : 'border-line bg-surface text-ink2 hover:border-ok hover:text-ok'}"
                  style={clean ? `background:${h.color}` : ""}
                  aria-pressed={clean}
                  onclick={() => toggleCheck(e)}
                  disabled={busyIds[h.id]}
                >
                  <Check size={13} /> Stayed clean
                </button>
                <button
                  class="btn-ghost !h-8 !px-2 !text-[11px] {slipped ? '' : 'hover:!bg-badsoft hover:!text-bad'}"
                  onclick={() => markSlipped(e)}
                  disabled={busyIds[h.id]}
                >
                  {slipped ? "Undo" : "Slipped"}
                </button>
              {:else if h.targetType === "check"}
                <button
                  class="inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition {e.done ? 'border-transparent text-white' : 'border-line bg-surface text-ink2 hover:border-ok hover:text-ok'}"
                  style={e.done ? `background:${h.color}` : ""}
                  aria-pressed={e.done}
                  onclick={() => toggleCheck(e)}
                  disabled={busyIds[h.id]}
                >
                  <Check size={13} /> {e.done ? "Done today" : "Check in"}
                </button>
              {:else if h.targetType === "weekly"}
                <div class="w-44">
                  <div class="flex items-center gap-2">
                    <div class="min-w-0 flex-1">
                      <div class="num text-right text-[12px] font-medium text-ink2">{habitValueText(h, e)}</div>
                      <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-surface2">
                        <div class="h-full rounded-full transition-all" style="width:{Math.round(prog * 100)}%;background:{h.color}"></div>
                      </div>
                    </div>
                    <button
                      class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border transition {weeklyToday ? 'border-transparent text-white' : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
                      style={weeklyToday ? `background:${h.color}` : ""}
                      title={weeklyToday ? "Undo today's check-in" : "Check in today"}
                      aria-label={weeklyToday ? "Undo today's check-in" : "Check in today"}
                      aria-pressed={weeklyToday}
                      onclick={() => toggleCheck(e)}
                      disabled={busyIds[h.id]}
                    >
                      <Check size={14} />
                    </button>
                  </div>
                </div>
              {:else}
                <div class="w-48">
                  <div class="flex items-center gap-1.5">
                    <button
                      class="flex h-7 w-7 shrink-0 items-center justify-center rounded-[6px] border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
                      aria-label={`Decrease ${h.name}`}
                      onclick={() => increment(e, -habitStep(h))}
                      disabled={busyIds[h.id] || !e.logged || e.stats.todayValue <= 0}
                    >
                      <Minus size={13} />
                    </button>
                    <div class="min-w-0 flex-1">
                      <div class="num text-right text-[12px] font-medium text-ink2">{habitValueText(h, e)}</div>
                      <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-surface2">
                        <div class="h-full rounded-full transition-all" style="width:{Math.round(prog * 100)}%;background:{h.color}"></div>
                      </div>
                    </div>
                    <button
                      class="flex h-7 w-7 shrink-0 items-center justify-center rounded-[6px] border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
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
                  class="btn-ghost !h-8 !w-8 !px-0"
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

            <div class="flex shrink-0 items-center gap-3 border-l border-line pl-4">
              <div class="text-right">
                <div class="flex items-center justify-end gap-1 text-[13px] font-semibold {e.stats.currentStreak > 0 ? 'text-ok' : 'text-muted'}">
                  <Flame size={14} />
                  <span class="num">{e.stats.currentStreak}</span>
                </div>
                <div class="mt-0.5 whitespace-nowrap text-[10px] text-muted">Best {e.stats.bestStreak}</div>
              </div>
              <div class="flex items-end gap-[3px]" title="This week">
                {#each e.weekDots ?? [] as filled, i (i)}
                  <div class="flex flex-col items-center gap-1">
                    <span class="text-[8px] font-medium leading-none text-muted/80">{weekDayLabels[i]}</span>
                    <span
                      class="h-2 w-2 rounded-full {filled ? '' : 'border border-line bg-surface2'}"
                      style={filled ? `background:${h.color}` : ""}
                    ></span>
                  </div>
                {/each}
              </div>
            </div>
          </div>
        {/each}
      </div>
      <p class="mt-3 text-[11px] text-muted">Click a habit name to open its detail, heatmap and full history.</p>
    {/if}
  {:else}
    {#if loading && allHabits.length === 0}
      <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {#each Array(3) as _, i (i)}
          <div class="card h-[190px] animate-pulse bg-surface2/40"></div>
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
              <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg" style="background:{habitTint(h.color)};color:{h.color}">
                <HIcon size={18} />
              </span>
              <div class="min-w-0 flex-1">
                <h3 class="truncate text-[14px] font-semibold tracking-[-0.01em]">{h.name}</h3>
                <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                  <span class={h.kind === "avoid" ? "chip-bad" : "chip-ok"}>{h.kind === "avoid" ? "Avoid" : habitTypeLabel(h)}</span>
                  {#if h.kind !== "avoid"}<span class="chip-neutral">{habitTargetText(h)}</span>{/if}
                  {#if h.reminderTime}<span class="chip-neutral"><Clock size={11} /> {h.reminderTime}</span>{/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition sm:opacity-0 sm:focus-within:opacity-100 sm:group-hover:opacity-100">
                <button class="btn-ghost !h-7 !w-7 !px-0" title="Edit habit" aria-label={`Edit ${h.name}`} onclick={(e) => { e.stopPropagation(); editing = h; }}>
                  <Pencil size={13} />
                </button>
                <button class="btn-ghost !h-7 !w-7 !px-0" title="Archive habit" aria-label={`Archive ${h.name}`} onclick={(e) => { e.stopPropagation(); void toggleArchived(h); }}>
                  <Archive size={13} />
                </button>
                <button class="btn-ghost !h-7 !w-7 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete habit" aria-label={`Delete ${h.name}`} onclick={(e) => { e.stopPropagation(); deleting = h; }}>
                  <Trash2 size={13} />
                </button>
              </div>
            </div>

            <div class="mt-4 flex items-end gap-5">
              <div>
                <div class="eyebrow !text-[10px]">Streak</div>
                <div class="num mt-1 flex items-center gap-1 text-[18px] font-semibold leading-none {d && d.stats.currentStreak > 0 ? 'text-ok' : 'text-ink'}">
                  <Flame size={15} /> {d?.stats.currentStreak ?? 0}
                </div>
              </div>
              <div>
                <div class="eyebrow !text-[10px]">Best</div>
                <div class="num mt-1 text-[18px] font-semibold leading-none text-ink">{d?.stats.bestStreak ?? 0}</div>
              </div>
              <div class="ml-auto text-right">
                <div class="eyebrow !text-[10px]">30-day rate</div>
                <div class="num mt-1 text-[18px] font-semibold leading-none text-ink">{d?.stats.rate30 ?? 0}%</div>
              </div>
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
                  <button class="block max-w-full truncate text-left text-[13px] font-semibold hover:text-accent" onclick={() => app.openHabit(h.id)}>{h.name}</button>
                  <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-muted">
                    <span class="chip-neutral">Archived</span>
                    {#if h.archivedAt}<span>on {archivedDay(h.archivedAt)}</span>{/if}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button class="btn-ghost !h-7 !px-2 !text-[11px]" title="Restore habit" aria-label={`Restore ${h.name}`} onclick={() => toggleArchived(h)}>
                    <ArchiveRestore size={13} /> Restore
                  </button>
                  <button class="btn-ghost !h-7 !w-7 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete habit" aria-label={`Delete ${h.name}`} onclick={() => (deleting = h)}>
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
{/if}
