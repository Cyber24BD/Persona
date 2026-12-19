<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit } from "../../../bindings/persona/internal/modules/habits/models";
  import { moods } from "../habits";
  import { formatDay } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    habit,
    date,
    value,
    note = "",
    mood = 0,
    onclose,
    onsaved,
  }: {
    habit: Habit;
    date: string;
    value: number;
    note?: string;
    mood?: number;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  const initial = untrack(() => ({ note, mood }));
  let noteText = $state(initial.note);
  let moodValue = $state(initial.mood);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    try {
      await HabitsService.SetHabitLog({
        habitId: habit.id,
        date,
        value,
        note: noteText.trim(),
        mood: moodValue,
      });
      toasts.success("Note saved");
      onsaved?.();
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Check-in note" subtitle={`${habit.name} · ${formatDay(date, true)}`} onclose={busy ? () => {} : onclose}>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="habit-checkin-note">Note</label>
      <textarea
        id="habit-checkin-note"
        class="input min-h-[84px] resize-y !py-2"
        bind:value={noteText}
        placeholder="How did it go? (optional)"
        use:focusOnMount
      ></textarea>
    </div>
    <div>
      <span class="label">Mood</span>
      <div class="flex flex-wrap gap-1.5">
        {#each moods as m (m.value)}
          <button
            type="button"
            class="flex min-h-9 items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-[12px] transition {moodValue === m.value ? 'border-accent/50 bg-accentsoft text-ink' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={moodValue === m.value}
            title={m.label}
            onclick={() => (moodValue = moodValue === m.value ? 0 : m.value)}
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
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : "Save note"}</button>
    </div>
  {/snippet}
</Modal>
