<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { Habit } from "../../../bindings/persona/internal/modules/habits/models";
  import { slipTriggers } from "../habits";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { ShieldCheck, Waves, Clock } from "lucide-svelte";

  let {
    habit,
    date = "",
    onclose,
    onsaved,
  }: {
    habit: Habit;
    date?: string;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  function nowClock(): string {
    const d = new Date();
    return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  }

  const initial = untrack(() => ({ date: date || todayISO() }));
  const intensityLabels = ["", "Mild", "Noticeable", "Strong", "Very strong", "Overwhelming"];

  let day = $state(initial.date);
  let time = $state(initial.date === todayISO() ? nowClock() : "");
  let intensity = $state(3);
  let trigger = $state("");
  let note = $state("");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!day) {
      error = "Pick a date.";
      return;
    }
    if (day > todayISO()) {
      error = "Future urges cannot be logged.";
      return;
    }
    busy = true;
    error = "";
    try {
      await HabitsService.SaveHabitUrge({
        habitId: habit.id,
        date: day,
        time: time || "",
        intensity,
        trigger: trigger.trim(),
        note: note.trim(),
      });
      toasts.success("Urge resisted — that is a win");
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
  title="Urge surfing"
  subtitle={`${habit.name} · log an urge you rode out instead of acting on it`}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-4" onsubmit={save}>
    <div class="rounded-xl border border-ok/25 bg-oksoft/70 px-3.5 py-3">
      <div class="flex items-start gap-2.5">
        <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-oksoft text-ok"><Waves size={15} /></span>
        <div>
          <p class="text-[12.5px] font-semibold text-ink">Urges rise, peak and pass — usually within 10–20 minutes.</p>
          <p class="mt-0.5 text-[11.5px] leading-relaxed text-muted">Breathe slowly, delay the decision, and remove yourself from the trigger. Logging the win makes the next urge easier.</p>
        </div>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="urge-date">Date</label>
        <input id="urge-date" type="date" class="input" max={todayISO()} aria-label="Urge date" bind:value={day} />
      </div>
      <div>
        <label class="label" for="urge-time">Time</label>
        <input id="urge-time" type="time" class="input" aria-label="Urge time" bind:value={time} />
        <p class="mt-1 flex items-center gap-1 text-[10.5px] text-muted"><Clock size={11} /> Optional, but it improves your trigger analysis.</p>
      </div>
    </div>

    <div>
      <span class="label">How strong was the urge?</span>
      <div class="grid grid-cols-5 gap-1.5">
        {#each [1, 2, 3, 4, 5] as n (n)}
          <button
            type="button"
            class="flex flex-col items-center gap-0.5 rounded-lg border px-1 py-2 text-center transition {intensity === n ? 'border-ok/50 bg-oksoft text-ok' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={intensity === n}
            title={intensityLabels[n]}
            onclick={() => (intensity = n)}
          >
            <span class="num text-[14px] font-semibold leading-none">{n}</span>
            <span class="text-[9px] font-semibold uppercase tracking-[0.03em]">{intensityLabels[n]}</span>
          </button>
        {/each}
      </div>
    </div>

    <div>
      <label class="label" for="urge-trigger">What set it off?</label>
      <div class="flex flex-wrap gap-1.5">
        {#each slipTriggers as t (t)}
          <button
            type="button"
            class="inline-flex min-h-8 items-center rounded-full border px-2.5 py-1 text-[11.5px] font-medium transition {trigger === t ? 'border-warn/50 bg-warnsoft text-warn' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={trigger === t}
            onclick={() => (trigger = trigger === t ? "" : t)}
          >
            {t}
          </button>
        {/each}
      </div>
      <input id="urge-trigger" class="input mt-2 !py-2 !text-[12px]" maxlength="80" placeholder="Or type your own trigger…" aria-label="Custom trigger" bind:value={trigger} />
    </div>

    <div>
      <label class="label" for="urge-note">What helped you get through it?</label>
      <textarea id="urge-note" class="input min-h-[60px] resize-y !py-2" placeholder="Breathing, a walk, calling someone, leaving the room…" bind:value={note}></textarea>
    </div>

    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}><ShieldCheck size={14} /> {busy ? "Saving…" : "I resisted"}</button>
    </div>
  {/snippet}
</Modal>
