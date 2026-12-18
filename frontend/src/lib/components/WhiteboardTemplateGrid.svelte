<script lang="ts">
  import type { TemplateInfo } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import WhiteboardTemplateThumb from "./WhiteboardTemplateThumb.svelte";
  import { Check } from "lucide-svelte";

  let {
    templates,
    selected = "",
    onselect,
    compact = false,
  }: {
    templates: TemplateInfo[];
    selected?: string;
    onselect?: (id: string) => void;
    compact?: boolean;
  } = $props();
</script>

<div class="grid gap-3 {compact ? 'sm:grid-cols-2 lg:grid-cols-3' : 'sm:grid-cols-2'}">
  {#each templates as tpl (tpl.id)}
    <button
      type="button"
      class="group relative overflow-hidden rounded-[10px] border bg-surface p-2 text-left transition hover:-translate-y-0.5 hover:shadow-card
        {selected === tpl.id ? 'border-accent ring-2 ring-accent/25' : 'border-line hover:border-linestrong'}"
      onclick={() => onselect?.(tpl.id)}
    >
      <div class="aspect-[16/10] w-full overflow-hidden rounded-[7px] border border-line/70">
        <WhiteboardTemplateThumb id={tpl.id} accent={tpl.accent} />
      </div>
      <div class="mt-2.5 flex items-start justify-between gap-2 px-0.5">
        <div class="min-w-0">
          <div class="truncate text-[13px] font-semibold text-ink">{tpl.name}</div>
          <div class="mt-0.5 text-[11px] font-medium text-muted">{tpl.category}</div>
        </div>
        {#if selected === tpl.id}
          <span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-accent text-white">
            <Check size={12} strokeWidth={3} />
          </span>
        {/if}
      </div>
      {#if !compact}
        <p class="mt-1.5 line-clamp-2 px-0.5 text-[12px] leading-relaxed text-muted">{tpl.description}</p>
        <div class="mt-2 flex items-center gap-1.5 px-0.5 text-[10px] font-medium uppercase tracking-[0.1em] text-muted/80">
          <span>{tpl.nodeCount} blocks</span>
          {#if tpl.edgeCount > 0}
            <span class="text-muted/40">·</span>
            <span>{tpl.edgeCount} connectors</span>
          {/if}
        </div>
      {/if}
    </button>
  {/each}
</div>
