<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { SkillGoal } from "../../../bindings/persona/internal/modules/skills/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    skillId,
    goal = null,
    onclose,
    onsaved,
  }: {
    skillId: number;
    goal?: SkillGoal | null;
    onclose: () => void;
    onsaved?: (g: SkillGoal) => void;
  } = $props();

  const initial = untrack(() => goal);
  const isEdit = initial != null;
  let title = $state(initial?.title ?? "");
  let dueDate = $state(initial?.dueDate ?? "");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Goal title is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        skillId,
        title: title.trim(),
        done: initial?.done ?? false,
        dueDate: dueDate || "",
        position: initial?.position ?? 0,
      };
      const saved = isEdit ? await SkillsService.UpdateGoal(payload) : await SkillsService.CreateGoal(payload);
      toasts.success(isEdit ? "Goal saved" : "Goal added");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={isEdit ? "Edit goal" : "Add goal"} subtitle="Milestones make progress concrete." onclose={busy ? () => {} : onclose}>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="goal-title">Goal</label>
      <input id="goal-title" class="input" bind:value={title} placeholder="For example: Build a small CLI app" use:focusOnMount />
    </div>
    <div>
      <label class="label" for="goal-due">Due date (optional)</label>
      <input id="goal-due" type="date" class="input" aria-label="Due date" bind:value={dueDate} />
    </div>
    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save goal" : "Add goal"}
      </button>
    </div>
  {/snippet}
</Modal>
