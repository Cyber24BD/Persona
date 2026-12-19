<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import WhiteboardTemplateGrid from "./WhiteboardTemplateGrid.svelte";
  import type {
    TemplateInfo,
    WhiteboardDetail,
  } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import * as Wb from "../../../bindings/persona/whiteboardservice";
  import { accentColors } from "../whiteboard";
  import { errorMessage } from "../format";
  import { LoaderCircle, Plus } from "lucide-svelte";

  let {
    templates,
    initialTemplate = "blank",
    oncreated,
    onclose,
  }: {
    templates: TemplateInfo[];
    initialTemplate?: string;
    oncreated: (detail: WhiteboardDetail) => void;
    onclose: () => void;
  } = $props();

  const startingTpl = untrack(
    () => templates.find((t) => t.id === initialTemplate) ?? templates.find((t) => t.id === "blank"),
  );
  let templateId = $state(startingTpl?.id ?? "blank");
  let title = $state(startingTpl && startingTpl.id !== "blank" ? startingTpl.name : "");
  let titleTouched = startingTpl != null && startingTpl.id !== "blank";
  let description = $state(startingTpl && startingTpl.id !== "blank" ? startingTpl.description : "");
  let background = $state(startingTpl?.background ?? "dots");
  let accent = $state(startingTpl?.accent ?? "#4f46e5");
  let busy = $state(false);
  let error = $state("");

  const current = $derived(templates.find((t) => t.id === templateId));

  function choose(id: string) {
    const prev = templates.find((t) => t.id === templateId);
    templateId = id;
    const next = templates.find((t) => t.id === id);
    if (!next) return;
    if (!titleTouched || title.trim() === "" || title.trim() === prev?.name) {
      title = next.id === "blank" ? "" : next.name;
      titleTouched = false;
    }
    if (!description.trim() || description.trim() === prev?.description) {
      description = next.id === "blank" ? "" : next.description;
    }
    background = next.background;
    accent = next.accent;
  }

  async function submit() {
    if (busy) return;
    busy = true;
    error = "";
    try {
      const detail = await Wb.CreateWhiteboard({
        id: 0,
        title: title.trim() || (templateId === "blank" ? "Untitled board" : current?.name ?? "Untitled board"),
        description: description.trim(),
        background,
        accent,
        pinned: false,
        template: templateId,
      });
      oncreated(detail);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title="New whiteboard"
  subtitle="Start blank or pick a planning layout. Every block and connector stays editable."
  {onclose}
  wide
>
  <form
    class="space-y-4"
    onsubmit={(e) => {
      e.preventDefault();
      void submit();
    }}
  >
    <div class="grid gap-3 sm:grid-cols-[1fr_200px]">
      <div>
        <label class="label" for="wb-new-title">Board title</label>
        <input
          id="wb-new-title"
          class="input"
          placeholder={templateId === "blank" ? "Untitled board" : current?.name ?? "Board title"}
          bind:value={title}
          oninput={() => (titleTouched = true)}
        />
      </div>
      <div>
        <label class="label" for="wb-new-desc">Description</label>
        <input id="wb-new-desc" class="input" placeholder="Optional context" bind:value={description} />
      </div>
    </div>

    <div>
      <div class="mb-2 flex items-center justify-between gap-2">
        <span class="label !mb-0">Template</span>
        <span class="text-[11px] text-muted">Click to preview and seed the canvas</span>
      </div>
      <div class="max-h-[40vh] overflow-y-auto pr-1">
        <WhiteboardTemplateGrid {templates} selected={templateId} onselect={choose} compact />
      </div>
    </div>

    <div class="flex flex-wrap items-end justify-between gap-4 border-t border-line pt-4">
      <div class="flex flex-wrap items-end gap-5">
        <div>
          <span class="label">Canvas background</span>
          <div class="flex items-center gap-1 rounded-lg border border-line bg-surface2/60 p-1">
            {#each [{ id: "dots", label: "Dots" }, { id: "grid", label: "Grid" }, { id: "plain", label: "Plain" }] as bg (bg.id)}
              <button
                type="button"
                class="min-h-8 rounded-md px-2.5 py-1 text-[12px] font-medium transition
                  {background === bg.id ? 'bg-surface text-ink shadow-card' : 'text-muted hover:text-ink'}"
                onclick={() => (background = bg.id)}
              >
                {bg.label}
              </button>
            {/each}
          </div>
        </div>
        <div>
          <span class="label">Board accent</span>
          <div class="flex flex-wrap items-center gap-1.5">
            {#each accentColors as c (c.value)}
              <button
                type="button"
                class="h-8 w-8 rounded-full border-2 transition hover:scale-110
                  {accent.toLowerCase() === c.value.toLowerCase() ? 'border-ink scale-110' : 'border-transparent'}"
                style="background:{c.value}"
                title={c.label}
                aria-label={c.label}
                onclick={() => (accent = c.value)}
              ></button>
            {/each}
          </div>
        </div>
      </div>
      {#if error}
        <p class="w-full rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
      {/if}
    </div>
  </form>

  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if templateId === "blank"}
        A clean canvas with full toolset.
      {:else if current}
        {current.nodeCount} blocks · {current.edgeCount} connectors
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="button" class="btn-accent" onclick={submit} disabled={busy}>
        {#if busy}
          <LoaderCircle size={15} class="animate-spin" /> Creating…
        {:else}
          <Plus size={15} /> Create whiteboard
        {/if}
      </button>
    </div>
  {/snippet}
</Modal>
