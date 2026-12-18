import type { Edge, Node, NodeMove } from "../../bindings/persona/internal/modules/whiteboards/models";
import { snapValue } from "./whiteboard";

export type FlowDirection = "TB" | "LR";

export interface FlowPreset {
  id: string;
  label: string;
  hint: string;
  shape: string;
  color: string;
  w: number;
  h: number;
}

export const flowPresets: FlowPreset[] = [
  {
    id: "topic",
    label: "Project / Topic",
    hint: "Root topic for a project tree",
    shape: "round",
    color: "#ede9fe",
    w: 248,
    h: 92,
  },
  {
    id: "process",
    label: "Process",
    hint: "A normal step in the flow",
    shape: "process",
    color: "#dbeafe",
    w: 240,
    h: 92,
  },
  {
    id: "decision",
    label: "Decision",
    hint: "Branch into YES and NO paths",
    shape: "diamond",
    color: "#fef3c7",
    w: 260,
    h: 156,
  },
  {
    id: "terminator",
    label: "Start / End",
    hint: "Entry or exit point",
    shape: "terminator",
    color: "#d1fae5",
    w: 200,
    h: 68,
  },
  {
    id: "io",
    label: "Input / Output",
    hint: "Data, result or handoff",
    shape: "parallelogram",
    color: "#cffafe",
    w: 240,
    h: 88,
  },
  {
    id: "document",
    label: "Document",
    hint: "Output, report or record",
    shape: "document",
    color: "#e6dcff",
    w: 240,
    h: 100,
  },
  {
    id: "database",
    label: "Database",
    hint: "Stored data or system",
    shape: "cylinder",
    color: "#ccfbf1",
    w: 220,
    h: 100,
  },
  {
    id: "note",
    label: "Note",
    hint: "Annotation or reminder",
    shape: "note",
    color: "#fff3bf",
    w: 240,
    h: 130,
  },
];

export function flowPreset(id: string): FlowPreset {
  return flowPresets.find((p) => p.id === id) ?? flowPresets.find((p) => p.id === "process") ?? flowPresets[1];
}

export function isFlowCapable(n: Node): boolean {
  return n.kind !== "frame" && n.kind !== "chart" && n.kind !== "embed";
}

export function isDecisionNode(n: Node): boolean {
  return n.kind === "shape" && n.shape === "diamond";
}

export function normalizeBranchLabel(label: string | null | undefined): string {
  return (label ?? "").trim().toUpperCase();
}

export function branchEdgeColor(label?: string): string {
  const normalized = normalizeBranchLabel(label);
  if (normalized === "YES" || normalized === "TRUE") return "#157f52";
  if (normalized === "NO" || normalized === "FALSE") return "#b83a6b";
  return "#64748b";
}

export function hasBranchLabel(edges: Edge[], nodeId: number, label: string): boolean {
  const target = normalizeBranchLabel(label);
  return edges.some((e) => e.fromNodeId === nodeId && normalizeBranchLabel(e.label) === target);
}

function rectsOverlap(
  a: { x: number; y: number; w: number; h: number },
  b: { x: number; y: number; w: number; h: number },
  pad = 18,
): boolean {
  return (
    a.x < b.x + b.w + pad &&
    a.x + a.w + pad > b.x &&
    a.y < b.y + b.h + pad &&
    a.y + a.h + pad > b.y
  );
}

