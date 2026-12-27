<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import * as Wb from "../../../bindings/persona/whiteboardservice";
  import type {
    Edge,
    Node,
    NodeInput,
    NodeMove,
    TemplateInfo,
    WhiteboardDetail,
  } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import WhiteboardEntityPicker from "./WhiteboardEntityPicker.svelte";
  import WhiteboardTemplateGallery from "./WhiteboardTemplateGallery.svelte";
  import WhiteboardShape from "./WhiteboardShape.svelte";
  import WhiteboardChart from "./WhiteboardChart.svelte";
  import WhiteboardEmbed from "./WhiteboardEmbed.svelte";
  import { app } from "../stores/app.svelte";
  import { toasts } from "../toast.svelte";
  import { errorMessage } from "../format";
  import type { IconComponent } from "../nav";
  import { isMobileViewport } from "../viewport.svelte";
  import { parsePublicHttpsUrl } from "../safeUrl";
  import { registerBackHandler } from "../back.svelte";
  import {
    branchEdgeColor,
    flowPreset,
    flowPresets,
    isDecisionNode,
    isFlowCapable,
    layoutFlowGraph,
    placeFlowChild,
    type FlowDirection,
  } from "../whiteboardFlow";
  import {
    arrowHead,
    chartTypeLabel,
    chartTypes,
    clampZoom,
    cloneEdge,
    cloneNode,
    connectorColors,
    defaultChartBody,
    defaultNodeColor,
    defaultNodeSize,
    edgeGeometry,
    embedTypeLabel,
    embedTypes,
    moduleInfo,
    nodeKindLabel,
    nodeShapeGroups,
    paletteForKind,
    shapeContentStyle,
    snapValue,
    toEdgeInput,
    toNodeInput,
    withAlpha,
    type EdgeGeometry,
    type PickedEntity,
  } from "../whiteboard";
  import {
    ArrowLeft,
    MousePointer2,
    Hand,
    StickyNote,
    Type,
    Shapes,
    Frame,
    Spline,
    Link2,
    Unlink,
    Undo2,
    Redo2,
    LayoutGrid,
    Download,
    PanelRight,
    Plus,
    Minus,
    Maximize,
    Copy,
    Trash2,
    Check,
    LoaderCircle,
    TriangleAlert,
    ExternalLink,
    BringToFront,
    SendToBack,
    X,
    FolderKanban,
    ListChecks,
    Flame,
    GraduationCap,
    NotebookPen,
    CalendarDays,
    Briefcase,
    ChartColumn,
    Image as ImageIcon,
    Workflow,
    MoveDown,
    MoveRight,
    WandSparkles,
    GitBranchPlus,
  } from "lucide-svelte";

  let {
    boardId,
    onclose,
    onchanged,
  }: {
    boardId: number;
    onclose: () => void;
    onchanged?: () => void;
  } = $props();

  type Tool = "select" | "hand" | "sticky" | "text" | "shape" | "flow" | "frame" | "chart" | "embed" | "connect";
  type PickerState = { mode: "add" } | { mode: "link"; nodeId: number };

  interface Snapshot {
    nodes: Node[];
    edges: Edge[];
  }
  interface MoveItem {
    id: number;
    ox: number;
    oy: number;
  }
  type DragState =
    | { kind: "pan"; startX: number; startY: number; viewX: number; viewY: number; moved: boolean }
    | {
        kind: "move";
        startX: number;
        startY: number;
        items: MoveItem[];
        snapshot: Snapshot;
        moved: boolean;
        primaryId: number;
        collapseOnClick: boolean;
      }
    | {
        kind: "resize";
        id: number;
        startX: number;
        startY: number;
        ow: number;
        oh: number;
        snapshot: Snapshot;
        moved: boolean;
      }
    | { kind: "marquee"; x0: number; y0: number; x1: number; y1: number; additive: boolean };

  interface RenderedEdge {
    edge: Edge;
    g: EdgeGeometry;
    startArrow: string;
    endArrow: string;
    labelW: number;
  }

  let detail = $state<WhiteboardDetail | null>(null);
  let nodes = $state<Node[]>([]);
  let edges = $state<Edge[]>([]);
  let templates = $state<TemplateInfo[]>([]);
  let loading = $state(true);
  let loadError = $state("");

  let tool = $state<Tool>("select");
  let shapeToolShape = $state("round");
  let flowToolPreset = $state("topic");
  let flowDirection = $state<FlowDirection>("TB");
  let chartToolType = $state("bar");
  let embedToolType = $state("image");
  let interactiveEmbedId = $state<number | null>(null);
  let selectedNodeIds = $state<number[]>([]);
  let selectedEdgeId = $state<number | null>(null);
  let editingNodeId = $state<number | null>(null);
  let connectFrom = $state<number | null>(null);
  let pointerWorld = $state({ x: 0, y: 0 });
  let drag = $state<DragState | null>(null);
  let spaceDown = $state(false);
  let inspectorOpen = $state(!isMobileViewport());
  const mobile = $derived(isMobileViewport());
  const toolPanels: Tool[] = ["shape", "flow", "chart", "embed"];
  let showTemplateGallery = $state(false);
  let picker = $state<PickerState | null>(null);

  let viewX = $state(0);
  let viewY = $state(0);
  let zoom = $state(1);
  let canvasEl = $state<HTMLDivElement | undefined>();
  let canvasW = $state(1200);
  let canvasH = $state(800);

  let past = $state<Snapshot[]>([]);
  let future = $state<Snapshot[]>([]);
  let editSnapshot: Snapshot | null = null;
  let editOriginal: { title: string; body: string } | null = null;
  let inspectorSnap: Snapshot | null = null;

  let saveInFlight = $state(0);
  let saveError = $state("");
  let savedAt = $state("");
  let boardTimer: ReturnType<typeof setTimeout> | undefined;
  let viewTimer: ReturnType<typeof setTimeout> | undefined;
  const nodeSaveTimers = new Map<number, ReturnType<typeof setTimeout>>();

  // --- Derived views ---

  const sortedNodes = $derived(
    [...nodes].sort((a, b) => {
      if (a.z !== b.z) return a.z - b.z;
      const af = a.kind === "frame" ? 0 : 1;
      const bf = b.kind === "frame" ? 0 : 1;
      if (af !== bf) return af - bf;
      return a.id - b.id;
    }),
  );
  const nodeMap = $derived(new Map(nodes.map((n) => [n.id, n])));
  const selectedNodes = $derived(nodes.filter((n) => selectedNodeIds.includes(n.id)));
  const selectedNode = $derived(selectedNodes.length === 1 ? selectedNodes[0] : null);
  const selectedEdge = $derived(selectedEdgeId != null ? edges.find((e) => e.id === selectedEdgeId) ?? null : null);
  const liveStats = $derived({
    nodes: nodes.length,
    edges: edges.length,
    links: nodes.filter((n) => n.linkedModule !== "").length,
  });
  const saveLabel = $derived(
    saveError ? "Save failed" : saveInFlight > 0 ? "Saving…" : savedAt ? `Saved ${savedAt}` : "All changes saved",
  );
  const zoomPercent = $derived(Math.round(zoom * 100));
  const bgClass = $derived(
    detail?.background === "grid" ? "wb-grid" : detail?.background === "plain" ? "wb-plain" : "wb-dots",
  );
  const gridSize = $derived((detail?.background === "grid" ? 28 : 22) * zoom);
  const canvasCursor = $derived(
    drag?.kind === "pan"
      ? "grabbing"
      : tool === "hand" || spaceDown
        ? "grab"
        : tool === "select"
          ? "default"
          : tool === "connect"
            ? "crosshair"
            : "copy",
  );

  const renderedEdges = $derived.by<RenderedEdge[]>(() => {
    const map = nodeMap;
    const out: RenderedEdge[] = [];
    for (const e of edges) {
      const from = map.get(e.fromNodeId);
      const to = map.get(e.toNodeId);
      if (!from || !to) continue;
      const g = edgeGeometry(from, to);
      out.push({
        edge: e,
        g,
        startArrow: arrowHead(g.startX, g.startY, g.startAngle, 10),
        endArrow: arrowHead(g.endX, g.endY, g.endAngle, 10),
        labelW: Math.max(34, e.label.length * 6.4 + 16),
      });
    }
    return out;
  });

  const connectPreview = $derived.by(() => {
    if (connectFrom == null) return null;
    const from = nodes.find((n) => n.id === connectFrom);
    if (!from) return null;
    return { x1: from.x + from.w / 2, y1: from.y + from.h / 2, x2: pointerWorld.x, y2: pointerWorld.y };
  });

  const marqueeBox = $derived.by(() => {
    if (!drag || drag.kind !== "marquee") return null;
    const x = Math.min(drag.x0, drag.x1);
    const y = Math.min(drag.y0, drag.y1);
    return { left: x, top: y, width: Math.abs(drag.x1 - drag.x0), height: Math.abs(drag.y1 - drag.y0) };
  });

  const mapBounds = $derived.by(() => {
    if (!nodes.length) return null;
    let minX = Infinity;
    let minY = Infinity;
    let maxX = -Infinity;
    let maxY = -Infinity;
    for (const n of nodes) {
      minX = Math.min(minX, n.x);
      minY = Math.min(minY, n.y);
      maxX = Math.max(maxX, n.x + n.w);
      maxY = Math.max(maxY, n.y + n.h);
    }
    const pad = Math.max(80, Math.max(maxX - minX, maxY - minY) * 0.1);
    return {
      x: minX - pad,
      y: minY - pad,
      w: Math.max(200, maxX - minX + pad * 2),
      h: Math.max(140, maxY - minY + pad * 2),
    };
  });
  const viewRect = $derived({ x: -viewX / zoom, y: -viewY / zoom, w: canvasW / zoom, h: canvasH / zoom });
  const minimapEdges = $derived.by(() => {
    const map = nodeMap;
    const out: { id: number; x1: number; y1: number; x2: number; y2: number }[] = [];
    for (const e of edges) {
      const a = map.get(e.fromNodeId);
      const b = map.get(e.toNodeId);
      if (!a || !b) continue;
      out.push({ id: e.id, x1: a.x + a.w / 2, y1: a.y + a.h / 2, x2: b.x + b.w / 2, y2: b.y + b.h / 2 });
    }
    return out;
  });

  // --- Helpers ---

  function isTypingTarget(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    if (!el || !el.tagName) return false;
    return el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable;
  }

  function snapshot(): Snapshot {
    return { nodes: nodes.map(cloneNode), edges: edges.map(cloneEdge) };
  }

  function encodeSnapshot(s: Snapshot): string {
    return JSON.stringify({
      n: s.nodes.map((n) => [
        n.id,
        n.kind,
        n.shape,
        n.x,
        n.y,
        n.w,
        n.h,
        n.color,
        n.title,
        n.body,
        n.linkedModule,
        n.linkedId,
        n.linkedLabel,
        n.linkedSubtitle,
        n.z,
      ]),
      e: s.edges.map((e) => [e.id, e.fromNodeId, e.toNodeId, e.label, e.color, e.style, e.arrowStart, e.arrowEnd]),
    });
  }

  function pushPast(snap: Snapshot) {
    if (past.length >= 40) past = [...past.slice(1), snap];
    else past = [...past, snap];
    future = [];
  }

  function clientToWorld(clientX: number, clientY: number) {
    const rect = canvasEl?.getBoundingClientRect();
    const sx = clientX - (rect?.left ?? 0);
    const sy = clientY - (rect?.top ?? 0);
    return { x: (sx - viewX) / zoom, y: (sy - viewY) / zoom };
  }

  function ensureCanvasSize() {
    if (!canvasEl) return;
    const w = canvasEl.clientWidth;
    const h = canvasEl.clientHeight;
    if (w > 0) canvasW = w;
    if (h > 0) canvasH = h;
  }

  function afterChange() {
    onchanged?.();
  }

  async function track<T>(fn: () => Promise<T>): Promise<T | null> {
    saveInFlight++;
    saveError = "";
    try {
      const res = await fn();
      savedAt = new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
      return res;
    } catch (e) {
      saveError = errorMessage(e);
      toasts.error(saveError);
      return null;
    } finally {
      saveInFlight = Math.max(0, saveInFlight - 1);
    }
  }

  // --- Persistence ---

  function scheduleBoardSave() {
    if (boardTimer) clearTimeout(boardTimer);
    boardTimer = setTimeout(() => {
      boardTimer = undefined;
      void saveBoardMeta();
    }, 600);
  }

  async function saveBoardMeta() {
    if (!detail) return;
    const d = detail;
    await track(() =>
      Wb.UpdateWhiteboard({
        id: d.id,
        title: d.title.trim() || "Untitled board",
        description: d.description,
        background: d.background,
        accent: d.accent,
        pinned: d.pinned,
        template: "",
      }),
    );
  }

  function scheduleViewSave() {
    if (viewTimer) clearTimeout(viewTimer);
    viewTimer = setTimeout(() => {
      viewTimer = undefined;
      void Wb.UpdateWhiteboardView(boardId, viewX, viewY, zoom).catch(() => {});
    }, 700);
  }

  function clearNodeTimer(id: number) {
    const t = nodeSaveTimers.get(id);
    if (t) {
      clearTimeout(t);
      nodeSaveTimers.delete(id);
    }
  }

  function clearPendingNodeSaves() {
    for (const t of nodeSaveTimers.values()) clearTimeout(t);
    nodeSaveTimers.clear();
  }

  async function saveNodeNow(id: number) {
    const n = nodes.find((x) => x.id === id);
    if (!n) return;
    clearNodeTimer(id);
    const saved = await track(() => Wb.UpdateNode(toNodeInput(n)));
    if (!saved) return;
    const cur = nodes.find((x) => x.id === id);
    if (cur) {
      cur.updatedAt = saved.updatedAt;
      cur.linkedMissing = saved.linkedMissing;
      if (saved.linkedModule && saved.linkedLabel && cur.linkedLabel !== saved.linkedLabel) {
        cur.linkedLabel = saved.linkedLabel;
        cur.linkedSubtitle = saved.linkedSubtitle;
      }
    }
  }

  function scheduleNodeSave(n: Node) {
    clearNodeTimer(n.id);
    nodeSaveTimers.set(
      n.id,
      setTimeout(() => {
        nodeSaveTimers.delete(n.id);
        void saveNodeNow(n.id);
      }, 450),
    );
  }

  async function reloadContent() {
    try {
      const d = await Wb.GetWhiteboard(boardId);
      nodes = (d.nodes ?? []).map(cloneNode);
      edges = (d.edges ?? []).map(cloneEdge);
      if (detail) {
        detail.nodeCount = d.nodeCount;
        detail.edgeCount = d.edgeCount;
        detail.linkCount = d.linkCount;
      }
      selectedNodeIds = selectedNodeIds.filter((id) => nodes.some((n) => n.id === id));
      selectedEdgeId = selectedEdgeId != null && edges.some((e) => e.id === selectedEdgeId) ? selectedEdgeId : null;
    } catch {
      // keep the local state if resync fails
    }
  }

  async function loadBoard() {
    loading = true;
    loadError = "";
    try {
      const [d, tpls] = await Promise.all([
        Wb.GetWhiteboard(boardId),
        Wb.ListWhiteboardTemplates().catch(() => [] as TemplateInfo[]),
      ]);
      detail = d;
      templates = tpls ?? [];
      nodes = (d.nodes ?? []).map(cloneNode);
      edges = (d.edges ?? []).map(cloneEdge);
      zoom = clampZoom(d.viewZoom || 1);
      viewX = Number.isFinite(d.viewX) ? d.viewX : 0;
      viewY = Number.isFinite(d.viewY) ? d.viewY : 0;
      past = [];
      future = [];
      const shouldFit = nodes.length > 0 && d.viewX === 0 && d.viewY === 0 && Math.abs(d.viewZoom - 1) < 0.001;
      loading = false;
      if (shouldFit) {
        await tick();
        fitToContent();
      }
    } catch (e) {
      loadError = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  // --- Viewport ---

  function zoomAt(px: number, py: number, nextZoom: number) {
    ensureCanvasSize();
    const z = clampZoom(nextZoom);
    const wx = (px - viewX) / zoom;
    const wy = (py - viewY) / zoom;
    zoom = z;
    viewX = px - wx * z;
    viewY = py - wy * z;
    scheduleViewSave();
  }

  function zoomBy(factor: number) {
    zoomAt(canvasW / 2, canvasH / 2, zoom * factor);
  }

  function setZoom(z: number) {
    zoomAt(canvasW / 2, canvasH / 2, z);
  }

  function centerViewAt(wx: number, wy: number) {
    ensureCanvasSize();
    viewX = canvasW / 2 - wx * zoom;
    viewY = canvasH / 2 - wy * zoom;
    scheduleViewSave();
  }

  function contentBounds(list: Node[]) {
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
    return { minX, minY, w: Math.max(1, maxX - minX), h: Math.max(1, maxY - minY) };
  }

  function fitToContent() {
    ensureCanvasSize();
    if (canvasW < 50 || canvasH < 50) return;
    if (!nodes.length) {
      zoom = 1;
      viewX = 0;
      viewY = 0;
      scheduleViewSave();
      return;
    }
    const b = contentBounds(nodes);
    const pad = 76;
    const z = clampZoom(Math.min((canvasW - pad * 2) / b.w, (canvasH - pad * 2) / b.h, 1.2));
    zoom = z;
    viewX = (canvasW - b.w * z) / 2 - b.minX * z;
    viewY = (canvasH - b.h * z) / 2 - b.minY * z;
    scheduleViewSave();
  }

  function centerOnNodes(list: Node[]) {
    if (!list.length) return;
    ensureCanvasSize();
    const b = contentBounds(list);
    const z = clampZoom(Math.min((canvasW - 140) / b.w, (canvasH - 140) / b.h, 1.15));
    zoom = z;
    viewX = canvasW / 2 - (b.minX + b.w / 2) * z;
    viewY = canvasH / 2 - (b.minY + b.h / 2) * z;
    scheduleViewSave();
  }

  function onMinimapClick(e: MouseEvent) {
    if (!mapBounds) return;
    const svg = e.currentTarget as SVGSVGElement;
    const r = svg.getBoundingClientRect();
    const b = mapBounds;
    const scale = Math.min(r.width / b.w, r.height / b.h);
    if (scale <= 0) return;
    const cw = b.w * scale;
    const ch = b.h * scale;
    const offX = (r.width - cw) / 2;
    const offY = (r.height - ch) / 2;
    const px = e.clientX - r.left - offX;
    const py = e.clientY - r.top - offY;
    if (px < 0 || py < 0 || px > cw || py > ch) return;
    centerViewAt(b.x + px / scale, b.y + py / scale);
  }

  // --- Load/save reactive hooks ---

  $effect(() => {
    const el = canvasEl;
    if (!el) return;
    const ro = new ResizeObserver(() => {
      canvasW = el.clientWidth;
      canvasH = el.clientHeight;
    });
    ro.observe(el);
    canvasW = el.clientWidth;
    canvasH = el.clientHeight;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = el.getBoundingClientRect();
      if (e.ctrlKey || e.metaKey) {
        const factor = Math.exp(-e.deltaY * 0.0022);
        zoomAt(e.clientX - rect.left, e.clientY - rect.top, zoom * factor);
      } else {
        const dx = e.shiftKey ? e.deltaY : e.deltaX;
        const dy = e.shiftKey ? 0 : e.deltaY;
        viewX -= dx;
        viewY -= dy;
        scheduleViewSave();
      }
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      ro.disconnect();
      el.removeEventListener("wheel", onWheel);
    };
  });

  onMount(() => {
    try {
      const savedDirection = localStorage.getItem("persona.wb.flowDirection");
      if (savedDirection === "TB" || savedDirection === "LR") flowDirection = savedDirection;
    } catch {
      // localStorage may be unavailable in tests or restricted contexts
    }
    const offBack = registerBackHandler(() => {
      if (editingNodeId != null) {
        void finishEditing();
        return true;
      }
      if (selectedNodeIds.length > 0 || selectedEdgeId != null) {
        selectedNodeIds = [];
        selectedEdgeId = null;
        return true;
      }
      if (tool !== "select") {
        setTool("select");
        return true;
      }
      if (mobile && inspectorOpen) {
        inspectorOpen = false;
        return true;
      }
      return false;
    });
    void loadBoard();
    return offBack;
  });

  onDestroy(() => {
    void finishEditing();
    const pending = Array.from(nodeSaveTimers.keys());
    for (const t of nodeSaveTimers.values()) clearTimeout(t);
    nodeSaveTimers.clear();
    for (const id of pending) void saveNodeNow(id);
    if (boardTimer) {
      clearTimeout(boardTimer);
      boardTimer = undefined;
      void saveBoardMeta();
    }
    if (viewTimer) {
      clearTimeout(viewTimer);
      viewTimer = undefined;
      void Wb.UpdateWhiteboardView(boardId, viewX, viewY, zoom).catch(() => {});
    }
  });

  // --- Editing ---

  function focusEditField(id: number, field: string) {
    const el = canvasEl?.querySelector(`[data-editor-id="${id}"] [data-edit-field="${field}"]`) as HTMLElement | null;
    if (!el) return;
    el.focus();
    if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
      const len = el.value.length;
      try {
        el.setSelectionRange(len, len);
      } catch {
        // some input types do not support selection
      }
    }
  }

  async function startEditing(id: number, field: "title" | "body" = "title") {
    const n = nodes.find((x) => x.id === id);
    if (!n) return;
    if (editingNodeId != null && editingNodeId !== id) void finishEditing();
    if (editingNodeId === id) {
      focusEditField(id, field);
      return;
    }
    editSnapshot = snapshot();
    editOriginal = { title: n.title, body: n.body };
    editingNodeId = id;
    selectedNodeIds = [id];
    selectedEdgeId = null;
    tool = "select";
    await tick();
    focusEditField(id, field);
  }

  function finishEditing(persist = true): Promise<void> | null {
    const id = editingNodeId;
    if (id == null) return null;
    const n = nodes.find((x) => x.id === id);
    const snap = editSnapshot;
    const orig = editOriginal;
    editingNodeId = null;
    editSnapshot = null;
    editOriginal = null;
    if (!n || !snap || !orig) return null;
    if (n.title !== orig.title || n.body !== orig.body) {
      pushPast(snap);
      clearNodeTimer(id);
      if (persist) return saveNodeNow(id);
    }
    return null;
  }

  function onEditorFocusOut(e: FocusEvent) {
    const box = e.currentTarget as HTMLElement | null;
    const next = e.relatedTarget as globalThis.Node | null;
    if (box && next && box.contains(next)) return;
    void finishEditing();
  }

  // --- Node mutations ---

  function commitNodePatch(n: Node, patch: Partial<Node>) {
    const before = snapshot();
    Object.assign(n, patch);
    if (encodeSnapshot(snapshot()) === encodeSnapshot(before)) return;
    pushPast(before);
    void saveNodeNow(n.id);
    afterChange();
  }

  function setNodeGeometry(n: Node, patch: Partial<Pick<Node, "x" | "y" | "w" | "h">>) {
    const minW = n.kind === "frame" ? 240 : 80;
    const minH = n.kind === "frame" ? 160 : 60;
    const x = patch.x !== undefined && Number.isFinite(patch.x) ? Math.max(-1_000_000, Math.min(1_000_000, patch.x)) : n.x;
    const y = patch.y !== undefined && Number.isFinite(patch.y) ? Math.max(-1_000_000, Math.min(1_000_000, patch.y)) : n.y;
    const w =
      patch.w !== undefined && Number.isFinite(patch.w) && patch.w > 0
        ? Math.max(minW, Math.min(8000, patch.w))
        : n.w;
    const h =
      patch.h !== undefined && Number.isFinite(patch.h) && patch.h > 0
        ? Math.max(minH, Math.min(8000, patch.h))
        : n.h;
    if (x === n.x && y === n.y && w === n.w && h === n.h) return;
    const snap = snapshot();
    n.x = x;
    n.y = y;
    n.w = w;
    n.h = h;
    pushPast(snap);
    void track(() => Wb.MoveNodes(boardId, [{ id: n.id, x: n.x, y: n.y, w: n.w, h: n.h }]));
    afterChange();
  }

  function beginInspectorEdit() {
    inspectorSnap = snapshot();
  }

  function finishNodeTextEdit(n: Node) {
    const before = inspectorSnap;
    inspectorSnap = null;
    if (!before) return;
    if (n.kind === "embed") {
      n.body = n.body.trim();
      if (n.body && !/^https?:\/\//i.test(n.body)) {
        const old = before.nodes.find((x) => x.id === n.id);
        if (old) {
          n.title = old.title;
          n.body = old.body;
        }
        toasts.error("Embed URL must start with http:// or https://");
        return;
      }
    }
    if (encodeSnapshot(snapshot()) !== encodeSnapshot(before)) {
      pushPast(before);
      clearNodeTimer(n.id);
      void saveNodeNow(n.id);
      afterChange();
    }
  }

  function finishEdgeTextEdit(e: Edge) {
    const before = inspectorSnap;
    inspectorSnap = null;
    if (!before) return;
    if (encodeSnapshot(snapshot()) !== encodeSnapshot(before)) {
      pushPast(before);
      void track(() => Wb.UpdateEdge(toEdgeInput(e)));
      afterChange();
    }
  }

  function bringToFront(n: Node) {
    const others = nodes.filter((x) => x.id !== n.id);
    if (!others.length) return;
    const maxZ = Math.max(...others.map((x) => x.z));
    if (n.z > maxZ) return;
    commitNodePatch(n, { z: maxZ + 1 });
  }

  function sendToBack(n: Node) {
    const others = nodes.filter((x) => x.id !== n.id);
    if (!others.length) return;
    const minZ = Math.min(...others.map((x) => x.z));
    if (n.z < minZ) return;
    commitNodePatch(n, { z: minZ - 1 });
  }

  function applyColorToSelection(color: string) {
    const list = selectedNodes;
    if (!list.length) return;
    if (list.length === 1) {
      commitNodePatch(list[0], { color });
      return;
    }
    const before = snapshot();
    for (const n of list) n.color = color;
    if (encodeSnapshot(snapshot()) === encodeSnapshot(before)) return;
    pushPast(before);
    for (const n of list) void saveNodeNow(n.id);
    afterChange();
  }

  function openLinked(n: Node) {
    if (!n.linkedModule || !n.linkedId) return;
    const id = n.linkedId;
    switch (n.linkedModule) {
      case "projects":
        app.openProject(id);
        break;
      case "skills":
        app.openSkill(id);
        break;
      case "todos":
        app.navigate("todos");
        break;
      case "habits":
        app.navigate("habits");
        break;
      case "notes":
        app.navigate("notes");
        break;
      case "schedule":
        app.navigate("schedule");
        break;
      default:
        app.navigate("business");
    }
  }

  function unlinkCard(n: Node) {
    const before = snapshot();
    if (!n.title.trim()) n.title = n.linkedLabel;
    n.linkedModule = "";
    n.linkedId = 0;
    n.linkedLabel = "";
    n.linkedSubtitle = "";
    n.linkedMissing = false;
    pushPast(before);
    clearNodeTimer(n.id);
    void saveNodeNow(n.id);
    afterChange();
  }

  function openPicker() {
    picker = { mode: "add" };
  }

  function onPickerPick(items: PickedEntity[]) {
    const ctx = picker;
    picker = null;
    if (!ctx || items.length === 0) return;
    if (ctx.mode === "link") {
      const n = nodes.find((x) => x.id === ctx.nodeId);
      const it = items[0];
      if (!n || !it) return;
      commitNodePatch(n, {
        linkedModule: it.module,
        linkedId: it.id,
        linkedLabel: it.label,
        linkedSubtitle: it.subtitle,
        linkedMissing: false,
      });
      toasts.success("Card linked");
      return;
    }
    void addCards(items);
  }

  async function addCards(items: PickedEntity[]) {
    ensureCanvasSize();
    const snap = snapshot();
    const cols = Math.min(3, items.length);
    const rows = Math.ceil(items.length / cols);
    const totalW = cols * 300 + (cols - 1) * 24;
    const totalH = rows * 130 + (rows - 1) * 24;
    const center = { x: (canvasW / 2 - viewX) / zoom, y: (canvasH / 2 - viewY) / zoom };
    const startX = center.x - totalW / 2;
    const startY = center.y - totalH / 2;
    const created: Node[] = [];
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      const col = i % cols;
      const row = Math.floor(i / cols);
      const input: NodeInput = {
        id: 0,
        boardId,
        kind: "card",
        shape: "",
        x: snapValue(startX + col * 324),
        y: snapValue(startY + row * 154),
        w: 300,
        h: 130,
        color: "#ffffff",
        title: "",
        body: "",
        linkedModule: it.module,
        linkedId: it.id,
        linkedLabel: it.label,
        linkedSubtitle: it.subtitle,
        z: 2,
      };
      const res = await track(() => Wb.CreateNode(input));
      if (res) created.push(cloneNode(res));
    }
    if (!created.length) return;
    pushPast(snap);
    nodes = [...nodes, ...created];
    selectedNodeIds = created.map((c) => c.id);
    selectedEdgeId = null;
    tool = "select";
    afterChange();
  }

  async function duplicateSelected() {
    const ids = [...selectedNodeIds];
    if (!ids.length) return;
    const srcNodes = nodes.filter((n) => ids.includes(n.id));
    const snap = snapshot();
    const idMap = new Map<number, number>();
    const created: Node[] = [];
    for (const n of srcNodes) {
      const input: NodeInput = {
        id: 0,
        boardId,
        kind: n.kind,
        shape: n.shape,
        x: n.x + 32,
        y: n.y + 32,
        w: n.w,
        h: n.h,
        color: n.color,
        title: n.title,
        body: n.body,
        linkedModule: n.linkedModule,
        linkedId: n.linkedId,
        linkedLabel: n.linkedLabel,
        linkedSubtitle: n.linkedSubtitle,
        z: n.z,
      };
      const res = await track(() => Wb.CreateNode(input));
      if (res) {
        created.push(cloneNode(res));
        idMap.set(n.id, res.id);
      }
    }
    if (!created.length) return;
    const createdEdges: Edge[] = [];
    for (const e of edges) {
      const from = idMap.get(e.fromNodeId);
      const to = idMap.get(e.toNodeId);
      if (!from || !to) continue;
      const res = await track(() =>
        Wb.CreateEdge({
          id: 0,
          boardId,
          fromNodeId: from,
          toNodeId: to,
          label: e.label,
          color: e.color,
          style: e.style,
          arrowStart: e.arrowStart,
          arrowEnd: e.arrowEnd,
        }),
      );
      if (res) createdEdges.push(cloneEdge(res));
    }
    pushPast(snap);
    nodes = [...nodes, ...created];
    edges = [...edges, ...createdEdges];
    selectedNodeIds = created.map((c) => c.id);
    selectedEdgeId = null;
    afterChange();
  }

  async function deleteSelection() {
    if (editingNodeId != null) await finishEditing();
    const ids = [...selectedNodeIds];
    const edgeId = selectedEdgeId;
    if (!ids.length && edgeId == null) return;
    const snap = snapshot();
    if (ids.length) {
      pushPast(snap);
      nodes = nodes.filter((n) => !ids.includes(n.id));
      edges = edges.filter((e) => !ids.includes(e.fromNodeId) && !ids.includes(e.toNodeId));
      selectedNodeIds = [];
      selectedEdgeId = null;
      connectFrom = null;
      const ok = await track(() => Wb.DeleteNodes(boardId, ids));
      if (!ok) await reloadContent();
      afterChange();
      return;
    }
    if (edgeId != null) {
      pushPast(snap);
      edges = edges.filter((e) => e.id !== edgeId);
      selectedEdgeId = null;
      const ok = await track(() => Wb.DeleteEdge(edgeId));
      if (!ok) await reloadContent();
      afterChange();
    }
  }

  async function undo() {
    const pending = finishEditing();
    if (pending) await pending;
    if (!past.length) return;
    clearPendingNodeSaves();
    const prev = past[past.length - 1];
    const cur = snapshot();
    const result = await track(() => Wb.RestoreWhiteboard(boardId, prev.nodes, prev.edges));
    if (!result) return;
    past = past.slice(0, -1);
    future = [...future, cur];
    nodes = (result.nodes ?? []).map(cloneNode);
    edges = (result.edges ?? []).map(cloneEdge);
    selectedNodeIds = selectedNodeIds.filter((id) => nodes.some((n) => n.id === id));
    selectedEdgeId = selectedEdgeId != null && edges.some((e) => e.id === selectedEdgeId) ? selectedEdgeId : null;
    editingNodeId = null;
    connectFrom = null;
    afterChange();
  }

  async function redo() {
    const pending = finishEditing();
    if (pending) await pending;
    if (!future.length) return;
    clearPendingNodeSaves();
    const next = future[future.length - 1];
    const cur = snapshot();
    const result = await track(() => Wb.RestoreWhiteboard(boardId, next.nodes, next.edges));
    if (!result) return;
    future = future.slice(0, -1);
    past = [...past, cur];
    nodes = (result.nodes ?? []).map(cloneNode);
    edges = (result.edges ?? []).map(cloneEdge);
    selectedNodeIds = selectedNodeIds.filter((id) => nodes.some((n) => n.id === id));
    selectedEdgeId = selectedEdgeId != null && edges.some((e) => e.id === selectedEdgeId) ? selectedEdgeId : null;
    editingNodeId = null;
    connectFrom = null;
    afterChange();
  }

  // --- Creation + connectors ---

  async function createNodeAt(
    kind: "sticky" | "text" | "shape" | "frame" | "chart" | "embed",
    wx: number,
    wy: number,
    keepTool: boolean,
  ) {
    const { w, h } = defaultNodeSize(kind);
    const x = kind === "frame" ? snapValue(wx) : snapValue(wx - w / 2);
    const y = kind === "frame" ? snapValue(wy) : snapValue(wy - h / 2);
    const shape =
      kind === "shape"
        ? shapeToolShape
        : kind === "frame"
          ? "rect"
          : kind === "chart"
            ? chartToolType
            : kind === "embed"
              ? embedToolType
              : "";
    const input: NodeInput = {
      id: 0,
      boardId,
      kind,
      shape,
      x,
      y,
      w,
      h,
      color: defaultNodeColor(kind),
      title: "",
      body: kind === "chart" ? defaultChartBody(chartToolType) : "",
      linkedModule: "",
      linkedId: 0,
      linkedLabel: "",
      linkedSubtitle: "",
      z: kind === "frame" ? 0 : 2,
    };
    const snap = snapshot();
    const created = await track(() => Wb.CreateNode(input));
    if (!created) return;
    pushPast(snap);
    nodes = [...nodes, cloneNode(created)];
    selectedNodeIds = [created.id];
    selectedEdgeId = null;
    interactiveEmbedId = null;
    if (keepTool) {
      tool = kind;
    } else if (kind === "embed") {
      tool = "select";
    } else {
      tool = "select";
      void startEditing(created.id, "title");
    }
    afterChange();
  }

  function setFlowDirection(direction: FlowDirection) {
    flowDirection = direction;
    try {
      localStorage.setItem("persona.wb.flowDirection", direction);
    } catch {
      // ignore persistence failure
    }
  }

  function flowNodeInput(presetId: string, x: number, y: number): NodeInput {
    const preset = flowPreset(presetId);
    return {
      id: 0,
      boardId,
      kind: "shape",
      shape: preset.shape,
      x,
      y,
      w: preset.w,
      h: preset.h,
      color: preset.color,
      title: "",
      body: "",
      linkedModule: "",
      linkedId: 0,
      linkedLabel: "",
      linkedSubtitle: "",
      z: 2,
    };
  }

  async function createFlowNodeAt(presetId: string, wx: number, wy: number, keepTool: boolean) {
    const preset = flowPreset(presetId);
    const x = snapValue(wx - preset.w / 2);
    const y = snapValue(wy - preset.h / 2);
    const snap = snapshot();
    const created = await track(() => Wb.CreateNode(flowNodeInput(presetId, x, y)));
    if (!created) return;
    pushPast(snap);
    nodes = [...nodes, cloneNode(created)];
    selectedNodeIds = [created.id];
    selectedEdgeId = null;
    interactiveEmbedId = null;
    if (keepTool) {
      tool = "flow";
    } else {
      tool = "select";
      void startEditing(created.id, "title");
    }
    afterChange();
  }

  // addFlowChild creates a connected child block for a flow node and opens its
  // label for editing immediately. Decision blocks pass a YES/NO branch label.
  async function addFlowChild(parent: Node, opts: { label?: string; presetId?: string } = {}) {
    if (!isFlowCapable(parent)) return;
    if (editingNodeId != null) await finishEditing();
    const label = (opts.label ?? "").trim();
    const preset = flowPreset(opts.presetId ?? "process");
    const pos = placeFlowChild(
      nodes,
      edges,
      parent,
      { w: preset.w, h: preset.h },
      { label, direction: flowDirection },
    );
    const snap = snapshot();
    const created = await track(() => Wb.CreateNode(flowNodeInput(opts.presetId ?? "process", pos.x, pos.y)));
    if (!created) return;
    let savedEdge: Edge | null = null;
    if (typeof parent.id === "number" && parent.id > 0) {
      savedEdge = await track(() =>
        Wb.CreateEdge({
          id: 0,
          boardId,
          fromNodeId: parent.id,
          toNodeId: created.id,
          label,
          color: label ? branchEdgeColor(label) : "#64748b",
          style: "solid",
          arrowStart: false,
          arrowEnd: true,
        }),
      );
    }
    pushPast(snap);
    nodes = [...nodes, cloneNode(created)];
    if (savedEdge) edges = [...edges, cloneEdge(savedEdge)];
    selectedNodeIds = [created.id];
    selectedEdgeId = null;
    tool = "select";
    afterChange();
    void startEditing(created.id, "title");
  }

  async function arrangeFlow(direction: FlowDirection = flowDirection) {
    if (editingNodeId != null) await finishEditing();
    setFlowDirection(direction);
    const moves = layoutFlowGraph(nodes, edges, {
      direction,
      selectedIds: selectedNodeIds,
    });
    if (!moves.length) {
      toasts.info("Add connected flow blocks to arrange them");
      return;
    }
    const snap = snapshot();
    const moveMap = new Map(moves.map((m) => [m.id, m]));
    const nextNodes = nodes.map((n) => {
      const move = moveMap.get(n.id);
      if (!move) return cloneNode(n);
      return { ...cloneNode(n), x: move.x, y: move.y, w: move.w, h: move.h };
    });
    if (encodeSnapshot({ nodes: nextNodes, edges }) === encodeSnapshot(snap)) {
      toasts.info("Flow is already arranged");
      return;
    }
    pushPast(snap);
    const arranged = await track(async () => {
      await Wb.MoveNodes(boardId, moves);
      return true;
    });
    if (!arranged) {
      await reloadContent();
      return;
    }
    nodes = nextNodes;
    afterChange();
    toasts.success("Flow arranged");
  }

  function handleConnectClick(n: Node) {
    if (connectFrom == null) {
      connectFrom = n.id;
      selectedNodeIds = [n.id];
      selectedEdgeId = null;
      return;
    }
    if (connectFrom === n.id) {
      connectFrom = null;
      return;
    }
    const from = connectFrom;
    connectFrom = null;
    void createEdge(from, n.id);
  }

  async function createEdge(from: number, to: number) {
    const snap = snapshot();
    const saved = await track(() =>
      Wb.CreateEdge({
        id: 0,
        boardId,
        fromNodeId: from,
        toNodeId: to,
        label: "",
        color: "#64748b",
        style: "solid",
        arrowStart: false,
        arrowEnd: true,
      }),
    );
    if (!saved) return;
    pushPast(snap);
    edges = [...edges, cloneEdge(saved)];
    selectedNodeIds = [];
    selectedEdgeId = saved.id;
    tool = "select";
    afterChange();
  }

  function commitEdgePatch(e: Edge, patch: Partial<Edge>) {
    const before = snapshot();
    Object.assign(e, patch);
    if (encodeSnapshot(snapshot()) === encodeSnapshot(before)) return;
    pushPast(before);
    void track(() => Wb.UpdateEdge(toEdgeInput(e)));
    afterChange();
  }

  // --- Templates + export ---

  async function openTemplates() {
    if (!templates.length) {
      try {
        templates = (await Wb.ListWhiteboardTemplates()) ?? [];
      } catch (e) {
        toasts.error(errorMessage(e));
        return;
      }
    }
    showTemplateGallery = true;
  }

  async function onTemplatePick(tplId: string) {
    showTemplateGallery = false;
    ensureCanvasSize();
    const center = { x: (canvasW / 2 - viewX) / zoom, y: (canvasH / 2 - viewY) / zoom };
    const ox = snapValue(center.x - 580);
    const oy = snapValue(center.y - 380);
    const prevIds = new Set(nodes.map((n) => n.id));
    const snap = snapshot();
    const d = await track(() => Wb.ApplyTemplate(boardId, tplId, ox, oy));
    if (!d) return;
    pushPast(snap);
    nodes = (d.nodes ?? []).map(cloneNode);
    edges = (d.edges ?? []).map(cloneEdge);
    const added = nodes.filter((n) => !prevIds.has(n.id));
    selectedNodeIds = added.map((n) => n.id);
    selectedEdgeId = null;
    tool = "select";
    if (added.length) centerOnNodes(added);
    afterChange();
  }

  function exportJson() {
    if (!detail) return;
    const payload = {
      format: "persona.whiteboard/v1",
      exportedAt: new Date().toISOString(),
      board: {
        id: detail.id,
        title: detail.title,
        description: detail.description,
        background: detail.background,
        accent: detail.accent,
        pinned: detail.pinned,
        view: { x: viewX, y: viewY, zoom },
      },
      nodes: nodes.map(cloneNode),
      edges: edges.map(cloneEdge),
    };
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    const slug = detail.title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "") || `whiteboard-${boardId}`;
    a.href = url;
    a.download = `${slug}.persona-whiteboard.json`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
    toasts.success("Board exported as JSON");
  }

  // --- Pointer interactions ---

  function onCanvasPointerMove(e: PointerEvent) {
    if (tool === "connect") {
      pointerWorld = clientToWorld(e.clientX, e.clientY);
    }
  }

  function onCanvasPointerDown(e: PointerEvent) {
    if (e.button === 2) return;
    if (interactiveEmbedId != null) interactiveEmbedId = null;
    if (editingNodeId != null) void finishEditing();
    if (e.button === 1 || tool === "hand" || spaceDown) {
      e.preventDefault();
      drag = { kind: "pan", startX: e.clientX, startY: e.clientY, viewX, viewY, moved: false };
      return;
    }
    if (tool === "select") {
      selectedEdgeId = null;
      if (!e.shiftKey) selectedNodeIds = [];
      const w = clientToWorld(e.clientX, e.clientY);
      drag = { kind: "marquee", x0: w.x, y0: w.y, x1: w.x, y1: w.y, additive: e.shiftKey };
      return;
    }
    if (tool === "connect") {
      connectFrom = null;
      return;
    }
    if (tool === "sticky" || tool === "text" || tool === "shape" || tool === "frame" || tool === "chart" || tool === "embed") {
      const w = clientToWorld(e.clientX, e.clientY);
      void createNodeAt(tool, w.x, w.y, e.shiftKey);
      return;
    }
    if (tool === "flow") {
      const w = clientToWorld(e.clientX, e.clientY);
      void createFlowNodeAt(flowToolPreset, w.x, w.y, e.shiftKey);
    }
  }

  function onNodePointerDown(e: PointerEvent, n: Node) {
    if (tool === "connect") {
      e.stopPropagation();
      e.preventDefault();
      handleConnectClick(n);
      return;
    }
    if (tool !== "select") return;
    const target = e.target as HTMLElement | null;
    if (editingNodeId === n.id && target?.closest("[data-node-editor]")) {
      e.stopPropagation();
      return;
    }
    if (e.button !== 0) {
      e.stopPropagation();
      return;
    }
    e.stopPropagation();
    if (target?.closest("input, textarea, select, button, a")) return;
    if (editingNodeId != null) void finishEditing();
    selectedEdgeId = null;
    const already = selectedNodeIds.includes(n.id);
    let nextSel: number[];
    if (e.shiftKey) {
      if (already) {
        selectedNodeIds = selectedNodeIds.filter((id) => id !== n.id);
        return;
      }
      nextSel = [...selectedNodeIds, n.id];
    } else if (already) {
      nextSel = [...selectedNodeIds];
    } else {
      nextSel = [n.id];
    }
    selectedNodeIds = nextSel;
    const idSet = new Set<number>(nextSel);
    for (const id of nextSel) {
      const node = nodes.find((x) => x.id === id);
      if (node?.kind === "frame") {
        for (const c of nodes) {
          if (c.id === node.id) continue;
          const cx = c.x + c.w / 2;
          const cy = c.y + c.h / 2;
          if (cx >= node.x && cx <= node.x + node.w && cy >= node.y && cy <= node.y + node.h) idSet.add(c.id);
        }
      }
    }
    const items = nodes.filter((x) => idSet.has(x.id)).map((x) => ({ id: x.id, ox: x.x, oy: x.y }));
    drag = {
      kind: "move",
      startX: e.clientX,
      startY: e.clientY,
      items,
      snapshot: snapshot(),
      moved: false,
      primaryId: n.id,
      collapseOnClick: !e.shiftKey && nextSel.length > 1 && already,
    };
  }

  function startResize(e: PointerEvent, n: Node) {
    if (e.button !== 0) return;
    e.stopPropagation();
    e.preventDefault();
    if (editingNodeId != null) void finishEditing();
    selectedNodeIds = [n.id];
    selectedEdgeId = null;
    drag = {
      kind: "resize",
      id: n.id,
      startX: e.clientX,
      startY: e.clientY,
      ow: n.w,
      oh: n.h,
      snapshot: snapshot(),
      moved: false,
    };
  }

  function onEdgePointerDown(e: PointerEvent, edge: Edge) {
    if (e.button !== 0) return;
    e.stopPropagation();
    if (editingNodeId != null) void finishEditing();
    selectedNodeIds = [];
    selectedEdgeId = edge.id;
    if (tool === "connect") connectFrom = null;
  }

  function onWindowPointerMove(e: PointerEvent) {
    const d = drag;
    if (!d) return;
    if (d.kind === "pan") {
      const dx = e.clientX - d.startX;
      const dy = e.clientY - d.startY;
      if (!d.moved && Math.abs(dx) + Math.abs(dy) < 3) return;
      d.moved = true;
      viewX = d.viewX + dx;
      viewY = d.viewY + dy;
      return;
    }
    if (d.kind === "marquee") {
      const w = clientToWorld(e.clientX, e.clientY);
      d.x1 = w.x;
      d.y1 = w.y;
      return;
    }
    if (d.kind === "move") {
      const dx = (e.clientX - d.startX) / zoom;
      const dy = (e.clientY - d.startY) / zoom;
      if (!d.moved && Math.hypot(e.clientX - d.startX, e.clientY - d.startY) < 3) return;
      d.moved = true;
      for (const it of d.items) {
        const node = nodes.find((x) => x.id === it.id);
        if (node) {
          node.x = snapValue(it.ox + dx);
          node.y = snapValue(it.oy + dy);
        }
      }
      return;
    }
    if (d.kind === "resize") {
      const node = nodes.find((x) => x.id === d.id);
      if (!node) return;
      const dx = (e.clientX - d.startX) / zoom;
      const dy = (e.clientY - d.startY) / zoom;
      if (!d.moved && Math.hypot(e.clientX - d.startX, e.clientY - d.startY) < 3) return;
      d.moved = true;
      const minW = node.kind === "frame" ? 240 : 80;
      const minH = node.kind === "frame" ? 160 : 60;
      node.w = Math.max(minW, snapValue(d.ow + dx));
      node.h = Math.max(minH, snapValue(d.oh + dy));
    }
  }

  async function onWindowPointerUp() {
    const d = drag;
    if (!d) return;
    drag = null;
    if (d.kind === "pan") {
      if (d.moved) scheduleViewSave();
      return;
    }
    if (d.kind === "marquee") {
      if (Math.abs(d.x1 - d.x0) < 3 && Math.abs(d.y1 - d.y0) < 3) return;
      const x0 = Math.min(d.x0, d.x1);
      const x1 = Math.max(d.x0, d.x1);
      const y0 = Math.min(d.y0, d.y1);
      const y1 = Math.max(d.y0, d.y1);
      const hits = nodes
        .filter((n) => n.x < x1 && n.x + n.w > x0 && n.y < y1 && n.y + n.h > y0)
        .map((n) => n.id);
      selectedNodeIds = d.additive ? Array.from(new Set([...selectedNodeIds, ...hits])) : hits;
      return;
    }
    if (d.kind === "move") {
      if (!d.moved) {
        if (d.collapseOnClick) selectedNodeIds = [d.primaryId];
        return;
      }
      pushPast(d.snapshot);
      const moves: NodeMove[] = [];
      for (const it of d.items) {
        const n = nodes.find((x) => x.id === it.id);
        if (n) moves.push({ id: n.id, x: n.x, y: n.y, w: n.w, h: n.h });
      }
      await track(() => Wb.MoveNodes(boardId, moves));
      afterChange();
      return;
    }
    if (d.kind === "resize") {
      if (!d.moved) return;
      const n = nodes.find((x) => x.id === d.id);
      if (!n) return;
      pushPast(d.snapshot);
      await track(() => Wb.MoveNodes(boardId, [{ id: n.id, x: n.x, y: n.y, w: n.w, h: n.h }]));
      afterChange();
    }
  }

  // --- Keyboard ---

  function onKeyDown(e: KeyboardEvent) {
    if (picker || showTemplateGallery) return;
    const typing = isTypingTarget(e.target);
    if (e.code === "Space" && !typing) {
      e.preventDefault();
      spaceDown = true;
      return;
    }
    if (typing) return;
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === "z") {
      e.preventDefault();
      if (e.shiftKey) void redo();
      else void undo();
      return;
    }
    if (mod && e.key.toLowerCase() === "y") {
      e.preventDefault();
      void redo();
      return;
    }
    if (mod && e.key.toLowerCase() === "d") {
      e.preventDefault();
      void duplicateSelected();
      return;
    }
    if (mod && e.key.toLowerCase() === "a") {
      e.preventDefault();
      selectedEdgeId = null;
      selectedNodeIds = nodes.map((n) => n.id);
      return;
    }
    if (mod && (e.key === "=" || e.key === "+")) {
      e.preventDefault();
      zoomBy(1.15);
      return;
    }
    if (mod && e.key === "-") {
      e.preventDefault();
      zoomBy(1 / 1.15);
      return;
    }
    if (mod && e.key === "0") {
      e.preventDefault();
      setZoom(1);
      return;
    }
    if (e.key === "Delete" || e.key === "Backspace") {
      if (selectedNodeIds.length || selectedEdgeId != null) {
        e.preventDefault();
        void deleteSelection();
      }
      return;
    }
    if (e.key === "Escape") {
      if (interactiveEmbedId != null) {
        interactiveEmbedId = null;
        return;
      }
      if (connectFrom != null) {
        connectFrom = null;
        return;
      }
      if (editingNodeId != null) {
        void finishEditing();
        return;
      }
      selectedNodeIds = [];
      selectedEdgeId = null;
      if (tool !== "select") tool = "select";
      return;
    }
    if (!mod && !e.altKey) {
      const k = e.key.toLowerCase();
      if (k === "v") tool = "select";
      else if (k === "h") tool = "hand";
      else if (k === "n") tool = "sticky";
      else if (k === "t") tool = "text";
      else if (k === "s") tool = "shape";
      else if (k === "w") tool = "flow";
      else if (k === "f") tool = "frame";
      else if (k === "b") tool = "chart";
      else if (k === "i") tool = "embed";
      else if (k === "c") {
        tool = "connect";
        connectFrom = null;
      }
    }
  }

  function onKeyUp(e: KeyboardEvent) {
    if (e.code === "Space") spaceDown = false;
  }

  function setTool(next: Tool) {
    if (editingNodeId != null) void finishEditing();
    tool = next;
    connectFrom = null;
    if (next !== "embed") interactiveEmbedId = null;
    if (mobile && next !== "select" && next !== "hand" && toolPanels.includes(next)) {
      inspectorOpen = false;
    }
  }

  function toggleInspector() {
    const next = !inspectorOpen;
    if (next && mobile && toolPanels.includes(tool)) setTool("select");
    inspectorOpen = next;
  }

  function moduleIcon(module: string): IconComponent {
    switch (module) {
      case "projects":
        return FolderKanban;
      case "todos":
        return ListChecks;
      case "habits":
        return Flame;
      case "skills":
        return GraduationCap;
      case "notes":
        return NotebookPen;
      case "schedule":
        return CalendarDays;
      default:
        return Briefcase;
    }
  }

  const toolButtons: { id: Tool; label: string; hint: string; icon: IconComponent }[] = [
    { id: "select", label: "Select", hint: "Select & move (V)", icon: MousePointer2 },
    { id: "hand", label: "Pan", hint: "Pan the canvas (H or hold Space)", icon: Hand },
    { id: "sticky", label: "Sticky", hint: "Sticky note (N)", icon: StickyNote },
    { id: "text", label: "Text", hint: "Text block (T)", icon: Type },
    { id: "shape", label: "Shape", hint: "Shapes & arrows (S)", icon: Shapes },
    { id: "flow", label: "Flow", hint: "Flow builder — add branches with + (W)", icon: Workflow },
    { id: "chart", label: "Chart", hint: "Charts & data blocks (B)", icon: ChartColumn },
    { id: "embed", label: "Embed", hint: "Image or website embed (I)", icon: ImageIcon },
    { id: "frame", label: "Frame", hint: "Frame (F)", icon: Frame },
    { id: "connect", label: "Connector", hint: "Connect two blocks (C)", icon: Spline },
  ];

  const backgroundOptions = [
    { id: "dots", label: "Dots" },
    { id: "grid", label: "Grid" },
    { id: "plain", label: "Plain" },
  ];

  const accentChoices = [
    "#4f46e5",
    "#2856b8",
    "#157f52",
    "#0f7a7a",
    "#b45309",
    "#b83a6b",
    "#6d3fc0",
    "#64748b",
  ];

  function setBoardBackground(bg: string) {
    if (!detail) return;
    detail.background = bg;
    if (boardTimer) clearTimeout(boardTimer);
    boardTimer = undefined;
    void saveBoardMeta();
  }

  function setBoardAccent(color: string) {
    if (!detail) return;
    detail.accent = color;
    if (boardTimer) clearTimeout(boardTimer);
    boardTimer = undefined;
    void saveBoardMeta();
  }

  function onBoardTitleInput(value: string) {
    if (!detail) return;
    detail.title = value;
    scheduleBoardSave();
  }

  function onBoardTitleBlur() {
    if (!detail) return;
    if (!detail.title.trim()) detail.title = "Untitled board";
    if (boardTimer) clearTimeout(boardTimer);
    boardTimer = undefined;
    void saveBoardMeta();
  }

  function onBoardDescriptionInput(value: string) {
    if (!detail) return;
    detail.description = value;
    scheduleBoardSave();
  }
