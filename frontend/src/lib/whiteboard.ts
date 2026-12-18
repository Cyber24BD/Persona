import type {
  Edge,
  EdgeInput,
  Node,
  NodeInput,
} from "../../bindings/persona/internal/modules/whiteboards/models";

export const WB_GRID = 8;

export interface ColorSwatch {
  value: string;
  label: string;
}

export const stickyColors: ColorSwatch[] = [
  { value: "#fff3bf", label: "Sunflower" },
  { value: "#ffe0cc", label: "Peach" },
  { value: "#ffd6e7", label: "Rose" },
  { value: "#e6dcff", label: "Lavender" },
  { value: "#dbeafe", label: "Sky" },
  { value: "#d1fae5", label: "Mint" },
  { value: "#cffafe", label: "Aqua" },
  { value: "#f1f5f9", label: "Cloud" },
];

export const shapeColors: ColorSwatch[] = [
  { value: "#dbeafe", label: "Sky" },
  { value: "#d1fae5", label: "Mint" },
  { value: "#fef3c7", label: "Sand" },
  { value: "#ffe0cc", label: "Peach" },
  { value: "#e6dcff", label: "Lavender" },
  { value: "#ffd6e7", label: "Rose" },
  { value: "#cffafe", label: "Aqua" },
  { value: "#ffffff", label: "White" },
];

export const frameColors: ColorSwatch[] = [
  { value: "#e0e7ff", label: "Indigo" },
  { value: "#dbeafe", label: "Sky" },
  { value: "#dcfce7", label: "Green" },
  { value: "#fef3c7", label: "Amber" },
  { value: "#fee2e2", label: "Red" },
  { value: "#ede9fe", label: "Violet" },
  { value: "#f1f5f9", label: "Slate" },
  { value: "#fce7f3", label: "Pink" },
];

export const textColors: ColorSwatch[] = [
  { value: "#1f2937", label: "Ink" },
  { value: "#4f46e5", label: "Indigo" },
  { value: "#157f52", label: "Green" },
  { value: "#b45309", label: "Amber" },
  { value: "#b83a6b", label: "Rose" },
  { value: "#6d3fc0", label: "Violet" },
  { value: "#0f7a7a", label: "Teal" },
  { value: "#64748b", label: "Slate" },
];

export const connectorColors: ColorSwatch[] = [
  { value: "#64748b", label: "Slate" },
  { value: "#4f46e5", label: "Indigo" },
  { value: "#157f52", label: "Green" },
  { value: "#b45309", label: "Amber" },
  { value: "#b83a6b", label: "Rose" },
  { value: "#6d3fc0", label: "Violet" },
  { value: "#0f7a7a", label: "Teal" },
  { value: "#1f2937", label: "Ink" },
];

export const accentColors: ColorSwatch[] = [
  { value: "#4f46e5", label: "Indigo" },
  { value: "#2856b8", label: "Blue" },
  { value: "#157f52", label: "Green" },
  { value: "#0f7a7a", label: "Teal" },
  { value: "#b45309", label: "Amber" },
  { value: "#b83a6b", label: "Rose" },
  { value: "#6d3fc0", label: "Violet" },
  { value: "#64748b", label: "Slate" },
];

export const nodeShapes: { value: string; label: string }[] = [
  { value: "round", label: "Rounded" },
  { value: "rect", label: "Rectangle" },
  { value: "pill", label: "Pill" },
  { value: "ellipse", label: "Ellipse" },
  { value: "diamond", label: "Diamond" },
  { value: "hexagon", label: "Hexagon" },
];

export function paletteForKind(kind: string): ColorSwatch[] {
  switch (kind) {
    case "frame":
      return frameColors;
    case "shape":
      return shapeColors;
    case "text":
      return textColors;
    case "card":
      return shapeColors;
    default:
      return stickyColors;
  }
}

export function defaultNodeColor(kind: string): string {
  switch (kind) {
    case "sticky":
      return "#fff3bf";
    case "text":
      return "#1f2937";
    case "shape":
      return "#dbeafe";
    case "frame":
      return "#e0e7ff";
    case "card":
      return "#ffffff";
    default:
      return "#ffffff";
  }
}

