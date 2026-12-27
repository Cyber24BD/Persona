<script lang="ts">
  import { hexToRgba, isEmojiCategoryIcon, resolveCategoryIcon } from "../../moneyIcons";

  let {
    icon = "",
    color = "#64748b",
    size = 16,
    tile = 30,
    rounded = "rounded-[9px]",
    className = "",
    title = "",
  }: {
    icon?: string;
    color?: string;
    size?: number;
    tile?: number;
    rounded?: string;
    className?: string;
    title?: string;
  } = $props();

  const trimmed = $derived((icon || "").trim());
  const emoji = $derived(isEmojiCategoryIcon(trimmed) ? trimmed : "");
  const Icon = $derived(resolveCategoryIcon(trimmed));
  const tint = $derived(hexToRgba(color || "#64748b", 0.14));
  const stroke = $derived(color || "#64748b");
</script>

<span
  class="inline-flex shrink-0 items-center justify-center {rounded} {className}"
  style="width:{tile}px;height:{tile}px;background:{tint};color:{stroke}"
  title={title || undefined}
  aria-hidden={title ? undefined : "true"}
>
  {#if emoji}
    <span class="leading-none" style="font-size:{Math.max(12, size + 1)}px">{emoji}</span>
  {:else}
    <Icon size={size} strokeWidth={1.9} />
  {/if}
</span>
