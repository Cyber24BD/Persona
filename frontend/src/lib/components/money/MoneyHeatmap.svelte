<script lang="ts">
  import type { HeatCell } from "../../../../bindings/persona/internal/modules/money/models";
  import { formatMoney } from "../../format";

  let { cells = [], currency = "USD" }: { cells: HeatCell[]; currency?: string } = $props();

  const prepared = $derived.by(() => {
    const list = [...(cells ?? [])].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
    let leading = 0;
    if (list.length > 0) {
      const [y, m, d] = list[0].date.split("-").map(Number);
      const wd = new Date(y, (m || 1) - 1, d || 1).getDay();
      leading = (wd + 6) % 7; // Monday = 0
    }
    const blanks = Array.from({ length: leading }, (_, i) => i);
    return { list, blanks };
  });
</script>

<div class="overflow-x-auto pb-1">
  <div class="inline-grid grid-flow-col grid-rows-7 gap-[3px]" role="img" aria-label="Daily spending heatmap">
    {#each prepared.blanks as b (b)}
      <span class="h-[11px] w-[11px] rounded-[2px] bg-transparent"></span>
    {/each}
    {#each prepared.list as cell, i (cell.date)}
      <span
        class="heat-cell heat-{Math.max(0, Math.min(4, cell.level ?? 0))}"
        style="animation-delay:{Math.min(i * 3, 360)}ms"
        title="{cell.date} · {formatMoney(cell.amount, currency)} · {cell.count} transaction{cell.count === 1 ? '' : 's'}"
      ></span>
    {/each}
  </div>
</div>

<style>
  .heat-cell {
    display: block;
    width: 11px;
    height: 11px;
    border-radius: 2px;
    animation: heat-in 420ms ease-out both;
    transition: transform 150ms ease;
  }
  .heat-cell:hover {
    transform: scale(1.35);
  }
  .heat-0 {
    background: var(--surface-2);
  }
  .heat-1 {
    background: color-mix(in srgb, var(--accent) 22%, var(--surface-2));
  }
  .heat-2 {
    background: color-mix(in srgb, var(--accent) 45%, var(--surface-2));
  }
  .heat-3 {
    background: color-mix(in srgb, var(--accent) 70%, var(--surface-2));
  }
  .heat-4 {
    background: var(--accent);
  }
  @keyframes heat-in {
    from {
      opacity: 0;
      transform: scale(0.6);
    }
    to {
      opacity: 1;
      transform: scale(1);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .heat-cell {
      animation: none;
    }
  }
</style>
