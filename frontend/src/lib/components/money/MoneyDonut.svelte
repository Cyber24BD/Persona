<script lang="ts">
  import { formatMoney, formatCompact } from "../../format";

  export interface DonutSlice {
    label: string;
    amount: number;
    color?: string;
  }

  let {
    slices = [],
    currency = "USD",
    size = 148,
    centerLabel = "Spent",
  }: {
    slices: DonutSlice[];
    currency?: string;
    size?: number;
    centerLabel?: string;
  } = $props();

  const fallbackColors = ["#4f46e5", "#ef7d3b", "#0f7a7a", "#b83a6b", "#6d3fc0", "#157f52", "#2856b8", "#a35f05", "#64748b"];

  const computed = $derived.by(() => {
    const rows = (slices ?? []).filter((s) => Number(s.amount) > 0).map((s, i) => ({
      label: s.label,
      amount: Number(s.amount),
      color: s.color || fallbackColors[i % fallbackColors.length],
    }));
    const total = rows.reduce((sum, s) => sum + s.amount, 0);
    const r = 56;
    const c = 2 * Math.PI * r;
    let offset = 0;
    const segments = rows.map((s, i) => {
      const frac = total > 0 ? s.amount / total : 0;
      const seg = {
        ...s,
        index: i,
        frac,
        dash: `${Math.max(0, frac * c - (rows.length > 1 ? 1.5 : 0))} ${c}`,
        offset: -offset * c,
      };
      offset += frac;
      return seg;
    });
    return { rows, total, segments, r, c };
  });
</script>

<div class="flex flex-wrap items-center gap-4">
  <div class="relative shrink-0" style="width:{size}px;height:{size}px" role="img" aria-label={centerLabel}>
    <svg viewBox="0 0 160 160" class="h-full w-full -rotate-90">
      <circle cx="80" cy="80" r={computed.r} fill="none" stroke="var(--surface-2)" stroke-width="16" />
      {#each computed.segments as seg}
        <circle
          cx="80"
          cy="80"
          r={computed.r}
          fill="none"
          stroke={seg.color}
          stroke-width="16"
          stroke-linecap={computed.segments.length > 1 ? "butt" : "round"}
          stroke-dasharray={seg.dash}
          stroke-dashoffset={seg.offset}
          class="money-seg"
          style="animation-delay:{seg.index * 70}ms"
        >
          <title>{seg.label}: {formatMoney(seg.amount, currency)} ({Math.round(seg.frac * 100)}%)</title>
        </circle>
      {/each}
    </svg>
    <div class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
      <span class="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">{centerLabel}</span>
      <span class="num mt-0.5 text-[16px] font-semibold text-ink">{formatCompact(computed.total)}</span>
      <span class="text-[10px] text-muted">{currency}</span>
    </div>
  </div>
  <div class="min-w-0 flex-1 space-y-1.5">
    {#if computed.rows.length === 0}
      <p class="text-[12px] text-muted">No activity in this window.</p>
    {:else}
      {#each computed.rows.slice(0, 6) as row}
        <div class="flex items-center gap-2 text-[12px]">
          <span class="h-2 w-2 shrink-0 rounded-full" style="background:{row.color}"></span>
          <span class="min-w-0 flex-1 truncate text-ink2">{row.label}</span>
          <span class="num shrink-0 font-medium text-ink">{formatMoney(row.amount, currency)}</span>
          <span class="w-9 shrink-0 text-right text-[10.5px] tabular-nums text-muted">{Math.round((row.amount / computed.total) * 100)}%</span>
        </div>
      {/each}
    {/if}
  </div>
</div>

<style>
  .money-seg {
    animation: money-seg-in 700ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
    transition: stroke-dasharray 400ms ease, stroke-dashoffset 400ms ease;
  }
  @keyframes money-seg-in {
    from {
      opacity: 0;
      stroke-dasharray: 0 400;
    }
    to {
      opacity: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .money-seg {
      animation: none;
    }
  }
</style>
