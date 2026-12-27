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
  <div class="modal-panel relative {wide ? 'max-w-2xl' : 'max-w-lg'}" role="dialog" aria-modal="true" aria-label={title}>
    <div class="flex shrink-0 items-start justify-between gap-3">
      <div class="min-w-0">
        <h2 class="break-words text-[17px] font-semibold leading-snug tracking-[-0.01em] text-ink">{title}</h2>
        {#if subtitle}<p class="mt-0.5 line-clamp-2 break-words text-[12px] leading-relaxed text-muted">{subtitle}</p>{/if}
      </div>
      <button class="btn-ghost -mr-1.5 -mt-1.5 !h-8 !w-8 shrink-0 !px-0" onclick={onclose} aria-label="Close dialog">
        <X size={17} />
      </button>
    </div>
    <div class="modal-body mt-3">{@render children()}</div>
    {#if footer}
      <div class="modal-footer mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">{@render footer()}</div>
    {/if}
  </div>
</div>
