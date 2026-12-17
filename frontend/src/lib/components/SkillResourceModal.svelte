<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { SkillResource } from "../../../bindings/persona/internal/modules/skills/models";
  import { resourceKinds, resourceStatuses } from "../skills";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    skillId,
    resource = null,
    onclose,
    onsaved,
  }: {
    skillId: number;
    resource?: SkillResource | null;
    onclose: () => void;
    onsaved?: (r: SkillResource) => void;
  } = $props();

  const initial = untrack(() => resource);
  const isEdit = initial != null;
  let title = $state(initial?.title ?? "");
  let url = $state(initial?.url ?? "");
  let kind = $state(initial?.kind ?? "link");
  let status = $state(initial?.status ?? "planned");
  let notes = $state(initial?.notes ?? "");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Resource title is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        skillId,
        title: title.trim(),
        url: url.trim(),
        kind,
        status,
        notes: notes.trim(),
      };
      const saved = isEdit ? await SkillsService.UpdateResource(payload) : await SkillsService.CreateResource(payload);
      toasts.success(isEdit ? "Resource saved" : "Resource added");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={isEdit ? "Edit resource" : "Add resource"} subtitle="Links, books, courses and docs to learn from." onclose={busy ? () => {} : onclose}>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="resource-title">Title</label>
      <input id="resource-title" class="input" bind:value={title} placeholder="For example: Official Go tour" use:focusOnMount />
    </div>
    <div>
      <label class="label" for="resource-url">URL (optional)</label>
      <input id="resource-url" type="url" class="input" bind:value={url} placeholder="https://…" />
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="resource-kind">Type</label>
        <select id="resource-kind" class="input" bind:value={kind}>
          {#each resourceKinds as k (k.value)}
            <option value={k.value}>{k.label}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="resource-status">Status</label>
        <select id="resource-status" class="input" bind:value={status}>
          {#each resourceStatuses as s (s.value)}
            <option value={s.value}>{s.label}</option>
          {/each}
        </select>
      </div>
    </div>
    <div>
      <label class="label" for="resource-notes">Notes (optional)</label>
      <textarea id="resource-notes" class="input min-h-[72px] resize-y !py-2" bind:value={notes} placeholder="Why this resource, where to start…"></textarea>
    </div>
    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save resource" : "Add resource"}
      </button>
    </div>
  {/snippet}
</Modal>
