<script lang="ts">
  import type { Snippet } from "svelte";
  import type { IconComponent } from "../nav";

  let {
    icon: Icon,
    title,
    hint = "",
    tone = "bg-surface2 text-muted",
    action,
  }: {
    icon: IconComponent;
    title: string;
    hint?: string;
    tone?: string;
    action?: Snippet;
  } = $props();
</script>

<div class="flex flex-col items-center justify-center px-6 py-9 text-center">
  <span class="flex h-11 w-11 items-center justify-center rounded-xl border border-line {tone}">
    <Icon size={20} />
  </span>
  <div class="mt-3 text-sm font-semibold text-ink">{title}</div>
  {#if hint}<p class="mt-1 max-w-sm text-[13px] leading-relaxed text-muted">{hint}</p>{/if}
  {#if action}<div class="mt-4">{@render action()}</div>{/if}
</div>
