<script lang="ts">
  import type { Snippet } from "svelte";
  import { toneTiles, type IconComponent, type Tone } from "../nav";

  let {
    eyebrow,
    icon: Icon,
    value,
    tone = "accent",
    sub,
  }: {
    eyebrow: string;
    icon: IconComponent;
    value: string | number;
    tone?: Tone;
    sub?: Snippet;
  } = $props();
</script>

<div class="card p-5">
  <div class="flex items-center justify-between">
    <span class="eyebrow">{eyebrow}</span>
    <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles[tone]}">
      <Icon size={15} />
    </span>
  </div>
  <div class="num mt-3 text-[28px] font-semibold leading-none">{value}</div>
  {#if sub}<div class="mt-2.5 text-xs text-muted">{@render sub()}</div>{/if}
</div>
