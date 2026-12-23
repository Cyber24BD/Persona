<script lang="ts">
  import { onMount } from "svelte";
  import EmptyState from "./EmptyState.svelte";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import type {
    ProjectTimeline as ProjectTimelineData,
    TimelineTask,
    TimelineWarning,
  } from "../../../bindings/persona/internal/modules/todos/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { addDays, dayDiff, formatDay, parseISODate, todayISO } from "../tasks";
  import { toneTiles } from "../nav";
  import { CalendarDays, RefreshCw, TriangleAlert, Zap, Lock, Check } from "lucide-svelte";

  let { projectId, onopenTask }: { projectId: number; onopenTask?: (id: number) => void } = $props();

  const BASE_LEFT_W = 176;
  const COMPACT_LEFT_W = 132;
  const PAD_DAYS = 2;
  const ROW_H = 46;
  const MAX_DAYS = 1830;
  const WARNINGS_PAGE = 15;
  const ROWS_PAGE = 200;

  let tl = $state<ProjectTimelineData | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let zoom = $state<"day" | "week">("day");
  let scrollEl = $state<HTMLDivElement | undefined>();
  let compactLayout = $state(false);
  let warningLimit = $state(WARNINGS_PAGE);
  let rowLimit = $state(ROWS_PAGE);
  let loadSeq = 0;
  let reloadTimer: ReturnType<typeof setTimeout> | undefined;
  let destroyed = false;

  const leftW = $derived(compactLayout ? COMPACT_LEFT_W : BASE_LEFT_W);

  async function load(silent = false) {
    const seq = ++loadSeq;
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const data = await TodosService.GetProjectTimeline(projectId, todayISO());
      if (destroyed || seq !== loadSeq) return;
      tl = data;
      if (data?.warnings && data.warnings.length <= warningLimit) warningLimit = WARNINGS_PAGE;
    } catch (e) {
      if (destroyed || seq !== loadSeq) return;
      error = errorMessage(e);
      if (!silent) tl = null;
    } finally {
      if (!destroyed && seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  function scheduleReload() {
    if (reloadTimer) clearTimeout(reloadTimer);
    reloadTimer = setTimeout(() => {
      reloadTimer = undefined;
      void load(true);
    }, 150);
  }

  onMount(() => {
    const mq = typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia("(max-width: 479px)")
      : null;
    const onMedia = () => {
      compactLayout = !!mq?.matches;
    };
    onMedia();
    if (mq && typeof mq.addEventListener === "function") mq.addEventListener("change", onMedia);
    void load();
    const off = onChanged((e) => {
      if (e.module === "todos" || e.module === "projects") scheduleReload();
    });
    return () => {
      destroyed = true;
      loadSeq++;
      off();
      if (reloadTimer) clearTimeout(reloadTimer);
      if (mq && typeof mq.removeEventListener === "function") mq.removeEventListener("change", onMedia);
    };
  });

  const today = $derived(tl?.today || todayISO());
  const rangeStart = $derived(tl?.rangeStart || today);
  const rangeEnd = $derived(tl?.rangeEnd || today);
  const chartStart = $derived(addDays(rangeStart, -PAD_DAYS));
  const chartEnd = $derived(addDays(rangeEnd, PAD_DAYS));
  const rawTotalDays = $derived(Math.max(1, dayDiff(chartEnd, chartStart) + 1));
  const totalDays = $derived(Math.min(MAX_DAYS, rawTotalDays));
  const clippedRange = $derived(rawTotalDays > MAX_DAYS);
  // Day zoom needs a column per day; very long ranges fall back to week columns.
  const effectiveZoom = $derived<"day" | "week">(zoom === "day" && totalDays <= 366 ? "day" : "week");
  const dayPx = $derived(effectiveZoom === "day" ? 34 : 12);
  const weekCols = $derived(effectiveZoom === "week" ? Math.ceil(totalDays / 7) : 0);
  const chartWidth = $derived(effectiveZoom === "week" ? weekCols * 7 * dayPx : totalDays * dayPx);
  const warnings = $derived<TimelineWarning[]>(tl?.warnings ?? []);
  const visibleWarnings = $derived(warnings.slice(0, warningLimit));
  const remainingWarnings = $derived(Math.max(0, warnings.length - visibleWarnings.length));
  const errorCount = $derived(warnings.filter((w) => w.severity === "error").length);
  const warnCount = $derived(warnings.filter((w) => w.severity !== "error").length);
  const noDatedTasks = $derived((tl?.tasks ?? []).length > 0 && (tl?.tasks ?? []).every((t) => !t.startDate && !t.dueDate));
  const rangeWithYear = $derived(rangeStart.slice(0, 4) !== today.slice(0, 4) || rangeEnd.slice(0, 4) !== today.slice(0, 4));

  const columns = $derived.by(() => {
    const out: { key: string; label: string; sub: string; todayCol: boolean }[] = [];
    if (!tl) return out;
    if (effectiveZoom === "day") {
      const n = Math.min(totalDays, 366);
      for (let i = 0; i < n; i++) {
        const d = addDays(chartStart, i);
        const dt = parseISODate(d);
        out.push({
          key: d,
          label: String(dt.getDate()),
          sub: dt.toLocaleDateString(undefined, { weekday: "short" }).slice(0, 2),
          todayCol: d === today,
        });
      }
    } else {
      const n = Math.min(weekCols, 400);
      for (let i = 0; i < n; i++) {
        const d = addDays(chartStart, i * 7);
        const dt = parseISODate(d);
        out.push({
          key: d,
          label: formatDay(d),
          sub: `${dt.getMonth() + 1}/${dt.getDate()}`,
          todayCol: today >= d && today < addDays(d, 7),
        });
      }
    }
    return out;
  });

  interface RowLayout {
    task: TimelineTask;
    index: number;
    displayStart: string;
    displayEnd: string;
    left: number;
    width: number;
    fallback: boolean;
  }

  const rows = $derived.by<RowLayout[]>(() => {
    if (!tl) return [];
    return (tl.tasks ?? []).map((task, index) => {
      const start = task.startDate || task.projectedStart || today;
      let end = task.dueDate || task.projectedEnd || start;
      if (end < start) end = start;
      const rawLeft = dayDiff(start, chartStart);
      const rawRight = dayDiff(end, chartStart) + 1;
      const leftDays = Math.max(0, Math.min(totalDays - 1, rawLeft));
      const rightDays = Math.max(leftDays + 1, Math.min(totalDays, rawRight));
      return {
        task,
        index,
        displayStart: start,
        displayEnd: end,
        left: leftDays * dayPx,
        width: Math.max(16, (rightDays - leftDays) * dayPx),
        fallback: !task.startDate || !task.dueDate,
      };
    });
  });

  const visibleRows = $derived(rows.slice(0, rowLimit));
  const hiddenRows = $derived(Math.max(0, rows.length - visibleRows.length));

  interface ArrowLayout {
    key: number;
    path: string;
    critical: boolean;
    violation: boolean;
  }

  const arrows = $derived.by<ArrowLayout[]>(() => {
    if (!tl) return [];
    const byId = new Map<number, RowLayout>();
    for (const row of visibleRows) byId.set(row.task.id, row);
    const out: ArrowLayout[] = [];
    for (const dep of tl.dependencies ?? []) {
      const blocker = byId.get(dep.dependsOnTaskId);
      const dependent = byId.get(dep.taskId);
      if (!blocker || !dependent) continue;
      if (out.length >= 250) break;
      const x1 = blocker.left + blocker.width;
      const y1 = blocker.index * ROW_H + ROW_H / 2;
      const x2 = dependent.left;
      const y2 = dependent.index * ROW_H + ROW_H / 2;
      const ax = Math.max(2, x2 - 2);
      const bend = ax > x1 + 8 ? x1 + Math.min(18, (ax - x1) / 2) : x1 + 6;
      const violation =
        dependent.task.status === "open" &&
        blocker.task.status === "open" &&
        ((dependent.task.startDate !== "" && blocker.task.dueDate !== "" && dependent.task.startDate < blocker.task.dueDate) ||
          (dependent.task.dueDate !== "" && blocker.task.dueDate !== "" && dependent.task.dueDate < blocker.task.dueDate));
      out.push({
        key: dep.id,
        path: `M ${x1} ${y1} L ${bend} ${y1} L ${bend} ${y2} L ${ax} ${y2}`,
        critical: blocker.task.critical && dependent.task.critical,
        violation,
      });
    }
    return out;
  });

  const todayOffset = $derived(dayDiff(today, chartStart) * dayPx + dayPx / 2);
  const todayInRange = $derived(dayDiff(today, chartStart) >= 0 && dayDiff(today, chartStart) < totalDays);
  const bodyHeight = $derived(visibleRows.length * ROW_H);

  function scrollToToday() {
    const el = scrollEl;
    if (!el) return;
    const target = Math.max(0, todayOffset - (el.clientWidth - leftW) / 2);
    el.scrollTo({ left: target, behavior: "smooth" });
  }

  function barClass(task: TimelineTask): string {
    if (task.status === "done" || task.status === "canceled") return "border border-line bg-surface2 text-muted";
    if (task.critical) return "border border-accent bg-accent text-white shadow-sm";
    if (task.overdue) return "border border-bad/50 bg-badsoft text-bad";
    if (task.blocked) return "border border-warn/50 bg-warnsoft text-warn";
    if (task.projectedLate) return "border border-warn/60 bg-warnsoft text-ink2";
    return "border border-accent/30 bg-accentsoft text-ink2";
  }

  function barTitle(row: RowLayout): string {
    const t = row.task;
    const parts: string[] = [t.title];
    parts.push(`${row.displayStart} → ${row.displayEnd} (${t.durationDays}d)`);
    if (t.startDate !== row.displayStart || t.dueDate !== row.displayEnd) parts.push(`Projected ${t.projectedStart} → ${t.projectedEnd}`);
    if (t.dueDate) parts.push(`Slack ${t.slackDays}d`);
    if (t.critical) parts.push("Critical path");
    if (t.blocked) parts.push("Blocked by unfinished tasks");
    if (t.overdue) parts.push("Overdue");
    if (t.projectedLate) parts.push("Projected late");
    if (t.missingDates) parts.push("Missing dates (projected fallback)");
    return parts.join(" · ");
  }

  function warningLabel(kind: string): string {
    switch (kind) {
      case "dependency_violation":
        return "Dependency clash";
      case "projected_late":
        return "Projected late";
      case "overdue":
        return "Overdue";
      case "missing_dates":
        return "Missing dates";
      case "cycle":
        return "Cycle";
      case "project_late":
        return "Project late";
      default:
        return kind;
    }
  }

  function warningClass(w: TimelineWarning): string {
    return w.severity === "error" ? "chip-bad" : "chip-warn";
  }
</script>

{#if loading && !tl}
  <div class="space-y-4">
    <div class="h-10 w-full animate-pulse rounded-lg bg-surface2"></div>
    <div class="h-64 w-full animate-pulse rounded-[10px] bg-surface2"></div>
  </div>
{:else if error && !tl}
  <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
    <p class="text-[13px] text-ink">Could not load the timeline: {error}</p>
    <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
  </section>
{:else if tl && (tl.tasks ?? []).length === 0}
  <section class="card">
    <EmptyState
      icon={CalendarDays}
      title="No tasks to plot"
      hint="Add tasks on the Board or List tab, then give them start and due dates in a task's details. Dependencies and the critical path appear here automatically."
      tone={toneTiles.accent}
    >
      {#snippet action()}
        <button class="btn-secondary btn-sm" onclick={() => void load(true)} disabled={refreshing}>
          <RefreshCw size={13} class={refreshing ? "animate-spin" : ""} /> Refresh
        </button>
      {/snippet}
    </EmptyState>
  </section>
{:else if tl}
  <!-- Header controls -->
  <div class="mb-3 flex flex-wrap items-center gap-2">
    <div class="flex flex-wrap items-center gap-1.5 text-[12px] text-muted">
      <CalendarDays size={14} />
      <span class="num font-medium text-ink2">{formatDay(rangeStart, rangeWithYear)} – {formatDay(rangeEnd, rangeWithYear)}</span>
      {#if tl.projectDueDate}
        <span class="chip-neutral">Due {formatDay(tl.projectDueDate, tl.projectDueDate.slice(0, 4) !== today.slice(0, 4))}</span>
      {/if}
      {#if tl.projectStartDate}
        <span class="chip-neutral">Start {formatDay(tl.projectStartDate, tl.projectStartDate.slice(0, 4) !== today.slice(0, 4))}</span>
      {/if}
    </div>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      <div class="inline-flex items-center rounded-lg border border-line bg-surface p-0.5" role="group" aria-label="Timeline zoom">
        <button
          type="button"
          class="inline-flex min-h-8 items-center rounded-md px-2.5 text-[12px] font-medium transition {effectiveZoom === 'day' ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
          aria-pressed={effectiveZoom === "day"}
          disabled={totalDays > 366}
          title={totalDays > 366 ? "Range is too long for day columns" : "Day columns"}
          onclick={() => (zoom = "day")}
        >
          Day
        </button>
        <button
          type="button"
          class="inline-flex min-h-8 items-center rounded-md px-2.5 text-[12px] font-medium transition {effectiveZoom === 'week' ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
          aria-pressed={effectiveZoom === "week"}
          onclick={() => (zoom = "week")}
        >
          Week
        </button>
      </div>
      <button type="button" class="btn-ghost !h-8" onclick={scrollToToday} title="Scroll to today">
        Today
      </button>
      <button type="button" class="btn-secondary !h-8 !px-2" onclick={() => void load(true)} disabled={refreshing} title="Refresh timeline" aria-label="Refresh timeline">
        <RefreshCw size={14} class={refreshing ? "animate-spin" : ""} />
      </button>
    </div>
  </div>

  <!-- Summary chips -->
  <div class="mb-4 flex flex-wrap items-center gap-1.5">
    <span class="chip-accent"><Zap size={11} /> Critical path · {tl.criticalDays}d</span>
    {#if tl.projectedEndDate}
      <span class={tl.projectLate ? "chip-bad" : "chip-ok"}>Projected end {formatDay(tl.projectedEndDate, tl.projectedEndDate.slice(0, 4) !== today.slice(0, 4))}</span>
    {/if}
    {#if warnings.length > 0}
      <span class={errorCount > 0 ? "chip-bad" : "chip-warn"}><TriangleAlert size={11} /> {warnings.length} warning{warnings.length === 1 ? "" : "s"}{errorCount > 0 ? ` · ${errorCount} critical` : ""}</span>
      {#if warnCount > 0}<span class="chip-warn">{warnCount} at risk</span>{/if}
    {:else}
      <span class="chip-ok"><Check size={11} /> No scheduling conflicts</span>
    {/if}
    {#if tl.dependencies && tl.dependencies.length > 0}
      <span class="chip-neutral">{tl.dependencies.length} dependenc{tl.dependencies.length === 1 ? "y" : "ies"}</span>
    {/if}
  </div>

  {#if error && tl}
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-xs text-bad" role="alert">
      <span class="min-w-0 break-words">Could not refresh the timeline: {error}</span>
      <button type="button" class="btn-secondary !h-8 !px-2.5 shrink-0 !text-[11px]" onclick={() => void load(true)}>Try again</button>
    </div>
  {/if}
  {#if noDatedTasks}
    <p class="mb-3 rounded-lg border border-warn/30 bg-warnsoft px-3 py-2 text-[12px] leading-relaxed text-warn">
      No tasks have start or due dates yet. Bars fall back to the projected schedule starting {formatDay(today)} — open a task to set its dates.
    </p>
  {/if}
  {#if tl.projectLate && tl.projectedEndDate}
    <p class="mb-3 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] leading-relaxed text-bad">
      Projected end {formatDay(tl.projectedEndDate, true)} is after the project due date {formatDay(tl.projectDueDate, true)}.
    </p>
  {/if}
  {#if clippedRange}
    <p class="mb-3 rounded-lg border border-line bg-surface2/60 px-3 py-2 text-[11px] text-muted">
      This timeline spans more than {Math.round(MAX_DAYS / 365)} years; tasks outside the visible range are pinned to the nearest edge.
    </p>
  {/if}

  {#if warnings.length > 0}
    <section class="card mb-4 overflow-hidden">
      <div class="flex items-center gap-2 border-b border-line px-3 py-2">
        <TriangleAlert size={13} class={errorCount > 0 ? "text-bad" : "text-warn"} />
        <h3 class="text-[12px] font-semibold tracking-[-0.01em] text-ink2">Warnings</h3>
        <span class="chip-neutral num">{warnings.length}</span>
      </div>
      <ul class="max-h-[168px] divide-y divide-line overflow-y-auto">
        {#each visibleWarnings as w, i (w.kind + "-" + w.taskId + "-" + i)}
          <li>
            <button
              type="button"
              class="flex w-full flex-wrap items-start gap-x-2 gap-y-1 px-3 py-2 text-left transition hover:bg-surface2/50 disabled:cursor-default disabled:hover:bg-transparent"
              disabled={w.taskId <= 0 || !onopenTask}
              onclick={() => w.taskId > 0 && onopenTask?.(w.taskId)}
            >
              <span class={warningClass(w)}>{warningLabel(w.kind)}</span>
              <span class="min-w-0 flex-1 break-words text-[12px] leading-snug text-ink2">{w.message}</span>
            </button>
          </li>
        {/each}
      </ul>
      {#if warnings.length > WARNINGS_PAGE}
        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line px-3 py-2 text-[11px] text-muted">
          <span>Showing {visibleWarnings.length} of {warnings.length} warnings</span>
          <div class="flex items-center gap-1.5">
            {#if remainingWarnings > 0}
              <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => (warningLimit += WARNINGS_PAGE)}>
                Show {Math.min(WARNINGS_PAGE, remainingWarnings)} more
              </button>
            {/if}
            {#if warningLimit > WARNINGS_PAGE}
              <button type="button" class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => (warningLimit = WARNINGS_PAGE)}>Show fewer</button>
            {/if}
          </div>
        </div>
      {/if}
    </section>
  {/if}

  <!-- Chart -->
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-b border-line px-3 py-2 text-[11px] text-muted">
      <span class="inline-flex items-center gap-1"><span class="inline-block h-2.5 w-4 rounded-sm border border-accent bg-accent"></span> Critical path</span>
      <span class="inline-flex items-center gap-1"><span class="inline-block h-2.5 w-4 rounded-sm border border-bad/50 bg-badsoft"></span> Overdue</span>
      <span class="inline-flex items-center gap-1"><span class="inline-block h-2.5 w-4 rounded-sm border border-warn/50 bg-warnsoft"></span> Blocked</span>
      <span class="inline-flex items-center gap-1"><span class="inline-block h-2.5 w-4 rounded-sm border border-line bg-surface2"></span> Done / canceled</span>
      <span class="inline-flex items-center gap-1"><span class="inline-block h-2.5 w-0.5 bg-accent"></span> Today</span>
      <span class="ml-auto hidden sm:inline">Click a bar or task to open it.</span>
    </div>

    <div class="overflow-x-auto overscroll-x-contain [-webkit-overflow-scrolling:touch]" bind:this={scrollEl}>
      <div class="relative flex" style="width:{leftW + chartWidth}px">
        <!-- Sticky task column -->
        <div class="sticky left-0 z-20 shrink-0 border-r border-line bg-surface" style="width:{leftW}px">
          <div class="flex h-9 items-center border-b border-line px-2.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">
            Task
          </div>
          {#each visibleRows as row (row.task.id)}
            <button
              type="button"
              class="flex w-full flex-col justify-center gap-0.5 border-b border-line/60 px-2.5 text-left transition hover:bg-surface2/60 focus:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
              style="height:{ROW_H}px"
              title={barTitle(row)}
              onclick={() => onopenTask?.(row.task.id)}
            >
              <span class="flex min-w-0 items-center gap-1.5">
                {#if row.task.status === "done"}
                  <Check size={11} class="shrink-0 text-ok" />
                {:else if row.task.status === "canceled"}
                  <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-muted"></span>
                {:else if row.task.critical}
                  <Zap size={11} class="shrink-0 text-accent" />
                {:else if row.task.overdue}
                  <TriangleAlert size={11} class="shrink-0 text-bad" />
                {:else if row.task.blocked}
                  <Lock size={11} class="shrink-0 text-warn" />
                {/if}
                <span class="truncate text-[12px] font-medium {row.task.status === 'done' || row.task.status === 'canceled' ? 'text-muted line-through' : 'text-ink'}">{row.task.title}</span>
              </span>
              <span class="flex items-center gap-1 truncate text-[10px] tabular-nums text-muted">
                <span class="truncate">{row.displayStart === row.displayEnd ? formatDay(row.displayStart, row.displayStart.slice(0, 4) !== today.slice(0, 4)) : `${formatDay(row.displayStart, row.displayStart.slice(0, 4) !== today.slice(0, 4))} – ${formatDay(row.displayEnd, row.displayEnd.slice(0, 4) !== today.slice(0, 4))}`}</span>
                {#if row.task.dueDate && row.task.slackDays < 0}
                  <span class="shrink-0 text-bad">· {row.task.slackDays}d</span>
                {/if}
                {#if row.task.blocked && row.task.status === "open"}
                  <Lock size={9} class="shrink-0 text-warn" />
                {/if}
              </span>
            </button>
          {/each}
        </div>

        <!-- Timeline grid -->
        <div class="relative shrink-0" style="width:{chartWidth}px">
          <!-- Column headers -->
          <div class="flex h-9 border-b border-line">
            {#each columns as col (col.key)}
              <div
                class="flex h-full shrink-0 flex-col items-center justify-center border-r border-line/60 text-[10px] leading-tight {col.todayCol ? 'bg-accentsoft font-semibold text-accent' : 'text-muted'}"
                style="width:{effectiveZoom === 'day' ? dayPx : 7 * dayPx}px"
              >
                <span>{col.label}</span>
                <span>{col.sub}</span>
              </div>
            {/each}
          </div>

          <!-- Rows, lines, arrows and bars -->
          <div class="relative" style="height:{bodyHeight}px">
            <div class="pointer-events-none absolute inset-0 flex flex-col">
              {#each visibleRows as row (row.task.id)}
                <div class="border-b border-line/60 {row.index % 2 === 1 ? 'bg-surface2/25' : ''}" style="height:{ROW_H}px"></div>
              {/each}
            </div>

            {#if todayInRange}
              <div class="pointer-events-none absolute inset-y-0 z-10 w-px bg-accent/70" style="left:{todayOffset}px"></div>
              <span class="pointer-events-none absolute top-0.5 z-10 -translate-x-1/2 rounded bg-accent px-1.5 py-0.5 text-[9px] font-semibold leading-none text-white" style="left:{todayOffset}px">Today</span>
            {/if}

            <svg class="pointer-events-none absolute left-0 top-0 z-10 overflow-visible" width={chartWidth} height={bodyHeight} aria-hidden="true">
              <defs>
                <marker id="tl-arrow-muted" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                  <path d="M 0 1 L 7 4 L 0 7 z" fill="var(--color-muted)" />
                </marker>
                <marker id="tl-arrow-accent" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                  <path d="M 0 1 L 7 4 L 0 7 z" fill="var(--color-accent)" />
                </marker>
                <marker id="tl-arrow-bad" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                  <path d="M 0 1 L 7 4 L 0 7 z" fill="var(--color-bad)" />
                </marker>
              </defs>
              {#each arrows as a (a.key)}
                <path
                  d={a.path}
                  fill="none"
                  stroke-width="1.5"
                  stroke-dasharray={a.violation ? "3 2" : undefined}
                  marker-end={`url(#${a.violation ? "tl-arrow-bad" : a.critical ? "tl-arrow-accent" : "tl-arrow-muted"})`}
                  class={a.violation ? "stroke-bad" : a.critical ? "stroke-accent" : "stroke-muted"}
                  opacity="0.8"
                />
              {/each}
            </svg>

            <div class="absolute inset-0 z-20">
              {#each visibleRows as row (row.task.id)}
                <button
                  type="button"
                  class="absolute flex items-center gap-1 overflow-hidden rounded-md px-1.5 text-left text-[11px] font-medium transition hover:brightness-95 focus:outline-none focus:ring-2 focus:ring-accent/40 {barClass(row.task)} {row.fallback ? 'border-dashed' : ''}"
                  style="left:{row.left}px;width:{row.width}px;top:{row.index * ROW_H + 10}px;height:26px"
                  title={barTitle(row)}
                  aria-label={`${row.task.title} (${row.displayStart} to ${row.displayEnd})`}
                  onclick={() => onopenTask?.(row.task.id)}
                >
                  {#if row.task.critical && row.task.status !== "done" && row.task.status !== "canceled"}
                    <Zap size={10} class="shrink-0" />
                  {:else if row.task.blocked && row.task.status === "open" && !row.task.overdue}
                    <Lock size={10} class="shrink-0" />
                  {:else if row.task.overdue}
                    <TriangleAlert size={10} class="shrink-0" />
                  {:else if row.task.status === "done"}
                    <Check size={10} class="shrink-0" />
                  {/if}
                  <span class="truncate">{row.task.title}</span>
                </button>
              {/each}
            </div>
          </div>
        </div>
      </div>
    </div>
    {#if hiddenRows > 0 || rowLimit > ROWS_PAGE}
      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line px-3 py-2 text-[11px] text-muted">
        <span>Showing {visibleRows.length} of {rows.length} tasks</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#if hiddenRows > 0}
            <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => (rowLimit += ROWS_PAGE)}>
              Show {Math.min(ROWS_PAGE, hiddenRows)} more tasks
            </button>
          {/if}
          {#if rowLimit > ROWS_PAGE}
            <button type="button" class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => (rowLimit = ROWS_PAGE)}>Show fewer</button>
          {/if}
        </div>
      </div>
    {/if}
    <div class="border-t border-line px-3 py-2 text-[11px] text-muted sm:hidden">
      Swipe sideways to see the full timeline. Tap a task or bar to open it.
    </div>
  </section>
{/if}
