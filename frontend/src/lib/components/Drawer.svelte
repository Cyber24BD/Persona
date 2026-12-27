<script lang="ts">
  import type { Snippet } from "svelte";
  import { X } from "lucide-svelte";
  import { registerBackHandler } from "../back.svelte";

  let {
    open = false,
    title,
    subtitle = "",
    onclose,
    width = "w-[420px]",
    children,
    footer,
  }: {
    open?: boolean;
    title: string;
    subtitle?: string;
    onclose: () => void;
    width?: string;
    children: Snippet;
    footer?: Snippet;
  } = $props();

  function onkeydown(e: KeyboardEvent) {
    if (e.key === "Escape" && open) onclose();
  }

  $effect(() => {
    if (!open) return;
    return registerBackHandler(() => {
      onclose();
      return true;
    });
  });
</script>

<svelte:window {onkeydown} />

{#if open}
  <div class="app-viewport-fixed fixed inset-0 z-40 flex justify-end">
    <button class="absolute inset-0 h-full w-full cursor-default bg-ink/35 backdrop-blur-sm" tabindex="-1" aria-label="Close panel" onclick={onclose}></button>
    <div class="relative flex h-full max-w-[calc(100vw-2rem)] flex-col border-l border-line bg-surface shadow-pop {width}" role="dialog" aria-modal="true" aria-label={title}>
      <div class="flex items-start justify-between gap-3 border-b border-line px-5 py-4">
        <div class="min-w-0">
          <h2 class="text-[15px] font-semibold tracking-[-0.01em] text-ink">{title}</h2>
          {#if subtitle}<p class="mt-0.5 text-xs text-muted">{subtitle}</p>{/if}
        </div>
        <button class="btn-ghost -mr-1.5 !h-8 !w-8 !px-0" onclick={onclose} aria-label="Close panel">
          <X size={17} />
        </button>
      </div>
      <div class="flex-1 overflow-y-auto px-5 py-4">{@render children()}</div>
      {#if footer}
        <div class="border-t border-line px-5 py-3.5">{@render footer()}</div>
      {/if}
    </div>
  </div>
{/if}