export function defaultNodeSize(kind: string): { w: number; h: number } {
  switch (kind) {
    case "sticky":
      return { w: 220, h: 180 };
    case "text":
      return { w: 280, h: 90 };
    case "shape":
      return { w: 220, h: 140 };
    case "frame":
      return { w: 720, h: 480 };
    case "card":
      return { w: 300, h: 130 };
    default:
      return { w: 220, h: 160 };
  }
}

export function nodeKindLabel(kind: string): string {
  switch (kind) {
    case "sticky":
      return "Sticky note";
    case "text":
      return "Text";
    case "shape":
      return "Shape";
    case "frame":
      return "Frame";
    case "card":
      return "Persona card";
    default:
      return "Node";
  }
}

export interface ModuleMeta {
  label: string;
  color: string;
  soft: string;
}

export const moduleMeta: Record<string, ModuleMeta> = {
  projects: { label: "Project", color: "#4f46e5", soft: "#eceafb" },
  todos: { label: "Task", color: "#2856b8", soft: "#e6ecfa" },
  habits: { label: "Habit", color: "#157f52", soft: "#e3f3ea" },
  skills: { label: "Skill", color: "#6d3fc0", soft: "#efe8fb" },
  notes: { label: "Note", color: "#b83a6b", soft: "#fbe7ef" },
  schedule: { label: "Event", color: "#0f7a7a", soft: "#e0f3f3" },
  business: { label: "Client", color: "#a35f05", soft: "#fbf0dc" },
  business_client: { label: "Client", color: "#a35f05", soft: "#fbf0dc" },
  business_deal: { label: "Deal", color: "#a35f05", soft: "#fbf0dc" },
  business_invoice: { label: "Invoice", color: "#a35f05", soft: "#fbf0dc" },
  business_product: { label: "Product", color: "#a35f05", soft: "#fbf0dc" },
};

export function moduleInfo(module: string): ModuleMeta {
  return moduleMeta[module] ?? { label: "Record", color: "#64748b", soft: "#f1f5f9" };
}

export function moduleDisplayName(module: string): string {
  switch (module) {
    case "projects":
      return "Projects";
    case "todos":
      return "Tasks";
    case "habits":
      return "Habits";
    case "skills":
      return "Skills";
    case "notes":
      return "Notes";
    case "schedule":
      return "Schedule";
    default:
      return "Business";
  }
}

export function clampZoom(z: number): number {
  if (!Number.isFinite(z)) return 1;
  return Math.min(4, Math.max(0.1, z));
}

export function snapValue(v: number, grid = WB_GRID): number {
  return Math.round(v / grid) * grid;
}

