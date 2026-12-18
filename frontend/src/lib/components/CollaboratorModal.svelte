<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Collaborator, CollaboratorInput } from "../../../bindings/persona/internal/modules/projects/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    projectId,
    collaborator = null,
    onclose,
    onsaved,
  }: {
    projectId: number;
    collaborator?: Collaborator | null;
    onclose: () => void;
    onsaved?: (c: Collaborator) => void;
  } = $props();

  const initial = untrack(() => collaborator);
  const isEdit = initial != null;
  let name = $state(initial?.name ?? "");
  let role = $state(initial?.role ?? "");
  let email = $state(initial?.email ?? "");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Collaborator name is required.";
      return;
    }
    busy = true;
    error = "";
    const payload: CollaboratorInput = {
      id: initial?.id ?? 0,
      projectId,
      name: name.trim(),
      role: role.trim(),
      email: email.trim(),
    };
    try {
      const saved = isEdit
        ? await ProjectsService.UpdateCollaborator(payload)
        : await ProjectsService.AddCollaborator(payload);
      toasts.success(isEdit ? "Collaborator updated" : "Collaborator added");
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
  title={isEdit ? "Edit collaborator" : "Add collaborator"}
  subtitle={isEdit ? "" : "Track who is helping on this project and how to reach them."}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="collab-name">Name</label>
      <input id="collab-name" class="input" bind:value={name} placeholder="For example: Maya Chen" use:focusOnMount />
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="collab-role">Role</label>
        <input id="collab-role" class="input" bind:value={role} placeholder="Designer, developer, client…" />
      </div>
      <div>
        <label class="label" for="collab-email">Email</label>
        <input id="collab-email" type="email" class="input" bind:value={email} placeholder="name@example.com" />
      </div>
    </div>
    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>
        {busy ? "Saving…" : isEdit ? "Save collaborator" : "Add collaborator"}
      </button>
    </div>
  {/snippet}
</Modal>
