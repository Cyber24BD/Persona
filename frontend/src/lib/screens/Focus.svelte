<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import ProgressRing from "../components/ProgressRing.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import FocusStartModal from "../components/FocusStartModal.svelte";
  import FocusSessionModal from "../components/FocusSessionModal.svelte";
  import { focus } from "../stores/focus.svelte";
  import { onChanged } from "../api/events";
  import type { FocusSession, SessionInput } from "../../../bindings/persona/internal/modules/focus/models";
  import {
    focusSecondsToMinutes,
    formatClock,
    formatFocusMinutes,
    focusPresets,
    formatSessionClock,
    formatSessionDayTime,
    sessionElapsed,
    sessionProgress,
    sessionRemaining,
    sessionTitle,
    stateChip,
    stateLabel,
  } from "../focus";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { addDays, todayISO } from "../tasks";
  import {
    Timer,
    Play,
    Pause,
    Check,
    X,
    RefreshCw,
    Loader2,
    Flame,
    CalendarClock,
    Clock,
    History,
    Settings2,
    ListChecks,
    ChevronDown,
    CircleAlert,
    Info,
  } from "lucide-svelte";

  const active = $derived(focus.active);
  const nowMs = $derived(focus.tick);
  const elapsed = $derived(sessionElapsed(active, nowMs));
  const remaining = $derived(sessionRemaining(active, nowMs));
  const pct = $derived(sessionProgress(active, nowMs));
  const summary = $derived(focus.today);

  let startOpen = $state(false);
  let startContext = $state<Partial<SessionInput>>({});
  let selectedSession = $state<FocusSession | null>(null);
  let cancelConfirm = $state(false);
  let actionBusy = $state(false);
  let actionError = $state("");

  let history = $state<FocusSession[]>([]);
  let historyLoading = $state(true);
  let historyError = $state("");
  let stateFilter = $state("");
  let rangeFilter = $state("30d");
  let visibleCount = $state(8);
  let historyTimer: ReturnType<typeof setTimeout> | undefined;
  let historySeq = 0;

  let plannedSetting = $state(25);
  let breakSetting = $state(5);
  let settingsError = $state("");
  let savingSettings = $state(false);

  const visibleHistory = $derived(history.slice(0, visibleCount));
  const remainingHistory = $derived(Math.max(0, history.length - visibleHistory.length));
  const rangeLabel = $derived(rangeFilter === "7d" ? "last 7 days" : rangeFilter === "30d" ? "last 30 days" : "all time");

  $effect(() => {
    const p = focus.settings.plannedMin;
    if (p >= 5 && p <= 480) plannedSetting = p;
  });
  $effect(() => {
    const b = focus.settings.breakMin;
    if (b >= 0 && b <= 120) breakSetting = b;
  });

  onMount(() => {
    const offFocus = focus.attach();
    const offChanged = onChanged((e) => {
      if (e.module === "focus") scheduleHistoryReload();
    });
    void loadHistory();
    return () => {
      offFocus();
      offChanged();
      historySeq++;
      if (historyTimer) clearTimeout(historyTimer);
    };
  });

  function scheduleHistoryReload() {
    if (historyTimer) clearTimeout(historyTimer);
    historyTimer = setTimeout(() => {
      historyTimer = undefined;
      void loadHistory(true);
    }, 160);
  }

  async function loadHistory(silent = false) {
    const seq = ++historySeq;
    if (!silent) historyLoading = true;
    historyError = "";
    try {
      const today = todayISO();
      const from = rangeFilter === "7d" ? addDays(today, -6) : rangeFilter === "30d" ? addDays(today, -29) : "";
      const to = rangeFilter === "all" ? "" : today;
      const rows = (await focus.listSessions({ from, to, taskId: 0, projectId: 0, state: stateFilter, limit: 200 })) ?? [];
      if (seq !== historySeq) return;
      history = rows;
    } catch (e) {
      if (seq !== historySeq) return;
      historyError = errorMessage(e);
      if (!silent) history = [];
    } finally {
      if (seq === historySeq) historyLoading = false;
    }
  }

  function changeFilter() {
    visibleCount = 8;
    void loadHistory();
  }

  async function refreshAll() {
    await Promise.all([focus.refresh(), loadHistory(true)]);
  }

  function openStart(context: Partial<SessionInput> = {}) {
    startContext = context;
    startOpen = true;
  }

  async function togglePause() {
    const a = active;
    if (!a || actionBusy) return;
    actionBusy = true;
    actionError = "";
    try {
      if (a.state === "running") await focus.pause(a.id);
      else await focus.resume(a.id);
    } catch (e) {
      actionError = errorMessage(e);
      toasts.error(actionError);
    } finally {
      actionBusy = false;
    }
  }

  async function finish() {
    const a = active;
    if (!a || actionBusy) return;
    actionBusy = true;
    actionError = "";
    try {
      const done = await focus.complete(a.id);
      toasts.success(`Focus complete — ${focusSecondsToMinutes(done.focusSeconds)} min`);
      if (done.timeLogError) toasts.error(`Time entry not logged: ${done.timeLogError}`);
      if (done.habitLogError) toasts.error(`Habit not checked in: ${done.habitLogError}`);
      await loadHistory(true);
    } catch (e) {
      actionError = errorMessage(e);
      toasts.error(actionError);
    } finally {
      actionBusy = false;
    }
  }

  async function cancelActive() {
    const a = active;
    if (!a || actionBusy) return;
    actionBusy = true;
    actionError = "";
    try {
      await focus.cancel(a.id);
      toasts.info("Focus session cancelled");
      cancelConfirm = false;
      await loadHistory(true);
    } catch (e) {
      actionError = errorMessage(e);
      toasts.error(actionError);
    } finally {
      actionBusy = false;
    }
  }

  async function saveSettings(e?: Event) {
    e?.preventDefault();
    if (savingSettings) return;
    settingsError = "";
    const p = Math.round(Number(plannedSetting) || 0);
    const b = Math.round(Number(breakSetting) || 0);
    if (p < 5 || p > 480) {
      settingsError = "Planned minutes must be between 5 and 480.";
      return;
    }
    if (b < 0 || b > 120) {
      settingsError = "Break minutes must be between 0 and 120.";
      return;
    }
    savingSettings = true;
    try {
      await focus.saveSettings({ plannedMin: p, breakMin: b });
      toasts.success("Focus defaults saved");
    } catch (err) {
      settingsError = errorMessage(err);
      toasts.error(settingsError);
    } finally {
      savingSettings = false;
    }
  }

  function historyMinutes(s: FocusSession): number {
    return focusSecondsToMinutes(s.focusSeconds);
  }
