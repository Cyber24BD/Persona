<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import MarkdownView from "./MarkdownView.svelte";
  import { focusOnMount } from "../actions";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { ProjectUpdate, ProjectUpdateInput } from "../../../bindings/persona/internal/modules/projects/models";
  import { projectUpdateKindMeta, projectUpdateKinds } from "../projectStyle";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Eye, Pencil } from "lucide-svelte";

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
  let preview = $state(false);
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
      <div class="mb-1 flex items-center justify-between">
        <label class="label !mb-0" for="update-body">Details</label>
        <button
          type="button"
          class="btn-ghost !h-7 !px-2"
          aria-pressed={preview}
          onclick={() => (preview = !preview)}
        >
          {#if preview}<Pencil size={13} /> Write{:else}<Eye size={13} /> Preview{/if}
        </button>
      </div>
      {#if preview}
        <div class="min-h-[120px] rounded-[8px] border border-line bg-surface2/40 px-3.5 py-3">
          {#if bodyMd.trim()}
            <MarkdownView content={bodyMd} />
          {:else}
            <p class="text-[13px] text-muted">Nothing to preview yet.</p>
          {/if}
        </div>
      {:else}
        <textarea
          id="update-body"
          class="input min-h-[120px] resize-y !py-2 !leading-relaxed"
          bind:value={bodyMd}
          placeholder="What changed? Markdown is supported — lists, links, **emphasis** and headings."
        ></textarea>
      {/if}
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
