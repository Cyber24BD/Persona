<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { Notebook } from "../../../bindings/persona/internal/modules/notes/models";
  import { notebookColors } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check } from "lucide-svelte";

  let {
    notebook = null,
    onclose,
    onsaved,
  }: {
    notebook?: Notebook | null;
    onclose: () => void;
    onsaved?: (nb: Notebook) => void;
  } = $props();

  const initial = untrack(() => notebook);
  const isEdit = initial != null;

  let name = $state(initial?.name ?? "");
  let color = $state(initial?.color || notebookColors[0]);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Notebook name is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const saved = isEdit
        ? await NotesService.UpdateNotebook({
            id: initial!.id,
            name: name.trim(),
            color,
            position: initial!.position,
          })
        : await NotesService.CreateNotebook({
            id: 0,
            name: name.trim(),
            color,
            position: 0,
          });
      toasts.success(isEdit ? "Notebook saved" : "Notebook created");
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
  title={isEdit ? "Edit notebook" : "New notebook"}
  subtitle={isEdit ? "" : "Group related notes in a colored notebook."}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="notebook-name">Name</label>
      <input
        id="notebook-name"
        class="input"
        bind:value={name}
        placeholder="For example: Work, Ideas, Journal"
        use:focusOnMount
      />
    </div>

    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap items-center gap-1.5">
        {#each notebookColors as c (c)}
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
            style="background:{c};--tw-ring-color:{c}"
            aria-label={`Color ${c}`}
            aria-pressed={color === c}
            onclick={() => (color = c)}
          >
            {#if color === c}<Check size={13} class="text-white" />{/if}
          </button>
        {/each}
        <label class="ml-1 inline-flex min-h-8 cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 text-[11px] text-muted hover:border-linestrong hover:text-ink">
          <input
            type="color"
            class="h-8 w-8 cursor-pointer border-0 bg-transparent p-0"
            value={color}
            aria-label="Custom notebook color"
            oninput={(e) => (color = (e.currentTarget as HTMLInputElement).value)}
          />
          Custom
        </label>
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
        {busy ? "Saving…" : isEdit ? "Save notebook" : "Create notebook"}
      </button>
    </div>
  {/snippet}
</Modal>