</script>

<PageHeader
  eyebrow="Plan"
  title="Focus"
  subtitle="Pomodoro-style focus sessions with breaks, automatic Business time logging, optional habit check-ins and a session history."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void refreshAll()} disabled={focus.loading || historyLoading}>
      <RefreshCw size={15} class={focus.loading ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={() => openStart({})}>
      <Play size={15} /> Start focus
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-5">
  {#if focus.error}
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">
      <span>Could not load focus state: {focus.error}</span>
      <button class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={() => void focus.refresh()}>Try again</button>
    </div>
  {/if}

  <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_320px]">
    <div class="min-w-0 space-y-5">
      <!-- Active timer / start -->
      <section class="card p-4 sm:p-5">
        {#if active}
          <div class="flex flex-col items-center gap-6 sm:flex-row sm:items-start">
            <div class="flex shrink-0 flex-col items-center gap-2">
              <ProgressRing
                value={pct}
                size={188}
                stroke={12}
                color="#6d3fc0"
                label={formatClock(remaining)}
                sublabel={active.state === "paused" ? "paused" : "remaining"}
              />
              <span class="chip {stateChip(active.state)}">{stateLabel(active.state)}</span>
            </div>
            <div class="min-w-0 flex-1 self-stretch">
              <div class="flex flex-wrap items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">Current session</div>
                  <h2 class="mt-0.5 break-words text-[22px] font-semibold leading-tight tracking-[-0.02em] text-ink">{sessionTitle(active)}</h2>
                </div>
              </div>

              <div class="mt-3 flex flex-wrap items-center gap-1.5">
                <span class="chip-neutral"><Timer size={11} /> {active.plannedMin} min planned</span>
                <span class="chip-neutral"><Clock size={11} /> {formatClock(elapsed)} focused</span>
                {#if active.breakMin > 0}
                  <span class="chip-neutral"><Flame size={11} /> {active.breakMin} min break after</span>
                {:else}
                  <span class="chip-neutral">No break</span>
                {/if}
                <span class="chip-neutral">Started {formatSessionClock(active.createdAt)}</span>
              </div>

              <div class="mt-3">
                <div class="flex items-center justify-between text-[10.5px] font-medium text-muted">
                  <span>{formatClock(elapsed)} elapsed</span>
                  <span>{Math.round(pct)}%</span>
                </div>
                <div class="mt-1.5 h-2 overflow-hidden rounded-full bg-surface2" role="img" aria-label={`${Math.round(pct)}% of the focus session complete`}>
                  <div class="h-full rounded-full bg-violet transition-all" style="width:{pct}%"></div>
                </div>
              </div>

              <div class="mt-4 flex flex-wrap items-center gap-2">
                <button class="btn-secondary" onclick={togglePause} disabled={actionBusy}>
                  {#if actionBusy}<Loader2 size={15} class="animate-spin" />{:else if active.state === "running"}<Pause size={15} />{:else}<Play size={15} />{/if}
                  {active.state === "running" ? "Pause" : "Resume"}
                </button>
                <button class="btn-accent" onclick={finish} disabled={actionBusy}>
                  {#if actionBusy}<Loader2 size={15} class="animate-spin" />{:else}<Check size={15} />{/if}
                  Finish session
                </button>
                <button
                  class="btn-ghost !text-bad hover:!bg-badsoft"
                  onclick={() => (cancelConfirm = true)}
                  disabled={actionBusy}
                >
                  <X size={14} /> Cancel
                </button>
              </div>

              {#if active.state === "paused"}
                <div class="mt-3 rounded-lg border border-warn/25 bg-warnsoft px-3 py-2 text-[11.5px] text-warn">
                  Paused since {formatSessionDayTime(active.pausedAt) || "now"} — paused time does not count toward this session.
                </div>
              {:else}
                <div class="mt-3 text-[11.5px] leading-relaxed text-muted">
                  The session completes automatically at {active.plannedMin} minutes. Completing it logs a Business time entry{#if active.habitId > 0}, checks in the linked habit{/if}{#if active.plannerBlockId > 0} and marks the planner block done{/if}.
                </div>
              {/if}

              {#if active.taskId > 0 || active.plannerBlockId > 0 || active.habitId > 0}
                <div class="mt-3 flex flex-wrap items-center gap-1.5 border-t border-line pt-3 text-[11px] text-muted">
                  {#if active.taskId > 0}<span class="chip-neutral"><ListChecks size={11} /> Task #{active.taskId}</span>{/if}
                  {#if active.projectId > 0}<span class="chip-neutral">Project #{active.projectId}</span>{/if}
                  {#if active.plannerBlockId > 0}<span class="chip-neutral"><CalendarClock size={11} /> Planner block #{active.plannerBlockId}</span>{/if}
                  {#if active.habitId > 0}<span class="chip-neutral"><Flame size={11} /> Habit #{active.habitId}</span>{/if}
                </div>
              {/if}
            </div>
          </div>
        {:else}
          <div class="flex flex-col items-center px-2 py-4 text-center">
            <span class="flex h-14 w-14 items-center justify-center rounded-2xl bg-violetsoft text-violet"><Timer size={26} /></span>
            <h2 class="mt-3 text-[18px] font-semibold tracking-[-0.01em] text-ink">Ready for a focus session?</h2>
            <p class="mt-1 max-w-md text-[12.5px] leading-relaxed text-muted">
              Pick a length and start. You can link a task, a planner block and a habit, and the session will log time for you when it finishes.
            </p>
            <div class="mt-4 flex flex-wrap items-center justify-center gap-2">
              {#each focusPresets as p (p)}
                <button class="btn-secondary" onclick={() => openStart({ plannedMin: p })}>
                  <Timer size={14} /> {p} min
                </button>
              {/each}
              <button class="btn-accent" onclick={() => openStart({})}>
                <Play size={15} /> Custom start
              </button>
            </div>
            <div class="mt-3 text-[11px] text-muted">
              Defaults: {focus.settings.plannedMin || 25} min focus · {focus.settings.breakMin > 0 ? `${focus.settings.breakMin} min break` : "no break"}
            </div>
          </div>
        {/if}

        {#if actionError}
          <div class="mt-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad" role="alert">{actionError}</div>
        {/if}
      </section>

      <!-- Session history -->
      <section class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
          <div class="flex min-w-0 items-center gap-2">
            <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-surface2 text-ink2"><History size={14} /></span>
            <div class="min-w-0">
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Session history</h2>
              <p class="text-[11px] text-muted">{history.length} session{history.length === 1 ? "" : "s"} · {rangeLabel}</p>
            </div>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            <select
              class="input !h-8 !w-auto max-w-full !px-2 !py-1 !text-[11px]"
              aria-label="Filter focus history by state"
              value={stateFilter}
              onchange={(e) => {
                stateFilter = (e.currentTarget as HTMLSelectElement).value;
                changeFilter();
              }}
            >
              <option value="">All states</option>
              <option value="completed">Completed</option>
              <option value="cancelled">Cancelled</option>
              <option value="running">Running</option>
              <option value="paused">Paused</option>
            </select>
            <select
              class="input !h-8 !w-auto max-w-full !px-2 !py-1 !text-[11px]"
              aria-label="Filter focus history by range"
              value={rangeFilter}
              onchange={(e) => {
                rangeFilter = (e.currentTarget as HTMLSelectElement).value;
                changeFilter();
              }}
            >
              <option value="7d">7 days</option>
              <option value="30d">30 days</option>
              <option value="all">All time</option>
            </select>
          </div>
        </div>

        {#if historyError}
          <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-xs text-bad">
            <span>Could not load history: {historyError}</span>
            <button class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={() => void loadHistory()}>Try again</button>
          </div>
        {:else if historyLoading && history.length === 0}
          <div class="space-y-2 p-4">
            {#each Array(4) as _, i (i)}
              <div class="h-10 animate-pulse rounded bg-surface2"></div>
            {/each}
          </div>
        {:else if history.length === 0}
          <div class="px-4 py-8 text-center">
            <div class="text-[13px] font-medium text-ink">No focus sessions in this view</div>
            <div class="mt-1 text-[11.5px] text-muted">Start a session above and it will show up here when it finishes or is cancelled.</div>
          </div>
        {:else}
          <div>
            {#each visibleHistory as s (s.id)}
              <button
                type="button"
                class="flex w-full items-start gap-3 border-b border-line px-4 py-2.5 text-left transition last:border-b-0 hover:bg-surface2/40"
                onclick={() => (selectedSession = s)}
                aria-label={`Open details for ${sessionTitle(s)}`}
              >
                <span
                  class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                    {s.state === 'completed' ? 'bg-oksoft text-ok' : s.state === 'cancelled' ? 'bg-surface2 text-muted' : s.state === 'paused' ? 'bg-warnsoft text-warn' : 'bg-accentsoft text-accent'}"
                >
                  {#if s.state === "completed"}<Check size={14} />{:else if s.state === "cancelled"}<X size={14} />{:else if s.state === "paused"}<Pause size={14} />{:else}<Timer size={14} />{/if}
                </span>
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <span class="min-w-0 truncate text-[13px] font-medium text-ink" title={sessionTitle(s)}>{sessionTitle(s)}</span>
                    <span class="chip {stateChip(s.state)} !px-1.5 !py-0 !text-[10px]">{stateLabel(s.state)}</span>
                  </div>
                  <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted">
                    <span>{formatSessionDayTime(s.createdAt) || "—"}</span>
                    <span class="num font-medium text-ink2">{historyMinutes(s)} min focused</span>
                    <span>planned {s.plannedMin}m{#if s.breakMin > 0} · {s.breakMin}m break{/if}</span>
                    {#if s.taskId > 0}<span>Task #{s.taskId}</span>{/if}
                    {#if s.plannerBlockId > 0}<span>Block #{s.plannerBlockId}</span>{/if}
                    {#if s.habitId > 0}<span>Habit #{s.habitId}{#if s.habitLogged} checked{/if}</span>{/if}
                  </div>
                  {#if s.timeLogError || s.habitLogError}
                    <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10.5px] text-warn">
                      {#if s.timeLogError}<span class="inline-flex items-center gap-1"><CircleAlert size={10} /> Time not logged</span>{/if}
                      {#if s.habitLogError}<span class="inline-flex items-center gap-1"><CircleAlert size={10} /> Habit not checked in</span>{/if}
                    </div>
                  {/if}
                </div>
                <span class="mt-1 shrink-0 text-[10.5px] text-muted">
                  {#if s.timeEntryId > 0}<span class="chip-ok !px-1.5 !py-0 !text-[10px]">Time logged</span>{/if}
                </span>
              </button>
            {/each}
            {#if remainingHistory > 0}
              <div class="border-t border-line px-4 py-2.5">
                <button class="btn-secondary btn-sm w-full !justify-center" onclick={() => (visibleCount += 12)}>
                  <ChevronDown size={13} /> Show more ({remainingHistory} remaining)
                </button>
              </div>
            {/if}
          </div>
        {/if}
      </section>
    </div>

    <!-- Sidebar -->
    <aside class="min-w-0 space-y-4">
      <section class="card p-4">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-violetsoft text-violet"><Timer size={14} /></span>
            <h2 class="text-[13px] font-semibold text-ink">Today</h2>
          </div>
          <span class="text-[11px] text-muted">{summary?.date || todayISO()}</span>
        </div>
        <div class="mt-3 flex items-end gap-2">
          <span class="num text-[30px] font-semibold leading-none text-ink">{formatFocusMinutes(summary?.focusMinutes ?? 0)}</span>
          <span class="pb-0.5 text-[11.5px] text-muted">focused today</span>
        </div>
        <div class="mt-3 grid grid-cols-2 gap-2">
          <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
            <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Completed</div>
            <div class="num mt-0.5 text-[15px] font-semibold text-ink">{summary?.completed ?? 0}<span class="text-[10.5px] font-normal text-muted"> / {summary?.sessions ?? 0}</span></div>
            <div class="text-[10px] text-muted">{summary?.cancelled ?? 0} cancelled</div>
          </div>
          <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
            <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Streak</div>
            <div class="num mt-0.5 text-[15px] font-semibold text-ink">{summary?.currentStreakDays ?? 0}<span class="text-[10.5px] font-normal text-muted"> day{summary?.currentStreakDays === 1 ? "" : "s"}</span></div>
            <div class="text-[10px] text-muted">best {formatFocusMinutes(summary?.bestSessionMinutes ?? 0)}</div>
          </div>
        </div>
      </section>

      <section class="card p-4">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-surface2 text-ink2"><Settings2 size={14} /></span>
          <h2 class="text-[13px] font-semibold text-ink">Focus defaults</h2>
        </div>
        <p class="mt-1 text-[11.5px] leading-relaxed text-muted">Used for quick starts and whenever a session does not set its own length.</p>
        <form class="mt-3 space-y-2.5" onsubmit={saveSettings}>
          <div class="grid grid-cols-2 gap-2">
            <div>
              <label class="label" for="focus-default-planned">Planned min</label>
              <input id="focus-default-planned" class="input !h-9 text-xs" type="number" min="5" max="480" step="1" bind:value={plannedSetting} />
            </div>
            <div>
              <label class="label" for="focus-default-break">Break min</label>
              <input id="focus-default-break" class="input !h-9 text-xs" type="number" min="0" max="120" step="1" bind:value={breakSetting} />
            </div>
          </div>
          {#if settingsError}
            <div class="rounded-lg border border-bad/25 bg-badsoft px-2.5 py-1.5 text-[11px] text-bad" role="alert">{settingsError}</div>
          {/if}
          <button type="submit" class="btn-secondary btn-sm w-full !justify-center" disabled={savingSettings}>
            {#if savingSettings}<Loader2 size={13} class="animate-spin" />{:else}<Check size={13} />{/if}
            Save defaults
          </button>
        </form>
      </section>

      <section class="card p-4">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-surface2 text-ink2"><Info size={14} /></span>
          <h2 class="text-[13px] font-semibold text-ink">How it works</h2>
        </div>
        <ul class="mt-2.5 space-y-2 text-[11.5px] leading-relaxed text-muted">
          <li class="flex gap-2"><span class="mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full bg-violet"></span><span>Sessions auto-complete at the planned length; pausing excludes the paused time.</span></li>
          <li class="flex gap-2"><span class="mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full bg-violet"></span><span>Finishing logs a Business time entry for sessions of at least one minute and records any logging error on the session.</span></li>
          <li class="flex gap-2"><span class="mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full bg-violet"></span><span>When a break is configured, a break-start reminder fires on completion and a break-over reminder follows once the break ends.</span></li>
          <li class="flex gap-2"><span class="mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full bg-violet"></span><span>Duration habits add focused minutes, check/weekly habits are marked done, and count habits add one.</span></li>
        </ul>
      </section>
    </aside>
  </div>
</div>

{#if startOpen}
  <FocusStartModal context={startContext} onclose={() => (startOpen = false)} onstarted={() => void loadHistory(true)} />
{/if}

{#if selectedSession}
  <FocusSessionModal session={selectedSession} onclose={() => (selectedSession = null)} />
{/if}

{#if cancelConfirm && active}
  <ConfirmDialog
    title="Cancel focus session"
    message={`Cancel "${sessionTitle(active)}"? Focus time from this session will not be logged and the linked habit will not be checked in.`}
    confirmLabel="Cancel session"
    busy={actionBusy}
    onclose={() => (cancelConfirm = false)}
    onconfirm={cancelActive}
  />
{/if}