// findFreeSpot searches outward from a preferred top-left position until the
// new rectangle no longer overlaps any existing block.
export function findFreeSpot(
  nodes: Node[],
  w: number,
  h: number,
  targetX: number,
  targetY: number,
): { x: number; y: number } {
  const stepX = w + 48;
  const stepY = h + 48;
  const baseX = snapValue(targetX);
  const baseY = snapValue(targetY);
  const offsets: [number, number][] = [[0, 0]];
  for (let ring = 1; ring <= 12; ring++) {
    offsets.push([ring, 0], [-ring, 0]);
    for (let dy = 1; dy <= ring; dy++) {
      for (let dx = -ring; dx <= ring; dx++) {
        if (Math.max(Math.abs(dx), Math.abs(dy)) === ring) offsets.push([dx, dy]);
      }
    }
    for (let dy = -1; dy >= -ring; dy--) {
      for (let dx = -ring; dx <= ring; dx++) {
        if (Math.max(Math.abs(dx), Math.abs(dy)) === ring) offsets.push([dx, dy]);
      }
    }
  }
  for (const [dx, dy] of offsets) {
    const x = snapValue(baseX + dx * stepX);
    const y = snapValue(baseY + dy * stepY);
    if (!nodes.some((n) => rectsOverlap({ x, y, w, h }, n))) return { x, y };
  }
  return { x: baseX, y: baseY };
}

function childSlot(count: number): number {
  if (count <= 0) return 0;
  return count % 2 === 1 ? (count + 1) / 2 : -count / 2;
}

// placeFlowChild picks a non-overlapping spot for a new block connected from
// parent. Decision branches go to opposite sides; other children fan out.
export function placeFlowChild(
  nodes: Node[],
  edges: Edge[],
  parent: Node,
  size: { w: number; h: number },
  opts: { label?: string; direction?: FlowDirection } = {},
): { x: number; y: number } {
  const direction = opts.direction ?? "TB";
  const label = normalizeBranchLabel(opts.label);
  const decision = isDecisionNode(parent);
  const outgoing = edges.filter((e) => e.fromNodeId === parent.id);
  const pcx = parent.x + parent.w / 2;
  const pcy = parent.y + parent.h / 2;
  let targetX = 0;
  let targetY = 0;

  if (direction === "LR") {
    targetX = parent.x + parent.w + 104;
    let centerY = pcy + childSlot(outgoing.length) * (size.h + 44);
    if (decision && (label === "YES" || label === "NO")) {
      const offset = parent.h / 2 + size.h / 2 + 44;
      centerY = pcy + (label === "NO" ? offset : -offset);
    }
    targetY = centerY - size.h / 2;
  } else {
    targetY = parent.y + parent.h + 104;
    let centerX = pcx + childSlot(outgoing.length) * (size.w + 44);
    if (decision && (label === "YES" || label === "NO")) {
      const offset = parent.w / 2 + size.w / 2 + 72;
      centerX = pcx + (label === "NO" ? offset : -offset);
    }
    targetX = centerX - size.w / 2;
  }

  return findFreeSpot(nodes, size.w, size.h, targetX, targetY);
}

export interface FlowLayoutOptions {
  direction?: FlowDirection;
  selectedIds?: number[];
  gap?: number;
  levelGap?: number;
}

interface LayoutTreeNode {
  id: number;
  node: Node;
  depth: number;
  children: LayoutTreeNode[];
  // During layout y stores depth for TB and x stores depth for LR.
  x: number;
  y: number;
}

function normalizeLayoutResult(result: NodeMove[], originals: Node[]): NodeMove[] {
  if (!result.length) return [];
  const oldMinX = Math.min(...originals.map((n) => n.x));
  const oldMinY = Math.min(...originals.map((n) => n.y));
  const newMinX = Math.min(...result.map((n) => n.x));
  const newMinY = Math.min(...result.map((n) => n.y));
  const dx = snapValue(oldMinX - newMinX);
  const dy = snapValue(oldMinY - newMinY);
  return result.map((move) => ({
    ...move,
    x: snapValue(move.x + dx),
    y: snapValue(move.y + dy),
  }));
}

