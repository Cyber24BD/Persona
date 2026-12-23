<script lang="ts">
  import { onMount } from "svelte";
  import ProgressRing from "./ProgressRing.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { app } from "../stores/app.svelte";
  import { focus } from "../stores/focus.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    emptySessionInput,
    focusSecondsToMinutes,
    formatClock,
    formatFocusMinutes,
    sessionElapsed,
    sessionProgress,
    sessionRemaining,
    sessionTitle,
    stateChip,
    stateLabel,
  } from "../focus";
  import { Timer, Pause, Play, Check, ArrowUpRight, Loader2 } from "lucide-svelte";

  let { compact = false }: { compact?: boolean } = $props();

  onMount(() => {
    const off = focus.attach();
    return off;
  });

  const active = $derived(focus.active);
  const nowMs = $derived(focus.tick);
  const elapsed = $derived(sessionElapsed(active, nowMs));
  const remaining = $derived(sessionRemaining(active, nowMs));
  const pct = $derived(sessionProgress(active, nowMs));
  const summary = $derived(focus.today);

  let busy = $state(false);
  let quickBusy = $state(false);
  let error = $state("");
  let cancelTarget = $state<{ id: number; title: string } | null>(null);

  async function quickStart() {
    if (quickBusy || focus.active) return;
    quickBusy = true;
    error = "";
    try {
      const planned = focus.settings.plannedMin || 25;
      // plannedMin/breakMin 0 let the backend apply saved focus settings.
      await focus.start(emptySessionInput({ label: "Focus session" }));
      toasts.success(`Focus started — ${planned} min`);
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    } finally {
      quickBusy = false;
    }
  }

  async function togglePause() {
    const a = active;
    if (!a || busy) return;
    busy = true;
    error = "";
    try {
      if (a.state === "running") await focus.pause(a.id);
      else await focus.resume(a.id);
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    } finally {
      busy = false;
    }
  }

  async function finish() {
    const a = active;
    if (!a || busy) return;
    busy = true;
    error = "";
    try {
      const done = await focus.complete(a.id);
      toasts.success(`Focus complete — ${focusSecondsToMinutes(done.focusSeconds)} min`);
      if (done.timeLogError) toasts.error(`Time entry not logged: ${done.timeLogError}`);
      if (done.habitLogError) toasts.error(`Habit not checked in: ${done.habitLogError}`);
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    } finally {
      busy = false;
    }
  }

  async function confirmCancel() {
    const target = cancelTarget;
    if (!target || busy) return;
    busy = true;
    error = "";
    try {
      await focus.cancel(target.id);
      toasts.info("Focus session cancelled");
      cancelTarget = null;
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    } finally {
      busy = false;
    }
  }
</script>

<section class="card {compact ? 'p-3.5' : 'p-4'}">
  <div class="flex items-center justify-between gap-2">
    <div class="flex min-w-0 items-center gap-2">
      <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-violetsoft text-violet"><Timer size={14} /></span>
      <h2 class="truncate text-sm font-semibold tracking-[-0.01em]">Focus</h2>
      {#if active}
        <span class="chip {stateChip(active.state)} !px-1.5 !py-0 !text-[10px]">{stateLabel(active.state)}</span>
      {/if}
    </div>
    <button class="btn-ghost shrink-0 whitespace-nowrap !h-7 !px-2 !text-[11px]" onclick={() => app.navigate("focus")}>
      Open Focus <ArrowUpRight size={12} />
    </button>
  </div>

  {#if active}
    <div class="mt-3 flex items-center gap-3 {compact ? '' : 'sm:gap-4'}">
      <ProgressRing
        value={pct}
        size={compact ? 68 : 88}
        stroke={6}
        color="#6d3fc0"
        label={formatClock(remaining)}
        sublabel={active.state === "paused" ? "paused" : "left"}
      />
      <div class="min-w-0 flex-1">
        <div class="truncate text-[13px] font-semibold text-ink" title={sessionTitle(active)}>{sessionTitle(active)}</div>
        <div class="mt-0.5 break-words text-[11px] text-muted">
          {formatClock(elapsed)} of {active.plannedMin} min{#if active.breakMin > 0} · {active.breakMin} min break{/if}
        </div>
        <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
          <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={togglePause} disabled={busy}>
            {#if busy}<Loader2 size={12} class="animate-spin" />{:else if active.state === "running"}<Pause size={12} />{:else}<Play size={12} />{/if}
            {active.state === "running" ? "Pause" : "Resume"}
          </button>
          <button class="btn-accent !h-8 !px-2.5 !text-xs" onclick={finish} disabled={busy}>
            <Check size={12} /> Finish
          </button>
          <button
            class="btn-ghost !h-8 !px-2 !text-[11px] hover:!bg-badsoft hover:!text-bad"
            onclick={() => (cancelTarget = { id: active.id, title: sessionTitle(active) })}
            disabled={busy}
          >
            Cancel
          </button>
        </div>
      </div>
    </div>
  {:else if compact}
    <div class="mt-2.5 flex flex-wrap items-center justify-between gap-2">
      <span class="min-w-0 text-[11.5px] text-muted">No active focus session</span>
      <button class="btn-accent !h-8 shrink-0 !px-2.5 !text-xs" onclick={quickStart} disabled={quickBusy}>
        {#if quickBusy}<Loader2 size={12} class="animate-spin" />{:else}<Play size={12} />{/if}
        Start {focus.settings.plannedMin || 25}m
      </button>
    </div>
  {:else}
    <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <div class="text-[13px] font-medium text-ink">Ready for deep work?</div>
        <div class="mt-0.5 text-[11.5px] text-muted">
          Start a {focus.settings.plannedMin || 25}-minute session or pick a task, planner block and habit on Focus.
        </div>
      </div>
      <div class="flex flex-wrap shrink-0 items-center gap-1.5">
        <button class="btn-secondary !h-9 !px-3 !text-xs" onclick={quickStart} disabled={quickBusy}>
          {#if quickBusy}<Loader2 size={13} class="animate-spin" />{:else}<Play size={13} />{/if}
          Start {focus.settings.plannedMin || 25}m
        </button>
        <button class="btn-accent !h-9 !px-3 !text-xs" onclick={() => app.navigate("focus")}>
          <Timer size={13} /> Open Focus
        </button>
      </div>
    </div>
  {/if}

  {#if error}
    <div class="mt-2.5 break-words rounded-lg border border-bad/25 bg-badsoft px-2.5 py-1.5 text-[11px] text-bad" role="alert">{error}</div>
  {/if}

  {#if summary && (summary.sessions > 0 || summary.focusMinutes > 0)}
    <div class="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line pt-2.5 text-[11px] text-muted">
      <span class="font-medium text-ink2">{formatFocusMinutes(summary.focusMinutes)} today</span>
      <span>{summary.completed} completed{#if summary.cancelled > 0} · {summary.cancelled} cancelled{/if}</span>
      {#if summary.currentStreakDays > 0}<span>{summary.currentStreakDays}-day streak</span>{/if}
      {#if summary.bestSessionMinutes > 0}<span>best {formatFocusMinutes(summary.bestSessionMinutes)}</span>{/if}
    </div>
  {/if}
</section>

{#if cancelTarget}
  <ConfirmDialog
    title="Cancel focus session"
    message={`Cancel "${cancelTarget.title}"? Focus time from this session will not be logged.`}
    confirmLabel="Cancel session"
    busy={busy}
    onclose={() => (cancelTarget = null)}
    onconfirm={confirmCancel}
  />
{/if}
