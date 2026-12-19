<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitSlip } from "../../../bindings/persona/internal/modules/habits/models";
  import { slipHarm, formatPoints, formatHabitValue, slipSeverities, slipSeverityMeta, slipTriggers, moods } from "../habits";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Trash2, Clock, Timer, Hash, ShieldAlert } from "lucide-svelte";

  let {
    habit,
    slip = null,
    date = "",
    onclose,
    onsaved,
  }: {
    habit: Habit;
    slip?: HabitSlip | null;
    date?: string;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  function nowClock(): string {
    const d = new Date();
    return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  }

  const initial = untrack(() => ({ slip, habit, date }));
  const existing = initial.slip != null;
  const startDay = initial.slip?.date || initial.date || todayISO();

  let day = $state(startDay);
  let time = $state(initial.slip ? initial.slip.time : startDay === todayISO() ? nowClock() : "");
  let amount = $state<number>(initial.slip?.amount ?? 1);
  let durationMin = $state<number>(initial.slip?.durationMin ?? 0);
  let severity = $state<number>(initial.slip?.severity ?? 3);
  let trigger = $state(initial.slip?.trigger ?? "");
  let moodBefore = $state(initial.slip?.moodBefore ?? 0);
  let moodAfter = $state(initial.slip?.moodAfter ?? 0);
  let note = $state(initial.slip?.note ?? "");
  let busy = $state(false);
  let error = $state("");

  const preview = $derived(slipHarm(habit, Number(amount) || 0, Number(durationMin) || 0));
  const sevMeta = $derived(slipSeverityMeta(severity));

  function pickTrigger(value: string) {
    trigger = trigger === value ? "" : value;
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!day) {
      error = "Pick a date.";
      return;
    }
    if (day > todayISO()) {
      error = "Future slips cannot be logged.";
      return;
    }
    const amt = Number(amount);
    if (!Number.isFinite(amt) || amt <= 0) {
      error = "Enter how many times (greater than zero).";
      return;
    }
    const dur = Number(durationMin) || 0;
    if (dur < 0) {
      error = "Time spent cannot be negative.";
      return;
    }
    busy = true;
    error = "";
    try {
      await HabitsService.SaveHabitSlip({
        id: initial.slip?.id ?? 0,
        habitId: habit.id,
        date: day,
        time: time || "",
        amount: amt,
        durationMin: dur,
        severity,
        trigger: trigger.trim(),
        moodBefore,
        moodAfter,
        note: note.trim(),
      });
      toasts.success(existing ? "Slip updated" : "Slip logged");
      onsaved?.();
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function removeSlip() {
    if (busy || !initial.slip) return;
    busy = true;
    error = "";
    try {
      await HabitsService.DeleteHabitSlip(initial.slip.id);
      toasts.success("Slip removed");
      onsaved?.();
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={existing ? "Edit slip" : "Log a slip"}
  subtitle={`${habit.name} · logging honestly is how the pattern becomes visible`}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-4" onsubmit={save}>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="slip-date">Date</label>
        <input id="slip-date" type="date" class="input" max={todayISO()} aria-label="Slip date" bind:value={day} />
      </div>
      <div>
        <label class="label" for="slip-time">Time of day</label>
        <input id="slip-time" type="time" class="input" aria-label="Slip time" bind:value={time} />
        <p class="mt-1 flex items-center gap-1 text-[10.5px] text-muted"><Clock size={11} /> Leave empty if you are not sure when it happened.</p>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="slip-amount">How many times?</label>
        <div class="relative">
          <Hash size={13} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
          <input
            id="slip-amount"
            type="number"
            class="input !pl-8"
            aria-label="How many times"
            min="0.5"
            step="1"
            bind:value={amount}
          />
        </div>
        <p class="mt-1 text-[10.5px] text-muted">One entry per slip, or count the times in a single episode.</p>
      </div>
      <div>
        <label class="label" for="slip-duration">Time spent (minutes)</label>
        <div class="relative">
          <Timer size={13} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
          <input
            id="slip-duration"
            type="number"
            class="input !pl-8"
            aria-label="Time spent in minutes"
            min="0"
            step="5"
            bind:value={durationMin}
          />
        </div>
        <p class="mt-1 text-[10.5px] text-muted">Use 0 if you did not track the time.</p>
      </div>
    </div>

    <div class="rounded-xl border border-bad/25 bg-badsoft/60 px-3.5 py-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="text-[12px] font-semibold text-ink">Harm impact of this slip</span>
        <span class="num text-[16px] font-semibold text-bad">{formatPoints(preview)} pts</span>
      </div>
      <p class="mt-1.5 text-[11px] leading-relaxed text-muted">
        {formatHabitValue(amount)} × {formatHabitValue(habit.harmPerSlip)} per slip
        {#if habit.harmPerMinute > 0} + {formatHabitValue(durationMin)} min × {formatHabitValue(habit.harmPerMinute)} per minute{/if}
        {#if habit.harmPerMinute <= 0} · minutes do not add harm for this habit{/if}
      </p>
    </div>

    <div>
      <span class="label">How severe was it?</span>
      <div class="grid grid-cols-5 gap-1.5">
        {#each slipSeverities as s (s.value)}
          <button
            type="button"
            class="flex flex-col items-center gap-0.5 rounded-lg border px-1 py-2 text-center transition {severity === s.value ? 'border-bad/50 bg-badsoft text-bad' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={severity === s.value}
            title={s.desc}
            onclick={() => (severity = s.value)}
          >
            <span class="num text-[14px] font-semibold leading-none">{s.value}</span>
            <span class="text-[9.5px] font-semibold uppercase tracking-[0.04em]">{s.label}</span>
          </button>
        {/each}
      </div>
      <p class="mt-1 text-[10.5px] text-muted">{sevMeta.value} · {sevMeta.desc}</p>
    </div>

    <div>
      <label class="label" for="slip-trigger">What triggered it?</label>
      <div class="flex flex-wrap gap-1.5">
        {#each slipTriggers as t (t)}
          <button
            type="button"
            class="inline-flex min-h-8 items-center rounded-full border px-2.5 py-1 text-[11.5px] font-medium transition {trigger === t ? 'border-warn/50 bg-warnsoft text-warn' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={trigger === t}
            onclick={() => pickTrigger(t)}
          >
            {t}
          </button>
        {/each}
      </div>
      <input id="slip-trigger" class="input mt-2 !py-2 !text-[12px]" maxlength="80" placeholder="Or type your own trigger…" aria-label="Custom trigger" bind:value={trigger} />
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <span class="label">Mood before</span>
        <div class="flex flex-wrap gap-1.5">
          {#each moods as m (m.value)}
            <button
              type="button"
              class="flex min-h-8 items-center gap-1 rounded-lg border px-2 py-1 text-[11.5px] transition {moodBefore === m.value ? 'border-accent/50 bg-accentsoft text-ink' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
              aria-pressed={moodBefore === m.value}
              aria-label={`Mood before: ${m.label}`}
              title={m.label}
              onclick={() => (moodBefore = moodBefore === m.value ? 0 : m.value)}
            >
              <span class="text-sm leading-none">{m.emoji}</span>
            </button>
          {/each}
        </div>
      </div>
      <div>
        <span class="label">Mood after</span>
        <div class="flex flex-wrap gap-1.5">
          {#each moods as m (m.value)}
            <button
              type="button"
              class="flex min-h-8 items-center gap-1 rounded-lg border px-2 py-1 text-[11.5px] transition {moodAfter === m.value ? 'border-accent/50 bg-accentsoft text-ink' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
              aria-pressed={moodAfter === m.value}
              aria-label={`Mood after: ${m.label}`}
              title={m.label}
              onclick={() => (moodAfter = moodAfter === m.value ? 0 : m.value)}
            >
              <span class="text-sm leading-none">{m.emoji}</span>
            </button>
          {/each}
        </div>
      </div>
    </div>

    <div>
      <label class="label" for="slip-note">What happened?</label>
      <textarea
        id="slip-note"
        class="input min-h-[68px] resize-y !py-2"
        placeholder="Where were you, what were you feeling, and what will you do differently next time?"
        bind:value={note}
      ></textarea>
    </div>

    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div>
      {#if existing}
        <button class="btn-danger" onclick={removeSlip} disabled={busy}><Trash2 size={13} /> Delete slip</button>
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}><ShieldAlert size={14} /> {busy ? "Saving…" : existing ? "Save slip" : "Log slip"}</button>
    </div>
  {/snippet}
</Modal>
