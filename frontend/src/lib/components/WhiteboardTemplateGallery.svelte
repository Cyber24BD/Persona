<script lang="ts">
  import Modal from "./Modal.svelte";
  import WhiteboardTemplateGrid from "./WhiteboardTemplateGrid.svelte";
  import type { TemplateInfo } from "../../../bindings/persona/internal/modules/whiteboards/models";

  let {
    templates,
    onpick,
    onclose,
  }: {
    templates: TemplateInfo[];
    onpick: (templateId: string) => void;
    onclose: () => void;
  } = $props();

  let selected = $state("");

  const insertable = $derived(templates.filter((t) => t.id !== "blank"));
  const current = $derived(templates.find((t) => t.id === selected));
</script>

<Modal
  title="Add a template"
  subtitle="Drop a ready-made planning layout into the center of this board. Everything can be edited or undone."
  {onclose}
  wide
>
  <div class="max-h-[54vh] overflow-y-auto pr-1">
    <WhiteboardTemplateGrid templates={insertable} {selected} onselect={(id) => (selected = id)} />
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if current}
        {current.name} · {current.nodeCount} blocks · {current.edgeCount} connectors
      {:else}
        Pick a layout to insert
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button type="button" class="btn-secondary" onclick={onclose}>Cancel</button>
      <button type="button" class="btn-accent" disabled={!selected} onclick={() => selected && onpick(selected)}>
        Insert template
      </button>
    </div>
  {/snippet}
</Modal>