export function toNodeInput(n: Node): NodeInput {
  return {
    id: n.id,
    boardId: n.boardId,
    kind: n.kind,
    shape: n.shape,
    x: n.x,
    y: n.y,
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
}

export function toEdgeInput(e: Edge): EdgeInput {
  return {
    id: e.id,
    boardId: e.boardId,
    fromNodeId: e.fromNodeId,
    toNodeId: e.toNodeId,
    label: e.label,
    color: e.color,
    style: e.style,
    arrowStart: e.arrowStart,
    arrowEnd: e.arrowEnd,
  };
}

export function cloneNode(n: Node): Node {
  return { ...n };
}

export function cloneEdge(e: Edge): Edge {
  return { ...e };
}

export function newStickyInput(
  boardId: number,
  x: number,
  y: number,
  color = "#fff3bf",
  text = "",
): NodeInput {
  const { w, h } = defaultNodeSize("sticky");
  return {
    id: 0,
    boardId,
    kind: "sticky",
    shape: "",
    x: Math.round(x),
    y: Math.round(y),
    w,
    h,
    color,
    title: text,
    body: "",
    linkedModule: "",
    linkedId: 0,
    linkedLabel: "",
    linkedSubtitle: "",
    z: 1,
  };
}

export interface RectLike {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface EdgeGeometry {
  d: string;
  labelX: number;
  labelY: number;
  startX: number;
  startY: number;
  endX: number;
  endY: number;
  startAngle: number;
  endAngle: number;
}

function anchorOnRect(rect: RectLike, towardX: number, towardY: number): { x: number; y: number } {
  const cx = rect.x + rect.w / 2;
  const cy = rect.y + rect.h / 2;
  const dx = towardX - cx;
  const dy = towardY - cy;
  if (dx === 0 && dy === 0) {
    return { x: cx + rect.w / 2, y: cy };
  }
  const hw = Math.max(1, rect.w / 2);
  const hh = Math.max(1, rect.h / 2);
  const sx = dx === 0 ? Infinity : hw / Math.abs(dx);
  const sy = dy === 0 ? Infinity : hh / Math.abs(dy);
  const s = Math.min(sx, sy);
  return { x: cx + dx * s, y: cy + dy * s };
}

export function edgeGeometry(from: RectLike, to: RectLike): EdgeGeometry {
  const fc = { x: from.x + from.w / 2, y: from.y + from.h / 2 };
  const tc = { x: to.x + to.w / 2, y: to.y + to.h / 2 };
  const p0 = anchorOnRect(from, tc.x, tc.y);
  const p3 = anchorOnRect(to, fc.x, fc.y);
  const dx = p3.x - p0.x;
  const dy = p3.y - p0.y;
  let c1x: number;
  let c1y: number;
  let c2x: number;
  let c2y: number;
  if (Math.abs(dx) >= Math.abs(dy)) {
    c1x = p0.x + dx * 0.5;
    c1y = p0.y;
    c2x = p3.x - dx * 0.5;
    c2y = p3.y;
  } else {
    c1x = p0.x;
    c1y = p0.y + dy * 0.5;
    c2x = p3.x;
    c2y = p3.y - dy * 0.5;
  }
  const d = `M ${p0.x} ${p0.y} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${p3.x} ${p3.y}`;
  const labelX = 0.125 * p0.x + 0.375 * c1x + 0.375 * c2x + 0.125 * p3.x;
  const labelY = 0.125 * p0.y + 0.375 * c1y + 0.375 * c2y + 0.125 * p3.y;
  const startAngle = (Math.atan2(p0.y - c1y, p0.x - c1x) * 180) / Math.PI;
  const endAngle = (Math.atan2(p3.y - c2y, p3.x - c2x) * 180) / Math.PI;
  return { d, labelX, labelY, startX: p0.x, startY: p0.y, endX: p3.x, endY: p3.y, startAngle, endAngle };
}

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "Never";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const diff = Date.now() - d.getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return "Just now";
  if (mins < 60) return `${mins}m ago`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h ago`;
  const days = Math.floor(hrs / 24);
  if (days < 7) return `${days}d ago`;
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function shortDescription(text: string, max = 110): string {
  const clean = text.trim();
  if (clean.length <= max) return clean;
  return `${clean.slice(0, max - 1).trimEnd()}…`;
}

export interface PickedEntity {
  module: string;
  id: number;
  label: string;
  subtitle: string;
}

export function entityKey(e: { module: string; id: number }): string {
  return `${e.module}:${e.id}`;
}

// withAlpha converts a 3- or 6-digit hex color plus alpha (0..1) into rgba().
export function withAlpha(hex: string, alpha: number): string {
  let h = hex.trim();
  if (!h.startsWith("#")) return h;
  h = h.slice(1);
  if (h.length === 3) {
    h = h
      .split("")
      .map((c) => c + c)
      .join("");
  }
  if (h.length !== 6) return hex;
  const r = parseInt(h.slice(0, 2), 16);
  const g = parseInt(h.slice(2, 4), 16);
  const b = parseInt(h.slice(4, 6), 16);
  if ([r, g, b].some((v) => Number.isNaN(v))) return hex;
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

// arrowHead returns polygon points for an arrowhead whose tip sits at x,y and
// points in the direction of angleDeg.
export function arrowHead(x: number, y: number, angleDeg: number, size = 10): string {
  const a = (angleDeg * Math.PI) / 180;
  const bx = x - Math.cos(a) * size;
  const by = y - Math.sin(a) * size;
  const spread = 0.48;
  const lx = bx + Math.cos(a + spread) * size * 0.55;
  const ly = by + Math.sin(a + spread) * size * 0.55;
  const rx = bx - Math.cos(a + spread) * size * 0.55;
  const ry = by - Math.sin(a + spread) * size * 0.55;
  return `${x},${y} ${lx},${ly} ${rx},${ry}`;
}

export interface TemplateMeta {
  id: string;
  icon: string;
}

export const templateIcons: Record<string, string> = {
  blank: "plus",
  mindmap: "waypoints",
  "business-model": "briefcase",
  "project-roadmap": "folder-kanban",
  "skill-roadmap": "graduation-cap",
  retrospective: "history",
  swot: "grid-2x2",
  "weekly-plan": "calendar-days",
  "strategy-page": "target",
};
