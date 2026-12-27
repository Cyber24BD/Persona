<script lang="ts">
  import type { Snippet } from "svelte";

  let {
    eyebrow,
    title,
    subtitle = "",
    actions,
    className = "",
  }: {
    eyebrow: string;
    title: string;
    subtitle?: string;
    actions?: Snippet;
    className?: string;
  } = $props();
</script>

<header class="page-header mb-7 flex flex-wrap items-end justify-between gap-4 {className}">
  <div class="min-w-0">
    <div class="eyebrow">{eyebrow}</div>
    <h1 class="page-title mt-1">{title}</h1>
    {#if subtitle}<p class="page-sub max-w-2xl">{subtitle}</p>{/if}
  </div>
  {#if actions}
    <div class="flex min-w-0 max-w-full flex-wrap items-center gap-2">{@render actions()}</div>
  {/if}
</header>