</script>

<svelte:window
  onpointermove={onWindowPointerMove}
  onpointerup={onWindowPointerUp}
  onpointercancel={onWindowPointerUp}
  onkeydown={onKeyDown}
  onkeyup={onKeyUp}
  onblur={() => (spaceDown = false)}
/>

{#if loading}
  <div class="flex app-shell items-center justify-center bg-bg text-ink">
    <div class="flex flex-col items-center gap-3 text-muted">
      <LoaderCircle size={26} class="animate-spin" />
      <span class="text-[13px]">Opening whiteboard…</span>
    </div>
  </div>
{:else if loadError || !detail}
  <div class="flex app-shell items-center justify-center bg-bg px-6 text-ink">
    <div class="card max-w-md p-6 text-center">
      <span class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-badsoft text-bad">
        <TriangleAlert size={20} />
      </span>
      <h2 class="mt-3 text-[15px] font-semibold">Could not open this whiteboard</h2>
      <p class="mt-1 text-[13px] leading-relaxed text-muted">{loadError || "The board may have been deleted."}</p>
      <div class="mt-4 flex items-center justify-center gap-2">
        <button class="btn-secondary" onclick={onclose}><ArrowLeft size={15} /> Back to boards</button>
        <button class="btn-accent" onclick={() => void loadBoard()}>Try again</button>
      </div>
    </div>
  </div>
{:else}
  <div class="flex app-shell flex-col bg-bg text-ink">
    <header class="flex min-h-14 shrink-0 flex-wrap items-center gap-1.5 border-b border-line bg-surface px-2 py-1.5 sm:flex-nowrap sm:gap-2 sm:px-3 sm:py-0">
      <button class="btn-ghost !h-8 shrink-0 !px-2" onclick={onclose} title="Back to whiteboards" aria-label="Back to whiteboards">
        <ArrowLeft size={16} />
        <span class="hidden sm:inline">Boards</span>
      </button>
      <span class="h-5 w-px bg-line"></span>
      <input
        class="min-h-8 min-w-[96px] max-w-[300px] flex-1 truncate rounded-md border border-transparent bg-transparent px-1.5 py-1 text-[14px] font-semibold text-ink outline-none transition hover:border-line focus:border-ink/40 focus:bg-surface2/50 sm:min-w-0 sm:px-2"
        value={detail.title}
        oninput={(e) => onBoardTitleInput(e.currentTarget.value)}
        onblur={onBoardTitleBlur}
        aria-label="Board title"
      />
      <span class="hidden items-center gap-1.5 text-[11px] text-muted md:inline-flex" title={saveError || saveLabel}>
        {#if saveError}
          <TriangleAlert size={13} class="text-bad" />
          <span class="text-bad">{saveLabel}</span>
        {:else if saveInFlight > 0}
          <LoaderCircle size={13} class="animate-spin" />
          <span>{saveLabel}</span>
        {:else}
          <Check size={13} class="text-ok" />
          <span>{saveLabel}</span>
        {/if}
      </span>

      <div class="ml-auto flex items-center gap-1 max-[639px]:ml-0 max-[639px]:w-full max-[639px]:justify-between sm:gap-1.5">
        <button class="icon-btn !h-8 !w-8" title="Undo (Ctrl+Z)" aria-label="Undo" onclick={() => void undo()} disabled={past.length === 0 || saveInFlight > 0}>
          <Undo2 size={15} />
        </button>
        <button class="icon-btn !h-8 !w-8" title="Redo (Ctrl+Shift+Z)" aria-label="Redo" onclick={() => void redo()} disabled={future.length === 0 || saveInFlight > 0}>
          <Redo2 size={15} />
        </button>
        <span class="mx-1 h-5 w-px bg-line"></span>
        <button class="btn-secondary btn-sm" onclick={() => void openTemplates()} title="Insert a planning template">
          <LayoutGrid size={14} />
          <span class="hidden lg:inline">Templates</span>
        </button>
        <button class="btn-secondary btn-sm" onclick={openPicker} title="Add linked Persona records as cards">
          <Link2 size={14} />
          <span class="hidden lg:inline">Add from Persona</span>
        </button>
        <button class="icon-btn !h-8 !w-8" onclick={exportJson} title="Export board as JSON" aria-label="Export board as JSON">
          <Download size={15} />
        </button>
        <button
          class="icon-btn !h-8 !w-8 {inspectorOpen ? '!border-accent/40 !bg-accentsoft !text-accent' : ''}"
          onclick={toggleInspector}
          title="Toggle inspector"
          aria-label="Toggle inspector"
        >
          <PanelRight size={15} />
        </button>
      </div>
    </header>

    <div class="relative flex min-h-0 flex-1">
      <div class="relative min-w-0 flex-1 overflow-hidden">
        <div
          bind:this={canvasEl}
          class="wb-surface {bgClass} absolute inset-0 overflow-hidden"
          style="background-position: {viewX}px {viewY}px; background-size: {gridSize}px {gridSize}px; cursor: {canvasCursor}; touch-action: none;"
          onpointerdown={onCanvasPointerDown}
          onpointermove={onCanvasPointerMove}
          role="application"
          aria-label="Whiteboard canvas"
        >
          <div
            class="absolute left-0 top-0 origin-top-left"
            style="width: 0; height: 0; transform: translate({viewX}px, {viewY}px) scale({zoom});"
          >
            {#if marqueeBox}
              <div
                class="pointer-events-none absolute rounded-[2px] border"
                style="left:{marqueeBox.left}px; top:{marqueeBox.top}px; width:{marqueeBox.width}px; height:{marqueeBox.height}px; border-color:{detail.accent}; background:{withAlpha(detail.accent, 0.1)};"
              ></div>
            {/if}

            {#each sortedNodes as n (n.id)}
              {@const isSelected = selectedNodeIds.includes(n.id)}
              {@const isEditing = editingNodeId === n.id}
              {@const isConnectSource = connectFrom === n.id}
              {@const showResize = selectedNodeIds.length === 1 && selectedNodeIds[0] === n.id && tool === "select" && !isEditing}
              {@const meta = moduleInfo(n.linkedModule)}
              {@const CardIcon = moduleIcon(n.linkedModule)}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                class="group absolute {tool === 'select' ? (isEditing ? 'cursor-text' : 'cursor-grab active:cursor-grabbing') : tool === 'connect' ? 'cursor-crosshair' : ''}"
                style="left:{n.x}px; top:{n.y}px; width:{n.w}px; height:{n.h}px; z-index:{Math.max(1, n.z + 2)}; {(isSelected || isConnectSource) ? `outline: 2px ${isConnectSource ? 'dashed' : 'solid'} ${detail.accent}; outline-offset: 3px; border-radius: 4px;` : ''}"
                data-node-id={n.id}
                data-editor-id={n.id}
                onpointerdown={(e) => onNodePointerDown(e, n)}
                ondblclick={(e) => {
                  e.stopPropagation();
                  if (n.kind === "card" && n.linkedModule) openLinked(n);
                  else if (n.kind === "chart") void startEditing(n.id, "title");
                  else if (n.kind === "embed") {
                    selectedNodeIds = [n.id];
                    selectedEdgeId = null;
                  } else void startEditing(n.id, "title");
                }}
              >
                {#if n.kind === "frame" && isEditing}
                  <div
                    data-node-editor
                    class="absolute -top-8 left-0 z-30 flex h-7 w-[300px] items-center rounded-md border border-black/10 bg-white px-2 shadow"
                    onfocusout={onEditorFocusOut}
                  >
                    <input
                      data-edit-field="title"
                      class="wb-inline-input text-[12px] font-semibold"
                      style="color:#334155"
                      value={n.title}
                      placeholder="Frame name"
                      oninput={(e) => (n.title = e.currentTarget.value)}
                    />
                  </div>
                {:else if n.kind === "frame"}
                  <div class="pointer-events-none absolute -top-6 left-0 flex items-center gap-1.5 whitespace-nowrap text-[12px] font-semibold text-[#475569]">
                    <span class="h-2 w-2 rounded-sm" style="background:{n.color}; box-shadow: inset 0 0 0 1px rgba(31,41,55,.22);"></span>
                    <span class="max-w-[420px] truncate">{n.title || "Frame"}</span>
                  </div>
                {/if}

                {#if n.kind === "frame"}
                  <div
                    class="h-full w-full rounded-[12px]"
                    style="background:{withAlpha(n.color, 0.42)}; border: 1px solid rgba(71,85,105,0.22);"
                  >
                    {#if n.body}
                      <div class="pointer-events-none whitespace-pre-wrap px-3.5 pt-2.5 text-[11px] leading-snug text-[#475569]/75">{n.body}</div>
                    {/if}
                  </div>
                {:else if n.kind === "sticky"}
                  {#if isEditing}
                    <div
                      data-node-editor
                      class="wb-node-shadow flex h-full w-full flex-col gap-1 overflow-hidden rounded-[10px] px-4 py-3.5"
                      style="background:{n.color};"
                      onfocusout={onEditorFocusOut}
                    >
                      <input
                        data-edit-field="title"
                        class="wb-inline-input text-[15px] font-semibold leading-snug"
                        value={n.title}
                        placeholder="Heading"
                        oninput={(e) => (n.title = e.currentTarget.value)}
                      />
                      <textarea
                        data-edit-field="body"
                        class="wb-inline-input flex-1 resize-none text-[12.5px] leading-relaxed"
                        value={n.body}
                        placeholder="Write details…"
                        oninput={(e) => (n.body = e.currentTarget.value)}
                      ></textarea>
                    </div>
                  {:else}
                    <div
                      class="flex h-full w-full flex-col overflow-hidden rounded-[10px] px-4 py-3.5"
                      style="background:{n.color}; box-shadow: inset 0 0 0 1px rgba(31,41,55,0.05), 0 1px 2px rgba(15,23,42,0.06), 0 10px 20px -12px rgba(15,23,42,0.22);"
                    >
                      {#if n.title}
                        <div class="whitespace-pre-wrap break-words text-[15px] font-semibold leading-snug text-[#1f2937]">{n.title}</div>
                      {/if}
                      {#if n.body}
                        <div class="mt-1.5 whitespace-pre-wrap break-words text-[12.5px] leading-relaxed text-[#374151]/85">{n.body}</div>
                      {/if}
                      {#if !n.title && !n.body}
                        <div class="text-[13px] text-[#1f2937]/35">Double-click to write…</div>
                      {/if}
                    </div>
                  {/if}
                {:else if n.kind === "text"}
                  {#if isEditing}
                    <div
                      data-node-editor
                      class="flex h-full w-full flex-col gap-1 rounded-md px-1 py-0.5"
                      style="color:{n.color};"
                      onfocusout={onEditorFocusOut}
                    >
                      <input
                        data-edit-field="title"
                        class="wb-inline-input text-[20px] font-semibold leading-tight"
                        style="color: inherit;"
                        value={n.title}
                        placeholder="Heading"
                        oninput={(e) => (n.title = e.currentTarget.value)}
                      />
                      <textarea
                        data-edit-field="body"
                        class="wb-inline-input flex-1 resize-none text-[13px] leading-relaxed"
                        style="color: inherit; opacity: 0.82;"
                        value={n.body}
                        placeholder="Write something…"
                        oninput={(e) => (n.body = e.currentTarget.value)}
                      ></textarea>
                    </div>
                  {:else}
                    <div class="flex h-full w-full flex-col overflow-hidden px-1 py-0.5" style="color:{n.color};">
                      {#if n.title}
                        <div class="whitespace-pre-wrap break-words text-[20px] font-semibold leading-tight tracking-[-0.01em]">{n.title}</div>
                      {/if}
                      {#if n.body}
                        <div class="mt-1 whitespace-pre-wrap break-words text-[13px] leading-relaxed opacity-80">{n.body}</div>
                      {/if}
                      {#if !n.title && !n.body}
                        <div class="text-[14px] opacity-30">Double-click to add text…</div>
                      {/if}
                    </div>
                  {/if}
                {:else if n.kind === "shape"}
                  <div class="relative h-full w-full">
                    <div class="pointer-events-none absolute inset-0">
                      <WhiteboardShape shape={n.shape} color={n.color} />
                    </div>
                    {#if isEditing}
                      <div
                        data-node-editor
                        class="absolute flex flex-col items-center justify-center gap-1 text-center"
                        style={shapeContentStyle(n.shape)}
                        onfocusout={onEditorFocusOut}
                      >
                        <input
                          data-edit-field="title"
                          class="wb-inline-input text-center text-[14px] font-semibold leading-snug"
                          value={n.title}
                          placeholder="Label"
                          oninput={(e) => (n.title = e.currentTarget.value)}
                        />
                        <textarea
                          data-edit-field="body"
                          class="wb-inline-input resize-none text-center text-[11.5px] leading-snug"
                          rows="2"
                          value={n.body}
                          placeholder="Details…"
                          oninput={(e) => (n.body = e.currentTarget.value)}
                        ></textarea>
                      </div>
                    {:else}
                      <div class="pointer-events-none absolute flex flex-col items-center justify-center overflow-hidden text-center" style={shapeContentStyle(n.shape)}>
                        {#if n.title}
                          <div class="whitespace-pre-wrap break-words text-[14px] font-semibold leading-snug text-[#1f2937]">{n.title}</div>
                        {/if}
                        {#if n.body}
                          <div class="mt-1 whitespace-pre-wrap break-words text-[11.5px] leading-snug text-[#374151]/80">{n.body}</div>
                        {/if}
                        {#if !n.title && !n.body}
                          <div class="text-[12px] text-[#1f2937]/35">Double-click…</div>
                        {/if}
                      </div>
                    {/if}
                  </div>
                {:else if n.kind === "chart"}
                  <div class="wb-node-shadow flex h-full w-full flex-col overflow-hidden rounded-[14px] border border-black/[0.07] bg-white">
                    {#if isEditing}
                      <div data-node-editor class="flex h-full w-full flex-col gap-1.5 p-3" onfocusout={onEditorFocusOut}>
                        <input
                          data-edit-field="title"
                          class="wb-inline-input text-[13px] font-semibold"
                          value={n.title}
                          placeholder="Chart title"
                          oninput={(e) => (n.title = e.currentTarget.value)}
                        />
                        <textarea
                          data-edit-field="body"
                          class="wb-inline-input min-h-0 flex-1 resize-none font-mono text-[11px] leading-relaxed"
                          spellcheck="false"
                          value={n.body}
                          placeholder={"One item per line:\nQ1 | 42\nQ2 | 58"}
                          oninput={(e) => (n.body = e.currentTarget.value)}
                        ></textarea>
                        <div class="text-[9.5px] leading-snug text-[#64748b]">Format: <span class="font-mono">Label | Value</span> · optional third column is a hex color</div>
                      </div>
                    {:else}
                      <div class="flex items-center justify-between gap-2 px-3 pb-1 pt-2.5">
                        <div class="truncate text-[12.5px] font-semibold text-[#1f2937]">{n.title || "Chart"}</div>
                        <span
                          class="inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-[0.08em]"
                          style="background:{withAlpha(n.color, 0.12)}; color:{n.color};"
                        >
                          <ChartColumn size={10} /> {chartTypeLabel(n.shape)}
                        </span>
                      </div>
                      <div class="relative min-h-0 flex-1 px-2 pb-2">
                        <WhiteboardChart node={n} />
                      </div>
                    {/if}
                  </div>
                {:else if n.kind === "embed"}
                  <div class="wb-node-shadow relative h-full w-full overflow-hidden rounded-[14px] border border-black/[0.08] bg-white">
                    <WhiteboardEmbed
                      node={n}
                      interactive={interactiveEmbedId === n.id}
                      oninteract={() => {
                        selectedNodeIds = [n.id];
                        selectedEdgeId = null;
                        interactiveEmbedId = interactiveEmbedId === n.id ? null : n.id;
                      }}
                    />
                  </div>
                {:else if n.kind === "card"}
                  {#if isEditing}
                    <div
                      data-node-editor
                      class="wb-node-shadow flex h-full w-full flex-col gap-1 rounded-[14px] border border-black/[0.07] bg-white px-4 py-3"
                      onfocusout={onEditorFocusOut}
                    >
                      <input
                        data-edit-field="title"
                        class="wb-inline-input text-[14px] font-semibold"
                        value={n.title}
                        placeholder="Card title"
                        oninput={(e) => (n.title = e.currentTarget.value)}
                      />
                      <textarea
                        data-edit-field="body"
                        class="wb-inline-input flex-1 resize-none text-[12px] leading-relaxed"
                        value={n.body}
                        placeholder="Add a note…"
                        oninput={(e) => (n.body = e.currentTarget.value)}
                      ></textarea>
                    </div>
                  {:else}
                    <div class="wb-node-shadow relative h-full w-full overflow-hidden rounded-[14px] border border-black/[0.07] bg-white">
                      <span class="absolute inset-y-0 left-0 w-[6px]" style="background:{meta.color};"></span>
                      <div class="flex h-full items-start gap-2.5 py-3 pl-4 pr-3">
                        <span
                          class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px]"
                          style="background:{meta.soft}; color:{meta.color};"
                        >
                          <CardIcon size={15} />
                        </span>
                        <div class="min-w-0 flex-1">
                          <div class="truncate text-[13.5px] font-semibold leading-snug text-[#1f2937]">
                            {n.linkedModule ? n.linkedLabel || "Linked record" : n.title || "Untitled card"}
                          </div>
                          <div class="mt-0.5 truncate text-[11.5px] text-[#64748b]">
                            {n.linkedModule
                              ? n.linkedMissing
                                ? "Record no longer exists"
                                : n.linkedSubtitle || meta.label
                              : "Persona card"}
                          </div>
                          {#if n.body}
                            <div class="mt-1.5 line-clamp-2 text-[11px] leading-snug text-[#475569]/80">{n.body}</div>
                          {/if}
                          <div class="mt-1.5 flex items-center gap-1.5">
                            <span
                              class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-[0.08em]"
                              style="background:{meta.soft}; color:{meta.color};"
                            >
                              {meta.label}
                            </span>
                            {#if n.linkedMissing}
                              <span class="inline-flex items-center gap-1 rounded bg-[#fee2e2] px-1.5 py-0.5 text-[10px] font-semibold text-[#b4291f]">Missing</span>
                            {/if}
                          </div>
                        </div>
                      </div>
                      {#if n.linkedModule && tool === "select"}
                        <button
                          class="absolute right-2 top-2 flex h-8 w-8 items-center justify-center rounded-md border border-black/10 bg-white/95 text-[#475569] shadow-sm hover:text-[#1f2937] min-[900px]:hidden min-[900px]:group-hover:flex"
                          title="Open in Persona"
                          aria-label="Open in Persona"
                          onclick={(e) => {
                            e.stopPropagation();
                            openLinked(n);
                          }}
                          onpointerdown={(e) => e.stopPropagation()}
                        >
                          <ExternalLink size={12} />
                        </button>
                      {/if}
                    </div>
                  {/if}
                {/if}

                {#if isFlowCapable(n) && tool === "select" && !isEditing && !isConnectSource}
                  {@const handleVisibility = isSelected ? "opacity-100" : "opacity-0 group-hover:opacity-100 focus-within:opacity-100"}
                  {#if isDecisionNode(n)}
                    {#if flowDirection === "TB"}
                      <div
                        class="absolute -bottom-5 left-1/2 z-30 flex -translate-x-1/2 items-center gap-1.5 transition {handleVisibility} {isSelected ? '' : 'pointer-events-none group-hover:pointer-events-auto'}"
                      >
                        <button
                          type="button"
                          class="flex h-8 items-center justify-center rounded-full border border-white px-2.5 text-[9.5px] font-bold uppercase tracking-[0.06em] text-white shadow-md transition hover:scale-105"
                          style="background:#157f52;"
                          title="Add YES branch"
                          aria-label="Add YES branch"
                          data-flow-add="YES"
                          onpointerdown={(e) => e.stopPropagation()}
                          onclick={(e) => {
                            e.stopPropagation();
                            void addFlowChild(n, { label: "YES" });
                          }}
                        >
                          + YES
                        </button>
                        <button
                          type="button"
                          class="flex h-8 items-center justify-center rounded-full border border-white px-2.5 text-[9.5px] font-bold uppercase tracking-[0.06em] text-white shadow-md transition hover:scale-105"
                          style="background:#b83a6b;"
                          title="Add NO branch"
                          aria-label="Add NO branch"
                          data-flow-add="NO"
                          onpointerdown={(e) => e.stopPropagation()}
                          onclick={(e) => {
                            e.stopPropagation();
                            void addFlowChild(n, { label: "NO" });
                          }}
                        >
                          + NO
                        </button>
                      </div>
                    {:else}
                      <div
                        class="absolute -right-5 top-1/2 z-30 flex -translate-y-1/2 flex-col items-center gap-1.5 transition {handleVisibility} {isSelected ? '' : 'pointer-events-none group-hover:pointer-events-auto'}"
                      >
                        <button
                          type="button"
                          class="flex h-8 w-[58px] items-center justify-center rounded-full border border-white text-[9.5px] font-bold uppercase tracking-[0.06em] text-white shadow-md transition hover:scale-105"
                          style="background:#157f52;"
                          title="Add YES branch"
                          aria-label="Add YES branch"
                          data-flow-add="YES"
                          onpointerdown={(e) => e.stopPropagation()}
                          onclick={(e) => {
                            e.stopPropagation();
                            void addFlowChild(n, { label: "YES" });
                          }}
                        >
                          + YES
                        </button>
                        <button
                          type="button"
                          class="flex h-8 w-[58px] items-center justify-center rounded-full border border-white text-[9.5px] font-bold uppercase tracking-[0.06em] text-white shadow-md transition hover:scale-105"
                          style="background:#b83a6b;"
                          title="Add NO branch"
                          aria-label="Add NO branch"
                          data-flow-add="NO"
                          onpointerdown={(e) => e.stopPropagation()}
                          onclick={(e) => {
                            e.stopPropagation();
                            void addFlowChild(n, { label: "NO" });
                          }}
                        >
                          + NO
                        </button>
                      </div>
                    {/if}
                  {:else}
                    <button
                      type="button"
                      class="absolute z-30 flex h-8 w-8 items-center justify-center rounded-full border-2 border-white text-white shadow-md transition hover:scale-110 {handleVisibility} {flowDirection === 'LR'
                        ? '-right-4 top-1/2 -translate-y-1/2'
                        : '-bottom-4 left-1/2 -translate-x-1/2'}"
                      style="background:{detail.accent};"
                      title="Add child block — type its name right away"
                      aria-label="Add child block"
                      data-flow-add="child"
                      onpointerdown={(e) => e.stopPropagation()}
                      onclick={(e) => {
                        e.stopPropagation();
                        void addFlowChild(n);
                      }}
                    >
                      <Plus size={16} strokeWidth={2.7} />
                    </button>
                  {/if}
                {/if}

                {#if showResize}
                  <!-- svelte-ignore a11y_no_static_element_interactions -->
                  <div
                    class="absolute bottom-0 right-0 z-20 h-3.5 w-3.5 translate-x-[45%] translate-y-[45%] cursor-nwse-resize rounded-[3px] border-2 border-white shadow"
                    style="background:{detail.accent};"
                    onpointerdown={(e) => startResize(e, n)}
                  ></div>
                {/if}
              </div>
            {/each}

            <svg
              class="pointer-events-none absolute left-0 top-0 overflow-visible"
              width="1"
              height="1"
              aria-hidden="true"
              style="z-index: 100;"
            >
              {#each renderedEdges as re (re.edge.id)}
                {@const e = re.edge}
                {@const sel = selectedEdgeId === e.id}
                <g>
                  {#if sel}
                    <path d={re.g.d} fill="none" stroke={detail.accent} stroke-opacity="0.22" stroke-width="9" stroke-linecap="round" pointer-events="none" />
                  {/if}
                  <path
                    d={re.g.d}
                    fill="none"
                    stroke={e.color}
                    stroke-width={sel ? 2.7 : 2}
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    stroke-dasharray={e.style === "dashed" ? "8 6" : e.style === "dotted" ? "1 6" : undefined}
                    opacity={sel ? 1 : 0.92}
                    pointer-events="none"
                  />
                  {#if e.arrowStart}
                    <polygon points={re.startArrow} fill={e.color} pointer-events="none" />
                  {/if}
                  {#if e.arrowEnd}
                    <polygon points={re.endArrow} fill={e.color} pointer-events="none" />
                  {/if}
                  {#if e.label}
                    <g transform="translate({re.g.labelX}, {re.g.labelY})" pointer-events="none">
                      <rect
                        x={-re.labelW / 2}
                        y="-11"
                        width={re.labelW}
                        height="22"
                        rx="7"
                        fill="#ffffff"
                        stroke={e.color}
                        stroke-opacity="0.35"
                        stroke-width="1"
                      />
                      <text x="0" y="0.5" text-anchor="middle" dominant-baseline="middle" font-size="11" font-weight="600" fill="#334155">
                        {e.label}
                      </text>
                    </g>
                  {/if}
                  <!-- svelte-ignore a11y_no_static_element_interactions -->
                  <path
                    d={re.g.d}
                    fill="none"
                    stroke="transparent"
                    stroke-width="18"
                    stroke-linecap="round"
                    style="pointer-events: stroke; cursor: pointer;"
                    onpointerdown={(ev) => onEdgePointerDown(ev, e)}
                  />
                </g>
              {/each}
              {#if connectPreview}
                <line
                  x1={connectPreview.x1}
                  y1={connectPreview.y1}
                  x2={connectPreview.x2}
                  y2={connectPreview.y2}
                  stroke={detail.accent}
                  stroke-width="2"
                  stroke-dasharray="6 5"
                  stroke-linecap="round"
                  opacity="0.8"
                  pointer-events="none"
                />
                <circle cx={connectPreview.x2} cy={connectPreview.y2} r="4" fill={detail.accent} pointer-events="none" />
              {/if}
            </svg>
          </div>
        </div>

        <!-- Floating tool palette -->
        <div class="absolute left-4 top-4 z-20 flex flex-col gap-0.5 rounded-xl border border-black/10 bg-white/95 p-1.5 text-[#475569] shadow-lg backdrop-blur">
          {#each toolButtons as tb (tb.id)}
            {@const ToolIcon = tb.icon}
            <button
              class="flex h-9 w-9 items-center justify-center rounded-lg transition {tool === tb.id
                ? 'text-white shadow-sm'
                : 'hover:bg-[#f1efe9] hover:text-[#1f2937]'}"
              style={tool === tb.id ? `background:${detail.accent};` : ""}
              title={tb.hint}
              aria-label={tb.label}
              aria-pressed={tool === tb.id}
              onclick={() => setTool(tb.id)}
            >
              <ToolIcon size={17} />
            </button>
          {/each}
          <span class="my-0.5 h-px bg-black/10"></span>
          <button
            class="flex h-9 w-9 items-center justify-center rounded-lg transition hover:bg-[#f1efe9] hover:text-[#1f2937]"
            title="Add linked Persona card"
            aria-label="Add from Persona"
            onclick={openPicker}
          >
            <Link2 size={17} />
          </button>
        </div>

        {#if tool === "shape"}
          <div class="absolute left-[64px] top-4 z-20 w-[286px] max-w-[calc(100vw-80px)] rounded-xl border border-black/10 bg-white/95 p-3 text-[#334155] shadow-lg backdrop-blur">
            <div class="mb-2 flex items-center justify-between gap-2">
              <div>
                <div class="text-[12px] font-semibold text-[#1f2937]">Shape library</div>
                <div class="text-[10.5px] text-[#64748b]">Pick a shape, then click the canvas</div>
              </div>
              <Shapes size={15} style="color:{detail.accent}" />
            </div>
            <div class="max-h-[min(68vh,500px)] space-y-3 overflow-y-auto pr-1">
              {#each nodeShapeGroups as group (group.label)}
                <div>
                  <div class="mb-1.5 text-[9.5px] font-semibold uppercase tracking-[0.12em] text-[#94a3b8]">{group.label}</div>
                  <div class="grid grid-cols-4 gap-1.5">
                    {#each group.shapes as sh (sh.value)}
                      {@const active = shapeToolShape === sh.value}
                      <button
                        type="button"
                        class="flex flex-col items-center gap-1 rounded-lg border px-1 py-1.5 transition {active
                          ? 'border-accent/55 bg-accentsoft'
                          : 'border-black/[0.07] bg-[#faf9f6] hover:border-black/20 hover:bg-white'}"
                        title={sh.label}
                        aria-label={sh.label}
                        aria-pressed={active}
                        onclick={() => (shapeToolShape = sh.value)}
                      >
                        <span class="relative block h-7 w-full">
                          <WhiteboardShape
                            shape={sh.value}
                            color={active ? withAlpha(detail.accent, 0.22) : "#eef2f7"}
                            stroke={active ? detail.accent : "rgba(71,85,105,0.42)"}
                            strokeWidth={1.6}
                          />
                        </span>
                        <span class="w-full truncate text-center text-[9.5px] font-medium {active ? 'text-accent' : 'text-[#64748b]'}">{sh.label}</span>
                      </button>
                    {/each}
                  </div>
                </div>
              {/each}
            </div>
            <div class="mt-2 border-t border-black/[0.06] pt-2 text-[10px] leading-snug text-[#64748b]">
              Hold <span class="kbd">Shift</span> while placing to keep the shape tool active.
            </div>
          </div>
        {:else if tool === "flow"}
          <div class="absolute left-[64px] top-4 z-20 w-[316px] max-w-[calc(100vw-80px)] rounded-xl border border-black/10 bg-white/95 p-3 text-[#334155] shadow-lg backdrop-blur">
            <div class="mb-2.5 flex items-start justify-between gap-2">
              <div>
                <div class="flex items-center gap-1.5 text-[12px] font-semibold text-[#1f2937]">
                  <Workflow size={14} style="color:{detail.accent}" /> Flow builder
                </div>
                <div class="mt-0.5 text-[10.5px] leading-snug text-[#64748b]">
                  Place a block, then grow branches with the <span class="font-semibold text-[#475569]">+</span> handle
                </div>
              </div>
            </div>

            <div class="mb-2.5 flex items-center justify-between gap-2 rounded-lg border border-black/[0.06] bg-[#faf9f6] px-2 py-1.5">
              <span class="text-[10px] font-semibold uppercase tracking-[0.1em] text-[#94a3b8]">Direction</span>
              <div class="flex items-center gap-1">
                <button
                  type="button"
                  class="flex h-8 items-center gap-1 rounded-md border px-2 text-[10.5px] font-semibold transition {flowDirection === 'TB'
                    ? 'border-accent/50 bg-accentsoft text-accent'
                    : 'border-black/[0.07] bg-white text-[#64748b] hover:border-black/20 hover:text-[#1f2937]'}"
                  aria-pressed={flowDirection === "TB"}
                  onclick={() => setFlowDirection("TB")}
                  title="Branches grow top to bottom"
                >
                  <MoveDown size={12} /> Top to bottom
                </button>
                <button
                  type="button"
                  class="flex h-8 items-center gap-1 rounded-md border px-2 text-[10.5px] font-semibold transition {flowDirection === 'LR'
                    ? 'border-accent/50 bg-accentsoft text-accent'
                    : 'border-black/[0.07] bg-white text-[#64748b] hover:border-black/20 hover:text-[#1f2937]'}"
                  aria-pressed={flowDirection === "LR"}
                  onclick={() => setFlowDirection("LR")}
                  title="Branches grow left to right"
                >
                  <MoveRight size={12} /> Left to right
                </button>
              </div>
            </div>

            <div class="grid grid-cols-2 gap-1.5">
              {#each flowPresets as fp (fp.id)}
                {@const active = flowToolPreset === fp.id}
                <button
                  type="button"
                  class="flex items-center gap-2 rounded-lg border px-2 py-1.5 text-left transition {active
                    ? 'border-accent/55 bg-accentsoft'
                    : 'border-black/[0.07] bg-[#faf9f6] hover:border-black/20 hover:bg-white'}"
                  title={fp.hint}
                  aria-label={fp.label}
                  aria-pressed={active}
                  onclick={() => (flowToolPreset = fp.id)}
                >
                  <span class="relative block h-7 w-8 shrink-0">
                    <WhiteboardShape
                      shape={fp.shape}
                      color={active ? withAlpha(detail.accent, 0.22) : fp.color}
                      stroke={active ? detail.accent : "rgba(71,85,105,0.42)"}
                      strokeWidth={1.5}
                    />
                  </span>
                  <span class="min-w-0">
                    <span class="block truncate text-[10.5px] font-semibold {active ? 'text-accent' : 'text-[#334155]'}">{fp.label}</span>
                  </span>
                </button>
              {/each}
            </div>

            <div class="mt-2.5 flex items-center justify-between gap-2 border-t border-black/[0.06] pt-2.5">
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  class="flex h-8 items-center gap-1 rounded-md border border-black/[0.08] bg-white px-2 text-[10.5px] font-semibold text-[#475569] transition hover:border-black/20 hover:text-[#1f2937]"
                  onclick={() => void arrangeFlow("TB")}
                  title="Tidy the selected branch or the whole flow top to bottom"
                >
                  <WandSparkles size={12} style="color:{detail.accent}" /> Arrange
                </button>
                <button
                  type="button"
                  class="flex h-8 items-center gap-1 rounded-md border border-black/[0.08] bg-white px-2 text-[10.5px] font-semibold text-[#475569] transition hover:border-black/20 hover:text-[#1f2937]"
                  onclick={() => void arrangeFlow(flowDirection === "TB" ? "LR" : "TB")}
                  title="Arrange the flow in the other direction"
                >
                  <MoveRight size={12} /> Flip
                </button>
              </div>
              <span class="flex items-center gap-1 text-[9.5px] text-[#94a3b8]">
                <GitBranchPlus size={12} /> + adds child
              </span>
            </div>

            <div class="mt-2 rounded-lg bg-[#f8f7f3] px-2.5 py-2 text-[10px] leading-snug text-[#64748b]">
              Click the canvas to place a block. On a decision block, use <span class="font-semibold text-[#157f52]">+ YES</span> and
              <span class="font-semibold text-[#b83a6b]">+ NO</span> branches. Every new child opens ready to rename.
            </div>
          </div>
        {:else if tool === "chart"}
          <div class="absolute left-[64px] top-4 z-20 w-[236px] max-w-[calc(100vw-80px)] rounded-xl border border-black/10 bg-white/95 p-3 text-[#334155] shadow-lg backdrop-blur">
            <div class="mb-2 flex items-center justify-between gap-2">
              <div>
                <div class="text-[12px] font-semibold text-[#1f2937]">Chart type</div>
                <div class="text-[10.5px] text-[#64748b]">Pick a chart, then click the canvas</div>
              </div>
              <ChartColumn size={15} style="color:{detail.accent}" />
            </div>
            <div class="grid grid-cols-2 gap-1.5">
              {#each chartTypes as ct (ct.value)}
                {@const active = chartToolType === ct.value}
                <button
                  type="button"
                  class="rounded-lg border px-2 py-2 text-left text-[11px] font-medium transition {active
                    ? 'border-accent/55 bg-accentsoft text-accent'
                    : 'border-black/[0.07] bg-[#faf9f6] text-[#475569] hover:border-black/20 hover:bg-white'}"
                  aria-pressed={active}
                  onclick={() => (chartToolType = ct.value)}
                >
                  {ct.label}
                </button>
              {/each}
            </div>
            <div class="mt-2 border-t border-black/[0.06] pt-2 text-[10px] leading-snug text-[#64748b]">
              Each chart block stores editable data lines as <span class="font-mono">Label | Value</span>.
            </div>
          </div>
        {:else if tool === "embed"}
          <div class="absolute left-[64px] top-4 z-20 w-[236px] max-w-[calc(100vw-80px)] rounded-xl border border-black/10 bg-white/95 p-3 text-[#334155] shadow-lg backdrop-blur">
            <div class="mb-2 flex items-center justify-between gap-2">
              <div>
                <div class="text-[12px] font-semibold text-[#1f2937]">Embed type</div>
                <div class="text-[10.5px] text-[#64748b]">Pick a type, then click the canvas</div>
              </div>
              <ImageIcon size={15} style="color:{detail.accent}" />
            </div>
            <div class="grid grid-cols-1 gap-1.5">
              {#each embedTypes as et (et.value)}
                {@const active = embedToolType === et.value}
                <button
                  type="button"
                  class="rounded-lg border px-2.5 py-2 text-left text-[11.5px] font-medium transition {active
                    ? 'border-accent/55 bg-accentsoft text-accent'
                    : 'border-black/[0.07] bg-[#faf9f6] text-[#475569] hover:border-black/20 hover:bg-white'}"
                  aria-pressed={active}
                  onclick={() => (embedToolType = et.value)}
                >
                  {et.label}
                </button>
              {/each}
            </div>
            <div class="mt-2 border-t border-black/[0.06] pt-2 text-[10px] leading-snug text-[#64748b]">
              Use a direct image or website URL (http/https). You can paste it in the inspector after placing.
            </div>
          </div>
        {/if}

        {#if tool === "connect"}
          <div class="pointer-events-none absolute left-1/2 top-4 z-20 hidden -translate-x-1/2 items-center gap-2 rounded-full border border-black/10 bg-white/95 px-3.5 py-1.5 text-[12px] font-medium text-[#334155] shadow-lg backdrop-blur sm:flex">
            <Spline size={14} style="color:{detail.accent}" />
            {#if connectFrom == null}
              Click a start block to begin a connector
            {:else}
              Click the target block · Esc to cancel
            {/if}
          </div>
        {/if}

        <!-- Zoom controls -->
        <div class="absolute bottom-4 left-4 z-20 flex items-center gap-0.5 rounded-xl border border-black/10 bg-white/95 p-1 text-[#334155] shadow-lg backdrop-blur">
          <button class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-[#f1efe9]" title="Zoom out (Ctrl+-)" aria-label="Zoom out" onclick={() => zoomBy(1 / 1.15)}>
            <Minus size={15} />
          </button>
          <button class="h-8 min-w-[54px] rounded-lg px-1 text-[12px] font-semibold tabular-nums transition hover:bg-[#f1efe9]" title="Reset zoom to 100% (Ctrl+0)" onclick={() => setZoom(1)}>
            {zoomPercent}%
          </button>
          <button class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-[#f1efe9]" title="Zoom in (Ctrl++)" aria-label="Zoom in" onclick={() => zoomBy(1.15)}>
            <Plus size={15} />
          </button>
          <span class="mx-0.5 h-5 w-px bg-black/10"></span>
          <button class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-[#f1efe9]" title="Fit to content" aria-label="Fit to content" onclick={fitToContent}>
            <Maximize size={14} />
          </button>
        </div>

        <!-- Minimap -->
        {#if mapBounds}
          <div class="absolute bottom-4 right-4 z-20 overflow-hidden rounded-xl border border-black/10 bg-white/95 p-1.5 shadow-lg backdrop-blur max-[899px]:hidden">
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
            <svg
              class="block h-[112px] w-[168px] cursor-pointer rounded-lg bg-[#f8f7f3]"
              viewBox={`${mapBounds.x} ${mapBounds.y} ${mapBounds.w} ${mapBounds.h}`}
              preserveAspectRatio="xMidYMid meet"
              onclick={onMinimapClick}
              role="img"
              aria-label="Board minimap. Click to move the viewport."
            >
              {#each minimapEdges as me (me.id)}
                <line x1={me.x1} y1={me.y1} x2={me.x2} y2={me.y2} stroke="#94a3b8" stroke-width="1" vector-effect="non-scaling-stroke" />
              {/each}
              {#each nodes as n (n.id)}
                {#if n.kind === "card" || n.kind === "chart" || n.kind === "embed"}
                  <rect x={n.x} y={n.y} width={n.w} height={n.h} rx="12" fill="#ffffff" stroke={n.kind === "chart" ? n.color : "#cbd5e1"} stroke-width="1" stroke-opacity={n.kind === "chart" ? 0.55 : 1} vector-effect="non-scaling-stroke" />
                {:else if n.kind === "text"}
                  <rect x={n.x} y={n.y} width={Math.max(24, n.w * 0.7)} height={Math.max(10, n.h * 0.35)} rx="3" fill={n.color} opacity="0.7" />
                {:else if n.kind === "frame"}
                  <rect x={n.x} y={n.y} width={n.w} height={n.h} rx="12" fill={n.color} fill-opacity="0.32" stroke={n.color} stroke-width="1" vector-effect="non-scaling-stroke" />
                {:else}
                  <rect
                    x={n.x}
                    y={n.y}
                    width={n.w}
                    height={n.h}
                    rx={n.kind === "shape" && n.shape === "ellipse" ? 999 : 10}
                    fill={n.color}
                    stroke="#1f2937"
                    stroke-opacity="0.12"
                    stroke-width="1"
                    vector-effect="non-scaling-stroke"
                  />
                {/if}
              {/each}
              <rect
                x={viewRect.x}
                y={viewRect.y}
                width={viewRect.w}
                height={viewRect.h}
                fill={detail.accent}
                fill-opacity="0.08"
                stroke={detail.accent}
                stroke-width="2"
                vector-effect="non-scaling-stroke"
                rx="4"
              />
            </svg>
          </div>
        {/if}
      </div>

      {#if mobile && inspectorOpen}
        <button
          class="absolute inset-0 z-20 bg-black/25 max-[899px]:block"
          aria-label="Close inspector"
          onclick={() => (inspectorOpen = false)}
        ></button>
      {/if}
      {#if inspectorOpen}
        <aside class="flex w-[304px] shrink-0 flex-col overflow-y-auto border-l border-line bg-surface max-[899px]:absolute max-[899px]:inset-y-0 max-[899px]:right-0 max-[899px]:z-30 max-[899px]:w-[min(304px,88vw)] max-[899px]:shadow-pop">
          <div class="flex h-12 shrink-0 items-center justify-between border-b border-line px-4">
            <div class="text-[11px] font-semibold uppercase tracking-[0.14em] text-muted">Inspector</div>
            <button
              class="btn-ghost !h-8 !w-8 !px-0"
              onclick={() => (inspectorOpen = false)}
              title="Close inspector"
              aria-label="Close inspector"
            >
              <X size={15} />
            </button>
          </div>

          {#if selectedNode}
            {@const n = selectedNode}
            <div class="flex-1 space-y-5 p-4">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="text-[13px] font-semibold text-ink">{nodeKindLabel(n.kind)}</div>
                  <div class="mt-0.5 truncate text-[11px] text-muted">
                    {n.linkedModule
                      ? `${moduleInfo(n.linkedModule).label} card`
                      : n.kind === "chart"
                        ? chartTypeLabel(n.shape)
                        : n.kind === "embed"
                          ? embedTypeLabel(n.shape)
                          : "Block on this board"}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button
                    class="icon-btn !h-8 !w-8"
                    title="Duplicate (Ctrl+D)"
                    aria-label="Duplicate"
                    onclick={() => void duplicateSelected()}
                  >
                    <Copy size={14} />
                  </button>
                  <button
                    class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad"
                    title="Delete (Del)"
                    aria-label="Delete"
                    onclick={() => void deleteSelection()}
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              </div>

              {#if n.linkedModule}
                {@const meta = moduleInfo(n.linkedModule)}
                {@const LinkedIcon = moduleIcon(n.linkedModule)}
                <div class="rounded-[10px] border border-line bg-surface2/50 p-3">
                  <div class="flex items-center gap-2">
                    <span
                      class="flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px]"
                      style="background:{meta.soft}; color:{meta.color};"
                    >
                      <LinkedIcon size={15} />
                    </span>
                    <div class="min-w-0 flex-1">
                      <div class="truncate text-[13px] font-semibold text-ink">{n.linkedLabel || "Linked record"}</div>
                      <div class="truncate text-[11px] text-muted">
                        {n.linkedMissing ? "Record no longer exists" : n.linkedSubtitle || meta.label}
                      </div>
                    </div>
                  </div>
                  <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
                    <button class="btn-secondary btn-sm" onclick={() => openLinked(n)} disabled={n.linkedMissing}>
                      <ExternalLink size={13} /> Open
                    </button>
                    <button
                      class="btn-secondary btn-sm"
                      onclick={() => (picker = { mode: "link", nodeId: n.id })}
                    >
                      <Link2 size={13} /> Change link
                    </button>
                    <button class="btn-ghost !h-8 hover:!text-bad" onclick={() => unlinkCard(n)}>
                      <Unlink size={13} /> Unlink
                    </button>
                  </div>
                </div>
              {/if}

              {#if n.kind !== "card" || !n.linkedModule}
                {@const embedIsIframe = n.kind === "embed" && n.shape === "iframe"}
                <div>
                  <label class="label" for="wb-insp-title">
                    {n.kind === "shape"
                      ? "Label"
                      : n.kind === "frame"
                        ? "Frame name"
                        : n.kind === "card"
                          ? "Card title"
                          : n.kind === "chart"
                            ? "Chart title"
                            : n.kind === "embed"
                              ? "Caption (optional)"
                              : "Title"}
                  </label>
                  <input
                    id="wb-insp-title"
                    class="input !py-2 !text-[13px]"
                    placeholder={n.kind === "frame"
                      ? "Frame name"
                      : n.kind === "shape"
                        ? "Label"
                        : n.kind === "chart"
                          ? "Chart title"
                          : n.kind === "embed"
                            ? "Image or page caption"
                            : "Add a title…"}
                    value={n.title}
                    onfocus={() => beginInspectorEdit()}
                    oninput={(e) => {
                      n.title = e.currentTarget.value;
                    }}
                    onblur={() => finishNodeTextEdit(n)}
                  />
                </div>

                <div>
                  <label class="label" for="wb-insp-body">
                    {n.kind === "card"
                      ? "Notes"
                      : n.kind === "frame"
                        ? "Frame note"
                        : n.kind === "chart"
                          ? "Chart data"
                          : n.kind === "embed"
                            ? embedIsIframe
                              ? "Website URL"
                              : "Image URL"
                            : "Details"}
                  </label>
                  <textarea
                    id="wb-insp-body"
                    class="input resize-y !py-2 !text-[12.5px] leading-relaxed {n.kind === 'chart' ? 'min-h-[116px] font-mono !text-[11.5px]' : 'min-h-[84px]'}"
                    rows={n.kind === "chart" ? 6 : 3}
                    spellcheck={n.kind === "chart" || n.kind === "embed" ? false : undefined}
                    placeholder={n.kind === "card"
                      ? "Add context to this card…"
                      : n.kind === "chart"
                        ? "One item per line:\nQ1 | 42\nQ2 | 58"
                        : n.kind === "embed"
                          ? embedIsIframe
                            ? "https://example.com"
                            : "https://example.com/image.png"
                          : "Add details…"}
                    value={n.body}
                    onfocus={() => beginInspectorEdit()}
                    oninput={(e) => {
                      n.body = e.currentTarget.value;
                    }}
                    onblur={() => finishNodeTextEdit(n)}
                  ></textarea>
                  {#if n.kind === "chart"}
                    <p class="mt-1.5 text-[10.5px] leading-snug text-muted">
                      Format: <span class="font-mono">Label | Value</span>, with an optional third hex color column. Use % signs for progress charts.
                    </p>
                  {:else if n.kind === "embed"}
                    <p class="mt-1.5 text-[10.5px] leading-snug text-muted">
                      Use a direct <span class="font-mono">http(s)://</span> URL. Some websites block iframe embedding; unlock the embed on the canvas to interact with it.
                    </p>
                  {/if}
                </div>
              {/if}

              {#if n.kind === "shape"}
                <div>
                  <span class="label">Shape</span>
                  <div class="max-h-[270px] space-y-3 overflow-y-auto rounded-[10px] border border-line bg-surface2/25 p-2 pr-1.5">
                    {#each nodeShapeGroups as group (group.label)}
                      <div>
                        <div class="mb-1.5 text-[9.5px] font-semibold uppercase tracking-[0.12em] text-muted">{group.label}</div>
                        <div class="grid grid-cols-4 gap-1.5">
                          {#each group.shapes as sh (sh.value)}
                            {@const active = n.shape === sh.value}
                            <button
                              type="button"
                              class="flex flex-col items-center gap-1 rounded-lg border px-1 py-1.5 transition
                                {active
                                  ? 'border-accent/55 bg-accentsoft text-accent'
                                  : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                              title={sh.label}
                              aria-label={sh.label}
                              aria-pressed={active}
                              onclick={() => commitNodePatch(n, { shape: sh.value })}
                            >
                              <span class="relative block h-6 w-full">
                                <WhiteboardShape
                                  shape={sh.value}
                                  color={active ? withAlpha(n.color, 0.95) : n.color}
                                  stroke={active ? detail.accent : "rgba(71,85,105,0.38)"}
                                  strokeWidth={1.5}
                                />
                              </span>
                              <span class="w-full truncate text-center text-[9px] font-medium leading-tight">{sh.label}</span>
                            </button>
                          {/each}
                        </div>
                      </div>
                    {/each}
                  </div>
                </div>
              {:else if n.kind === "chart"}
                <div>
                  <span class="label">Chart type</span>
                  <div class="grid grid-cols-2 gap-1.5">
                    {#each chartTypes as ct (ct.value)}
                      <button
                        type="button"
                        class="rounded-lg border px-2 py-1.5 text-left text-[11.5px] font-medium transition
                          {n.shape === ct.value
                            ? 'border-accent/50 bg-accentsoft text-accent'
                            : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                        aria-pressed={n.shape === ct.value}
                        onclick={() => commitNodePatch(n, { shape: ct.value })}
                      >
                        {ct.label}
                      </button>
                    {/each}
                  </div>
                </div>
              {:else if n.kind === "embed"}
                <div>
                  <span class="label">Embed type</span>
                  <div class="grid grid-cols-2 gap-1.5">
                    {#each embedTypes as et (et.value)}
                      <button
                        type="button"
                        class="rounded-lg border px-2 py-1.5 text-left text-[11.5px] font-medium transition
                          {n.shape === et.value
                            ? 'border-accent/50 bg-accentsoft text-accent'
                            : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                        aria-pressed={n.shape === et.value}
                        onclick={() => commitNodePatch(n, { shape: et.value })}
                      >
                        {et.label}
                      </button>
                    {/each}
                  </div>
                  {#if parsePublicHttpsUrl(n.body.trim())}
                    <a
                      class="btn-secondary btn-sm mt-2 inline-flex"
                      href={parsePublicHttpsUrl(n.body.trim())?.href}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      <ExternalLink size={13} /> Open URL
                    </a>
                  {/if}
                </div>
              {/if}

              {#if n.kind !== "card" && n.kind !== "embed"}
                {@const pal = paletteForKind(n.kind)}
                <div>
                  <span class="label">{n.kind === "text" ? "Text color" : "Color"}</span>
                  <div class="flex flex-wrap gap-2">
                    {#each pal as c (c.value)}
                      {@const activeColor = n.color.toLowerCase() === c.value.toLowerCase()}
                      <button
                        type="button"
                        class="relative h-8 w-8 rounded-full border transition hover:scale-110
                          {activeColor ? 'scale-110 border-ink shadow-sm' : 'border-black/10'}"
                        style="background:{c.value}"
                        title={c.label}
                        aria-label={c.label}
                        aria-pressed={activeColor}
                        onclick={() => commitNodePatch(n, { color: c.value })}
                      >
                        {#if activeColor}
                          <span
                            class="absolute inset-0 flex items-center justify-center"
                            style="color:{n.kind === 'text' ? '#ffffff' : '#1f2937'};"
                          >
                            <Check size={13} strokeWidth={3} />
                          </span>
                        {/if}
                      </button>
                    {/each}
                  </div>
                </div>
              {/if}

              {#if isFlowCapable(n)}
                <div class="rounded-[10px] border border-line bg-surface2/40 p-3">
                  <div class="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">
                    <GitBranchPlus size={13} style="color:{detail.accent}" /> Flow branches
                  </div>
                  <div class="mt-2 flex flex-wrap gap-1.5">
                    {#if isDecisionNode(n)}
                      <button
                        type="button"
                        class="btn-secondary btn-sm !border-[#157f52]/30 !text-[#157f52] hover:!bg-[#157f52]/10"
                        onclick={() => void addFlowChild(n, { label: "YES" })}
                      >
                        + YES branch
                      </button>
                      <button
                        type="button"
                        class="btn-secondary btn-sm !border-[#b83a6b]/30 !text-[#b83a6b] hover:!bg-[#b83a6b]/10"
                        onclick={() => void addFlowChild(n, { label: "NO" })}
                      >
                        + NO branch
                      </button>
                    {:else}
                      <button type="button" class="btn-secondary btn-sm" onclick={() => void addFlowChild(n)}>
                        <Plus size={13} /> Add child
                      </button>
                    {/if}
                    <button type="button" class="btn-secondary btn-sm" onclick={() => void arrangeFlow(flowDirection)}>
                      <WandSparkles size={13} /> Tidy flow
                    </button>
                  </div>
                  <p class="mt-2 text-[10.5px] leading-snug text-muted">
                    The <span class="font-semibold">+</span> handle on the block adds a connected child and lets you type its name
                    right away. Use the Connector tool to add review loops.
                  </p>
                </div>
              {/if}

              <div>
                <span class="label">Layout</span>
                <div class="grid grid-cols-2 gap-2">
                  <label class="block">
                    <span class="mb-1 block text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">X</span>
                    <input
                      class="input !py-1.5 !text-[12px] tabular-nums"
                      type="number"
                      step="8"
                      value={Math.round(n.x)}
                      onchange={(e) => {
                        const v = Number(e.currentTarget.value);
                        if (Number.isFinite(v)) setNodeGeometry(n, { x: v });
                      }}
                    />
                  </label>
                  <label class="block">
                    <span class="mb-1 block text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Y</span>
                    <input
                      class="input !py-1.5 !text-[12px] tabular-nums"
                      type="number"
                      step="8"
                      value={Math.round(n.y)}
                      onchange={(e) => {
                        const v = Number(e.currentTarget.value);
                        if (Number.isFinite(v)) setNodeGeometry(n, { y: v });
                      }}
                    />
                  </label>
                  <label class="block">
                    <span class="mb-1 block text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Width</span>
                    <input
                      class="input !py-1.5 !text-[12px] tabular-nums"
                      type="number"
                      step="8"
                      value={Math.round(n.w)}
                      onchange={(e) => {
                        const v = Number(e.currentTarget.value);
                        if (Number.isFinite(v)) setNodeGeometry(n, { w: v });
                      }}
                    />
                  </label>
                  <label class="block">
                    <span class="mb-1 block text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Height</span>
                    <input
                      class="input !py-1.5 !text-[12px] tabular-nums"
                      type="number"
                      step="8"
                      value={Math.round(n.h)}
                      onchange={(e) => {
                        const v = Number(e.currentTarget.value);
                        if (Number.isFinite(v)) setNodeGeometry(n, { h: v });
                      }}
                    />
                  </label>
                </div>
              </div>

              <div class="flex flex-wrap gap-1.5 border-t border-line pt-4">
                <button class="btn-secondary btn-sm" onclick={() => bringToFront(n)}>
                  <BringToFront size={13} /> Bring to front
                </button>
                <button class="btn-secondary btn-sm" onclick={() => sendToBack(n)}>
                  <SendToBack size={13} /> Send to back
                </button>
              </div>

              <p class="text-[11.5px] leading-relaxed text-muted">
                {#if n.kind === "sticky" || n.kind === "text" || n.kind === "shape" || n.kind === "chart"}
                  Double-click the block on the canvas to edit it in place. Hold Shift while placing to keep the active tool.
                {:else if n.kind === "embed"}
                  Drag the embed to move or resize it. Use the lock button on an iframe to interact with the page, then lock it again to keep editing the board.
                {:else if n.kind === "frame"}
                  Drag the frame to move every block inside it together. Frame blocks stay behind other blocks.
                {:else}
                  Linked cards follow their Persona record. Double-click a linked card to open it in Persona.
                {/if}
              </p>
            </div>
          {:else if selectedEdge}
            {@const e = selectedEdge}
            <div class="flex-1 space-y-5 p-4">
              <div class="flex items-start justify-between gap-2">
                <div>
                  <div class="text-[13px] font-semibold text-ink">Connector</div>
                  <div class="mt-0.5 text-[11px] text-muted">Link between two blocks</div>
                </div>
                <button
                  class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad"
                  title="Delete connector"
                  aria-label="Delete connector"
                  onclick={() => void deleteSelection()}
                >
                  <Trash2 size={14} />
                </button>
              </div>

              <div>
                <label class="label" for="wb-edge-label">Label</label>
                <input
                  id="wb-edge-label"
                  class="input !py-2 !text-[13px]"
                  placeholder="e.g. leads to, blocks, next"
                  value={e.label}
                  onfocus={() => beginInspectorEdit()}
                  oninput={(ev) => {
                    e.label = ev.currentTarget.value;
                  }}
                  onblur={() => finishEdgeTextEdit(e)}
                />
              </div>

              <div>
                <span class="label">Line color</span>
                <div class="flex flex-wrap gap-2">
                  {#each connectorColors as c (c.value)}
                    {@const activeColor = e.color.toLowerCase() === c.value.toLowerCase()}
                    <button
                      type="button"
                      class="relative h-8 w-8 rounded-full border transition hover:scale-110
                        {activeColor ? 'scale-110 border-ink shadow-sm' : 'border-black/10'}"
                      style="background:{c.value}"
                      title={c.label}
                      aria-label={c.label}
                      aria-pressed={activeColor}
                      onclick={() => commitEdgePatch(e, { color: c.value })}
                    >
                      {#if activeColor}
                        <span class="absolute inset-0 flex items-center justify-center text-white">
                          <Check size={13} strokeWidth={3} />
                        </span>
                      {/if}
                    </button>
                  {/each}
                </div>
              </div>

              <div>
                <span class="label">Line style</span>
                <div class="grid grid-cols-3 gap-1.5">
                  {#each [{ id: "solid", label: "Solid" }, { id: "dashed", label: "Dashed" }, { id: "dotted", label: "Dotted" }] as st (st.id)}
                    <button
                      type="button"
                      class="min-h-8 rounded-lg border px-2 py-1.5 text-[11.5px] font-medium transition
                        {e.style === st.id
                          ? 'border-accent/50 bg-accentsoft text-accent'
                          : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                      aria-pressed={e.style === st.id}
                      onclick={() => commitEdgePatch(e, { style: st.id })}
                    >
                      {st.label}
                    </button>
                  {/each}
                </div>
              </div>

              <div>
                <span class="label">Arrowheads</span>
                <div class="grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    class="rounded-lg border px-2 py-1.5 text-[11.5px] font-medium transition
                      {e.arrowStart
                        ? 'border-accent/50 bg-accentsoft text-accent'
                        : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                    aria-pressed={e.arrowStart}
                    onclick={() => commitEdgePatch(e, { arrowStart: !e.arrowStart })}
                  >
                    Start
                  </button>
                  <button
                    type="button"
                    class="rounded-lg border px-2 py-1.5 text-[11.5px] font-medium transition
                      {e.arrowEnd
                        ? 'border-accent/50 bg-accentsoft text-accent'
                        : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                    aria-pressed={e.arrowEnd}
                    onclick={() => commitEdgePatch(e, { arrowEnd: !e.arrowEnd })}
                  >
                    End
                  </button>
                </div>
              </div>

              <p class="text-[11.5px] leading-relaxed text-muted">
                Use the Connector tool (C) to draw another link between blocks. Press Delete to remove this connector.
              </p>
            </div>
          {:else if selectedNodes.length > 1}
            {@const pal = paletteForKind(selectedNodes[0]?.kind ?? "sticky")}
            <div class="flex-1 space-y-5 p-4">
              <div class="flex items-start justify-between gap-2">
                <div>
                  <div class="text-[13px] font-semibold text-ink">{selectedNodes.length} blocks selected</div>
                  <div class="mt-0.5 text-[11px] text-muted">Drag any selected block to move them together</div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button
                    class="icon-btn !h-8 !w-8"
                    title="Duplicate (Ctrl+D)"
                    aria-label="Duplicate selection"
                    onclick={() => void duplicateSelected()}
                  >
                    <Copy size={14} />
                  </button>
                  <button
                    class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad"
                    title="Delete (Del)"
                    aria-label="Delete selection"
                    onclick={() => void deleteSelection()}
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              </div>

              <div>
                <span class="label">Apply color</span>
                <div class="flex flex-wrap gap-2">
                  {#each pal as c (c.value)}
                    <button
                      type="button"
                      class="relative h-8 w-8 rounded-full border border-black/10 transition hover:scale-110"
                      style="background:{c.value}"
                      title={c.label}
                      aria-label={c.label}
                      onclick={() => applyColorToSelection(c.value)}
                    ></button>
                  {/each}
                </div>
              </div>

              <p class="text-[11.5px] leading-relaxed text-muted">
                Select one block or connector to edit its details. Configure frames to move their contained blocks together.
              </p>
            </div>
          {:else}
            <div class="flex-1 space-y-5 p-4">
              <div>
                <div class="text-[13px] font-semibold text-ink">Board settings</div>
                <div class="mt-0.5 text-[11px] text-muted">
                  {liveStats.nodes} {liveStats.nodes === 1 ? "block" : "blocks"} · {liveStats.edges}
                  {liveStats.edges === 1 ? "connector" : "connectors"} · {liveStats.links} linked
                </div>
              </div>

              <div>
                <label class="label" for="wb-board-title">Title</label>
                <input
                  id="wb-board-title"
                  class="input !py-2 !text-[13px]"
                  aria-label="Board title"
                  value={detail.title}
                  oninput={(e) => onBoardTitleInput(e.currentTarget.value)}
                  onblur={onBoardTitleBlur}
                />
              </div>

              <div>
                <label class="label" for="wb-board-desc">Description</label>
                <textarea
                  id="wb-board-desc"
                  class="input min-h-[72px] resize-y !py-2 !text-[12.5px] leading-relaxed"
                  aria-label="Board description"
                  rows="3"
                  placeholder="What is this board for?"
                  value={detail.description}
                  oninput={(e) => onBoardDescriptionInput(e.currentTarget.value)}
                ></textarea>
              </div>

              <div>
                <span class="label">Canvas background</span>
                <div class="grid grid-cols-3 gap-1.5">
                  {#each backgroundOptions as bg (bg.id)}
                    <button
                      type="button"
                      class="min-h-8 rounded-lg border px-2 py-1.5 text-[11.5px] font-medium transition
                        {detail.background === bg.id
                          ? 'border-accent/50 bg-accentsoft text-accent'
                          : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                      aria-pressed={detail.background === bg.id}
                      onclick={() => setBoardBackground(bg.id)}
                    >
                      {bg.label}
                    </button>
                  {/each}
                </div>
              </div>

              <div>
                <span class="label">Board accent</span>
                <div class="flex flex-wrap gap-2">
                  {#each accentChoices as c (c)}
                    <button
                      type="button"
                      class="relative h-8 w-8 rounded-full border transition hover:scale-110
                        {detail.accent.toLowerCase() === c.toLowerCase()
                          ? 'scale-110 border-ink shadow-sm'
                          : 'border-black/10'}"
                      style="background:{c}"
                      title={c}
                      aria-label={`Accent ${c}`}
                      aria-pressed={detail.accent.toLowerCase() === c.toLowerCase()}
                      onclick={() => setBoardAccent(c)}
                    ></button>
                  {/each}
                </div>
              </div>

              <div class="rounded-[10px] border border-line bg-surface2/50 p-3">
                <div class="text-[11px] font-semibold uppercase tracking-[0.12em] text-muted">Shortcuts</div>
                <ul class="mt-2 space-y-1.5 text-[12px] text-ink2">
                  <li class="flex items-center justify-between gap-2"><span>Pan canvas</span><span class="kbd">Space + drag</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Zoom</span><span class="kbd">Ctrl + wheel</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Sticky / Text / Shape / Frame</span><span class="kbd">N T S F</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Flow builder</span><span class="kbd">W</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Connector</span><span class="kbd">C</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Undo / Redo</span><span class="kbd">Ctrl + Z</span></li>
                  <li class="flex items-center justify-between gap-2"><span>Duplicate</span><span class="kbd">Ctrl + D</span></li>
                </ul>
              </div>

              <p class="text-[11.5px] leading-relaxed text-muted">
                Select a block or connector to edit its content, color and link. Double-click any block to write directly on the
                canvas.
              </p>
            </div>
          {/if}
        </aside>
      {/if}
    </div>
  </div>
{/if}

{#if showTemplateGallery}
  <WhiteboardTemplateGallery {templates} onpick={(id) => void onTemplatePick(id)} onclose={() => (showTemplateGallery = false)} />
{/if}

{#if picker}
  <WhiteboardEntityPicker
    mode={picker.mode === "link" ? "single" : "multiple"}
    onpick={onPickerPick}
    onclose={() => (picker = null)}
  />
{/if}
