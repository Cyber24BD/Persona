<script lang="ts">
  import type { Edge, Node } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import {
    chartSeriesColors,
    edgeGeometry,
    moduleInfo,
    parseChartData,
    shapeGeometry,
    type ChartDatum,
    type RectLike,
  } from "../whiteboard";
  import { Plus } from "lucide-svelte";

  let {
    nodes = [],
    edges = [],
    background = "dots",
    accent = "#4f46e5",
  }: {
    nodes?: Node[] | null;
    edges?: Edge[] | null;
    background?: string;
    accent?: string;
  } = $props();

  const bgClass = $derived(background === "grid" ? "wb-grid" : background === "plain" ? "wb-plain" : "wb-dots");

  const view = $derived.by(() => {
    const list = nodes ?? [];
    if (list.length === 0) return null;
    let minX = Infinity;
    let minY = Infinity;
    let maxX = -Infinity;
    let maxY = -Infinity;
    for (const n of list) {
      minX = Math.min(minX, n.x);
      minY = Math.min(minY, n.y);
      maxX = Math.max(maxX, n.x + n.w);
      maxY = Math.max(maxY, n.y + n.h);
    }
    const pad = Math.max(40, Math.max(maxX - minX, maxY - minY) * 0.07);
    const x = minX - pad;
    const y = minY - pad;
    const w = Math.max(120, maxX - minX + pad * 2);
    const h = Math.max(80, maxY - minY + pad * 2);
    const unit = Math.max(w, h) / 320;
    return { x, y, w, h, unit };
  });

  const nodeMap = $derived(new Map((nodes ?? []).map((n) => [n.id, n])));
  const edgePaths = $derived.by(() => {
    const out: { id: number; d: string; color: string }[] = [];
    for (const e of edges ?? []) {
      const from = nodeMap.get(e.fromNodeId);
      const to = nodeMap.get(e.toNodeId);
      if (!from || !to) continue;
      const g = edgeGeometry(from as RectLike, to as RectLike);
      out.push({ id: e.id, d: g.d, color: e.color });
    }
    return out;
  });

  function rxFor(n: Node): number {
    if (n.kind === "sticky") return Math.min(10, n.w / 16);
    if (n.kind === "frame") return 12;
    if (n.kind === "card" || n.kind === "chart" || n.kind === "embed") return Math.min(14, Math.min(n.w, n.h) / 8);
    return 2;
  }

  const skipShapeLabel = new Set([
    "arrow_right",
    "arrow_left",
    "arrow_up",
    "arrow_down",
    "arrow_double",
    "chevron_right",
    "chevron_left",
    "chevron_up",
    "chevron_down",
    "star5",
    "burst",
    "lightning",
    "heart",
    "shield",
  ]);

  type MiniBar = { x: number; y: number; w: number; h: number; color: string };
  type MiniPreviewChart =
    | { mode: "bars"; bars: MiniBar[] }
    | { mode: "line"; path: string; area: string }
    | { mode: "pie"; slices: { d: string; color: string }[]; donut: boolean; hasData: boolean };

  function seriesColor(n: Node, d: ChartDatum, i: number, colorful = false): string {
    if (d.color) return d.color;
    if (colorful && i > 0) return chartSeriesColors[i % chartSeriesColors.length];
    return n.color;
  }

  function previewChart(n: Node): MiniPreviewChart {
    const data = parseChartData(n.body).slice(0, 12);
    const type = n.shape || "bar";
    if (type === "pie" || type === "donut") {
      const positive = data.map((d, i) => ({ d, i, value: Math.max(0, d.value) }));
      const total = positive.reduce((s, v) => s + v.value, 0);
      if (total <= 0) return { mode: "pie", slices: [], donut: type === "donut", hasData: false };
      const cx = 80;
      const cy = 50;
      const r = 36;
      const inner = type === "donut" ? 20 : 0;
      let cursor = -Math.PI / 2;
      const slices: { d: string; color: string }[] = [];
      for (const item of positive) {
        if (item.value <= 0) continue;
        const start = cursor;
        const end = cursor + (item.value / total) * Math.PI * 2;
        cursor = end;
        const p0 = { x: cx + Math.cos(start) * r, y: cy + Math.sin(start) * r };
        const p1 = { x: cx + Math.cos(end) * r, y: cy + Math.sin(end) * r };
        const large = end - start > Math.PI ? 1 : 0;
        let d: string;
        if (item.value >= total - 0.00001) {
          if (inner > 0) {
            d = `M ${cx} ${cy - r} A ${r} ${r} 0 1 1 ${cx - 0.01} ${cy - r} M ${cx} ${cy - inner} A ${inner} ${inner} 0 1 0 ${cx - 0.01} ${cy - inner} Z`;
          } else {
            d = `M ${cx} ${cy - r} A ${r} ${r} 0 1 1 ${cx - 0.01} ${cy - r} Z`;
          }
        } else if (inner > 0) {
          const q0 = { x: cx + Math.cos(start) * inner, y: cy + Math.sin(start) * inner };
          const q1 = { x: cx + Math.cos(end) * inner, y: cy + Math.sin(end) * inner };
          d = `M ${p0.x} ${p0.y} A ${r} ${r} 0 ${large} 1 ${p1.x} ${p1.y} L ${q1.x} ${q1.y} A ${inner} ${inner} 0 ${large} 0 ${q0.x} ${q0.y} Z`;
        } else {
          d = `M ${cx} ${cy} L ${p0.x} ${p0.y} A ${r} ${r} 0 ${large} 1 ${p1.x} ${p1.y} Z`;
        }
        slices.push({ d, color: seriesColor(n, item.d, item.i, true) });
      }
      return { mode: "pie", slices, donut: type === "donut", hasData: true };
    }
    const max = Math.max(1, ...data.map((d) => Math.max(0, d.value)));
    const left = 14;
    const top = 14;
    const w = 132;
    const h = 66;
    if (type === "line" || type === "area") {
      const pts = data.map((d, i) => {
        const value = Math.max(0, d.value);
        const x = left + (data.length <= 1 ? w / 2 : (w * i) / (data.length - 1));
        const y = top + h - (value / max) * h;
        return { x, y };
      });
      const path = pts.map((p, i) => `${i === 0 ? "M" : "L"} ${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(" ");
      const area = pts.length
        ? `${path} L ${pts[pts.length - 1].x.toFixed(1)} ${top + h} L ${pts[0].x.toFixed(1)} ${top + h} Z`
        : "";
      return { mode: "line", path, area };
    }
    const slot = w / Math.max(1, data.length);
    const barW = Math.min(18, Math.max(5, slot * 0.58));
    const bars = data.map((d, i) => {
      const value = Math.max(0, d.value);
      const bh = (value / max) * h;
      return {
        x: left + slot * i + (slot - barW) / 2,
        y: top + h - bh,
        w: barW,
        h: Math.max(1, bh),
        color: seriesColor(n, d, i),
      };
    });
    return { mode: "bars", bars };
  }
</script>

<div class="wb-surface relative h-full w-full overflow-hidden {bgClass}">
  {#if !view}
    <div class="absolute inset-0 flex flex-col items-center justify-center gap-2 text-[#8b8a83]">
      <span
        class="flex h-9 w-9 items-center justify-center rounded-full border border-dashed"
        style="border-color:{accent}66; color:{accent}; background:{accent}12"
      >
        <Plus size={17} />
      </span>
      <span class="text-[10px] font-semibold uppercase tracking-[0.16em]">Blank canvas</span>
    </div>
  {:else}
    <svg
      class="absolute inset-0 h-full w-full"
      viewBox={`${view.x} ${view.y} ${view.w} ${view.h}`}
      preserveAspectRatio="xMidYMid meet"
      aria-hidden="true"
    >
      {#each edgePaths as e (e.id)}
        <path d={e.d} fill="none" stroke={e.color} stroke-width={Math.max(1.4, view.unit * 1.5)} stroke-linecap="round" opacity="0.85" />
      {/each}
      {#each nodes ?? [] as n (n.id)}
        {#if n.kind === "frame"}
          <rect
            x={n.x}
            y={n.y}
            width={n.w}
            height={n.h}
            rx={rxFor(n)}
            fill={n.color}
            fill-opacity="0.38"
            stroke={n.color}
            stroke-width={Math.max(1.2, view.unit * 1.6)}
          />
          <rect x={n.x + n.w * 0.025} y={n.y + n.h * 0.025} width={Math.min(n.w * 0.4, view.unit * 58)} height={Math.max(5, view.unit * 6)} rx={2} fill="#1f2937" fill-opacity="0.3" />
        {:else if n.kind === "text"}
          <rect x={n.x + n.w * 0.05} y={n.y + n.h * 0.22} width={n.w * 0.75} height={Math.max(3, view.unit * 5)} rx={2} fill={n.color} fill-opacity="0.85" />
          <rect x={n.x + n.w * 0.05} y={n.y + n.h * 0.48} width={n.w * 0.55} height={Math.max(2.5, view.unit * 3.5)} rx={2} fill={n.color} fill-opacity="0.4" />
        {:else if n.kind === "card"}
          <rect x={n.x} y={n.y} width={n.w} height={n.h} rx={rxFor(n)} fill="#ffffff" stroke="#d6d2c7" stroke-width={Math.max(1, view.unit * 1.2)} />
          <rect x={n.x} y={n.y} width={Math.max(4, view.unit * 7)} height={n.h} rx={3} fill={moduleInfo(n.linkedModule).color} />
          <circle cx={n.x + n.w * 0.15} cy={n.y + n.h * 0.3} r={Math.max(2.5, view.unit * 4)} fill={moduleInfo(n.linkedModule).soft} stroke={moduleInfo(n.linkedModule).color} stroke-width={Math.max(0.8, view.unit)} />
          <rect x={n.x + n.w * 0.27} y={n.y + n.h * 0.24} width={n.w * 0.48} height={Math.max(3, view.unit * 4)} rx={2} fill="#1f2937" fill-opacity="0.45" />
          <rect x={n.x + n.w * 0.27} y={n.y + n.h * 0.48} width={n.w * 0.34} height={Math.max(2.5, view.unit * 3)} rx={1.5} fill="#1f2937" fill-opacity="0.2" />
        {:else if n.kind === "chart"}
          {@const chart = previewChart(n)}
          <rect x={n.x} y={n.y} width={n.w} height={n.h} rx={rxFor(n)} fill="#ffffff" stroke="#d6d2c7" stroke-width={Math.max(1, view.unit * 1.2)} />
          <svg x={n.x + n.w * 0.02} y={n.y + n.h * 0.04} width={n.w * 0.96} height={n.h * 0.92} viewBox="0 0 160 100" preserveAspectRatio="xMidYMid meet">
            <rect x="10" y="6" width="62" height="5" rx="2.5" fill="#1f2937" fill-opacity="0.34" />
            {#if chart.mode === "bars"}
              <line x1="14" y1="80" x2="146" y2="80" stroke="#e2e8f0" stroke-width="1" />
              {#each chart.bars as b, i (i)}
                <rect x={b.x} y={b.y} width={b.w} height={b.h} rx="2.5" fill={b.color} opacity="0.9" />
              {/each}
            {:else if chart.mode === "line"}
              {#if n.shape === "area"}
                <path d={chart.area} fill={n.color} fill-opacity="0.16" />
              {/if}
              <path d={chart.path} fill="none" stroke={n.color} stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
            {:else}
              {#each chart.slices as s, i (i)}
                <path d={s.d} fill={s.color} fill-rule="evenodd" stroke="#ffffff" stroke-width={chart.donut ? 0 : 1.2} />
              {/each}
              {#if chart.donut && chart.hasData}
                <circle cx="80" cy="50" r="17" fill="#ffffff" />
              {/if}
            {/if}
          </svg>
        {:else if n.kind === "embed"}
          <rect x={n.x} y={n.y} width={n.w} height={n.h} rx={rxFor(n)} fill="#ffffff" stroke="#d6d2c7" stroke-width={Math.max(1, view.unit * 1.2)} />
          <svg x={n.x} y={n.y} width={n.w} height={n.h} viewBox="0 0 100 100" preserveAspectRatio="none">
            <rect x="0" y="0" width="100" height="100" fill={n.shape === "iframe" ? "#eef2f7" : "#f4f2ed"} />
            {#if n.shape === "iframe"}
              <rect x="0" y="0" width="100" height="14" fill="#e2e8f0" />
              <circle cx="8" cy="7" r="2" fill="#94a3b8" />
              <circle cx="15" cy="7" r="2" fill="#94a3b8" />
              <circle cx="50" cy="55" r="18" fill="none" stroke={accent} stroke-opacity="0.55" stroke-width="3" vector-effect="non-scaling-stroke" />
              <ellipse cx="50" cy="55" rx="8" ry="18" fill="none" stroke={accent} stroke-opacity="0.55" stroke-width="2.4" vector-effect="non-scaling-stroke" />
              <path d="M33 55h34M37 44h26M37 66h26" stroke={accent} stroke-opacity="0.45" stroke-width="2.4" vector-effect="non-scaling-stroke" />
            {:else}
              <circle cx="72" cy="28" r="8" fill={accent} fill-opacity="0.35" />
              <path d="M18 78 L40 48 L54 64 L67 50 L86 78 Z" fill={accent} fill-opacity="0.4" />
              <rect x="8" y="8" width="84" height="84" rx="8" fill="none" stroke={accent} stroke-opacity="0.25" stroke-width="2" vector-effect="non-scaling-stroke" />
            {/if}
          </svg>
        {:else if n.kind === "shape"}
          {@const geo = shapeGeometry(n.shape)}
          <svg x={n.x} y={n.y} width={n.w} height={n.h} viewBox="0 0 100 100" preserveAspectRatio="none">
            {#if geo.kind === "rect"}
              <rect x="1" y="1" width="98" height="98" rx={geo.rx} fill={n.color} stroke="#1f2937" stroke-opacity="0.1" stroke-width={Math.max(1, view.unit * 1.1)} vector-effect="non-scaling-stroke" />
            {:else if geo.kind === "ellipse"}
              <ellipse cx="50" cy="50" rx="49" ry="49" fill={n.color} stroke="#1f2937" stroke-opacity="0.1" stroke-width={Math.max(1, view.unit * 1.1)} vector-effect="non-scaling-stroke" />
            {:else if geo.kind === "polygon"}
              <polygon points={geo.points} fill={n.color} stroke="#1f2937" stroke-opacity="0.1" stroke-width={Math.max(1, view.unit * 1.1)} stroke-linejoin="round" vector-effect="non-scaling-stroke" />
            {:else}
              <path d={geo.d} fill={n.color} stroke="#1f2937" stroke-opacity="0.1" stroke-width={Math.max(1, view.unit * 1.1)} stroke-linejoin="round" vector-effect="non-scaling-stroke" />
              {#if geo.detail}
                <path d={geo.detail} fill="none" stroke="#1f2937" stroke-opacity="0.1" stroke-width={Math.max(1, view.unit * 1.1)} vector-effect="non-scaling-stroke" />
              {/if}
            {/if}
            {#if !skipShapeLabel.has(n.shape)}
              <rect x="30" y="46" width="40" height="8" rx="3" fill="#1f2937" fill-opacity="0.22" />
            {/if}
          </svg>
        {:else}
          <rect
            x={n.x}
            y={n.y}
            width={n.w}
            height={n.h}
            rx={rxFor(n)}
            fill={n.color}
            stroke="#1f2937"
            stroke-opacity="0.09"
            stroke-width={Math.max(1, view.unit)}
          />
          <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.14} width={n.w * 0.52} height={Math.max(3.5, view.unit * 5)} rx={2} fill="#1f2937" fill-opacity="0.42" />
          <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.32} width={n.w * 0.72} height={Math.max(2.5, view.unit * 3.2)} rx={1.5} fill="#1f2937" fill-opacity="0.18" />
          {#if n.h > view.unit * 55}
            <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.44} width={n.w * 0.58} height={Math.max(2.5, view.unit * 3.2)} rx={1.5} fill="#1f2937" fill-opacity="0.18" />
          {/if}
        {/if}
      {/each}
    </svg>
  {/if}
</div>
