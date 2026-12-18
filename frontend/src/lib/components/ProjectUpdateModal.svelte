<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import ArticleEditor from "./ArticleEditor.svelte";
  import { focusOnMount } from "../actions";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { ProjectUpdate, ProjectUpdateInput } from "../../../bindings/persona/internal/modules/projects/models";
  import { projectUpdateKindMeta, projectUpdateKinds } from "../projectStyle";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    projectId,
    update = null,
    onclose,
    onsaved,
  }: {
    projectId: number;
    update?: ProjectUpdate | null;
    onclose: () => void;
    onsaved?: (u: ProjectUpdate) => void;
  } = $props();

  const initial = untrack(() => update);
  const isEdit = initial != null;
  let title = $state(initial?.title ?? "");
  let bodyMd = $state(initial?.bodyMd ?? "");
  let kind = $state(initial?.kind ?? "update");
  let updateDate = $state(initial?.updateDate || todayISO());
  let author = $state(initial?.author ?? "");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Update title is required.";
      return;
    }
    busy = true;
    error = "";
    const payload: ProjectUpdateInput = {
      id: initial?.id ?? 0,
      projectId,
      title: title.trim(),
      bodyMd: bodyMd.trim(),
      kind,
      updateDate,
      author: author.trim(),
    };
    try {
      const saved = isEdit
        ? await ProjectsService.UpdateProjectUpdate(payload)
        : await ProjectsService.AddProjectUpdate(payload);
      toasts.success(isEdit ? "Update saved" : "Update posted");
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
  title={isEdit ? "Edit update" : "New project update"}
  subtitle={isEdit ? "" : "Log progress, milestones, risks or decisions for this project."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="update-title">Title</label>
      <input id="update-title" class="input" bind:value={title} placeholder="For example: Homepage copy approved" use:focusOnMount />
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="update-kind">Kind</label>
        <select id="update-kind" class="input !py-2 !text-[13px]" bind:value={kind}>
          {#each projectUpdateKinds as k (k.value)}
            <option value={k.value}>{k.label}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="update-date">Date</label>
        <input id="update-date" type="date" class="input !px-2.5 !py-2 !text-[12px]" bind:value={updateDate} />
      </div>
      <div>
        <label class="label" for="update-author">Author</label>
        <input id="update-author" class="input !py-2 !text-[13px]" bind:value={author} placeholder="Optional" />
      </div>
    </div>

    <div>
      <div class="mb-1 flex items-baseline justify-between gap-2">
        <label class="label !mb-0" for="update-body">Details</label>
        <span class="text-[11px] text-muted">Article editor · images &amp; video</span>
      </div>
      <ArticleEditor
        id="update-body"
        bind:value={bodyMd}
        minHeight={170}
        placeholder="What changed? Add formatted notes, images or embedded videos."
        ariaLabel="Update details"
      />
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <span class="text-[11px] text-muted">
      {#if updateDate}{projectUpdateKindMeta(kind).label} · {updateDate}{/if}
    </span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save update" : "Post update"}
      </button>
    </div>
  {/snippet}
</Modal>
