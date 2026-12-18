<script lang="ts">
  import type { Node } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import { chartSeriesColors, parseChartData, withAlpha } from "../whiteboard";
  import { ChartColumn } from "lucide-svelte";

  let { node }: { node: Node } = $props();

  const W = 360;
  const H = 230;
  const plot = { x: 38, y: 14, w: 306, h: 170 };

  const data = $derived(parseChartData(node.body));
  const chartType = $derived(node.shape || "bar");
  const baseColor = $derived(node.color || "#4f46e5");
  const maxVal = $derived(Math.max(1, ...data.map((d) => Math.max(0, d.value))));

  function niceCeil(v: number): number {
    if (!Number.isFinite(v) || v <= 0) return 1;
    const exponent = Math.floor(Math.log10(v));
    const pow = Math.pow(10, exponent);
    const fraction = v / pow;
    const nice = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 5 ? 5 : 10;
    return nice * pow;
  }

  function seriesColor(i: number, explicit?: string, colorful = false): string {
    if (explicit) return explicit;
    if (colorful && i > 0) return chartSeriesColors[i % chartSeriesColors.length];
    return baseColor;
  }

  function polar(cx: number, cy: number, r: number, angle: number) {
    return { x: cx + Math.cos(angle) * r, y: cy + Math.sin(angle) * r };
  }

  const axisMax = $derived(niceCeil(maxVal));
  const grid = $derived(
    [0, 1, 2, 3, 4].map((i) => ({
      y: plot.y + (plot.h * i) / 4,
      label: Math.round(axisMax - (axisMax * i) / 4),
    })),
  );

  const bars = $derived.by(() => {
    const n = Math.max(1, data.length);
    const slot = plot.w / n;
    const barW = Math.min(46, Math.max(10, slot * 0.58));
    const base = plot.y + plot.h;
    return data.map((d, i) => {
      const value = Math.max(0, d.value);
      const h = (value / axisMax) * plot.h;
      const cx = plot.x + slot * (i + 0.5);
      return {
        ...d,
        color: seriesColor(i, d.color),
        value,
        x: cx - barW / 2,
        y: base - h,
        w: barW,
        h,
        cx,
        base,
      };
    });
  });

  const hbars = $derived.by(() => {
    const left = 108;
    const right = 312;
    const track = right - left;
    const rowH = plot.h / Math.max(1, data.length);
    return data.map((d, i) => {
      const value = Math.max(0, d.value);
      const w = Math.max(2, (value / axisMax) * track);
      const y = plot.y + rowH * i + rowH / 2;
      return { ...d, color: seriesColor(i, d.color), value, x: left, y: y - 11, w, h: 22, labelY: y + 4, valueX: Math.min(W - 8, left + w + 6) };
    });
  });

  const linePoints = $derived.by(() => {
    const n = data.length;
    const base = plot.y + plot.h;
    return data.map((d, i) => {
      const value = Math.max(0, d.value);
      const x = plot.x + (n <= 1 ? plot.w / 2 : (plot.w * i) / (n - 1));
      const y = base - (value / axisMax) * plot.h;
      return { ...d, color: seriesColor(i, d.color), value, x, y };
    });
  });
  const linePath = $derived(linePoints.map((p, i) => `${i === 0 ? "M" : "L"} ${p.x} ${p.y}`).join(" "));
  const areaPath = $derived(
    linePoints.length
      ? `${linePath} L ${linePoints[linePoints.length - 1].x} ${plot.y + plot.h} L ${linePoints[0].x} ${plot.y + plot.h} Z`
      : "",
  );

  const pieCenter = { x: 132, y: 112, r: 78 };
  const slices = $derived.by(() => {
    const positive = data.map((d, i) => ({ ...d, value: Math.max(0, d.value), idx: i }));
    const total = positive.reduce((s, d) => s + d.value, 0);
    if (total <= 0) return [] as { path: string; color: string; label: string; value: number }[];
    let cursor = -Math.PI / 2;
    const out: { path: string; color: string; label: string; value: number }[] = [];
    for (const d of positive) {
      if (d.value <= 0) continue;
      const start = cursor;
      const end = cursor + (d.value / total) * Math.PI * 2;
      cursor = end;
      const full = end - start >= Math.PI * 2 - 0.0001;
      const color = seriesColor(d.idx, d.color, true);
      let path = "";
      if (full) {
        if (chartType === "donut") {
          const r = pieCenter.r;
          const inner = r * 0.58;
          path = `M ${pieCenter.x} ${pieCenter.y - r} A ${r} ${r} 0 1 1 ${pieCenter.x - 0.01} ${pieCenter.y - r} M ${pieCenter.x} ${pieCenter.y - inner} A ${inner} ${inner} 0 1 0 ${pieCenter.x - 0.01} ${pieCenter.y - inner} Z`;
        } else {
          const p = polar(pieCenter.x, pieCenter.y, pieCenter.r, -Math.PI / 2);
          path = `M ${pieCenter.x} ${pieCenter.y} L ${p.x} ${p.y} A ${pieCenter.r} ${pieCenter.r} 0 1 1 ${pieCenter.x + 0.01} ${p.y} Z`;
        }
      } else {
        const p0 = polar(pieCenter.x, pieCenter.y, pieCenter.r, start);
        const p1 = polar(pieCenter.x, pieCenter.y, pieCenter.r, end);
        const large = end - start > Math.PI ? 1 : 0;
        if (chartType === "donut") {
          const inner = pieCenter.r * 0.58;
          const q1 = polar(pieCenter.x, pieCenter.y, inner, end);
          const q0 = polar(pieCenter.x, pieCenter.y, inner, start);
          path = `M ${p0.x} ${p0.y} A ${pieCenter.r} ${pieCenter.r} 0 ${large} 1 ${p1.x} ${p1.y} L ${q1.x} ${q1.y} A ${inner} ${inner} 0 ${large} 0 ${q0.x} ${q0.y} Z`;
        } else {
          path = `M ${pieCenter.x} ${pieCenter.y} L ${p0.x} ${p0.y} A ${pieCenter.r} ${pieCenter.r} 0 ${large} 1 ${p1.x} ${p1.y} Z`;
        }
      }
      out.push({ path, color, label: d.label, value: d.value });
    }
    return out;
  });
  const pieTotal = $derived(data.reduce((s, d) => s + Math.max(0, d.value), 0));

  const progressRows = $derived.by(() => {
    const rowH = plot.h / Math.max(1, data.length);
    return data.map((d, i) => {
      const value = Math.max(0, d.value);
      const pct = Math.min(100, value);
      const y = 20 + rowH * i;
      return { ...d, color: seriesColor(i, d.color), value, pct, y, barY: y + rowH * 0.42, rowH };
    });
  });

  const funnelRows = $derived.by(() => {
    const n = Math.max(1, data.length);
    const rowH = (H - 24) / n;
    const maxW = 292;
    return data.map((d, i) => {
      const value = Math.max(0, d.value);
      const next = data[i + 1] ? Math.max(0, data[i + 1].value) : value * 0.72;
      const topW = Math.max(12, (value / maxVal) * maxW);
      const bottomW = Math.max(8, (next / maxVal) * maxW);
      const y = 12 + rowH * i;
      const h = Math.max(4, rowH - 6);
      const cx = 180;
      return {
        ...d,
        color: seriesColor(i, d.color),
        value,
        points: `${cx - topW / 2},${y} ${cx + topW / 2},${y} ${cx + bottomW / 2},${y + h} ${cx - bottomW / 2},${y + h}`,
        y,
        h,
        midY: y + h / 2 + 3.5,
      };
    });
  });

  function shortLabel(label: string, max = 9): string {
    return label.length > max ? `${label.slice(0, max - 1)}…` : label;
  }
