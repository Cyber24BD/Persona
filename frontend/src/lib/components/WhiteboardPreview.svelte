<script lang="ts">
  import type { Edge, Node } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import { edgeGeometry, moduleInfo, type RectLike } from "../whiteboard";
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
    const unit = view?.unit ?? 1;
    const out: { id: number; d: string; color: string }[] = [];
    for (const e of edges ?? []) {
      const from = nodeMap.get(e.fromNodeId);
      const to = nodeMap.get(e.toNodeId);
      if (!from || !to) continue;
      const g = edgeGeometry(from as RectLike, to as RectLike);
      out.push({ id: e.id, d: g.d, color: e.color });
    }
    void unit;
    return out;
  });

  function rxFor(n: Node): number {
    const base = Math.min(n.w, n.h) / 5;
    if (n.kind === "shape") {
      if (n.shape === "pill") return Math.min(n.w, n.h) / 2;
      if (n.shape === "rect" || n.shape === "hexagon") return 2;
      if (n.shape === "diamond" || n.shape === "ellipse") return 4;
      return Math.min(18, base);
    }
    if (n.kind === "sticky") return Math.min(10, n.w / 16);
    if (n.kind === "card") return Math.min(14, n.w / 18);
    if (n.kind === "frame") return 12;
    return 2;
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
        {:else if n.kind === "shape" && n.shape === "ellipse"}
          <ellipse cx={n.x + n.w / 2} cy={n.y + n.h / 2} rx={n.w / 2} ry={n.h / 2} fill={n.color} stroke="#1f2937" stroke-opacity="0.08" stroke-width={Math.max(1, view.unit)} />
          <rect x={n.x + n.w * 0.22} y={n.y + n.h * 0.42} width={n.w * 0.56} height={Math.max(3, view.unit * 4)} rx={2} fill="#1f2937" fill-opacity="0.35" />
        {:else if n.kind === "shape" && n.shape === "diamond"}
          <polygon
            points={`${n.x + n.w / 2},${n.y} ${n.x + n.w},${n.y + n.h / 2} ${n.x + n.w / 2},${n.y + n.h} ${n.x},${n.y + n.h / 2}`}
            fill={n.color}
            stroke="#1f2937"
            stroke-opacity="0.08"
            stroke-width={Math.max(1, view.unit)}
          />
          <rect x={n.x + n.w * 0.28} y={n.y + n.h * 0.44} width={n.w * 0.44} height={Math.max(3, view.unit * 4)} rx={2} fill="#1f2937" fill-opacity="0.32" />
        {:else}
          <rect
            x={n.x}
            y={n.y}
            width={n.w}
            height={n.h}
            rx={rxFor(n)}
            fill={n.color}
            stroke="#1f2937"
            stroke-opacity={n.kind === "sticky" ? "0.09" : "0.07"}
            stroke-width={Math.max(1, view.unit)}
          />
          {#if n.kind !== "shape"}
            <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.14} width={n.w * 0.52} height={Math.max(3.5, view.unit * 5)} rx={2} fill="#1f2937" fill-opacity="0.42" />
            <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.32} width={n.w * 0.72} height={Math.max(2.5, view.unit * 3.2)} rx={1.5} fill="#1f2937" fill-opacity="0.18" />
            {#if n.h > view.unit * 55}
              <rect x={n.x + n.w * 0.1} y={n.y + n.h * 0.44} width={n.w * 0.58} height={Math.max(2.5, view.unit * 3.2)} rx={1.5} fill="#1f2937" fill-opacity="0.18" />
            {/if}
          {:else}
            <rect x={n.x + n.w * 0.22} y={n.y + n.h * 0.44} width={n.w * 0.56} height={Math.max(3, view.unit * 4)} rx={2} fill="#1f2937" fill-opacity="0.35" />
          {/if}
        {/if}
      {/each}
    </svg>
  {/if}
</div>
