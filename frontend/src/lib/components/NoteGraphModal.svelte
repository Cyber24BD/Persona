<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { GraphNode, NoteGraph } from "../../../bindings/persona/internal/modules/notes/models";
  import { errorMessage } from "../format";
  import { LoaderCircle, Network, ArrowUpRight, X, RefreshCw } from "lucide-svelte";

  let {
    onclose,
    onopen,
  }: {
    onclose: () => void;
    onopen: (noteId: number) => void;
  } = $props();

  interface PositionedNode extends GraphNode {
    x: number;
    y: number;
  }

  const fallbackColors = ["#4f46e5", "#0f7a7a", "#157f52", "#a35f05", "#b83a6b", "#6d3fc0", "#2856b8"];

  let graph = $state<NoteGraph | null>(null);
  let layout = $state<PositionedNode[]>([]);
  let loading = $state(true);
  let error = $state("");
  let selectedId = $state<number | null>(null);
  let reloadSeq = 0;

  const nodeMap = $derived.by(() => {
    const map = new Map<number, PositionedNode>();
    for (const n of layout) map.set(n.id, n);
    return map;
  });

  const selectedNode = $derived(selectedId != null ? nodeMap.get(selectedId) ?? null : null);

  const neighborIds = $derived.by(() => {
    const set = new Set<number>();
    if (selectedId == null || !graph) return set;
    set.add(selectedId);
    for (const e of graph.edges ?? []) {
      if (e.from === selectedId) set.add(e.to);
      if (e.to === selectedId) set.add(e.from);
    }
    return set;
  });

  const edgeLines = $derived.by(() => {
    const out: { key: string; x1: number; y1: number; x2: number; y2: number; active: boolean; dim: boolean }[] = [];
    for (const e of graph?.edges ?? []) {
      const a = nodeMap.get(e.from);
      const b = nodeMap.get(e.to);
      if (!a || !b) continue;
      const active = selectedId != null && (e.from === selectedId || e.to === selectedId);
      out.push({
        key: `${e.from}-${e.to}`,
        x1: a.x,
        y1: a.y,
        x2: b.x,
        y2: b.y,
        active,
        dim: selectedId != null && !active,
      });
    }
    return out;
  });

  function radiusFor(n: GraphNode): number {
    return 8 + Math.min(n.degree, 6) * 2.2 + (n.pinned ? 1 : 0);
  }

  function colorFor(n: GraphNode, index: number): string {
    if (n.color && /^#[0-9a-fA-F]{3,8}$/.test(n.color)) return n.color;
    return fallbackColors[index % fallbackColors.length];
  }

  function colorForNode(node: PositionedNode): string {
    const index = layout.findIndex((n) => n.id === node.id);
    return colorFor(node, index);
  }

  function truncateTitle(raw: string): string {
    const title = (raw || "Untitled note").trim();
    return title.length > 18 ? title.slice(0, 17) + "…" : title;
  }

  function computeLayout(g: NoteGraph): PositionedNode[] {
    const raw = (g.nodes ?? []).map((n, i, arr) => {
      const angle = (i / Math.max(arr.length, 1)) * Math.PI * 2 - Math.PI / 2;
      const ring = arr.length === 1 ? 0 : 160 + (i % 2) * 50;
      return { ...n, x: 400 + Math.cos(angle) * ring, y: 280 + Math.sin(angle) * ring * 0.68 };
    });
    const n = raw.length;
    if (n === 0) return raw;
    const edges = g.edges ?? [];
    const minX = 46, maxX = 754, minY = 44, maxY = 500;
    const cx = 400, cy = 272;
    const ideal = n > 24 ? 95 : 130;

    for (let iter = 0; iter < 260; iter++) {
      const cooling = 1 - iter / 300;
      // Repulsion
      for (let i = 0; i < n; i++) {
        for (let j = i + 1; j < n; j++) {
          let dx = raw[i].x - raw[j].x;
          let dy = raw[i].y - raw[j].y;
          let dist = Math.hypot(dx, dy);
          if (dist < 0.01) {
            dx = (i % 2 === 0 ? 1 : -1) * 0.5;
            dy = (j % 2 === 0 ? 1 : -1) * 0.5;
            dist = 0.5;
          }
          const reach = 230;
          if (dist < reach) {
            const force = ((reach - dist) / reach) * 2.2 * cooling;
            const fx = (dx / dist) * force;
            const fy = (dy / dist) * force;
            raw[i].x += fx;
            raw[i].y += fy;
            raw[j].x -= fx;
            raw[j].y -= fy;
          }
        }
      }
      // Spring for edges
      for (const e of edges) {
        const a = raw.find((x) => x.id === e.from);
        const b = raw.find((x) => x.id === e.to);
        if (!a || !b) continue;
        const dx = b.x - a.x;
        const dy = b.y - a.y;
        const dist = Math.max(Math.hypot(dx, dy), 0.01);
        const delta = (dist - ideal) * 0.022 * cooling;
        const fx = (dx / dist) * delta;
        const fy = (dy / dist) * delta;
        a.x += fx;
        a.y += fy;
        b.x -= fx;
        b.y -= fy;
      }
      // Gravity to center
      for (const node of raw) {
        node.x += (cx - node.x) * 0.004;
        node.y += (cy - node.y) * 0.004;
        node.x = Math.max(minX, Math.min(maxX, node.x));
        node.y = Math.max(minY, Math.min(maxY, node.y));
      }
    }
    return raw;
  }

  async function load() {
    const seq = ++reloadSeq;
    loading = true;
    error = "";
    try {
      const res = await NotesService.Graph();
      if (seq !== reloadSeq) return;
      graph = res;
      layout = computeLayout(res);
      if (selectedId != null && !layout.some((n) => n.id === selectedId)) selectedId = null;
    } catch (e) {
      if (seq !== reloadSeq) return;
      error = errorMessage(e);
    } finally {
      if (seq === reloadSeq) loading = false;
    }
  }

  function selectNode(id: number) {
    selectedId = selectedId === id ? null : id;
  }

  function onNodeKey(e: KeyboardEvent, id: number) {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      selectNode(id);
    }
  }

  function openSelected() {
    if (selectedNode) onopen(selectedNode.id);
  }

  onMount(() => {
    void load();
  });
