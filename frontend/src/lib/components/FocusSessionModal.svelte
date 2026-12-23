<script lang="ts">
  import Modal from "./Modal.svelte";
  import type { FocusSession } from "../../../bindings/persona/internal/modules/focus/models";
  import {
    focusSecondsToMinutes,
    formatSessionDayTime,
    formatFocusMinutes,
    sessionTitle,
    stateChip,
    stateLabel,
  } from "../focus";
  import { Check, CircleAlert, Clock, Flame, Link2, Timer } from "lucide-svelte";

  let {
    session,
    onclose,
  }: {
    session: FocusSession;
    onclose: () => void;
  } = $props();

  const minutes = $derived(focusSecondsToMinutes(session.focusSeconds));
</script>

<Modal title={sessionTitle(session)} subtitle="Focus session details" onclose={onclose} wide>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-1.5">
      <span class="chip {stateChip(session.state)}">{stateLabel(session.state)}</span>
      <span class="chip-neutral"><Timer size={11} /> {session.plannedMin} min planned</span>
      {#if session.breakMin > 0}
        <span class="chip-neutral"><Clock size={11} /> {session.breakMin} min break</span>
      {/if}
      {#if session.habitId > 0}
        <span class="chip-neutral"><Flame size={11} /> Habit #{session.habitId}</span>
      {/if}
    </div>

    <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
      <div class="min-w-0 rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Focused</div>
        <div class="num mt-0.5 break-words text-[16px] font-semibold text-ink">{minutes} min</div>
        <div class="break-words text-[10px] text-muted">{formatFocusMinutes(minutes)} · {session.focusSeconds}s</div>
      </div>
      <div class="min-w-0 rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Started</div>
        <div class="mt-0.5 break-words text-[12px] font-medium text-ink">{formatSessionDayTime(session.createdAt) || "—"}</div>
        <div class="text-[10px] text-muted">session start</div>
      </div>
      <div class="min-w-0 rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Ended</div>
        <div class="mt-0.5 break-words text-[12px] font-medium text-ink">{formatSessionDayTime(session.endedAt) || "—"}</div>
        {#if session.state === "running"}
          <div class="text-[10px] text-muted">still running</div>
        {:else if session.state === "paused"}
          <div class="text-[10px] text-muted">paused {formatSessionDayTime(session.pausedAt)}</div>
        {:else}
          <div class="text-[10px] text-muted">finished</div>
        {/if}
      </div>
      <div class="min-w-0 rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Break</div>
        <div class="mt-0.5 break-words text-[12px] font-medium text-ink">{session.breakDueAt ? formatSessionDayTime(session.breakDueAt) : "None"}</div>
        <div class="break-words text-[10px] text-muted">{session.breakFiredAt ? "break ended" : session.breakDueAt ? "break pending" : "no break scheduled"}</div>
      </div>
    </div>

    <div class="space-y-2">
      <div class="flex items-start gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2 text-[12px]">
        {#if session.timeEntryId > 0}
          <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-oksoft text-ok"><Check size={12} /></span>
          <div class="min-w-0">
            <div class="font-medium text-ink">Business time entry logged</div>
            <div class="text-[11px] text-muted">Time entry #{session.timeEntryId} · {minutes} min</div>
          </div>
        {:else if session.timeLogError}
          <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-badsoft text-bad"><CircleAlert size={12} /></span>
          <div class="min-w-0">
            <div class="font-medium text-bad">Time entry not logged</div>
            <div class="break-words text-[11px] text-muted">{session.timeLogError}</div>
          </div>
        {:else}
          <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted"><Clock size={12} /></span>
          <div class="min-w-0">
            <div class="font-medium text-ink2">No time entry</div>
            <div class="text-[11px] text-muted">
              {session.state === "completed" ? "Sessions under one minute, cancelled sessions and sessions without auto-logging have no time entry." : "Time is logged when the session completes."}
            </div>
          </div>
        {/if}
      </div>

      {#if session.habitId > 0}
        <div class="flex items-start gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2 text-[12px]">
          {#if session.habitLogged}
            <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-oksoft text-ok"><Flame size={12} /></span>
            <div class="min-w-0">
              <div class="font-medium text-ink">Habit #{session.habitId} checked in</div>
              <div class="text-[11px] text-muted">Check-in recorded automatically on completion</div>
            </div>
          {:else if session.habitLogError}
            <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-warnsoft text-warn"><CircleAlert size={12} /></span>
            <div class="min-w-0">
              <div class="font-medium text-warn">Habit #{session.habitId} not checked in</div>
              <div class="break-words text-[11px] text-muted">{session.habitLogError}</div>
            </div>
          {:else}
            <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted"><Flame size={12} /></span>
            <div class="min-w-0">
              <div class="font-medium text-ink2">Habit #{session.habitId}</div>
              <div class="text-[11px] text-muted">Checked in when the session completes</div>
            </div>
          {/if}
        </div>
      {/if}
    </div>

    {#if session.taskId > 0 || session.projectId > 0 || session.plannerBlockId > 0}
      <div class="flex flex-wrap items-center gap-1.5 border-t border-line pt-3 text-[11px] text-muted">
        <Link2 size={12} />
        {#if session.taskId > 0}<span class="chip-neutral">Task #{session.taskId}</span>{/if}
        {#if session.projectId > 0}<span class="chip-neutral">Project #{session.projectId}</span>{/if}
        {#if session.plannerBlockId > 0}<span class="chip-neutral">Planner block #{session.plannerBlockId}</span>{/if}
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <div class="text-[10.5px] text-muted">Session #{session.id} · created {formatSessionDayTime(session.createdAt) || "—"}</div>
    <button class="btn-secondary" onclick={onclose}>Close</button>
  {/snippet}
</Modal>
