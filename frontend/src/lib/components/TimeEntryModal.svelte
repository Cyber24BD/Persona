<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import type { Client, TimeEntry } from "../../../bindings/persona/internal/modules/business/models";
  import type { Task } from "../../../bindings/persona/internal/modules/todos/models";
  import { emptyTimeEntryInput, timeEntryToInput } from "../business";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    entry = null,
    clients,
    projects,
    onclose,
    onsaved,
  }: {
    entry?: TimeEntry | null;
    clients: Client[];
    projects: { id: number; name: string }[];
    onclose: () => void;
    onsaved?: (t: TimeEntry) => void;
  } = $props();

  const initial = untrack(() => entry);
  const isEdit = initial != null;
  const isRunning = untrack(() => initial?.running ?? false);
  const base = untrack(() =>
    initial ? timeEntryToInput(initial) : emptyTimeEntryInput({ date: todayISO() }),
  );

  let projectId = $state(base.projectId);
  let taskId = $state(base.taskId);
  let clientId = $state(base.clientId);
  let description = $state(base.description);
  let date = $state(base.date || todayISO());
  let startTime = $state(base.startTime || "09:00");
  let durationMinutes = $state(base.durationMinutes || 60);
  let billable = $state(base.billable);
  let hourlyRate = $state(base.hourlyRate);
  let invoiced = $state(base.invoiced);
  let tasks = $state<Task[]>([]);
  let busy = $state(false);
  let error = $state("");

  // Load task choices when the project changes.
  $effect(() => {
    const pid = Number(projectId) || 0;
    untrack(() => {
      if (pid <= 0) {
        tasks = [];
        taskId = 0;
        return;
      }
      void TodosService.ListTasks({
        view: "project",
        projectId: pid,
        boardId: 0,
        columnId: 0,
        tag: "",
        priority: 0,
        search: "",
        today: "",
      })
        .then((list) => {
          tasks = list ?? [];
          if (taskId && !tasks.some((t) => t.id === taskId)) taskId = 0;
        })
        .catch(() => (tasks = []));
    });
  });

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!isRunning) {
      if (!date) {
        error = "Date is required.";
        return;
      }
      if ((Number(durationMinutes) || 0) <= 0) {
        error = "Duration must be more than zero minutes.";
        return;
      }
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        projectId: Number(projectId) || 0,
        taskId: Number(taskId) || 0,
        clientId: Number(clientId) || 0,
        description: description.trim(),
        date,
        startTime,
        durationMinutes: Math.round(Number(durationMinutes) || 0),
        billable,
        hourlyRate: Math.max(0, Number(hourlyRate) || 0),
        invoiced: isRunning ? (initial?.invoiced ?? false) : invoiced,
      };
      const saved = isEdit ? await BusinessService.UpdateTimeEntry(payload) : await BusinessService.CreateTimeEntry(payload);
      toasts.success(isEdit ? "Time entry saved" : "Time entry added");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit time entry" : "New time entry"}
  subtitle={isEdit ? (isRunning ? "This timer is running. You can change its description, links and rate." : "") : "Add time you worked without the timer."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="time-desc">Description</label>
      <input id="time-desc" class="input" bind:value={description} placeholder="What did you work on?" use:focusOnMount />
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="time-project">Project</label>
        <select id="time-project" class="input" bind:value={projectId}>
          <option value={0}>No project</option>
          {#each projects as p (p.id)}
            <option value={p.id}>{p.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="time-task">Task</label>
        <select id="time-task" class="input" bind:value={taskId} disabled={!projectId || tasks.length === 0}>
          <option value={0}>{projectId && tasks.length === 0 ? "No tasks in project" : "No task"}</option>
          {#each tasks as t (t.id)}
            <option value={t.id}>{t.title}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="time-client">Client</label>
        <select id="time-client" class="input" bind:value={clientId}>
          <option value={0}>No client</option>
          {#each clients as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="time-rate">Hourly rate</label>
        <input id="time-rate" type="number" min="0" step="0.01" class="input" aria-label="Hourly rate" bind:value={hourlyRate} />
      </div>
    </div>

    {#if !isRunning}
      <div class="grid gap-3 sm:grid-cols-3">
        <div>
          <label class="label" for="time-date">Date</label>
          <input id="time-date" type="date" class="input" aria-label="Date" bind:value={date} />
        </div>
        <div>
          <label class="label" for="time-start">Start time</label>
          <input id="time-start" type="time" class="input" aria-label="Start time" bind:value={startTime} />
        </div>
        <div>
          <label class="label" for="time-duration">Duration (minutes)</label>
          <input id="time-duration" type="number" min="1" step="1" class="input" aria-label="Duration in minutes" bind:value={durationMinutes} />
        </div>
      </div>
    {:else}
      <p class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12px] text-muted">
        Started at {initial?.date} {initial?.startTime}. Stop the timer from the Time tab to set the duration.
      </p>
    {/if}

    <div class="flex flex-wrap items-center gap-5">
      <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
        <input type="checkbox" class="accent-[var(--accent)]" aria-label="Billable" bind:checked={billable} />
        Billable
      </label>
      {#if !isRunning}
        <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
          <input type="checkbox" class="accent-[var(--accent)]" aria-label="Invoiced" bind:checked={invoiced} />
          Already invoiced
        </label>
      {/if}
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>
        {busy ? "Saving…" : isEdit ? "Save entry" : "Add entry"}
      </button>
    </div>
  {/snippet}
</Modal>
