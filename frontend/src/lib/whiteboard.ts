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

export const chartColors: ColorSwatch[] = [
  { value: "#4f46e5", label: "Indigo" },
  { value: "#2856b8", label: "Blue" },
  { value: "#0f7a7a", label: "Teal" },
  { value: "#157f52", label: "Green" },
  { value: "#b45309", label: "Amber" },
  { value: "#b83a6b", label: "Rose" },
  { value: "#6d3fc0", label: "Violet" },
  { value: "#334155", label: "Slate" },
];

export interface ShapeDef {
  value: string;
  label: string;
}

export const nodeShapeGroups: { label: string; shapes: ShapeDef[] }[] = [
  {
    label: "Basic",
    shapes: [
      { value: "round", label: "Rounded" },
      { value: "rect", label: "Square" },
      { value: "pill", label: "Pill" },
      { value: "ellipse", label: "Ellipse" },
      { value: "circle", label: "Circle" },
      { value: "hexagon", label: "Hexagon" },
      { value: "triangle", label: "Triangle" },
      { value: "star5", label: "Star" },
    ],
  },
  {
    label: "Flowchart",
    shapes: [
      { value: "terminator", label: "Terminator" },
      { value: "process", label: "Process" },
      { value: "diamond", label: "Decision" },
      { value: "parallelogram", label: "Input / output" },
      { value: "trapezoid", label: "Manual step" },
      { value: "document", label: "Document" },
      { value: "cylinder", label: "Database" },
      { value: "delay", label: "Delay" },
      { value: "cloud", label: "Cloud" },
      { value: "note", label: "Note" },
      { value: "callout", label: "Callout" },
    ],
  },
  {
    label: "Arrows & symbols",
    shapes: [
      { value: "arrow_right", label: "Arrow right" },
      { value: "arrow_left", label: "Arrow left" },
      { value: "arrow_up", label: "Arrow up" },
      { value: "arrow_down", label: "Arrow down" },
      { value: "arrow_double", label: "Double arrow" },
      { value: "chevron_right", label: "Chevron right" },
      { value: "chevron_left", label: "Chevron left" },
      { value: "chevron_up", label: "Chevron up" },
      { value: "chevron_down", label: "Chevron down" },
      { value: "shield", label: "Shield" },
      { value: "heart", label: "Heart" },
      { value: "burst", label: "Burst" },
      { value: "lightning", label: "Lightning" },
    ],
  },
];

export const nodeShapes: ShapeDef[] = nodeShapeGroups.flatMap((g) => g.shapes);

export const chartTypes: ShapeDef[] = [
  { value: "bar", label: "Column chart" },
  { value: "hbar", label: "Bar chart" },
  { value: "line", label: "Line chart" },
  { value: "area", label: "Area chart" },
  { value: "pie", label: "Pie chart" },
  { value: "donut", label: "Donut chart" },
  { value: "progress", label: "Progress bars" },
  { value: "funnel", label: "Funnel chart" },
];

export const embedTypes: ShapeDef[] = [
  { value: "image", label: "Image" },
  { value: "iframe", label: "Website / iframe" },
];

export function chartTypeLabel(value: string): string {
  return chartTypes.find((t) => t.value === value)?.label ?? "Chart";
}

export function embedTypeLabel(value: string): string {
  return embedTypes.find((t) => t.value === value)?.label ?? "Embed";
}

