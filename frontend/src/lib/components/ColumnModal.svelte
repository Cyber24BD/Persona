<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Column } from "../../../bindings/persona/internal/modules/projects/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    column,
    onclose,
    onsaved,
  }: {
    column: Column;
    onclose: () => void;
    onsaved: () => void;
  } = $props();

  const initial = untrack(() => column);
  let name = $state(initial.name);
  let wipLimit = $state(initial.wipLimit);
  let isDone = $state(initial.isDone);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Column name is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      await ProjectsService.UpdateColumn({ id: column.id, name: name.trim(), wipLimit: Math.max(0, Number(wipLimit) || 0), isDone });
      toasts.success("Column updated");
      onsaved();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Edit column" onclose={busy ? () => {} : onclose}>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="column-name">Name</label>
      <input id="column-name" class="input" aria-label="Column name" bind:value={name} placeholder="Column name" />
    </div>
    <div>
      <label class="label" for="column-wip">WIP limit (0 = no limit)</label>
      <input id="column-wip" type="number" min="0" class="input" aria-label="WIP limit" bind:value={wipLimit} />
    </div>
    <label class="flex min-h-8 cursor-pointer items-start gap-2.5 rounded-lg border border-line bg-surface2/40 px-3 py-2.5">
      <input type="checkbox" class="mt-0.5 accent-[var(--accent)]" aria-label="Done column" bind:checked={isDone} />
      <span class="text-[13px] leading-snug text-ink2">
        <span class="block font-medium text-ink">Done column</span>
        Cards moved here are marked done. Cards moved out become open again.
      </span>
    </label>
    {#if error}<p class="text-xs text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>{busy ? "Saving…" : "Save column"}</button>
    </div>
  {/snippet}
</Modal>