</script>

<Modal
  title="Note graph"
  subtitle="Active notes and their resolved [[wiki]] links. Select a node to highlight its connections."
  onclose={onclose}
  wide
>
  <div class="-mx-2 space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2 px-2">
      <div class="flex flex-wrap items-center gap-2 text-[11.5px] text-muted">
        <span class="chip-violet"><Network size={11} /> {graph?.nodes?.length ?? 0} notes</span>
        <span class="chip-neutral">{graph?.links ?? 0} links</span>
        <span class="chip-neutral">{graph?.isolated ?? 0} unlinked</span>
      </div>
      <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => void load()} disabled={loading}>
        <RefreshCw size={12} class={loading ? "animate-spin" : ""} /> Refresh
      </button>
    </div>

    {#if loading}
      <div class="flex h-[360px] items-center justify-center gap-2 text-[12px] text-muted sm:h-[420px]">
        <LoaderCircle size={15} class="animate-spin" /> Building the graph…
      </div>
    {:else if error}
      <div class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</div>
    {:else if !graph || (graph.nodes ?? []).length === 0}
      <div class="flex h-[300px] flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-line text-center text-[12px] text-muted">
        <Network size={22} class="text-muted" />
        <div>No notes yet. Create notes and link them with <span class="font-mono">[[Note title]]</span> to see the graph.</div>
      </div>
    {:else}
      <div class="overflow-hidden rounded-xl border border-line bg-surface2/40">
        <svg viewBox="0 0 800 560" class="block h-auto max-h-[62vh] w-full" role="img" aria-label="Note graph">
          <defs>
            <marker id="note-graph-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
              <path d="M 0 0 L 10 5 L 0 10 z" fill="var(--muted)" />
            </marker>
            <marker id="note-graph-arrow-active" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
              <path d="M 0 0 L 10 5 L 0 10 z" fill="var(--accent)" />
            </marker>
          </defs>

          {#each edgeLines as edge (edge.key)}
            <line
              x1={edge.x1}
              y1={edge.y1}
              x2={edge.x2}
              y2={edge.y2}
              stroke={edge.active ? "var(--accent)" : "var(--muted)"}
              stroke-width={edge.active ? 1.8 : 1}
              stroke-opacity={edge.active ? 0.8 : edge.dim ? 0.12 : 0.28}
              marker-end={edge.active ? "url(#note-graph-arrow-active)" : "url(#note-graph-arrow)"}
            />
          {/each}

          {#each layout as node, i (node.id)}
            {@const r = radiusFor(node)}
            {@const dimmed = selectedId != null && !neighborIds.has(node.id)}
            {@const selected = selectedId === node.id}
            <g
              class="cursor-pointer outline-none transition-opacity"
              opacity={dimmed ? 0.28 : 1}
              role="button"
              tabindex="0"
              aria-label={`${node.title || "Untitled note"} · ${node.degree} links`}
              onclick={() => selectNode(node.id)}
              onkeydown={(e) => onNodeKey(e, node.id)}
            >
              <title>{node.title || "Untitled note"}{node.notebook ? ` · ${node.notebook}` : ""} · {node.degree} links</title>
              {#if selected}
                <circle cx={node.x} cy={node.y} r={r + 6} fill="var(--accent)" opacity="0.18" />
              {/if}
              {#if node.pinned}
                <circle cx={node.x} cy={node.y} r={r + 3} fill="none" stroke="var(--accent)" stroke-width="1.4" stroke-opacity="0.75" />
              {/if}
              <circle
                cx={node.x}
                cy={node.y}
                r={r}
                fill={colorFor(node, i)}
                stroke={selected ? "var(--ink)" : "var(--surface)"}
                stroke-width={selected ? 2.5 : 2}
              />
              {#if selected}
                <circle cx={node.x} cy={node.y} r={r + 10} fill="var(--surface)" opacity="0" />
              {/if}
              <text
                x={node.x}
                y={node.y + r + 13}
                text-anchor="middle"
                font-size="11"
                font-weight="500"
                fill={dimmed ? "var(--muted)" : "var(--ink-2)"}
                pointer-events="none"
              >{truncateTitle(node.title)}</text>
            </g>
          {/each}
        </svg>
      </div>

      {#if selectedNode}
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-line bg-surface px-3 py-2.5">
          <div class="flex min-w-0 items-center gap-2.5">
            <span class="h-3 w-3 shrink-0 rounded-full" style="background:{colorForNode(selectedNode)}"></span>
            <div class="min-w-0">
              <div class="truncate text-[13px] font-semibold text-ink">{selectedNode.title || "Untitled note"}</div>
              <div class="truncate text-[11px] text-muted">
                {selectedNode.notebook || "No notebook"} · {selectedNode.degree} link{selectedNode.degree === 1 ? "" : "s"}
              </div>
            </div>
          </div>
          <div class="flex items-center gap-2">
            <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => (selectedId = null)}><X size={12} /> Clear</button>
            <button class="btn-accent btn-sm" onclick={openSelected}>
              Open note <ArrowUpRight size={13} />
            </button>
          </div>
        </div>
      {:else}
        <p class="px-1 text-[11px] text-muted">Tip: select a node to highlight its neighbors, then open it to edit. Link notes with <span class="font-mono">[[Title]]</span> to add edges.</p>
      {/if}
    {/if}
  </div>
</Modal>