export function paletteForKind(kind: string): ColorSwatch[] {
  switch (kind) {
    case "frame":
      return frameColors;
    case "shape":
      return shapeColors;
    case "chart":
      return chartColors;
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
    case "chart":
      return "#4f46e5";
    case "card":
    case "embed":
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
    case "chart":
      return { w: 380, h: 264 };
    case "embed":
      return { w: 420, h: 280 };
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
    case "chart":
      return "Chart";
    case "embed":
      return "Image / embed";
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

export type ShapeGeometry =
  | { kind: "rect"; rx: number }
  | { kind: "ellipse" }
  | { kind: "polygon"; points: string }
  | { kind: "path"; d: string; detail?: string };

function starPolygon(points: number, innerRatio: number, outer = 48, inner = innerRatio): string {
  const list: string[] = [];
  for (let i = 0; i < points * 2; i++) {
    const r = i % 2 === 0 ? outer : outer * inner;
    const a = -Math.PI / 2 + (Math.PI * i) / points;
    list.push(`${(50 + Math.cos(a) * r).toFixed(1)},${(50 + Math.sin(a) * r).toFixed(1)}`);
  }
  return list.join(" ");
}

// shapeGeometry returns a normalized 0..100 geometry description used by both
// the canvas and the library preview so shapes render consistently everywhere.
export function shapeGeometry(shape: string): ShapeGeometry {
  switch (shape) {
    case "rect":
    case "process":
      return { kind: "rect", rx: 2 };
    case "round":
      return { kind: "rect", rx: 12 };
    case "pill":
    case "terminator":
      return { kind: "rect", rx: 50 };
    case "ellipse":
    case "circle":
      return { kind: "ellipse" };
    case "diamond":
      return { kind: "polygon", points: "50,2 98,50 50,98 2,50" };
    case "hexagon":
      return { kind: "polygon", points: "24,2 76,2 98,50 76,98 24,98 2,50" };
    case "triangle":
      return { kind: "polygon", points: "50,3 98,97 2,97" };
    case "parallelogram":
      return { kind: "polygon", points: "22,4 98,4 78,96 2,96" };
    case "trapezoid":
      return { kind: "polygon", points: "20,6 80,6 98,94 2,94" };
    case "arrow_right":
      return { kind: "polygon", points: "2,34 58,34 58,8 98,50 58,92 58,66 2,66" };
    case "arrow_left":
      return { kind: "polygon", points: "98,34 42,34 42,8 2,50 42,92 42,66 98,66" };
    case "arrow_up":
      return { kind: "polygon", points: "50,2 92,40 68,40 68,98 32,98 32,40 8,40" };
    case "arrow_down":
      return { kind: "polygon", points: "32,2 68,2 68,60 92,60 50,98 8,60 32,60" };
    case "arrow_double":
      return { kind: "polygon", points: "2,50 28,18 28,36 72,36 72,18 98,50 72,82 72,64 28,64 28,82" };
    case "chevron_right":
      return { kind: "polygon", points: "6,8 42,8 94,50 42,92 6,92 58,50" };
    case "chevron_left":
      return { kind: "polygon", points: "94,8 58,8 6,50 58,92 94,92 42,50" };
    case "chevron_up":
      return { kind: "polygon", points: "8,90 50,44 92,90 92,66 50,10 8,66" };
    case "chevron_down":
      return { kind: "polygon", points: "8,10 50,56 92,10 92,34 50,90 8,34" };
    case "star5":
      return { kind: "polygon", points: starPolygon(5, 0.45) };
    case "burst":
      return { kind: "polygon", points: starPolygon(12, 0.74) };
    case "lightning":
      return { kind: "polygon", points: "58,2 18,56 46,56 38,98 86,42 56,42" };
    case "shield":
      return { kind: "path", d: "M50 2 L94 14 V50 C94 76 76 93 50 98 C24 93 6 76 6 50 V14 Z" };
    case "heart":
      return {
        kind: "path",
        d: "M50 92 C20 72 4 52 4 32 C4 16 16 6 30 6 C40 6 47 12 50 20 C53 12 60 6 70 6 C84 6 96 16 96 32 C96 52 80 72 50 92 Z",
      };
    case "document":
      return {
        kind: "path",
        d: "M2 1 H98 V84 C82 98 64 70 50 84 C34 98 18 70 2 84 Z",
      };
    case "cylinder":
      return {
        kind: "path",
        d: "M2 18 C2 6 98 6 98 18 V82 C98 94 2 94 2 82 Z",
        detail: "M2 18 C2 30 98 30 98 18",
      };
    case "cloud":
      return {
        kind: "path",
        d: "M26 80 C12 80 4 68 10 54 C6 38 20 28 35 32 C43 12 70 11 80 28 C93 24 101 37 97 51 C103 65 91 80 76 80 Z",
      };
    case "callout":
      return {
        kind: "path",
        d: "M8 4 H92 C96 4 99 7 99 11 V66 C99 70 96 73 92 73 H52 L30 96 V73 H8 C4 73 1 70 1 66 V11 C1 7 4 4 8 4 Z",
      };
    case "note":
      return {
        kind: "path",
        d: "M4 4 H72 L96 28 V96 H4 Z",
        detail: "M72 4 V28 H96",
      };
    case "delay":
      return {
        kind: "path",
        d: "M2 2 H62 C88 2 98 24 98 50 C98 76 88 98 62 98 H2 Z",
      };
    default:
      return { kind: "rect", rx: 12 };
  }
}

// shapeContentInset keeps labels inside the solid area of irregular shapes.
export function shapeContentInset(shape: string): { l: number; t: number; r: number; b: number } {
  switch (shape) {
    case "diamond":
      return { l: 17, t: 17, r: 17, b: 17 };
    case "hexagon":
      return { l: 12, t: 8, r: 12, b: 8 };
    case "triangle":
      return { l: 22, t: 30, r: 22, b: 8 };
    case "parallelogram":
      return { l: 19, t: 12, r: 19, b: 12 };
    case "trapezoid":
      return { l: 18, t: 14, r: 18, b: 14 };
    case "arrow_right":
      return { l: 6, t: 19, r: 39, b: 19 };
    case "arrow_left":
      return { l: 39, t: 19, r: 6, b: 19 };
    case "arrow_up":
      return { l: 22, t: 46, r: 22, b: 6 };
    case "arrow_down":
      return { l: 22, t: 6, r: 22, b: 46 };
    case "arrow_double":
      return { l: 23, t: 19, r: 23, b: 19 };
    case "chevron_right":
      return { l: 10, t: 18, r: 27, b: 18 };
    case "chevron_left":
      return { l: 27, t: 18, r: 10, b: 18 };
    case "chevron_up":
      return { l: 24, t: 32, r: 24, b: 8 };
    case "chevron_down":
      return { l: 24, t: 8, r: 24, b: 32 };
    case "cloud":
      return { l: 18, t: 20, r: 18, b: 22 };
    case "callout":
      return { l: 8, t: 10, r: 8, b: 28 };
    case "note":
      return { l: 10, t: 12, r: 16, b: 12 };
    case "cylinder":
      return { l: 12, t: 22, r: 12, b: 12 };
    case "document":
      return { l: 10, t: 10, r: 10, b: 22 };
    case "delay":
      return { l: 8, t: 14, r: 16, b: 14 };
    case "pill":
    case "terminator":
      return { l: 8, t: 12, r: 8, b: 12 };
    case "ellipse":
    case "circle":
      return { l: 14, t: 16, r: 14, b: 16 };
    case "star5":
      return { l: 24, t: 26, r: 24, b: 26 };
    case "burst":
      return { l: 20, t: 22, r: 20, b: 22 };
    case "shield":
    case "heart":
      return { l: 18, t: 20, r: 18, b: 24 };
    case "lightning":
      return { l: 26, t: 22, r: 26, b: 22 };
    default:
      return { l: 8, t: 10, r: 8, b: 10 };
  }
}

export function shapeContentStyle(shape: string): string {
  const i = shapeContentInset(shape);
  return `left:${i.l}%;top:${i.t}%;right:${i.r}%;bottom:${i.b}%;`;
}

export interface ChartDatum {
  label: string;
  value: number;
  color?: string;
}

// parseChartData reads chart values from simple lines such as "Q1 | 42" or
// "Label: 42" with an optional third hex color column.
export function parseChartData(body: string): ChartDatum[] {
  const out: ChartDatum[] = [];
  const lines = (body ?? "").split(/\r?\n/);
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    let parts: string[];
    if (line.includes("|")) parts = line.split("|");
    else if (line.includes("\t")) parts = line.split("\t");
    else if (line.includes(":")) parts = line.split(":");
    else parts = [line];
    let label = "";
    let valueRaw = "";
    let color = "";
    if (parts.length >= 2) {
      label = parts[0].trim();
      valueRaw = parts[1].trim();
      color = (parts[2] ?? "").trim();
    } else {
      valueRaw = line;
      label = `Item ${out.length + 1}`;
    }
    let scan = valueRaw.trim();
    if (/^\-?\d{1,3}(,\d{3})+(\.\d+)?$/.test(scan)) scan = scan.replace(/,/g, "");
    else scan = scan.replace(",", ".");
    const numMatch = scan.match(/-?\d+(\.\d+)?/);
    if (!numMatch) continue;
    const value = Number(numMatch[0]);
    if (!Number.isFinite(value)) continue;
    const hex = /^#[0-9a-fA-F]{3,6}$/.test(color) ? color : undefined;
    out.push({ label: label || `Item ${out.length + 1}`, value, color: hex });
  }
  return out;
}

export function defaultChartBody(type: string): string {
  if (type === "progress") return "Research | 80\nDesign | 60\nBuild | 35\nLaunch | 10";
  if (type === "funnel") return "Visitors | 1200\nLeads | 480\nQualified | 210\nCustomers | 86";
  if (type === "pie" || type === "donut") return "Core | 45\nGrowth | 30\nOther | 25";
  return "Q1 | 32\nQ2 | 48\nQ3 | 61\nQ4 | 76";
}

export const chartSeriesColors = [
  "#4f46e5",
  "#2856b8",
  "#0f7a7a",
  "#157f52",
  "#b45309",
  "#b83a6b",
  "#6d3fc0",
  "#64748b",
];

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
  flowchart: "workflow",
  "project-tree": "list-tree",
  "kpi-dashboard": "chart-column",
};