</script>

{#if data.length === 0}
  <div class="flex h-full flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed border-black/10 bg-[#fbfaf7] px-4 text-center text-[#64748b]">
    <ChartColumn size={20} class="opacity-50" />
    <div class="text-[11.5px] font-semibold">No chart data yet</div>
    <div class="text-[10.5px] leading-snug opacity-80">Select the chart and add lines like<br /><span class="font-mono">Label | 42</span> in the inspector.</div>
  </div>
{:else if chartType === "bar"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each grid as g}
      <line x1={plot.x} y1={g.y} x2={plot.x + plot.w} y2={g.y} stroke="#e2e8f0" stroke-width="1" />
      <text x={plot.x - 7} y={g.y + 3} text-anchor="end" font-size="9" fill="#94a3b8">{g.label}</text>
    {/each}
    {#each bars as b (b.label + b.cx)}
      <rect x={b.x} y={b.y} width={b.w} height={Math.max(1, b.h)} rx="4" fill={b.color} opacity="0.9" />
      {#if bars.length <= 9}
        <text x={b.cx} y={Math.max(10, b.y - 5)} text-anchor="middle" font-size="9.5" font-weight="600" fill="#475569">{b.value}</text>
      {/if}
      <text x={b.cx} y={H - 7} text-anchor="middle" font-size="9.5" fill="#64748b">{shortLabel(b.label, 10)}</text>
    {/each}
  </svg>
{:else if chartType === "hbar"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each hbars as b (b.label + b.y)}
      <text x="100" y={b.labelY} text-anchor="end" font-size="10" fill="#475569">{shortLabel(b.label, 14)}</text>
      <rect x={b.x} y={b.y} width="204" height="22" rx="5" fill="#f1f5f9" />
      <rect x={b.x} y={b.y} width={b.w} height="22" rx="5" fill={b.color} opacity="0.9" />
      <text x={b.valueX} y={b.labelY} font-size="10" font-weight="600" fill="#334155">{b.value}</text>
    {/each}
  </svg>
{:else if chartType === "line" || chartType === "area"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each grid as g}
      <line x1={plot.x} y1={g.y} x2={plot.x + plot.w} y2={g.y} stroke="#e2e8f0" stroke-width="1" />
      <text x={plot.x - 7} y={g.y + 3} text-anchor="end" font-size="9" fill="#94a3b8">{g.label}</text>
    {/each}
    {#if chartType === "area" && areaPath}
      <path d={areaPath} fill={withAlpha(baseColor, 0.16)} />
    {/if}
    <path d={linePath} fill="none" stroke={baseColor} stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" />
    {#each linePoints as p, i (i)}
      <circle cx={p.x} cy={p.y} r="4" fill="#ffffff" stroke={baseColor} stroke-width="2" />
      {#if linePoints.length <= 8}
        <text x={p.x} y={p.y - 9} text-anchor="middle" font-size="9.5" font-weight="600" fill="#475569">{p.value}</text>
      {/if}
      <text x={p.x} y={H - 7} text-anchor="middle" font-size="9.5" fill="#64748b">{shortLabel(p.label, 8)}</text>
    {/each}
  </svg>
{:else if chartType === "pie" || chartType === "donut"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each slices as s, i (i)}
      <path d={s.path} fill={s.color} fill-rule="evenodd" stroke="#ffffff" stroke-width={chartType === "donut" ? 0 : 1.5} />
    {/each}
    {#if chartType === "donut"}
      <text x={pieCenter.x} y={pieCenter.y - 4} text-anchor="middle" font-size="18" font-weight="700" fill="#1f2937">{pieTotal}</text>
      <text x={pieCenter.x} y={pieCenter.y + 12} text-anchor="middle" font-size="9" fill="#94a3b8">TOTAL</text>
    {/if}
    {#each slices.slice(0, 7) as s, i (i)}
      <rect x="232" y={45 + i * 25} width="10" height="10" rx="3" fill={s.color} />
      <text x="248" y={53 + i * 25} font-size="10" fill="#475569">{shortLabel(s.label, 14)}</text>
      <text x="348" y={53 + i * 25} text-anchor="end" font-size="10" font-weight="600" fill="#334155">{s.value}</text>
    {/each}
  </svg>
{:else if chartType === "progress"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each progressRows as r (r.label + r.y)}
      <text x="12" y={r.y} font-size="10.5" font-weight="600" fill="#334155">{shortLabel(r.label, 24)}</text>
      <text x="348" y={r.y} text-anchor="end" font-size="10.5" font-weight="600" fill="#475569">{r.value}%</text>
      <rect x="12" y={r.barY} width="336" height="11" rx="5.5" fill="#eef2f7" />
      <rect x="12" y={r.barY} width={Math.max(2, (336 * r.pct) / 100)} height="11" rx="5.5" fill={r.color} opacity="0.9" />
    {/each}
  </svg>
{:else if chartType === "funnel"}
  <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid meet" class="block h-full w-full" aria-hidden="true">
    {#each funnelRows as f, i (i)}
      <polygon points={f.points} fill={f.color} opacity={0.9 - i * 0.06} stroke="#ffffff" stroke-width="1.5" />
      <text x="180" y={f.midY} text-anchor="middle" font-size="10" font-weight="600" fill="#ffffff">{shortLabel(f.label, 16)} · {f.value}</text>
    {/each}
  </svg>
{:else}
  <div class="flex h-full items-center justify-center text-[11px] text-muted">Unsupported chart type</div>
{/if}
