<script lang="ts" module>
  // Track open modals so only the topmost one handles Escape.
  let modalStack: symbol[] = [];
</script>

<script lang="ts">
  import { onMount, untrack, type Snippet } from "svelte";
  import { X } from "lucide-svelte";
  import { registerBackHandler } from "../back.svelte";

  let {
    title,
    subtitle = "",
    onclose,
    wide = false,
    children,
    footer,
  }: {
    title: string;
    subtitle?: string;
    onclose: () => void;
    wide?: boolean;
    children: Snippet;
    footer?: Snippet;
  } = $props();

  const id = Symbol("modal");
  let closeFn = $state(untrack(() => onclose));
  $effect(() => {
    closeFn = onclose;
  });

  onMount(() => {
    modalStack.push(id);
    const offBack = registerBackHandler(() => {
      if (modalStack[modalStack.length - 1] !== id) return false;
      closeFn();
      return true;
    });
    return () => {
      offBack();
      modalStack = modalStack.filter((x) => x !== id);
    };
  });

  function onkeydown(e: KeyboardEvent) {
    if (e.key === "Escape" && modalStack[modalStack.length - 1] === id) {
      e.preventDefault();
      closeFn();
    }
  }
</script>

<svelte:window {onkeydown} />

<div class="modal-backdrop" role="presentation">
  <button class="absolute inset-0 h-full w-full cursor-default" tabindex="-1" aria-label="Close dialog" onclick={onclose}></button>
  <div class="modal-panel relative max-h-[90vh] overflow-y-auto {wide ? 'max-w-2xl' : 'max-w-lg'}" role="dialog" aria-modal="true" aria-label={title}>
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <h2 class="break-words text-[17px] font-semibold tracking-[-0.01em] text-ink">{title}</h2>
        {#if subtitle}<p class="mt-1 break-words text-[13px] leading-relaxed text-muted">{subtitle}</p>{/if}
      </div>
      <button class="btn-ghost -mr-1.5 -mt-1.5 !h-8 !w-8 shrink-0 !px-0" onclick={onclose} aria-label="Close dialog">
        <X size={17} />
      </button>
    </div>
    <div class="mt-4">{@render children()}</div>
    {#if footer}
      <div class="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">{@render footer()}</div>
    {/if}
  </div>
</div>
