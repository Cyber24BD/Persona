<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { GraphEdge, GraphNode, NoteGraph } from "../../../bindings/persona/internal/modules/notes/models";
  import { errorMessage, formatDate } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    ArrowUpRight,
    LoaderCircle,
    Minus,
    Network,
    Pin,
    Plus,
    RefreshCw,
    Search,
    X,
  } from "lucide-svelte";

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

  interface NeighborRow {
    node: PositionedNode;
    direction: "out" | "in" | "both";
    kind: string;
    count: number;
  }

  const fallbackColors = ["#4f46e5", "#0f7a7a", "#157f52", "#a35f05", "#b83a6b", "#6d3fc0", "#2856b8"];
  const BASE_W = 800;
  const BASE_H = 560;

  let graph = $state<NoteGraph | null>(null);
  let layout = $state<PositionedNode[]>([]);
  let loading = $state(true);
  let error = $state("");
  let selectedId = $state<number | null>(null);
  let reloadSeq = 0;
  let creatingMissing = $state(false);

  // Filters / controls
  let query = $state("");
  let notebookFilter = $state("all");
  let hideIsolated = $state(false);
  let showMissing = $state(true);
  let focusOnly = $state(false);
  let zoom = $state(1);

  // Drag state
  let svgEl = $state<SVGSVGElement>();
  let dragId = $state<number | null>(null);
  let dragMoved = false;
  let suppressClick = false;
  let dragStart = { x: 0, y: 0 };

  const nodeMap = $derived.by(() => {
    const map = new Map<number, PositionedNode>();
    for (const n of layout) map.set(n.id, n);
    return map;
  });

  const selectedNode = $derived(selectedId != null ? nodeMap.get(selectedId) ?? null : null);

  const notebookOptions = $derived.by(() => {
    const set = new Set<string>();
    for (const n of graph?.nodes ?? []) {
      if (n.kind !== "missing" && n.notebook) set.add(n.notebook);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  });

  const neighborMap = $derived.by(() => {
    const map = new Map<number, NeighborRow>();
    if (selectedId == null || !graph) return map;
    for (const e of graph.edges ?? []) {
      if (e.from === selectedId) {
        const target = nodeMap.get(e.to);
        if (!target) continue;
        const cur = map.get(e.to);
        if (cur) cur.direction = "both";
        else map.set(e.to, { node: target, direction: "out", kind: e.kind, count: e.count });
      }
      if (e.to === selectedId) {
        const source = nodeMap.get(e.from);
        if (!source) continue;
        const cur = map.get(e.from);
        if (cur) {
          if (cur.direction === "out") cur.direction = "both";
        } else {
          map.set(e.from, { node: source, direction: "in", kind: e.kind, count: e.count });
        }
      }
    }
    return map;
  });

  const neighborIds = $derived.by(() => {
    const set = new Set<number>();
    if (selectedId != null) set.add(selectedId);
    for (const id of neighborMap.keys()) set.add(id);
    return set;
  });

  const outgoingRows = $derived.by(() => {
    const rows: NeighborRow[] = [];
    for (const row of neighborMap.values()) {
      if (row.direction === "out" || row.direction === "both") rows.push(row);
    }
    return rows.sort((a, b) => (a.node.title || "Untitled").localeCompare(b.node.title || "Untitled"));
  });

  const incomingRows = $derived.by(() => {
    const rows: NeighborRow[] = [];
    for (const row of neighborMap.values()) {
      if (row.direction === "in" || row.direction === "both") rows.push(row);
    }
    return rows.sort((a, b) => (a.node.title || "Untitled").localeCompare(b.node.title || "Untitled"));
  });

  const filteredNodes = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return layout.filter((n) => {
      if (n.kind === "missing" && !showMissing) return false;
      if (hideIsolated && n.degree === 0 && n.kind !== "missing") return false;
      if (notebookFilter !== "all" && (n.kind === "missing" || n.notebook !== notebookFilter)) return false;
      if (q) {
        const hay = `${n.title} ${n.notebook} ${(n.tags ?? []).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const displayNodes = $derived.by(() => {
    if (!focusOnly || selectedId == null) return filteredNodes;
    return filteredNodes.filter((n) => neighborIds.has(n.id));
  });

  const displayIdSet = $derived(new Set(displayNodes.map((n) => n.id)));

  const displayEdges = $derived.by(() => {
    const edges: GraphEdge[] = [];
    for (const e of graph?.edges ?? []) {
      if (displayIdSet.has(e.from) && displayIdSet.has(e.to)) edges.push(e);
    }
    return edges;
  });

  const edgeLines = $derived.by(() => {
    const out: { key: string; x1: number; y1: number; x2: number; y2: number; active: boolean; dim: boolean; kind: string }[] = [];
    for (const e of displayEdges) {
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
        dim: selectedId != null && !active && !focusOnly,
        kind: e.kind,
      });
    }
    return out;
  });

  const viewBox = $derived.by(() => {
    const w = BASE_W / zoom;
    const h = BASE_H / zoom;
    return `${(BASE_W - w) / 2} ${(BASE_H - h) / 2} ${w} ${h}`;
  });

  function radiusFor(n: GraphNode): number {
    if (n.kind === "missing") return 7 + Math.min(n.degree, 4) * 1.2;
    return 8 + Math.min(n.degree, 6) * 2.2 + (n.pinned ? 1 : 0);
  }

  function colorFor(n: GraphNode, index: number): string {
    if (n.kind === "missing") return "var(--surface)";
    if (n.color && /^#[0-9a-fA-F]{3,8}$/.test(n.color)) return n.color;
    return fallbackColors[index % fallbackColors.length];
  }

  function colorForNode(node: PositionedNode): string {
    if (node.kind === "missing") return "var(--surface)";
    const index = layout.findIndex((n) => n.id === node.id);
    return colorFor(node, Math.max(index, 0));
  }

  function truncateTitle(raw: string): string {
    const title = (raw || "Untitled note").trim();
    return title.length > 18 ? title.slice(0, 17) + "…" : title;
  }

  function edgeDash(kind: string): string | undefined {
    if (kind === "unresolved") return "4 3";
    if (kind === "entity") return "2 3";
    if (kind === "mixed") return "6 2";
    return undefined;
  }

  function computeLayout(g: NoteGraph): PositionedNode[] {
    const raw: PositionedNode[] = (g.nodes ?? []).map((n, i, arr) => {
      if (n.kind === "missing") {
        // Place missing nodes on an outer ring so they stay readable.
        const angle = (i / Math.max(arr.length, 1)) * Math.PI * 2 - Math.PI / 2;
        return { ...n, x: 400 + Math.cos(angle) * 210, y: 280 + Math.sin(angle) * 175 };
      }
      const angle = (i / Math.max(arr.length, 1)) * Math.PI * 2 - Math.PI / 2;
      const ring = arr.length === 1 ? 0 : 160 + (i % 2) * 50;
      return { ...n, x: 400 + Math.cos(angle) * ring, y: 280 + Math.sin(angle) * ring * 0.68 };
    });
    const n = raw.length;
    if (n === 0) return raw;
    const byId = new Map<number, PositionedNode>();
    for (const node of raw) byId.set(node.id, node);
    const edges = (g.edges ?? []).map((e) => ({ a: byId.get(e.from), b: byId.get(e.to) })).filter((e) => e.a && e.b) as { a: PositionedNode; b: PositionedNode }[];
    const minX = 46, maxX = 754, minY = 44, maxY = 510;
    const cx = 400, cy = 275;
    const ideal = n > 120 ? 70 : n > 48 ? 95 : 130;
    const reach = n > 120 ? 150 : 230;
    const cell = reach;
    const iterations = n > 140 ? 70 : n > 60 ? 140 : 240;

    for (let iter = 0; iter < iterations; iter++) {
      const cooling = 1 - iter / (iterations + 30);
      // Spatial hash for repulsion (nearby cells only) keeps large graphs fast.
      const buckets = new Map<string, PositionedNode[]>();
      for (const node of raw) {
        const key = `${Math.floor(node.x / cell)}:${Math.floor(node.y / cell)}`;
        const list = buckets.get(key);
        if (list) list.push(node);
        else buckets.set(key, [node]);
      }
      for (const node of raw) {
        const gx = Math.floor(node.x / cell);
        const gy = Math.floor(node.y / cell);
        for (let ox = -1; ox <= 1; ox++) {
          for (let oy = -1; oy <= 1; oy++) {
            const list = buckets.get(`${gx + ox}:${gy + oy}`);
            if (!list) continue;
            for (const other of list) {
              if (other.id <= node.id) continue;
              let dx = node.x - other.x;
              let dy = node.y - other.y;
              let dist = Math.hypot(dx, dy);
              if (dist < 0.01) {
                dx = (node.id % 2 === 0 ? 1 : -1) * 0.5;
                dy = (other.id % 2 === 0 ? 1 : -1) * 0.5;
                dist = 0.5;
              }
              if (dist < reach) {
                const force = ((reach - dist) / reach) * 2.2 * cooling;
                const fx = (dx / dist) * force;
                const fy = (dy / dist) * force;
                node.x += fx;
                node.y += fy;
                other.x -= fx;
                other.y -= fy;
              }
            }
          }
        }
      }
      // Spring for edges
      for (const e of edges) {
        const dx = e.b.x - e.a.x;
        const dy = e.b.y - e.a.y;
        const dist = Math.max(Math.hypot(dx, dy), 0.01);
        const delta = (dist - ideal) * 0.022 * cooling;
        const fx = (dx / dist) * delta;
        const fy = (dy / dist) * delta;
        e.a.x += fx;
        e.a.y += fy;
        e.b.x -= fx;
        e.b.y -= fy;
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
    if (suppressClick) return;
    selectedId = selectedId === id ? null : id;
  }

  function onNodeKey(e: KeyboardEvent, id: number) {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      selectNode(id);
    }
  }

  function openSelected() {
    if (selectedNode && selectedNode.kind !== "missing") onopen(selectedNode.id);
  }

  async function createSelectedMissing() {
    if (!selectedNode || selectedNode.kind !== "missing" || creatingMissing) return;
    creatingMissing = true;
    try {
      const created = await NotesService.CreateNote({
        id: 0,
        title: selectedNode.title,
        bodyMd: "",
        notebookId: 0,
        pinned: false,
        color: "",
        type: "note",
        tags: [],
      });
      toasts.success(`Created "${created.title || "Untitled note"}"`);
      onopen(created.id);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      creatingMissing = false;
    }
  }

  function svgPoint(e: PointerEvent): { x: number; y: number } | null {
    if (!svgEl) return null;
    const rect = svgEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return null;
    const w = BASE_W / zoom;
    const h = BASE_H / zoom;
    const vx = (BASE_W - w) / 2;
    const vy = (BASE_H - h) / 2;
    return {
      x: vx + ((e.clientX - rect.left) / rect.width) * w,
      y: vy + ((e.clientY - rect.top) / rect.height) * h,
    };
  }

  function onNodePointerDown(e: PointerEvent, node: PositionedNode) {
    if (e.button !== 0) return;
    e.stopPropagation();
    dragId = node.id;
    dragMoved = false;
    dragStart = { x: e.clientX, y: e.clientY };
    svgEl?.setPointerCapture?.(e.pointerId);
  }

  function onSvgPointerMove(e: PointerEvent) {
    if (dragId == null) return;
    const dxScreen = e.clientX - dragStart.x;
    const dyScreen = e.clientY - dragStart.y;
    if (!dragMoved && Math.hypot(dxScreen, dyScreen) < 3) return;
    dragMoved = true;
    const pt = svgPoint(e);
    if (!pt) return;
    const node = layout.find((n) => n.id === dragId);
    if (!node) return;
    node.x = Math.max(24, Math.min(BASE_W - 24, pt.x));
    node.y = Math.max(24, Math.min(BASE_H - 24, pt.y));
    layout = [...layout];
  }

  function onSvgPointerUp() {
    if (dragId == null) return;
    dragId = null;
    if (dragMoved) {
      suppressClick = true;
      setTimeout(() => (suppressClick = false), 60);
    }
  }

  function setZoom(next: number) {
    zoom = Math.max(0.6, Math.min(2.4, Math.round(next * 10) / 10));
  }

  function focusHub() {
    const hub = graph?.hub;
    if (hub && hub.id > 0) selectedId = selectedNode?.id === hub.id ? null : hub.id;
  }

  onMount(() => {
    void load();
  });
</script>

<Modal
  title="Note graph"
  subtitle="Active notes, wiki/entity links and unresolved targets. Drag nodes, select to see outgoing links and backlinks, or create missing notes."
  onclose={onclose}
  wide
>
  <div class="-mx-2 space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2 px-2">
      <div class="flex flex-wrap items-center gap-1.5 text-[11.5px] text-muted">
        <span class="chip-violet"><Network size={11} /> {graph?.notes ?? 0} notes</span>
        <span class="chip-neutral">{graph?.links ?? 0} links</span>
        <span class="chip-neutral">{graph?.backlinks ?? 0} backlinks</span>
        {#if (graph?.missing ?? 0) > 0}
          <span class="chip-warn">{graph?.missing} unresolved</span>
        {/if}
        <span class="chip-neutral">{graph?.isolated ?? 0} unlinked</span>
        {#if graph?.hub && graph.hub.id > 0}
          <button type="button" class="chip-accent transition hover:opacity-80" title="Select the most connected note" onclick={focusHub}>
            Hub: {graph.hub.title || "Untitled"} · {graph.hub.degree}
          </button>
        {/if}
      </div>
      <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => void load()} disabled={loading}>
        <RefreshCw size={12} class={loading ? "animate-spin" : ""} /> Refresh
      </button>
    </div>

    {#if !loading && graph && (graph.nodes ?? []).length > 0}
      <div class="flex flex-wrap items-center gap-2 px-2">
        <div class="relative min-w-[160px] flex-1">
          <Search size={12} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
          <input
            class="input !h-8 !py-1 !pl-8 !pr-8 text-xs"
            placeholder="Filter by title, tag or notebook…"
            aria-label="Filter graph nodes"
            bind:value={query}
          />
          {#if query}
            <button class="absolute right-1 top-1/2 grid h-7 w-7 -translate-y-1/2 place-items-center rounded text-muted hover:text-ink" aria-label="Clear filter" onclick={() => (query = "")}>
              <X size={12} />
            </button>
          {/if}
        </div>
        <select class="input !h-8 !w-auto !py-1 text-xs" bind:value={notebookFilter} aria-label="Filter by notebook">
          <option value="all">All notebooks</option>
          {#each notebookOptions as nb (nb)}
            <option value={nb}>{nb}</option>
          {/each}
        </select>
        <label class="inline-flex min-h-8 cursor-pointer items-center gap-1.5 text-[11px] text-ink2">
          <input type="checkbox" bind:checked={showMissing} /> Unresolved
        </label>
        <label class="inline-flex min-h-8 cursor-pointer items-center gap-1.5 text-[11px] text-ink2">
          <input type="checkbox" bind:checked={hideIsolated} /> Hide unlinked
        </label>
        <label class="inline-flex min-h-8 cursor-pointer items-center gap-1.5 text-[11px] text-ink2" title="Show only the selected note and its direct neighbors">
          <input type="checkbox" bind:checked={focusOnly} disabled={selectedId == null} /> Focus neighbors
        </label>
        <div class="ml-auto flex items-center gap-1">
          <button type="button" class="icon-btn !h-8 !w-8" aria-label="Zoom out" title="Zoom out" onclick={() => setZoom(zoom - 0.2)} disabled={zoom <= 0.6}>
            <Minus size={13} />
          </button>
          <span class="w-10 text-center text-[10.5px] tabular-nums text-muted">{Math.round(zoom * 100)}%</span>
          <button type="button" class="icon-btn !h-8 !w-8" aria-label="Zoom in" title="Zoom in" onclick={() => setZoom(zoom + 0.2)} disabled={zoom >= 2.4}>
            <Plus size={13} />
          </button>
        </div>
      </div>
    {/if}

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
    {:else if displayNodes.length === 0}
      <div class="flex h-[240px] flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-line text-center text-[12px] text-muted">
        <div>No nodes match the current filter.</div>
        <button class="btn-secondary btn-sm" onclick={() => { query = ""; notebookFilter = "all"; hideIsolated = false; showMissing = true; focusOnly = false; }}>Reset filters</button>
      </div>
    {:else}
      <div class="overflow-hidden rounded-xl border border-line bg-surface2/40">
        <svg
          bind:this={svgEl}
          {viewBox}
          class="block h-auto max-h-[58vh] w-full touch-none select-none"
          role="img"
          aria-label="Note graph"
          onpointermove={onSvgPointerMove}
          onpointerup={onSvgPointerUp}
          onpointercancel={onSvgPointerUp}
          onpointerleave={onSvgPointerUp}
        >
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
              stroke={edge.active ? "var(--accent)" : edge.kind === "unresolved" ? "var(--warn, #a35f05)" : "var(--muted)"}
              stroke-width={edge.active ? 1.8 : 1}
              stroke-opacity={edge.active ? 0.85 : edge.dim ? 0.1 : 0.3}
              stroke-dasharray={edgeDash(edge.kind)}
              marker-end={edge.active ? "url(#note-graph-arrow-active)" : "url(#note-graph-arrow)"}
            />
          {/each}

          {#each displayNodes as node, i (node.id)}
            {@const r = radiusFor(node)}
            {@const dimmed = selectedId != null && !neighborIds.has(node.id) && !focusOnly}
            {@const selected = selectedId === node.id}
            {@const missing = node.kind === "missing"}
            <g
              class="cursor-grab outline-none active:cursor-grabbing"
              opacity={dimmed ? 0.28 : 1}
              role="button"
              tabindex="0"
              aria-label={`${node.title || "Untitled note"} · ${node.degree} links${missing ? " · unresolved" : ""}`}
              onpointerdown={(e) => onNodePointerDown(e, node)}
              onclick={() => selectNode(node.id)}
              onkeydown={(e) => onNodeKey(e, node.id)}
            >
              <title>
                {node.title || "Untitled note"}{node.notebook ? ` · ${node.notebook}` : ""}{missing ? " · unresolved link target" : ` · ${node.degree} links · ${node.incoming} in / ${node.outgoing} out`}
              </title>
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
                fill-opacity={missing ? 0.7 : 1}
                stroke={selected ? "var(--ink)" : "var(--surface)"}
                stroke-width={selected ? 2.5 : 2}
                stroke-dasharray={missing ? "3 2" : undefined}
              />
              {#if node.source === "obsidian"}
                <rect x={node.x - r - 5} y={node.y - r - 5} width="7" height="7" rx="1.5" fill="var(--violet, #6d3fc0)" opacity="0.85">
                  <title>Synced from Obsidian</title>
                </rect>
              {/if}
              <text
                x={node.x}
                y={node.y + r + 13}
                text-anchor="middle"
                font-size="11"
                font-weight="500"
                fill={missing ? "var(--muted)" : dimmed ? "var(--muted)" : "var(--ink-2)"}
                pointer-events="none"
              >{truncateTitle(node.title)}</text>
            </g>
          {/each}
        </svg>
        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-surface px-2.5 py-1.5 text-[10px] text-muted">
          <span class="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
            <span class="inline-flex items-center gap-1"><span class="inline-block h-2 w-2 rounded-full bg-accent"></span> note</span>
            <span class="inline-flex items-center gap-1"><span class="inline-block h-2 w-2 rounded-full border border-dashed border-muted bg-surface"></span> unresolved</span>
            <span class="inline-flex items-center gap-1"><span class="inline-block h-1.5 w-3 border-t border-muted"></span> wiki</span>
            <span class="inline-flex items-center gap-1"><span class="inline-block h-1.5 w-3 border-t border-dotted border-muted"></span> entity</span>
            <span class="inline-flex items-center gap-1"><span class="inline-block h-2 w-2 rounded-sm bg-violet"></span> Obsidian</span>
            <span class="inline-flex items-center gap-1"><Pin size={9} /> pinned ring</span>
          </span>
          <span>Drag nodes · click to select · zoom with controls</span>
        </div>
      </div>

      {#if selectedNode}
        <div class="rounded-xl border border-line bg-surface px-3 py-2.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2.5">
              <span class="h-3 w-3 shrink-0 rounded-full border {selectedNode.kind === 'missing' ? 'border-dashed border-muted bg-surface' : ''}" style={selectedNode.kind === 'missing' ? '' : `background:${colorForNode(selectedNode)}`}></span>
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate text-[13px] font-semibold text-ink">{selectedNode.title || "Untitled note"}</span>
                  {#if selectedNode.kind === "missing"}<span class="chip-warn">unresolved target</span>{/if}
                  {#if selectedNode.source === "obsidian"}<span class="chip-violet">Obsidian</span>{/if}
                  {#if selectedNode.notebook}<span class="chip-neutral">{selectedNode.notebook}</span>{/if}
                </div>
                <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted">
                  {#if selectedNode.kind === "missing"}
                    <span>Referenced by {selectedNode.incoming} note{selectedNode.incoming === 1 ? "" : "s"}</span>
                  {:else}
                    <span>{selectedNode.incoming} incoming · {selectedNode.outgoing} outgoing</span>
                    <span>· {selectedNode.degree} link{selectedNode.degree === 1 ? "" : "s"}</span>
                    {#if selectedNode.updatedAt}<span>· updated {formatDate(selectedNode.updatedAt)}</span>{/if}
                  {/if}
                  {#each selectedNode.tags ?? [] as tag (tag)}
                    <span class="text-rose/80">#{tag}</span>
                  {/each}
                </div>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => (selectedId = null)}><X size={12} /> Clear</button>
              {#if selectedNode.kind === "missing"}
                <button class="btn-accent btn-sm" onclick={() => void createSelectedMissing()} disabled={creatingMissing}>
                  {#if creatingMissing}<LoaderCircle size={13} class="animate-spin" />{:else}<Plus size={13} />{/if}
                  Create note
                </button>
              {:else}
                <button class="btn-accent btn-sm" onclick={openSelected}>
                  Open note <ArrowUpRight size={13} />
                </button>
              {/if}
            </div>
          </div>

          {#if selectedNode.kind !== "missing" && (incomingRows.length > 0 || outgoingRows.length > 0)}
            <div class="mt-2.5 grid gap-2 border-t border-line pt-2.5 sm:grid-cols-2">
              <div>
                <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Links from this note</div>
                {#if outgoingRows.length === 0}
                  <p class="mt-1 text-[11px] text-muted">No outgoing links.</p>
                {:else}
                  <div class="mt-1 max-h-[130px] space-y-0.5 overflow-y-auto pr-1">
                    {#each outgoingRows as row (row.node.id)}
                      <button
                        type="button"
                        class="flex w-full items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-[11.5px] text-ink2 transition hover:bg-surface2"
                        onclick={() => (selectedId = row.node.id)}
                      >
                        <span class="shrink-0 text-muted">→</span>
                        <span class="min-w-0 flex-1 truncate">{row.node.title || "Untitled note"}</span>
                        {#if row.direction === "both"}<span class="chip-neutral !px-1 !py-0 !text-[9px]">mutual</span>{/if}
                        {#if row.kind !== "wiki"}<span class="chip-neutral !px-1 !py-0 !text-[9px]">{row.kind}</span>{/if}
                      </button>
                    {/each}
                  </div>
                {/if}
              </div>
              <div>
                <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Backlinks to this note</div>
                {#if incomingRows.length === 0}
                  <p class="mt-1 text-[11px] text-muted">No backlinks yet.</p>
                {:else}
                  <div class="mt-1 max-h-[130px] space-y-0.5 overflow-y-auto pr-1">
                    {#each incomingRows as row (row.node.id)}
                      <button
                        type="button"
                        class="flex w-full items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-[11.5px] text-ink2 transition hover:bg-surface2"
                        onclick={() => (selectedId = row.node.id)}
                      >
                        <span class="shrink-0 text-muted">←</span>
                        <span class="min-w-0 flex-1 truncate">{row.node.title || "Untitled note"}</span>
                        {#if row.kind !== "wiki"}<span class="chip-neutral !px-1 !py-0 !text-[9px]">{row.kind}</span>{/if}
                      </button>
                    {/each}
                  </div>
                {/if}
              </div>
            </div>
          {/if}
          {#if selectedNode.kind === "missing"}
            <p class="mt-2 text-[11px] leading-relaxed text-muted">
              This ghost node represents one or more wiki links whose target note does not exist or is archived. Create the note to resolve the link(s), or select a linked note to see the context.
            </p>
          {/if}
        </div>
      {:else}
        <p class="px-1 text-[11px] text-muted">
          Tip: select a node to inspect its outgoing links and backlinks, drag nodes to untangle the layout, use filters to focus a notebook/tag, or click a dashed unresolved node to create the missing note. Link notes with <span class="font-mono">[[Title]]</span> or <span class="font-mono">[[Title|Alias]]</span>.
        </p>
      {/if}
    {/if}
  </div>
</Modal>
