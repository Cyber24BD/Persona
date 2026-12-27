<script lang="ts">
  import { formatMoney } from "../../format";

  export interface TrendPoint {
    label: string;
    income: number;
    expense: number;
    net: number;
  }

  let {
    series = [],
    currency = "USD",
    showLegend = true,
  }: {
    series: TrendPoint[];
    currency?: string;
    showLegend?: boolean;
  } = $props();

  const W = 640;
  const H = 200;
  const top = 14;
  const bottom = 26;
  const plotH = H - top - bottom;

  const model = $derived.by(() => {
    const rows = (series ?? []).map((p) => ({
      label: p.label || "",
      income: Number(p.income) || 0,
      expense: Number(p.expense) || 0,
      net: Number(p.net) || 0,
    }));
    if (rows.length === 0) {
      rows.push({ label: "", income: 0, expense: 0, net: 0 });
    }
    let maxPos = 0;
    let minVal = 0;
    for (const r of rows) {
      maxPos = Math.max(maxPos, r.income, r.expense, r.net);
      minVal = Math.min(minVal, r.net);
    }
    if (maxPos <= 0) maxPos = 1;
    const span = maxPos - minVal || 1;
    const zeroY = top + (maxPos / span) * plotH;
    const yFor = (v: number) => top + ((maxPos - v) / span) * plotH;
    const slot = W / rows.length;
    const barW = Math.max(2, Math.min(18, slot * 0.32));
    const bars: { x: number; y: number; h: number; kind: "income" | "expense"; label: string; value: number }[] = [];
    rows.forEach((r, i) => {
      const cx = slot * i + slot / 2;
      const incH = Math.max(0, zeroY - yFor(r.income));
      const expH = Math.max(0, zeroY - yFor(r.expense));
      bars.push({ x: cx - barW - 1, y: yFor(r.income), h: incH, kind: "income", label: r.label, value: r.income });
      bars.push({ x: cx + 1, y: yFor(r.expense), h: expH, kind: "expense", label: r.label, value: r.expense });
    });
    const linePoints = rows.map((r, i) => ({ x: slot * i + slot / 2, y: yFor(r.net), label: r.label, net: r.net }));
    let linePath = "";
    if (linePoints.length > 1) {
      linePath = linePoints.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
    }
    const grid = [0, 0.5, 1].map((f) => top + f * plotH);
    const labelIdx = rows.length <= 1 ? [0] : rows.length <= 6 ? rows.map((_, i) => i) : [0, Math.floor((rows.length - 1) / 2), rows.length - 1];
    return { rows, zeroY, bars, linePoints, linePath, grid, labelIdx, slot };
  });

  const pathKey = $derived.by(() =>
    (series ?? []).map((p) => `${p.label}:${Math.round(p.income * 100)}:${Math.round(p.expense * 100)}:${Math.round(p.net * 100)}`).join("|"),
  );
</script>

<div class="w-full">
  {#if showLegend}
    <div class="mb-2 flex flex-wrap items-center justify-end gap-3 text-[10.5px] text-muted">
      <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-sm bg-ok"></span>Income</span>
      <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-sm bg-bad"></span>Expense</span>
      <span class="inline-flex items-center gap-1.5"><span class="h-0.5 w-3 rounded-full bg-accent"></span>Net</span>
    </div>
  {/if}
  {#key pathKey}
    <svg viewBox="0 0 {W} {H}" class="block h-auto w-full overflow-visible" role="img" aria-label="Income, expense and net trend">
      {#each model.grid as gy}
        <line x1="0" x2={W} y1={gy} y2={gy} stroke="var(--line)" stroke-width="1" stroke-dasharray={gy === model.zeroY ? "0" : "3 5"} />
      {/each}
      <line x1="0" x2={W} y1={model.zeroY} y2={model.zeroY} stroke="var(--line-strong)" stroke-width="1" />
      {#each model.bars as b, i}
        {#if b.h > 0.2}
          <rect
            x={b.x}
            y={b.y}
            width={Math.max(2, model.slot * 0.32)}
            height={b.h}
            rx="2"
            class={b.kind === "income" ? "money-bar bg-ok" : "money-bar bg-bad"}
            style="animation-delay:{Math.min(i * 8, 420)}ms; transform-origin: center {model.zeroY}px"
          >
            <title>{b.label} · {b.kind === "income" ? "Income" : "Expense"} {formatMoney(b.value, currency)}</title>
          </rect>
        {/if}
      {/each}
      {#if model.linePath}
        <path d={model.linePath} fill="none" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="money-line" pathLength="1000" />
      {/if}
      {#each model.linePoints as p}
        <g class="money-dot">
          <circle cx={p.x} cy={p.y} r="2.6" fill="var(--surface)" stroke="var(--accent)" stroke-width="1.6">
            <title>{p.label} · Net {formatMoney(p.net, currency)}</title>
          </circle>
        </g>
      {/each}
      {#each model.labelIdx as idx}
        <text x={model.slot * idx + model.slot / 2} y={H - 8} text-anchor="middle" font-size="10.5" fill="var(--muted)">
          {model.rows[idx]?.label ?? ""}
        </text>
      {/each}
    </svg>
  {/key}
</div>

<style>
  .money-bar {
    animation: money-grow 620ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  .money-line {
    stroke-dasharray: 1000;
    stroke-dashoffset: 1000;
    animation: money-draw 900ms cubic-bezier(0.3, 0.8, 0.3, 1) 120ms forwards;
  }
  .money-dot {
    opacity: 0;
    animation: money-fade 300ms ease-out 700ms forwards;
  }
  @keyframes money-grow {
    from {
      transform: scaleY(0);
      opacity: 0.2;
    }
    to {
      transform: scaleY(1);
      opacity: 1;
    }
  }
  @keyframes money-draw {
    to {
      stroke-dashoffset: 0;
    }
  }
  @keyframes money-fade {
    to {
      opacity: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .money-bar,
    .money-line,
    .money-dot {
      animation: none;
      opacity: 1;
      stroke-dashoffset: 0;
    }
  }
</style>
