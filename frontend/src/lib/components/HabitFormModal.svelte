<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitInput } from "../../../bindings/persona/internal/modules/habits/models";
  import { habitColors, habitIcons, habitIcon, habitKinds, habitTint, targetTypes, emptyHabitInput, habitToInput } from "../habits";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check } from "lucide-svelte";

  let {
    habit = null,
    onclose,
    onsaved,
  }: {
    habit?: Habit | null;
    onclose: () => void;
    onsaved: (h: Habit) => void;
  } = $props();

  const initial = untrack(() => habit);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? habitToInput(initial) : emptyHabitInput({ startDate: todayISO() })));

  let name = $state(base.name);
  let kind = $state(base.kind);
  let targetType = $state(base.kind === "avoid" ? "check" : base.targetType);
  let targetValue = $state(base.targetValue);
  let unit = $state(base.unit);
  let timesPerWeek = $state(base.timesPerWeek || 3);
  let icon = $state(base.icon);
  let color = $state(base.color);
  let reminderEnabled = $state(Boolean(base.reminderTime));
  let reminderTime = $state(base.reminderTime || "08:00");
  let startDate = $state(base.startDate);
  let notes = $state(base.notes);
  let quitReason = $state(base.quitReason ?? "");
  let harmPerSlip = $state<number>(base.harmPerSlip || 1);
  let harmPerMinute = $state<number>(base.harmPerMinute ?? 0);
  let busy = $state(false);
  let error = $state("");

  const PreviewIcon = $derived(habitIcon(icon));

  function setKind(value: string) {
    kind = value;
    if (value === "avoid") {
      targetType = "check";
      targetValue = 1;
      unit = "";
      if (!harmPerSlip) harmPerSlip = 1;
    }
  }

  function setTargetType(value: string) {
    if (value === targetType) return;
    targetType = value;
    if (value === "check") {
      targetValue = 1;
      unit = "";
    } else if (value === "count") {
      if (targetValue <= 1) targetValue = 8;
      if (unit === "min") unit = "";
    } else if (value === "duration") {
      if (targetValue <= 1) targetValue = 30;
      unit = "min";
    } else if (value === "weekly") {
      if (!timesPerWeek) timesPerWeek = 3;
    }
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Habit name is required.";
      return;
    }
    busy = true;
    error = "";
    const effectiveType = kind === "avoid" ? "check" : targetType;
    let value = 1;
    if (effectiveType === "count" || effectiveType === "duration") value = Number(targetValue) || 0;
    if (effectiveType === "weekly") value = Number(timesPerWeek) || 0;
    const payload: HabitInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      icon,
      color,
      kind,
      targetType: effectiveType,
      unit: effectiveType === "count" ? unit.trim() : "",
      targetValue: value,
      timesPerWeek: effectiveType === "weekly" ? Number(timesPerWeek) || 0 : 0,
      reminderTime: reminderEnabled ? reminderTime : "",
      startDate: startDate || "",
      notes: notes.trim(),
      quitReason: kind === "avoid" ? quitReason.trim() : "",
      harmPerSlip: kind === "avoid" ? Number(harmPerSlip) || 0 : 0,
      harmPerMinute: kind === "avoid" ? Number(harmPerMinute) || 0 : 0,
    };
    try {
      const saved = isEdit ? await HabitsService.UpdateHabit(payload) : await HabitsService.CreateHabit(payload);
      toasts.success(isEdit ? "Habit saved" : "Habit created");
      onsaved(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit habit" : "New habit"}
  subtitle={isEdit ? "" : "Pick a target type and how often you want to reach it."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3" onsubmit={save}>
    <div class="flex items-start gap-3">
      <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl" style="background:{habitTint(color)};color:{color}">
        <PreviewIcon size={21} />
      </span>
      <div class="min-w-0 flex-1">
        <label class="label" for="habit-name">Name</label>
        <input id="habit-name" class="input" bind:value={name} placeholder="For example: Drink water" use:focusOnMount />
      </div>
    </div>

    <div>
      <span class="label">Kind</span>
      <div class="grid grid-cols-2 gap-2">
        {#each habitKinds as k (k.value)}
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-left transition {kind === k.value ? 'border-accent/50 bg-accentsoft' : 'border-line bg-surface hover:border-linestrong'}"
            aria-pressed={kind === k.value}
            onclick={() => setKind(k.value)}
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-[13px] font-semibold text-ink">{k.label}</span>
              {#if kind === k.value}<Check size={14} class="text-accent" />{/if}
            </div>
            <div class="mt-0.5 text-[11px] text-muted">{k.desc}</div>
          </button>
        {/each}
      </div>
    </div>

    {#if kind === "build"}
      <div>
        <span class="label">Target type</span>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {#each targetTypes as t (t.value)}
            <button
              type="button"
              class="rounded-lg border px-2.5 py-2 text-left transition {targetType === t.value ? 'border-accent/50 bg-accentsoft' : 'border-line bg-surface hover:border-linestrong'}"
              aria-pressed={targetType === t.value}
              onclick={() => setTargetType(t.value)}
            >
              <div class="flex items-center justify-between gap-1">
                <span class="text-[12px] font-semibold text-ink">{t.label}</span>
                {#if targetType === t.value}<Check size={12} class="shrink-0 text-accent" />{/if}
              </div>
              <div class="mt-0.5 text-[10px] leading-snug text-muted">{t.desc}</div>
            </button>
          {/each}
        </div>
      </div>
    {:else}
      <div class="space-y-3 rounded-xl border border-bad/20 bg-badsoft/40 p-3.5">
        <p class="text-[12px] leading-relaxed text-ink2">
          Quit habits track clean days and let you log every slip with its time, duration, severity and trigger. Each slip adds to a harm score so you can see which times and triggers cost you the most.
        </p>
        <div>
          <label class="label" for="habit-quit-reason">Why do you want to quit?</label>
          <textarea
            id="habit-quit-reason"
            class="input min-h-[56px] resize-y !py-2"
            placeholder="Your reasons — health, focus, relationships, self-respect…"
            bind:value={quitReason}
          ></textarea>
          <p class="mt-1 text-[10.5px] text-muted">Shown on your quit dashboard when an urge hits.</p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="habit-harm-slip">Harm points per slip</label>
            <input
              id="habit-harm-slip"
              type="number"
              class="input"
              aria-label="Harm points per slip"
              min="0"
              step="0.5"
              bind:value={harmPerSlip}
            />
          </div>
          <div>
            <label class="label" for="habit-harm-minute">Harm points per minute</label>
            <input
              id="habit-harm-minute"
              type="number"
              class="input"
              aria-label="Harm points per minute"
              min="0"
              step="0.5"
              bind:value={harmPerMinute}
            />
          </div>
        </div>
        <p class="text-[10.5px] leading-relaxed text-muted">
          Harm score = times logged × per-slip points + minutes logged × per-minute points. For example, 5 per slip and 1 per minute makes a 2×, 30-minute slip cost 40 points.
        </p>
      </div>
    {/if}

    {#if kind === "build" && (targetType === "count" || targetType === "duration")}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="habit-target">{targetType === "duration" ? "Minutes per day" : "Daily target"}</label>
          <input
            id="habit-target"
            type="number"
            class="input"
            aria-label={targetType === "duration" ? "Minutes per day" : "Daily target"}
            min="0.5"
            step={targetType === "duration" ? "5" : "0.5"}
            bind:value={targetValue}
          />
        </div>
        {#if targetType === "count"}
          <div>
            <label class="label" for="habit-unit">Unit</label>
            <input id="habit-unit" class="input" bind:value={unit} placeholder="glasses, pages, steps…" />
          </div>
        {:else}
          <div class="flex items-end pb-1">
            <p class="text-[12px] leading-relaxed text-muted">Log time in minutes. Small logs add up to the daily target.</p>
          </div>
        {/if}
      </div>
    {/if}

    {#if kind === "build" && targetType === "weekly"}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="habit-weekly">Times per week</label>
          <select id="habit-weekly" class="input" value={timesPerWeek} onchange={(e) => (timesPerWeek = Number((e.currentTarget as HTMLSelectElement).value))}>
            {#each [1, 2, 3, 4, 5, 6, 7] as n (n)}
              <option value={n}>{n} {n === 1 ? "time" : "times"} per week</option>
            {/each}
          </select>
        </div>
        <div class="flex items-end pb-1">
          <p class="text-[12px] leading-relaxed text-muted">Each check-in counts as one day this week.</p>
        </div>
      </div>
    {/if}

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <span class="label">Color</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each habitColors as c (c)}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
              style="background:{c};--tw-ring-color:{c}"
              aria-label={`Color ${c}`}
              aria-pressed={color === c}
              onclick={() => (color = c)}
            >
              {#if color === c}<Check size={13} class="text-white" />{/if}
            </button>
          {/each}
        </div>
      </div>
      <div>
        <span class="label">Icon</span>
        <div class="flex flex-wrap gap-1.5">
          {#each habitIcons as it (it.id)}
            {@const ItIcon = it.icon}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-lg border transition {icon === it.id ? 'border-accent/50 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
              title={it.label}
              aria-label={it.label}
              aria-pressed={icon === it.id}
              onclick={() => (icon = it.id)}
            >
              <ItIcon size={15} />
            </button>
          {/each}
        </div>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="habit-start">Start date</label>
        <input id="habit-start" type="date" class="input !px-2.5 !py-2 !text-[12px]" aria-label="Start date" bind:value={startDate} />
      </div>
      <div>
        <span class="label">Reminder</span>
        <div class="flex items-center gap-2">
          <label class="flex h-9 cursor-pointer items-center gap-2 rounded-[8px] border border-line bg-surface px-2.5 text-[12px] text-ink2">
            <input type="checkbox" class="accent-[var(--accent)]" aria-label="Remind me" bind:checked={reminderEnabled} />
            Remind me
          </label>
          <input
            id="habit-reminder"
            type="time"
            class="input !w-auto flex-1 !px-2.5 !py-2 !text-[12px]"
            bind:value={reminderTime}
            disabled={!reminderEnabled}
            aria-label="Reminder time"
          />
        </div>
        <p class="mt-1 text-[10px] text-muted">Shows a toast while Persona is open, until you check in that day.</p>
      </div>
    </div>

    <div>
      <label class="label" for="habit-notes">Notes</label>
      <textarea id="habit-notes" class="input min-h-[56px] resize-y !py-2" bind:value={notes} placeholder="Why this habit matters, or how you want to do it…"></textarea>
    </div>

    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>
        {busy ? "Saving…" : isEdit ? "Save habit" : "Create habit"}
      </button>
    </div>
  {/snippet}
</Modal>
