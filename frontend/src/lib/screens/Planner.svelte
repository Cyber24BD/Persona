<script lang="ts">
  import { onMount, tick } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import PlannerBlockModal from "../components/PlannerBlockModal.svelte";
  import FocusTimerCard from "../components/FocusTimerCard.svelte";
  import * as PlannerService from "../../../bindings/persona/plannerservice";
  import type { Block, BlockInput, DayPlan, TaskBrief } from "../../../bindings/persona/internal/modules/planner/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { addDays, dayDiff, formatDay, parseISODate, todayISO } from "../tasks";
  import {
    blockTone,
    formatDurationMin,
    formatHourLabel,
    formatMinuteRange,
    kindMeta,
    nextFreeSlot,
    plannerKinds,
    snapMinutes,
  } from "../planner";
  import {
    ArrowUpRight,
    CalendarClock,
    Check,
    ChevronLeft,
    ChevronRight,
    Clock,
    ListChecks,
    Plus,
    RefreshCw,
    Sparkles,
  } from "lucide-svelte";

  const HOURS = Array.from({ length: 24 }, (_, i) => i);
  const PAD_TOP = 14;
  const PX_PER_MIN = 1;
  const SNAP = 15;

  interface ModalState {
    block: Block | null;
    defaults: Partial<BlockInput>;
  }

  interface DragPreview {
    id: number;
    startMin: number;
    endMin: number;
  }

  interface DragSession {
    id: number;
    mode: "move" | "resize-start" | "resize-end";
    startY: number;
    origStart: number;
    origEnd: number;
    moved: boolean;
    block: Block;
  }

  const quickPresets: { label: string; title: string; kind: string; minutes: number; hint: string }[] = [
    { label: "Deep work", title: "Deep work", kind: "focus", minutes: 90, hint: "90 min protected focus" },
    { label: "Task sprint", title: "Task sprint", kind: "task", minutes: 45, hint: "45 min on linked tasks" },
    { label: "Admin sweep", title: "Admin sweep", kind: "admin", minutes: 30, hint: "Inbox, planning, errands" },
    { label: "Break", title: "Break", kind: "break", minutes: 15, hint: "Step away and reset" },
    { label: "Personal", title: "Personal time", kind: "personal", minutes: 60, hint: "Health, family, rest" },
  ];

  let date = $state(todayISO());
  let today = $state(todayISO());
  let plan = $state<DayPlan | null>(null);
  let tasks = $state<TaskBrief[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let modal = $state<ModalState | null>(null);
  let taskSearch = $state("");
  let nowMin = $state(currentMinutes());
  let preview = $state<DragPreview | null>(null);
  let dragSession: DragSession | null = null;
  let gridEl = $state<HTMLElement>();
  let scrollerEl = $state<HTMLElement>();
  let lastScrolledDate = "";
  let nowTimer: ReturnType<typeof setInterval> | undefined;

  const blocks = $derived(plan?.blocks ?? []);
  const isToday = $derived(date === today);
  const dateLabel = $derived.by(() => {
    const d = parseISODate(date);
    if (isNaN(d.getTime())) return date;
    const weekday = d.toLocaleDateString(undefined, { weekday: "long" });
    const monthDay = d.toLocaleDateString(undefined, { month: "long", day: "numeric" });
    const year = d.getFullYear() !== new Date().getFullYear() ? `, ${d.getFullYear()}` : "";
    return `${weekday}, ${monthDay}${year}`;
  });
  const relativeLabel = $derived.by(() => {
    const diff = dayDiff(date, today);
    if (diff === 0) return "Today";
    if (diff === 1) return "Tomorrow";
    if (diff === -1) return "Yesterday";
    return formatDay(date, date.slice(0, 4) !== today.slice(0, 4));
  });
  const plannedPercent = $derived(Math.min(100, Math.round(((plan?.plannedMin ?? 0) / 1440) * 100)));
  const filteredTasks = $derived.by(() => {
    const q = taskSearch.trim().toLowerCase();
    const scheduledToday = new Set(blocks.filter((b) => b.taskId > 0).map((b) => b.taskId));
    const open = tasks.filter((t) => !scheduledToday.has(t.id));
    if (!q) return open;
    return open.filter((t) => t.title.toLowerCase().includes(q) || (t.projectName ?? "").toLowerCase().includes(q));
  });
  const dayUnscheduledCount = $derived.by(() => {
    const scheduledToday = new Set(blocks.filter((b) => b.taskId > 0).map((b) => b.taskId));
    return tasks.filter((t) => !scheduledToday.has(t.id)).length;
  });
  const kindBreakdown = $derived.by(() => {
    return plannerKinds
      .map((k) => {
        const mins = blocks.filter((b) => b.kind === k.value).reduce((sum, b) => sum + (b.endMin - b.startMin), 0);
        return { ...k, mins };
      })
      .filter((k) => k.mins > 0)
      .sort((a, b) => b.mins - a.mins);
  });

  function currentMinutes(): number {
    const now = new Date();
    return now.getHours() * 60 + now.getMinutes();
  }

  onMount(() => {
    void load(false, true);
    const off = onChanged((e) => {
      if (e.module === "planner" || e.module === "todos" || e.module === "projects" || e.module === "focus") {
        void load(true);
      }
    });
    nowTimer = setInterval(() => {
      nowMin = currentMinutes();
    }, 30_000);
    return () => {
      off();
      if (nowTimer) clearInterval(nowTimer);
      removeDragListeners();
    };
  });

  async function load(silent = false, scroll = false) {
    if (silent && refreshing) return;
    if (silent) refreshing = true;
    else loading = true;
    if (!silent) error = "";
    today = todayISO();
    try {
      const [day, open] = await Promise.all([PlannerService.ListDay(date), PlannerService.ListOpenTasks()]);
      plan = day;
      tasks = open ?? [];
      if (scroll || lastScrolledDate !== date) {
        lastScrolledDate = date;
        await tick();
        scrollToStart();
      }
    } catch (e) {
      error = errorMessage(e);
      if (!silent) plan = null;
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  function scrollToStart() {
    if (!scrollerEl) return;
    const p = plan;
    let target = 7 * 60;
    if (p && p.blocks && p.blocks.length > 0 && p.earliest >= 0) {
      target = Math.max(0, p.earliest - 45);
    } else if (date === today) {
      target = Math.max(0, nowMin - 90);
    }
    scrollerEl.scrollTop = target;
  }

  function shiftDate(days: number) {
    date = addDays(date, days);
    void load(false, true);
  }

  function goToday() {
    date = todayISO();
    void load(false, true);
  }

  function pickDate(e: Event) {
    const value = (e.currentTarget as HTMLInputElement).value;
    if (!value) return;
    date = value;
    void load(false, true);
  }

  function openCreate(defaults: Partial<BlockInput> = {}) {
    const base: Partial<BlockInput> = {
      date,
      startMin: 9 * 60,
      endMin: 10 * 60,
      kind: "focus",
      color: kindMeta("focus").color,
      taskId: 0,
      title: "",
      ...defaults,
    };
    modal = { block: null, defaults: base };
  }

  function navigateTasks() {
    app.navigate("todos");
  }

  function openEdit(b: Block) {
    modal = { block: b, defaults: {} };
  }

  function closeModal() {
    modal = null;
  }

  function onSaved() {
    modal = null;
    void load(true);
  }

  function preferredStart(): number {
    if (isToday) {
      const next = Math.ceil(Math.max(nowMin, 8 * 60) / SNAP) * SNAP;
      return Math.min(next, 1440 - SNAP);
    }
    return 9 * 60;
  }

  function scheduleTask(t: TaskBrief) {
    const duration = 45;
    const slot = nextFreeSlot(blocks, preferredStart(), duration) ?? nextFreeSlot(blocks, 8 * 60, duration);
    if (!slot) {
      toasts.error("No free 45-minute stretch left on this day. Try another date.");
      return;
    }
    openCreate({
      date,
      startMin: slot.startMin,
      endMin: slot.endMin,
      title: t.title,
      kind: "task",
      color: kindMeta("task").color,
      taskId: t.id,
    });
  }

  function schedulePreset(p: (typeof quickPresets)[number]) {
    const slot = nextFreeSlot(blocks, preferredStart(), p.minutes) ?? nextFreeSlot(blocks, 8 * 60, p.minutes);
    if (!slot) {
      toasts.error(`No free ${p.minutes}-minute stretch left on this day. Try another date.`);
      return;
    }
    openCreate({
      date,
      startMin: slot.startMin,
      endMin: slot.endMin,
      title: p.title,
      kind: p.kind,
      color: kindMeta(p.kind).color,
    });
  }

  function onGridClick(e: MouseEvent) {
    if (dragSession || !gridEl) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("[data-block]")) return;
    const rect = gridEl.getBoundingClientRect();
    const raw = e.clientY - rect.top;
    const start = Math.max(0, Math.min(1440 - SNAP, Math.floor(raw / SNAP) * SNAP));
    const end = Math.min(1440, start + 60);
    openCreate({ date, startMin: start, endMin: end, title: "", kind: "focus" });
  }

  function spanFor(b: Block): { startMin: number; endMin: number } {
    if (preview && preview.id === b.id) return { startMin: preview.startMin, endMin: preview.endMin };
    return { startMin: b.startMin, endMin: b.endMin };
  }

  function startDrag(e: PointerEvent, b: Block, mode: DragSession["mode"]) {
    if (e.button !== 0) return;
    const target = e.target as HTMLElement | null;
    if (mode === "move" && target?.closest("[data-no-drag]")) return;
    e.preventDefault();
    e.stopPropagation();
    dragSession = {
      id: b.id,
      mode,
      startY: e.clientY,
      origStart: b.startMin,
      origEnd: b.endMin,
      moved: false,
      block: b,
    };
    preview = { id: b.id, startMin: b.startMin, endMin: b.endMin };
    try {
      (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    } catch {
      // pointer capture is best-effort
    }
    window.addEventListener("pointermove", onDragMove);
    window.addEventListener("pointerup", onDragEnd);
    window.addEventListener("pointercancel", onDragCancel);
  }

  function onDragMove(ev: PointerEvent) {
    const s = dragSession;
    if (!s) return;
    const dy = ev.clientY - s.startY;
    if (!s.moved && Math.abs(dy) < 4) return;
    s.moved = true;
    const delta = Math.round(dy / PX_PER_MIN / SNAP) * SNAP;
    let start = s.origStart;
    let end = s.origEnd;
    if (s.mode === "move") {
      const dur = s.origEnd - s.origStart;
      start = Math.max(0, Math.min(1440 - dur, s.origStart + delta));
      end = start + dur;
    } else if (s.mode === "resize-start") {
      start = Math.max(0, Math.min(s.origEnd - 5, s.origStart + delta));
      end = s.origEnd;
    } else {
      end = Math.max(s.origStart + 5, Math.min(1440, s.origEnd + delta));
      start = s.origStart;
    }
    preview = { id: s.id, startMin: start, endMin: end };
  }

  function removeDragListeners() {
    window.removeEventListener("pointermove", onDragMove);
    window.removeEventListener("pointerup", onDragEnd);
    window.removeEventListener("pointercancel", onDragCancel);
  }

  function onDragEnd() {
    removeDragListeners();
    const s = dragSession;
    const p = preview;
    dragSession = null;
    if (!s) {
      preview = null;
      return;
    }
    if (!s.moved) {
      preview = null;
      openEdit(s.block);
      return;
    }
    preview = null;
    if (!p || (p.startMin === s.origStart && p.endMin === s.origEnd)) return;
    void commitDrag(s.block, p.startMin, p.endMin);
  }

  function onDragCancel() {
    removeDragListeners();
    dragSession = null;
    preview = null;
  }

  async function commitDrag(b: Block, startMin: number, endMin: number) {
    try {
      await PlannerService.UpdateBlock({
        id: b.id,
        date: b.date,
        startMin,
        endMin,
        title: b.title,
        notesMd: b.notesMd,
        kind: b.kind,
        color: b.color,
        taskId: b.taskId,
        done: b.done,
      });
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      await load(true);
    }
  }

  async function toggleDone(b: Block) {
    try {
      await PlannerService.SetDone(b.id, !b.done);
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    }
  }
</script>

<PageHeader
  eyebrow="Plan"
  title="Daily Planner"
  subtitle="Time-block your day around tasks, focus and recovery. Drag blocks to move, pull an edge to resize, or click an open slot to add one."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void load(true)} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={() => openCreate()}>
      <Plus size={15} /> Add block
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-5">
  {#if error}
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">
      <span>Could not load the plan: {error}</span>
      <button class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={() => void load()}>Try again</button>
    </div>
  {/if}

  <!-- Date navigation and day glance -->
  <div class="card flex flex-wrap items-center gap-2 p-2.5">
    <div class="flex items-center gap-1">
      <span class="mr-1 hidden h-8 w-8 items-center justify-center rounded-lg bg-accentsoft text-accent sm:inline-flex">
        <CalendarClock size={16} />
      </span>
      <button class="icon-btn !h-9 !w-9" aria-label="Previous day" onclick={() => shiftDate(-1)}>
        <ChevronLeft size={16} />
      </button>
      <button class="btn-secondary !h-9 !px-3 !text-xs" onclick={goToday} disabled={isToday}>Today</button>
      <button class="icon-btn !h-9 !w-9" aria-label="Next day" onclick={() => shiftDate(1)}>
        <ChevronRight size={16} />
      </button>
      <input
        class="input !h-9 !w-auto !px-2.5 text-xs"
        type="date"
        aria-label="Planner date"
        value={date}
        onchange={pickDate}
      />
    </div>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      <span class="chip-accent"><Clock size={11} /> {formatDurationMin(plan?.plannedMin ?? 0)} planned</span>
      <span class="chip-teal">{formatDurationMin(plan?.freeMin ?? 1440)} free</span>
      <span class="chip-neutral num">{plan?.doneCount ?? 0}/{plan?.blockCount ?? 0} done</span>
    </div>
  </div>

  <div class="grid gap-5 xl:grid-cols-[minmax(0,1fr)_312px]">
    <!-- Timeline -->
    <section class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3.5">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="truncate text-[15px] font-semibold tracking-[-0.01em] text-ink">{dateLabel}</h2>
            <span class={isToday ? "chip-accent" : "chip-neutral"}>{relativeLabel}</span>
          </div>
          <p class="mt-0.5 text-[11.5px] text-muted">
            {#if blocks.length > 0}
              {blocks.length} block{blocks.length === 1 ? "" : "s"}
              {#if plan && plan.taskBlockCount > 0} · {plan.taskBlockCount} linked to tasks{/if}
              · {formatMinuteRange(plan?.earliest ?? 0, plan?.latest ?? 0)}
            {:else}
              No blocks yet — click a time or add one above.
            {/if}
          </p>
        </div>
        <div class="w-full max-w-[230px]">
          <div class="flex items-center justify-between text-[10.5px] font-medium text-muted">
            <span>Day filled</span>
            <span class="num">{plannedPercent}%</span>
          </div>
          <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2" role="img" aria-label={`${plannedPercent}% of the day planned`}>
            <div class="h-full rounded-full bg-accent transition-all" style="width:{plannedPercent}%"></div>
          </div>
        </div>
      </div>

      {#if loading && !plan}
        <div class="flex items-center gap-2 p-8 text-xs text-muted">
          <RefreshCw size={13} class="animate-spin" /> Loading your day…
        </div>
      {:else}
        <div class="relative bg-bg/20">
          <div class="overflow-y-auto overflow-x-hidden overscroll-contain" style="max-height: min(68vh, 760px);" bind:this={scrollerEl}>
            <div class="relative px-2" style="height:{1440 + PAD_TOP * 2}px;">
              {#each HOURS as h (h)}
                <div
                  class="pointer-events-none absolute left-0 z-0 w-9 -translate-y-1/2 text-right text-[10.5px] font-medium tabular-nums text-muted"
                  style="top:{PAD_TOP + h * 60}px"
                >
                  {formatHourLabel(h)}
                </div>
              {/each}

              <div
                class="relative ml-11 mr-1"
                style="height:1440px; margin-top:{PAD_TOP}px; margin-bottom:{PAD_TOP}px;"
                bind:this={gridEl}
                onclick={onGridClick}
                role="presentation"
              >
                {#each HOURS as h (h)}
                  <div class="pointer-events-none absolute inset-x-0 border-b border-line" style="top:{h * 60}px; height:60px;"></div>
                  <div class="pointer-events-none absolute inset-x-0 border-t border-dashed border-line/50" style="top:{h * 60 + 30}px;"></div>
                {/each}

                {#if isToday}
                  <div class="pointer-events-none absolute -inset-x-1 z-20 h-[1.5px] bg-rose" style="top:{nowMin}px" aria-hidden="true">
                    <span class="absolute -left-1 -top-[3.5px] h-2 w-2 rounded-full bg-rose"></span>
                  </div>
                {/if}

                {#if blocks.length === 0}
                  <div class="pointer-events-none absolute inset-x-0 z-0 flex justify-center" style="top:{9 * 60 - 42}px">
                    <div class="rounded-xl border border-dashed border-linestrong bg-surface/90 px-4 py-3 text-center shadow-sm">
                      <div class="text-[12px] font-semibold text-ink2">A clear day</div>
                      <div class="mt-0.5 text-[11px] text-muted">Click any time to add a block, or pick a task on the right.</div>
                    </div>
                  </div>
                {/if}

                {#each blocks as b (b.id)}
                  {@const span = spanFor(b)}
                  {@const topPx = span.startMin * PX_PER_MIN}
                  {@const heightPx = Math.max((span.endMin - span.startMin) * PX_PER_MIN, 18)}
                  {@const dragging = preview?.id === b.id}
                  <div
                    class="group absolute left-1 right-1 z-10 cursor-grab overflow-hidden rounded-lg border pl-3 pr-2 shadow-sm transition-shadow {dragging
                      ? 'z-30 cursor-grabbing shadow-pop ring-2 ring-accent/30'
                      : 'hover:z-20 hover:shadow-md'} {b.done ? 'opacity-65' : ''}"
                    style="top:{topPx}px; height:{heightPx}px; background:{blockTone(b.color, '1c')}; border-color:{blockTone(b.color, '70')}; touch-action:pan-y;"
                    data-block
                    role="button"
                    tabindex="0"
                    aria-label={`${b.title || "Time block"}, ${formatMinuteRange(span.startMin, span.endMin)}${b.done ? ", done" : ""}`}
                    onpointerdown={(e) => startDrag(e, b, "move")}
                    onclick={(e) => e.stopPropagation()}
                    onkeydown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault();
                        openEdit(b);
                      }
                    }}
                  >
                    <span class="pointer-events-none absolute inset-y-0 left-0 w-[3px]" style="background:{b.color}"></span>

                    {#if heightPx >= 32}
                      <span
                        class="absolute -top-1 inset-x-3 z-20 h-3 cursor-ns-resize touch-none"
                        role="separator"
                        aria-label="Resize start time"
                        onpointerdown={(e) => {
                          e.stopPropagation();
                          startDrag(e, b, "resize-start");
                        }}
                      ></span>
                      <span
                        class="absolute -bottom-1 inset-x-3 z-20 h-3 cursor-ns-resize touch-none"
                        role="separator"
                        aria-label="Resize end time"
                        onpointerdown={(e) => {
                          e.stopPropagation();
                          startDrag(e, b, "resize-end");
                        }}
                      ></span>
                    {/if}

                    <div class="flex h-full min-w-0 items-start gap-2 pr-1">
                      <button
                        type="button"
                        class="mt-1.5 flex h-[18px] w-[18px] shrink-0 items-center justify-center rounded-full border text-transparent transition {b.done
                          ? 'border-transparent text-white'
                          : 'border-linestrong bg-surface hover:border-ok hover:text-ok'}"
                        style={b.done ? `background:${b.color}` : ""}
                        data-no-drag
                        aria-label={b.done ? `Reopen ${b.title || "block"}` : `Complete ${b.title || "block"}`}
                        aria-pressed={b.done}
                        onpointerdown={(e) => e.stopPropagation()}
                        onclick={(e) => {
                          e.stopPropagation();
                          void toggleDone(b);
                        }}
                      >
                        <Check size={11} />
                      </button>

                      <div class="min-w-0 flex-1 pt-1">
                        <div class="flex min-w-0 items-center gap-2">
                          <span class="truncate text-[12.5px] font-semibold leading-[18px] text-ink {b.done ? 'line-through decoration-ink/40' : ''}">
                            {b.title || "Untitled block"}
                          </span>
                          {#if heightPx >= 34}
                            <span class="shrink-0 rounded bg-surface/75 px-1.5 py-0.5 text-[10px] font-medium tabular-nums text-ink2">
                              {formatMinuteRange(span.startMin, span.endMin)}
                            </span>
                          {/if}
                        </div>
                        {#if heightPx >= 44}
                          <div class="mt-1 flex min-w-0 flex-wrap items-center gap-1.5 text-[10.5px] text-muted">
                            <span>{formatDurationMin(span.endMin - span.startMin)}</span>
                            {#if b.taskId > 0}
                              <span class="inline-flex max-w-[180px] items-center gap-1 truncate rounded bg-surface/75 px-1.5 py-0.5 text-[10px] font-medium text-ink2">
                                <ListChecks size={10} /> {b.taskProjectName || "Linked task"}
                              </span>
                            {/if}
                            {#if b.notesMd.trim()}
                              <span class="max-w-[260px] truncate">{b.notesMd.trim().split("\n")[0]}</span>
                            {/if}
                          </div>
                        {/if}
                      </div>
                    </div>
                  </div>
                {/each}
              </div>
            </div>
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-surface2/30 px-4 py-2 text-[10.5px] text-muted">
          <span>Drag a block to move · drag an edge to resize · click to edit</span>
          <span class="hidden sm:inline">15-minute snap · overlaps are prevented</span>
        </div>
      {/if}
    </section>

    <!-- Sidebar -->
    <aside class="min-w-0 space-y-4">
      <!-- Focus timer -->
      <FocusTimerCard compact />

      <!-- Unscheduled tasks -->
      <section class="card p-4">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-infosoft text-info"><ListChecks size={14} /></span>
            <h3 class="text-[13px] font-semibold text-ink">Unscheduled tasks</h3>
          </div>
          {#if dayUnscheduledCount > 0}<span class="chip-neutral num">{dayUnscheduledCount}</span>{/if}
        </div>
        <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
          Open todos without a block today. Pick one and the next free stretch is reserved.
        </p>
        {#if dayUnscheduledCount > 6}
          <input
            class="input mt-3 !h-8 !px-2.5 text-xs"
            type="search"
            placeholder="Filter tasks…"
            aria-label="Filter unscheduled tasks"
            bind:value={taskSearch}
          />
        {/if}
        {#if loading && !plan}
          <div class="mt-3 space-y-2">
            {#each Array(3) as _, i (i)}
              <div class="h-7 animate-pulse rounded bg-surface2"></div>
            {/each}
          </div>
        {:else if tasks.length === 0}
          <div class="mt-3 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[11.5px] text-muted">
            Every open task is done. Enjoy the clear runway.
          </div>
        {:else if dayUnscheduledCount === 0}
          <div class="mt-3 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[11.5px] text-muted">
            Every open task has a block today. You can still link one again from a new block.
          </div>
        {:else if filteredTasks.length === 0}
          <div class="mt-3 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[11.5px] text-muted">
            No tasks match “{taskSearch.trim()}”.
          </div>
        {:else}
          <div class="mt-2.5 max-h-[310px] space-y-0.5 overflow-y-auto pr-0.5">
            {#each filteredTasks as t (t.id)}
              <button
                type="button"
                class="group flex min-h-11 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left transition hover:bg-surface2"
                onclick={() => scheduleTask(t)}
                title="Schedule this task into the next free time block"
              >
                <span
                  class="h-2 w-2 shrink-0 rounded-full"
                  style="background:{t.projectColor || '#64748b'}"
                ></span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-[12.5px] font-medium text-ink">{t.title}</span>
                  <span class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-muted">
                    {#if t.projectName}<span class="truncate">{t.projectName}</span>{/if}
                    {#if t.dueDate}<span class={t.dueDate < today ? "font-medium text-bad" : ""}>due {formatDay(t.dueDate)}</span>{/if}
                    {#if t.priority >= 3}<span class="chip-bad !px-1 !py-0 !text-[9.5px]">{t.priority >= 4 ? "Urgent" : "High"}</span>{/if}
                  </span>
                </span>
                <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md border border-line bg-surface text-muted transition group-hover:border-accent/40 group-hover:text-accent">
                  <Plus size={13} />
                </span>
              </button>
            {/each}
          </div>
        {/if}
        <div class="mt-2 border-t border-line pt-2">
          <button class="btn-ghost !h-8 !px-2 !text-[11.5px]" onclick={() => navigateTasks()}>
            Open Todos <ArrowUpRight size={12} />
          </button>
        </div>
      </section>

      <!-- Quick blocks -->
      <section class="card p-4">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-violetsoft text-violet"><Sparkles size={14} /></span>
          <h3 class="text-[13px] font-semibold text-ink">Quick blocks</h3>
        </div>
        <p class="mt-1 text-[11.5px] leading-relaxed text-muted">One-tap templates placed in the next free stretch.</p>
        <div class="mt-2.5 space-y-1">
          {#each quickPresets as p (p.label)}
            {@const meta = kindMeta(p.kind)}
            <button
              type="button"
              class="group flex min-h-11 w-full items-center gap-2.5 rounded-lg border border-transparent px-2 py-1.5 text-left transition hover:border-line hover:bg-surface2/60"
              onclick={() => schedulePreset(p)}
            >
              <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg" style="background:{blockTone(meta.color, '22')};color:{meta.color}">
                <Clock size={13} />
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[12.5px] font-medium text-ink">{p.label}</span>
                <span class="block truncate text-[10.5px] text-muted">{p.hint}</span>
              </span>
              <span class="shrink-0 text-[10.5px] font-medium tabular-nums text-muted group-hover:text-accent">+{formatDurationMin(p.minutes)}</span>
            </button>
          {/each}
        </div>
      </section>

      <!-- Breakdown -->
      {#if kindBreakdown.length > 0}
        <section class="card p-4">
          <h3 class="text-[13px] font-semibold text-ink">Where the time goes</h3>
          <div class="mt-3 space-y-2.5">
            {#each kindBreakdown as k (k.value)}
              <div>
                <div class="flex items-center justify-between gap-2 text-[11.5px]">
                  <span class="flex items-center gap-1.5 font-medium text-ink2">
                    <span class="h-2 w-2 rounded-full" style="background:{k.color}"></span> {k.label}
                  </span>
                  <span class="tabular-nums text-muted">{formatDurationMin(k.mins)}</span>
                </div>
                <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-surface2">
                  <div class="h-full rounded-full" style="width:{Math.max(4, Math.round((k.mins / 1440) * 100))}%;background:{k.color}"></div>
                </div>
              </div>
            {/each}
          </div>
        </section>
      {/if}
    </aside>
  </div>
</div>

{#if modal}
  <PlannerBlockModal
    date={date}
    block={modal.block}
    defaults={modal.defaults}
    tasks={tasks}
    onclose={closeModal}
    onsaved={onSaved}
  />
{/if}
