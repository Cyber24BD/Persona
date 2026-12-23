<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as PlannerService from "../../../bindings/persona/plannerservice";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { FocusSession, SessionInput } from "../../../bindings/persona/internal/modules/focus/models";
  import type { Block, TaskBrief } from "../../../bindings/persona/internal/modules/planner/models";
  import type { Habit } from "../../../bindings/persona/internal/modules/habits/models";
  import { focus } from "../stores/focus.svelte";
  import { emptySessionInput, breakInputValue, focusPresets } from "../focus";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { todayISO } from "../tasks";
  import { formatDurationMin, formatMinuteRange } from "../planner";
  import { Timer, Loader2, ListChecks, CalendarClock, Flame, Info } from "lucide-svelte";

  let {
    context = {},
    onclose,
    onstarted,
  }: {
    context?: Partial<SessionInput>;
    onclose: () => void;
    onstarted?: (session: FocusSession) => void;
  } = $props();

  const clampPlanned = (n: number) => Math.max(5, Math.min(480, Math.round(n)));

  let label = $state(untrack(() => (context.label ?? "").trim()));
  let plannedMin = $state(
    untrack(() => {
      const p = context.plannedMin ?? 0;
      return p >= 5 ? clampPlanned(p) : focus.settings.plannedMin || 25;
    }),
  );
  let plannedTouched = untrack(() => (context.plannedMin ?? 0) >= 5);
  let breakMin = $state(
    untrack(() => {
      if (context.breakMin !== undefined) {
        return context.breakMin <= 0 ? 0 : Math.min(120, Math.round(context.breakMin));
      }
      const b = focus.settings.breakMin || 0;
      return b > 0 ? b : 0;
    }),
  );
  let breakTouched = untrack(() => context.breakMin !== undefined);
  let taskId = $state(untrack(() => (context.taskId && context.taskId > 0 ? context.taskId : 0)));
  let plannerBlockId = $state(
    untrack(() => (context.plannerBlockId && context.plannerBlockId > 0 ? context.plannerBlockId : 0)),
  );
  let habitId = $state(untrack(() => (context.habitId && context.habitId > 0 ? context.habitId : 0)));

  let tasks = $state<TaskBrief[]>([]);
  let blocks = $state<Block[]>([]);
  let habits = $state<Habit[]>([]);
  let optionsLoading = $state(true);
  let busy = $state(false);
  let error = $state("");

  $effect(() => {
    const s = focus.settings.plannedMin;
    if (!plannedTouched && s >= 5 && s <= 480) plannedMin = s;
  });
  $effect(() => {
    const b = focus.settings.breakMin;
    if (!breakTouched && !optionsLoading) breakMin = b > 0 ? Math.min(120, b) : 0;
  });

  const breakChoices = $derived.by(() => {
    const set = new Set<number>([0, 5, 10, 15]);
    if (breakMin > 0) set.add(breakMin);
    const s = focus.settings.breakMin;
    if (s > 0) set.add(s);
    return [...set].sort((a, b) => a - b);
  });

  const active = $derived(focus.active);
  const selectedBlock = $derived(blocks.find((b) => b.id === plannerBlockId) ?? null);

  onMount(() => {
    // focus.attach() already triggers a shared refresh.
    const off = focus.attach();
    void loadOptions();
    return off;
  });

  async function loadOptions() {
    optionsLoading = true;
    const [t, p, h] = await Promise.allSettled([
      PlannerService.ListOpenTasks(),
      PlannerService.ListDay(todayISO()),
      HabitsService.ListHabits(false),
    ]);
    if (t.status === "fulfilled") tasks = (t.value ?? []).filter((x) => x && x.title);
    if (p.status === "fulfilled") blocks = p.value?.blocks ?? [];
    if (h.status === "fulfilled") habits = (h.value ?? []).filter((x) => x.kind !== "avoid");
    optionsLoading = false;
  }

  function choosePreset(p: number) {
    plannedMin = p;
    plannedTouched = true;
  }

  function onBlockChange(raw: string) {
    const id = Number(raw) || 0;
    plannerBlockId = id;
    const b = blocks.find((x) => x.id === id);
    if (!b) return;
    if (!label.trim()) label = (b.title || "").trim();
    if (b.taskId > 0) taskId = b.taskId;
    if (b.endMin > b.startMin) {
      plannedMin = clampPlanned(b.endMin - b.startMin);
      plannedTouched = true;
    }
  }

  function onTaskChange(raw: string) {
    const id = Number(raw) || 0;
    taskId = id;
    const task = tasks.find((x) => x.id === id);
    if (task && !label.trim()) label = task.title;
  }

  async function submit(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    error = "";
    const p = Math.round(Number(plannedMin) || 0);
    if (p < 5 || p > 480) {
      error = "Planned minutes must be between 5 and 480.";
      return;
    }
    const b = Math.round(Number(breakMin) || 0);
    if (b < 0 || b > 120) {
      error = "Break minutes must be between 0 and 120.";
      return;
    }
    const cleanLabel = label.trim();
    if (cleanLabel.length > 200) {
      error = "Label must be 200 characters or fewer.";
      return;
    }
    busy = true;
    try {
      const input = emptySessionInput({
        label: cleanLabel,
        taskId: taskId > 0 ? taskId : 0,
        projectId: context.projectId && context.projectId > 0 ? context.projectId : 0,
        plannerBlockId: plannerBlockId > 0 ? plannerBlockId : 0,
        habitId: habitId > 0 ? habitId : 0,
        plannedMin: p,
        // UI 0 means "No break"; the backend uses -1 as the explicit disable sentinel.
        breakMin: breakInputValue(b),
      });
      const sess = await focus.start(input);
      toasts.success(`Focus started — ${sess.plannedMin} min`);
      onstarted?.(sess);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title="Start a focus session"
  subtitle="Pick a length, optional task, planner block and habit. Finishing logs the time and reminders."
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-4" onsubmit={submit}>
    {#if error}
      <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad" role="alert">{error}</div>
    {/if}
    {#if active}
      <div class="flex items-start gap-2 rounded-lg border border-warn/25 bg-warnsoft px-3 py-2 text-[12px] text-warn" role="status">
        <Info size={14} class="mt-0.5 shrink-0" />
        <span>
          “{active.label || "Focus session"}” is already {active.state === "paused" ? "paused" : "running"}. Finish or cancel it before starting another.
        </span>
      </div>
    {/if}

    <div>
      <label class="label" for="focus-label">What are you focusing on?</label>
      <input
        id="focus-label"
        class="input"
        type="text"
        maxlength="200"
        placeholder="Optional — defaults to the task title, planner block title or “Focus session”"
        bind:value={label}
        autocomplete="off"
      />
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <span class="label">Planned length</span>
        <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label="Planned minutes">
          {#each focusPresets as p (p)}
            <button
              type="button"
              class="btn-secondary !h-9 !px-3 !text-xs {plannedMin === p ? '!border-accent/50 !bg-accentsoft !text-ink' : ''}"
              aria-pressed={plannedMin === p}
              onclick={() => choosePreset(p)}
            >
              {p} min
            </button>
          {/each}
          <label class="inline-flex items-center gap-1.5 text-[11px] text-muted">
            Custom
            <input
              type="number"
              class="input !h-9 !w-[78px] !px-2 text-xs"
              min="5"
              max="480"
              step="1"
              aria-label="Custom planned minutes"
              bind:value={plannedMin}
              oninput={() => (plannedTouched = true)}
            />
          </label>
        </div>
        <p class="mt-1 text-[11px] text-muted">5 to 480 minutes. Default comes from Focus settings.</p>
      </div>

      <div>
        <label class="label" for="focus-break">Break after</label>
        <select
          id="focus-break"
          class="input !h-10 text-xs"
          value={breakMin}
          onchange={(e) => {
            breakMin = Number((e.currentTarget as HTMLSelectElement).value);
            breakTouched = true;
          }}
        >
          {#each breakChoices as b (b)}
            <option value={b}>{b === 0 ? "No break" : `${b} min`}</option>
          {/each}
        </select>
        <p class="mt-1 text-[11px] text-muted">
          A break reminder fires when the session completes{#if breakMin > 0}, then again when the {breakMin}-minute break ends{/if}.
        </p>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="focus-task"><ListChecks size={11} class="mr-1 inline" /> Linked task</label>
        <select
          id="focus-task"
          class="input !h-10 text-xs"
          value={taskId}
          disabled={optionsLoading}
          onchange={(e) => onTaskChange((e.currentTarget as HTMLSelectElement).value)}
        >
          <option value={0}>No linked task</option>
          {#each tasks as t (t.id)}
            <option value={t.id}>{t.title}{t.projectName ? ` · ${t.projectName}` : ""}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="focus-block"><CalendarClock size={11} class="mr-1 inline" /> Planner block</label>
        <select
          id="focus-block"
          class="input !h-10 text-xs"
          value={plannerBlockId}
          disabled={optionsLoading}
          onchange={(e) => onBlockChange((e.currentTarget as HTMLSelectElement).value)}
        >
          <option value={0}>No planner block</option>
          {#each blocks as b (b.id)}
            <option value={b.id}>
              {formatMinuteRange(b.startMin, b.endMin)} · {b.title || "Untitled"}{b.done ? " (done)" : ""}
            </option>
          {/each}
        </select>
        {#if selectedBlock}
          <p class="mt-1 truncate text-[11px] text-muted" title={`${formatDurationMin(selectedBlock.endMin - selectedBlock.startMin)} block · completing the session marks it done`}>
            {formatDurationMin(selectedBlock.endMin - selectedBlock.startMin)} block · completing the session marks it done
          </p>
        {/if}
      </div>
      <div>
        <label class="label" for="focus-habit"><Flame size={11} class="mr-1 inline" /> Habit check-in</label>
        <select id="focus-habit" class="input !h-10 text-xs" value={habitId} disabled={optionsLoading} onchange={(e) => (habitId = Number((e.currentTarget as HTMLSelectElement).value) || 0)}>
          <option value={0}>No habit</option>
          {#each habits as h (h.id)}
            <option value={h.id}>{h.name}{h.targetType === "duration" ? " (adds focused minutes)" : h.targetType === "count" ? " (adds 1)" : ""}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="flex items-start gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2 text-[11.5px] leading-relaxed text-muted">
      <Info size={13} class="mt-0.5 shrink-0" />
      <span>
        On completion, sessions of at least one minute are logged as a Business time entry. Duration habits add the focused minutes, check/weekly habits are marked done, and count habits add one.
      </span>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
      <span class="inline-flex min-w-0 items-center gap-1.5 text-[11px] text-muted"><Timer size={12} /> {plannedMin || 0} min focus{#if breakMin > 0} · {breakMin} min break{:else} · no break{/if}</span>
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
        <button type="submit" class="btn-accent" disabled={busy || Boolean(active) || optionsLoading}>
          {#if busy}<Loader2 size={14} class="animate-spin" />{:else}<Timer size={14} />{/if}
          Start focus
        </button>
      </div>
    </div>
  </form>
</Modal>
