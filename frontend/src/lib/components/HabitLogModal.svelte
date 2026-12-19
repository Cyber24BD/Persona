<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit, HabitLog } from "../../../bindings/persona/internal/modules/habits/models";
  import { formatHabitValue, habitTargetText, moods } from "../habits";
  import { todayISO, formatDay } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Trash2 } from "lucide-svelte";

  let {
    habit,
    date = "",
    log = null,
    onclose,
    onsaved,
  }: {
    habit: Habit;
    date?: string;
    log?: HabitLog | null;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  const initial = untrack(() => ({ date: date || todayISO(), log, habit }));
  const existing = initial.log != null;
  const isBinary = initial.habit.kind === "avoid" || initial.habit.targetType === "check" || initial.habit.targetType === "weekly";
  const isAvoid = initial.habit.kind === "avoid";

  let day = $state(initial.date);
  let done = $state(isAvoid ? initial.log?.value === 1 : (initial.log?.value ?? 0) >= 1);
  let slipped = $state(isAvoid && initial.log != null && initial.log.value < 1);
  let value = $state<number>(initial.log?.value ?? 0);
  let note = $state(initial.log?.note ?? "");
  let mood = $state(initial.log?.mood ?? 0);
  let busy = $state(false);
  let error = $state("");

  function pickClean() {
    done = true;
    slipped = false;
  }
  function pickSlipped() {
    done = false;
    slipped = true;
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!day) {
      error = "Pick a date.";
      return;
    }
    busy = true;
    error = "";
    let v = Number(value) || 0;
    if (isAvoid) {
      v = slipped ? 0 : 1;
    } else if (isBinary) {
      if (!done && !existing) {
        error = "Mark the day as done to save a check-in.";
        busy = false;
        return;
      }
      v = done ? 1 : 0;
    }
    if (!isBinary && v < 0) {
      error = "Value cannot be negative.";
      busy = false;
      return;
    }
    try {
      await HabitsService.SetHabitLog({
        habitId: habit.id,
        date: day,
        value: v,
        note: note.trim(),
        mood,
      });
      toasts.success(existing ? "Check-in saved" : "Check-in logged");
      onsaved?.();
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function removeLog() {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await HabitsService.DeleteHabitLog(habit.id, day);
      toasts.success("Check-in removed");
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
  title={existing ? "Edit check-in" : "Log for another day"}
  subtitle={`${habit.name} · ${habitTargetText(habit)}`}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="habit-log-date">Date</label>
      {#if existing}
        <div class="input flex items-center !bg-surface2/60 !text-ink2">{formatDay(day, true)}</div>
      {:else}
        <input id="habit-log-date" type="date" class="input" max={todayISO()} aria-label="Date" bind:value={day} />
      {/if}
    </div>

    {#if isAvoid}
      <div>
        <span class="label">How did it go?</span>
        <div class="grid grid-cols-2 gap-2">
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-[13px] font-medium transition {!slipped ? 'border-ok/50 bg-oksoft text-ok' : 'border-line bg-surface text-muted hover:border-linestrong'}"
            aria-pressed={!slipped}
            onclick={pickClean}
          >
            Stayed clean
          </button>
          <button
            type="button"
            class="rounded-lg border px-3 py-2 text-[13px] font-medium transition {slipped ? 'border-bad/50 bg-badsoft text-bad' : 'border-line bg-surface text-muted hover:border-linestrong'}"
            aria-pressed={slipped}
            onclick={pickSlipped}
          >
            Slipped
          </button>
        </div>
      </div>
    {:else if isBinary}
      <div>
        <span class="label">{habit.targetType === "weekly" ? "Did you do it this day?" : "Done on this day?"}</span>
        <label class="flex h-10 cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 text-[13px] text-ink">
          <input type="checkbox" class="accent-[var(--accent)]" aria-label="Done" bind:checked={done} />
          {habit.targetType === "weekly" ? "Did it" : "Done"}
        </label>
      </div>
    {:else}
      <div>
        <label class="label" for="habit-log-value">
          {habit.targetType === "duration" ? "Minutes" : habit.unit ? `Amount (${habit.unit})` : "Amount"}
        </label>
        <input
          id="habit-log-value"
          type="number"
          class="input"
          aria-label={habit.targetType === "duration" ? "Minutes" : habit.unit ? `Amount (${habit.unit})` : "Amount"}
          min="0"
          step={habit.targetType === "duration" ? "5" : "0.5"}
          bind:value={value}
        />
        <p class="mt-1 text-[11px] text-muted">Target: {formatHabitValue(habit.targetValue)} {habit.unit || (habit.targetType === "duration" ? "min" : "")}</p>
      </div>
    {/if}

    <div>
      <label class="label" for="habit-log-note">Note</label>
      <textarea id="habit-log-note" class="input min-h-[72px] resize-y !py-2" bind:value={note} placeholder="Optional note about this day…"></textarea>
    </div>

    <div>
      <span class="label">Mood</span>
      <div class="flex flex-wrap gap-1.5">
        {#each moods as m (m.value)}
          <button
            type="button"
            class="flex min-h-9 items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-[12px] transition {mood === m.value ? 'border-accent/50 bg-accentsoft text-ink' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={mood === m.value}
            title={m.label}
            onclick={() => (mood = mood === m.value ? 0 : m.value)}
          >
            <span class="text-base leading-none">{m.emoji}</span>
            <span>{m.label}</span>
          </button>
        {/each}
      </div>
    </div>

    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div>
      {#if existing}
        <button class="btn-danger" onclick={removeLog} disabled={busy}><Trash2 size={13} /> Delete check-in</button>
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : "Save check-in"}</button>
    </div>
  {/snippet}
</Modal>