// layoutFlowGraph computes a tidy hierarchical layout for the connected flow
// graph. If selectedIds is provided only that connected component is arranged;
// otherwise every connected flow block on the board is included.
export function layoutFlowGraph(nodes: Node[], edges: Edge[], opts: FlowLayoutOptions = {}): NodeMove[] {
  const direction = opts.direction ?? "TB";
  const gap = opts.gap ?? 48;
  const levelGap = opts.levelGap ?? 92;
  const candidates = nodes.filter(isFlowCapable);
  if (!candidates.length) return [];

  const byId = new Map(candidates.map((n) => [n.id, n]));
  const usableEdges = edges.filter(
    (e) => e.fromNodeId !== e.toNodeId && byId.has(e.fromNodeId) && byId.has(e.toNodeId),
  );
  const undirected = new Map<number, Set<number>>();
  for (const n of candidates) undirected.set(n.id, new Set());
  for (const e of usableEdges) {
    undirected.get(e.fromNodeId)?.add(e.toNodeId);
    undirected.get(e.toNodeId)?.add(e.fromNodeId);
  }

  let targetIds: Set<number>;
  const selected = (opts.selectedIds ?? []).filter((id) => byId.has(id));
  if (selected.length) {
    targetIds = new Set<number>();
    const queue = [...selected];
    while (queue.length) {
      const id = queue.shift()!;
      if (targetIds.has(id)) continue;
      targetIds.add(id);
      for (const next of undirected.get(id) ?? []) {
        if (!targetIds.has(next)) queue.push(next);
      }
    }
  } else {
    const connected = candidates.filter((n) => (undirected.get(n.id)?.size ?? 0) > 0);
    targetIds = new Set((connected.length ? connected : candidates).map((n) => n.id));
  }

  const targetNodes = candidates.filter((n) => targetIds.has(n.id));
  if (!targetNodes.length) return [];
  const targetSet = new Set(targetNodes.map((n) => n.id));

  const childMap = new Map<number, number[]>();
  const inCount = new Map<number, number>();
  for (const n of targetNodes) {
    childMap.set(n.id, []);
    inCount.set(n.id, 0);
  }
  for (const e of usableEdges) {
    if (!targetSet.has(e.fromNodeId) || !targetSet.has(e.toNodeId)) continue;
    const list = childMap.get(e.fromNodeId);
    if (!list || list.includes(e.toNodeId)) continue;
    list.push(e.toNodeId);
    inCount.set(e.toNodeId, (inCount.get(e.toNodeId) ?? 0) + 1);
  }

  const orderKey = (a: Node, b: Node) =>
    direction === "LR"
      ? a.x - b.x || a.y - b.y || a.id - b.id
      : a.y - b.y || a.x - b.x || a.id - b.id;
  for (const list of childMap.values()) {
    list.sort((a, b) => orderKey(byId.get(a)!, byId.get(b)!));
  }
  const sorted = [...targetNodes].sort(orderKey);

  const covered = new Set<number>();
  const cover = (start: number) => {
    const stack = [start];
    while (stack.length) {
      const id = stack.pop()!;
      if (covered.has(id)) continue;
      covered.add(id);
      for (const child of childMap.get(id) ?? []) {
        if (targetSet.has(child)) stack.push(child);
      }
    }
  };

  const rootIds: number[] = [];
  for (const n of sorted) {
    if ((inCount.get(n.id) ?? 0) === 0 && !covered.has(n.id)) {
      rootIds.push(n.id);
      cover(n.id);
    }
  }
  for (const n of sorted) {
    if (!covered.has(n.id)) {
      rootIds.push(n.id);
      cover(n.id);
    }
  }

  const built = new Set<number>();
  const build = (id: number, depth: number, path: Set<number>): LayoutTreeNode | null => {
    if (path.has(id) || built.has(id)) return null;
    const node = byId.get(id);
    if (!node) return null;
    built.add(id);
    path.add(id);
    const children: LayoutTreeNode[] = [];
    for (const childId of childMap.get(id) ?? []) {
      const child = build(childId, depth + 1, path);
      if (child) children.push(child);
    }
    path.delete(id);
    return { id, node, depth, children, x: 0, y: 0 };
  };

  const roots: LayoutTreeNode[] = [];
  for (const rootId of rootIds) {
    const tree = build(rootId, 0, new Set());
    if (tree) roots.push(tree);
  }
  for (const n of sorted) {
    if (built.has(n.id)) continue;
    const tree = build(n.id, 0, new Set());
    if (tree) roots.push(tree);
  }
  if (!roots.length) return [];

  const all: LayoutTreeNode[] = [];
  const collect = (tree: LayoutTreeNode) => {
    all.push(tree);
    tree.children.forEach(collect);
  };
  roots.forEach(collect);

  if (direction === "TB") {
    const levelHeights: number[] = [];
    const subW = new Map<LayoutTreeNode, number>();
    const measure = (tree: LayoutTreeNode): number => {
      const spans = tree.children.map(measure);
      const childSpan = spans.reduce((sum, value) => sum + value, 0) + gap * Math.max(0, spans.length - 1);
      const width = Math.max(tree.node.w, childSpan);
      subW.set(tree, width);
      return width;
    };
    const place = (tree: LayoutTreeNode, left: number) => {
      const ownW = subW.get(tree)!;
      const childSpan =
        tree.children.reduce((sum, child) => sum + (subW.get(child) ?? child.node.w), 0) +
        gap * Math.max(0, tree.children.length - 1);
      tree.x = left + (ownW - tree.node.w) / 2;
      tree.y = tree.depth;
      levelHeights[tree.depth] = Math.max(levelHeights[tree.depth] ?? 0, tree.node.h);
      let cursor = left + (ownW - childSpan) / 2;
      for (const child of tree.children) {
        place(child, cursor);
        cursor += (subW.get(child) ?? child.node.w) + gap;
      }
    };
    let cursor = 0;
    for (const root of roots) {
      const width = measure(root);
      place(root, cursor);
      cursor += width + gap * 2;
    }
    const levelY: number[] = [];
    let y = 0;
    for (let depth = 0; depth < levelHeights.length; depth++) {
      levelY[depth] = y;
      y += (levelHeights[depth] ?? 0) + levelGap;
    }
    const result: NodeMove[] = all.map((tree) => ({
      id: tree.id,
      x: tree.x,
      y: levelY[tree.y] + ((levelHeights[tree.y] ?? tree.node.h) - tree.node.h) / 2,
      w: tree.node.w,
      h: tree.node.h,
    }));
    return normalizeLayoutResult(result, targetNodes);
  }

  const levelWidths: number[] = [];
  const subH = new Map<LayoutTreeNode, number>();
  const measure = (tree: LayoutTreeNode): number => {
    const spans = tree.children.map(measure);
    const childSpan = spans.reduce((sum, value) => sum + value, 0) + gap * Math.max(0, spans.length - 1);
    const height = Math.max(tree.node.h, childSpan);
    subH.set(tree, height);
    return height;
  };
  const place = (tree: LayoutTreeNode, top: number) => {
    const ownH = subH.get(tree)!;
    const childSpan =
      tree.children.reduce((sum, child) => sum + (subH.get(child) ?? child.node.h), 0) +
      gap * Math.max(0, tree.children.length - 1);
    tree.y = top + (ownH - tree.node.h) / 2;
    tree.x = tree.depth;
    levelWidths[tree.depth] = Math.max(levelWidths[tree.depth] ?? 0, tree.node.w);
    let cursor = top + (ownH - childSpan) / 2;
    for (const child of tree.children) {
      place(child, cursor);
      cursor += (subH.get(child) ?? child.node.h) + gap;
    }
  };
  let cursor = 0;
  for (const root of roots) {
    const height = measure(root);
    place(root, cursor);
    cursor += height + gap * 2;
  }
  const levelX: number[] = [];
  let x = 0;
  for (let depth = 0; depth < levelWidths.length; depth++) {
    levelX[depth] = x;
    x += (levelWidths[depth] ?? 0) + levelGap;
  }
  const result: NodeMove[] = all.map((tree) => ({
    id: tree.id,
    x: levelX[tree.x] + ((levelWidths[tree.x] ?? tree.node.w) - tree.node.w) / 2,
    y: tree.y,
    w: tree.node.w,
    h: tree.node.h,
  }));
  return normalizeLayoutResult(result, targetNodes);
}
