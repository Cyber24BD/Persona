<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as PlannerService from "../../../bindings/persona/plannerservice";
  import type { Block, BlockInput, TaskBrief } from "../../../bindings/persona/internal/modules/planner/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    blockToInput,
    emptyBlockInput,
    formatDurationMin,
    kindMeta,
    minutesToTime,
    plannerColors,
    plannerKinds,
    timeToMinutes,
  } from "../planner";
  import { focus } from "../stores/focus.svelte";
  import { emptySessionInput } from "../focus";
  import { CalendarClock, Clock, Loader2, Save, Timer, Trash2 } from "lucide-svelte";

  let {
    date,
    block = null,
    defaults = {},
    tasks = [],
    onclose,
    onsaved,
  }: {
    date: string;
    block?: Block | null;
    defaults?: Partial<BlockInput>;
    tasks?: TaskBrief[];
    onclose: () => void;
    onsaved: () => void;
  } = $props();

  const initial = untrack(() =>
    block
      ? blockToInput(block)
      : emptyBlockInput({ date, kind: "focus", color: kindMeta("focus").color, ...defaults }),
  );

  let title = $state(initial.title);
  let notesMd = $state(initial.notesMd);
  let blockDate = $state(untrack(() => initial.date || date));
  let startTime = $state(minutesToTime(initial.startMin));
  let endTime = $state(minutesToTime(initial.endMin));
  let kind = $state(initial.kind);
  let color = $state(initial.color);
  let taskId = $state(initial.taskId);
  let done = $state(initial.done);
  let busy = $state(false);
  let deleting = $state(false);
  let starting = $state(false);
  let error = $state("");

  const editing = untrack(() => block !== null);
  const linkedOption = $derived(taskId > 0 && !tasks.some((t) => t.id === taskId));
  const duration = $derived(timeToMinutes(endTime) - timeToMinutes(startTime));

  function onKindChange(next: string) {
    kind = next;
    color = kindMeta(next).color;
  }

  function onTaskChange(raw: string) {
    const id = Number(raw) || 0;
    taskId = id;
    const task = tasks.find((t) => t.id === id);
    if (task && !title.trim()) title = task.title;
    if (task && kind !== "task") {
      kind = "task";
      color = kindMeta("task").color;
    }
  }

  function onStartChange() {
    const s = timeToMinutes(startTime);
    const e = timeToMinutes(endTime);
    if (e <= s || e - s < 15) {
      const next = Math.min(1440, s + 60);
      endTime = minutesToTime(next > s ? next : 1440);
    }
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy || deleting) return;
    error = "";
    const startMin = timeToMinutes(startTime);
    const endMin = timeToMinutes(endTime);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(blockDate)) {
      error = "Choose a date for this block.";
      return;
    }
    if (!startTime || !endTime || endMin <= startMin) {
      error = "End time must be after the start time.";
      return;
    }
    if (endMin - startMin < 5) {
      error = "A block must be at least 5 minutes.";
      return;
    }
    if (!title.trim() && taskId <= 0) {
      error = "Add a title, or link a task to fill it in for you.";
      return;
    }
    busy = true;
    try {
      const payload: BlockInput = {
        id: block ? block.id : 0,
        date: blockDate,
        startMin,
        endMin,
        title: title.trim(),
        notesMd,
        kind,
        color,
        taskId,
        done,
      };
      if (editing) await PlannerService.UpdateBlock(payload);
      else await PlannerService.CreateBlock(payload);
      toasts.success(editing ? "Time block updated" : "Time block added");
      onsaved();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function startFocus() {
    if (!block || busy || deleting || starting) return;
    error = "";
    const dur = timeToMinutes(endTime) - timeToMinutes(startTime);
    const plannedMin = dur >= 5 ? Math.min(180, Math.round(dur)) : focus.settings.plannedMin || 25;
    starting = true;
    try {
      const sess = await focus.start(
        emptySessionInput({
          label: (title.trim() || block.title || "Focus session").slice(0, 200),
          taskId: taskId > 0 ? taskId : 0,
          plannerBlockId: block.id,
          plannedMin,
          // 0 applies the saved default break length in the backend.
          breakMin: 0,
        }),
      );
      toasts.success(`Focus started — ${sess.plannedMin} min`);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      starting = false;
    }
  }

  async function remove() {
    if (!block || busy || deleting) return;
    deleting = true;
    error = "";
    try {
      await PlannerService.DeleteBlock(block.id);
      toasts.success("Time block removed");
      onsaved();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      deleting = false;
    }
  }
</script>

<Modal
  title={editing ? "Edit time block" : "New time block"}
  subtitle={editing
    ? "Adjust the time, notes, category or linked task. Moving across another block is blocked."
    : "Reserve a clear stretch of time. Link an open task to complete both together."}
  onclose={busy || deleting || starting ? () => {} : onclose}
  wide
>
  <form class="space-y-4" onsubmit={save}>
    {#if error}
      <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad" role="alert">{error}</div>
    {/if}

    <div>
      <label class="label" for="block-title">Title</label>
      <input
        id="block-title"
        class="input"
        type="text"
        maxlength="200"
        placeholder="What are you doing in this block?"
        bind:value={title}
        autocomplete="off"
      />
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="block-date">Date</label>
        <input id="block-date" class="input !h-10 text-xs" type="date" bind:value={blockDate} />
      </div>
      <div>
        <label class="label" for="block-start">Starts</label>
        <input id="block-start" class="input !h-10 text-xs" type="time" step="300" bind:value={startTime} onchange={onStartChange} />
      </div>
      <div>
        <label class="label" for="block-end">Ends</label>
        <input id="block-end" class="input !h-10 text-xs" type="time" step="300" bind:value={endTime} />
      </div>
    </div>
    <div class="flex items-center gap-2 text-[11.5px] text-muted">
      <Clock size={12} />
      {#if duration > 0}
        <span>{formatDurationMin(duration)} planned</span>
        <span>·</span>
        <span class="tabular-nums">{startTime} – {endTime}</span>
      {:else}
        <span>End time must be later than the start time.</span>
      {/if}
    </div>

    <div>
      <span class="label">Block type</span>
      <div class="grid grid-cols-2 gap-2 sm:grid-cols-3" role="group" aria-label="Block type">
        {#each plannerKinds as k (k.value)}
          <button
            type="button"
            class="flex min-h-14 items-start gap-2 rounded-lg border px-3 py-2 text-left transition
              {kind === k.value ? 'border-accent/50 bg-accentsoft' : 'border-line bg-surface hover:border-linestrong'}"
            aria-pressed={kind === k.value}
            onclick={() => onKindChange(k.value)}
          >
            <span class="mt-1 h-3 w-3 shrink-0 rounded-full" style="background:{k.color}"></span>
            <span class="min-w-0">
              <span class="block text-[12.5px] font-medium text-ink">{k.label}</span>
              <span class="mt-0.5 block text-[10.5px] leading-snug text-muted">{k.hint}</span>
            </span>
          </button>
        {/each}
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="block-task">Linked task</label>
        <select
          id="block-task"
          class="input !h-10 text-xs"
          value={taskId}
          onchange={(e) => onTaskChange((e.currentTarget as HTMLSelectElement).value)}
        >
          <option value={0}>No linked task</option>
          {#if linkedOption && block}
            <option value={taskId}>{block.title || "Linked task"} (linked)</option>
          {/if}
          {#each tasks as t (t.id)}
            <option value={t.id}>
              {t.title}{t.projectName ? ` · ${t.projectName}` : ""}{t.dueDate ? ` · due ${t.dueDate}` : ""}
            </option>
          {/each}
        </select>
        <p class="mt-1 text-[11px] text-muted">Marking this block done completes the linked task too.</p>
      </div>
      <div>
        <span class="label">Accent color</span>
        <div class="flex h-10 flex-wrap items-center gap-1.5">
          {#each plannerColors as c (c)}
            <button
              type="button"
              class="h-7 w-7 rounded-full border-2 transition {color.toLowerCase() === c.toLowerCase() ? 'border-ink scale-105' : 'border-transparent'}"
              style="background:{c}"
              aria-label={`Use ${c} color`}
              aria-pressed={color.toLowerCase() === c.toLowerCase()}
              onclick={() => (color = c)}
            ></button>
          {/each}
          <label class="ml-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-line bg-surface px-2 py-1 text-[11px] text-muted">
            Custom
            <input type="color" class="h-5 w-6 cursor-pointer bg-transparent p-0" aria-label="Custom block color" bind:value={color} />
          </label>
        </div>
      </div>
    </div>

    <div>
      <label class="label" for="block-notes">Notes</label>
      <textarea
        id="block-notes"
        class="input min-h-[90px] resize-y leading-relaxed"
        rows="4"
        maxlength="4000"
        placeholder="Agenda, outcome or a reminder for future you…"
        bind:value={notesMd}
      ></textarea>
    </div>

    {#if editing}
      <label class="flex min-h-9 cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 text-[12.5px] text-ink2">
        <input type="checkbox" bind:checked={done} />
        Completed
        <span class="text-[11px] text-muted">— syncs with the linked task when present</span>
      </label>
    {/if}

    <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
      {#if editing}
        <div class="flex flex-wrap items-center gap-2">
          <button type="button" class="btn-danger !h-9 !px-3" onclick={() => void remove()} disabled={busy || deleting || starting}>
            {#if deleting}<Loader2 size={13} class="animate-spin" />{:else}<Trash2 size={13} />{/if}
            Delete block
          </button>
          {#if block}
            <button type="button" class="btn-secondary !h-9 !px-3" onclick={() => void startFocus()} disabled={busy || deleting || starting} title="Start a focus session linked to this block">
              {#if starting}<Loader2 size={13} class="animate-spin" />{:else}<Timer size={13} />{/if}
              Start focus
            </button>
          {/if}
        </div>
      {:else}
        <span class="inline-flex items-center gap-1.5 text-[11px] text-muted"><CalendarClock size={12} /> Stored locally with your day plan</span>
      {/if}
      <div class="flex items-center gap-2">
        <button type="button" class="btn-secondary" onclick={onclose} disabled={busy || deleting || starting}>Cancel</button>
        <button type="submit" class="btn-accent" disabled={busy || deleting || starting}>
          {#if busy}<Loader2 size={14} class="animate-spin" />{:else}<Save size={14} />{/if}
          {editing ? "Save block" : "Add block"}
        </button>
      </div>
    </div>
  </form>
</Modal>
