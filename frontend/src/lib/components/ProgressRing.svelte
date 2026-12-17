<script lang="ts">
  let {
    value = 0,
    size = 56,
    stroke = 5,
    color = "#6d3fc0",
    label = "",
    sublabel = "",
  }: {
    value?: number;
    size?: number;
    stroke?: number;
    color?: string;
    label?: string;
    sublabel?: string;
  } = $props();

  const pct = $derived(Math.max(0, Math.min(100, Number(value) || 0)));
  const radius = $derived((size - stroke) / 2);
  const circumference = $derived(2 * Math.PI * radius);
  const offset = $derived(circumference * (1 - pct / 100));
  const center = $derived(size / 2);
  const valueSize = $derived(Math.max(10, Math.round(size * 0.24)));
</script>

<div class="relative inline-flex shrink-0 items-center justify-center" style="width:{size}px;height:{size}px" role="img" aria-label={`${pct}% progress`}>
  <svg width={size} height={size} viewBox="0 0 {size} {size}" class="-rotate-90" aria-hidden="true">
    <circle cx={center} cy={center} r={radius} fill="none" stroke="var(--line)" stroke-width={stroke} />
    <circle
      cx={center}
      cy={center}
      r={radius}
      fill="none"
      stroke={color}
      stroke-width={stroke}
      stroke-linecap="round"
      stroke-dasharray={circumference}
      stroke-dashoffset={offset}
      style="transition:stroke-dashoffset .35s ease"
    />
  </svg>
  <div class="absolute inset-0 flex flex-col items-center justify-center leading-none">
    <span class="num font-semibold text-ink" style="font-size:{valueSize}px">{label || `${pct}%`}</span>
    {#if sublabel}<span class="mt-0.5 text-[9px] font-medium uppercase tracking-[0.08em] text-muted">{sublabel}</span>{/if}
  </div>
</div>
