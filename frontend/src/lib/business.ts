import type {
  Budget,
  BudgetInput,
  Client,
  ClientInput,
  Deal,
  DealInput,
  Invoice,
  InvoiceInput,
  MoneyEntry,
  MoneyEntryInput,
  Product,
  ProductInput,
  RecurringRule,
  RecurringRuleInput,
  TimeEntry,
  TimeEntryInput,
} from "../../bindings/persona/internal/modules/business/models";
import { formatMoney } from "./format";

export function money(v: number | null | undefined, currency = "USD"): string {
  return formatMoney(v ?? 0, currency);
}

export function formatDuration(total: number | null | undefined): string {
  const m = Math.max(0, Math.round(Number(total) || 0));
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  return rem ? `${h}h ${rem}m` : `${h}h`;
}

export function formatTimer(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const hh = String(Math.floor(s / 3600)).padStart(2, "0");
  const mm = String(Math.floor((s % 3600) / 60)).padStart(2, "0");
  const ss = String(s % 60).padStart(2, "0");
  return `${hh}:${mm}:${ss}`;
}

export function monthLabel(month: string): string {
  const [y, m] = month.split("-").map(Number);
  if (!y || !m) return month;
  return new Date(y, m - 1, 1).toLocaleDateString(undefined, { month: "short", year: "numeric" });
}

export const moneyColors = [
  "#a35f05",
  "#157f52",
  "#2856b8",
  "#6d3fc0",
  "#b83a6b",
  "#0f7a7a",
  "#b4291f",
  "#64748b",
];

export const clientStatuses = [
  { value: "lead", label: "Lead", chip: "chip-info" },
  { value: "active", label: "Active", chip: "chip-ok" },
  { value: "inactive", label: "Inactive", chip: "chip-neutral" },
];

export function clientStatusMeta(status: string): { value: string; label: string; chip: string } {
  return clientStatuses.find((s) => s.value === status) ?? clientStatuses[0];
}

export const invoiceStatuses = [
  { value: "draft", label: "Draft", chip: "chip-neutral" },
  { value: "sent", label: "Sent", chip: "chip-info" },
  { value: "partially_paid", label: "Partially paid", chip: "chip-warn" },
  { value: "paid", label: "Paid", chip: "chip-ok" },
  { value: "overdue", label: "Overdue", chip: "chip-bad" },
  { value: "void", label: "Void", chip: "chip-neutral" },
];

export function invoiceStatusMeta(status: string): { value: string; label: string; chip: string } {
  return invoiceStatuses.find((s) => s.value === status) ?? invoiceStatuses[0];
}

export function emptyClientInput(overrides: Partial<ClientInput> = {}): ClientInput {
  return {
    id: 0,
    name: "",
    company: "",
    email: "",
    phone: "",
    website: "",
    address: "",
    kind: "person",
    status: "lead",
    notesMd: "",
    tags: [],
    ...overrides,
  };
}

export function clientToInput(c: Client): ClientInput {
  return {
    id: c.id,
    name: c.name,
    company: c.company,
    email: c.email,
    phone: c.phone,
    website: c.website,
    address: c.address,
    kind: c.kind,
    status: c.status,
    notesMd: c.notesMd,
    tags: [...(c.tags ?? [])],
  };
}

export function parseTags(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(",")) {
    const t = part.trim();
    if (!t) continue;
    const key = t.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(t);
  }
  return out;
}

export function emptyDealInput(stageId = 0, overrides: Partial<DealInput> = {}): DealInput {
  return {
    id: 0,
    title: "",
    clientId: 0,
    stageId,
    value: 0,
    probability: 20,
    expectedCloseDate: "",
    notesMd: "",
    ...overrides,
  };
}

export function dealToInput(d: Deal): DealInput {
  return {
    id: d.id,
    title: d.title,
    clientId: d.clientId,
    stageId: d.stageId,
    value: d.value,
    probability: d.probability,
    expectedCloseDate: d.expectedCloseDate,
    notesMd: d.notesMd,
  };
}

export function emptyProductInput(overrides: Partial<ProductInput> = {}): ProductInput {
  return {
    id: 0,
    name: "",
    description: "",
    price: 0,
    unit: "unit",
    active: true,
    ...overrides,
  };
}

export function productToInput(p: Product): ProductInput {
  return {
    id: p.id,
    name: p.name,
    description: p.description,
    price: p.price,
    unit: p.unit,
    active: p.active,
  };
}

export function recurrenceLabel(value: string): string {
  switch (value) {
    case "weekly":
      return "Weekly";
    case "monthly":
      return "Monthly";
    case "quarterly":
      return "Quarterly";
    case "yearly":
      return "Yearly";
    default:
      return "One-time";
  }
}

export function invoiceToInput(inv: Invoice): InvoiceInput {
  // paid, partially_paid and overdue map to "sent" on the backend.
  const raw = inv.status === "void" || inv.status === "draft" ? inv.status : "sent";
  return {
    id: inv.id,
    clientId: inv.clientId,
    issueDate: inv.issueDate,
    dueDate: inv.dueDate,
    status: raw,
    taxPct: inv.taxPct,
    discount: inv.discount,
    notesMd: inv.notesMd,
    recurrence: inv.recurrence ?? "",
    recurrenceNext: inv.recurrenceNext ?? "",
    recurrenceEnd: inv.recurrenceEnd ?? "",
    recurrenceParentId: inv.recurrenceParentId ?? 0,
    items: (inv.items ?? []).map((it) => ({
      description: it.description,
      quantity: it.quantity,
      unitPrice: it.unitPrice,
      productId: it.productId,
    })),
  };
}

export function emptyMoneyEntryInput(overrides: Partial<MoneyEntryInput> = {}): MoneyEntryInput {
  return {
    id: 0,
    date: "",
    kind: "expense",
    amount: 0,
    categoryId: 0,
    clientId: 0,
    projectId: 0,
    accountLabel: "",
    notesMd: "",
    recurringRuleId: 0,
    ...overrides,
  };
}

export function moneyEntryToInput(m: MoneyEntry): MoneyEntryInput {
  return {
    id: m.id,
    date: m.date,
    kind: m.kind,
    amount: m.amount,
    categoryId: m.categoryId,
    clientId: m.clientId,
    projectId: m.projectId,
    accountLabel: m.accountLabel,
    notesMd: m.notesMd,
    recurringRuleId: m.recurringRuleId ?? 0,
  };
}

export function emptyTimeEntryInput(overrides: Partial<TimeEntryInput> = {}): TimeEntryInput {
  return {
    id: 0,
    projectId: 0,
    taskId: 0,
    clientId: 0,
    description: "",
    date: "",
    startTime: "09:00",
    durationMinutes: 60,
    billable: true,
    hourlyRate: 0,
    invoiced: false,
    ...overrides,
  };
}

export function timeEntryToInput(t: TimeEntry): TimeEntryInput {
  return {
    id: t.id,
    projectId: t.projectId,
    taskId: t.taskId,
    clientId: t.clientId,
    description: t.description,
    date: t.date,
    startTime: t.startTime || "09:00",
    durationMinutes: t.durationMinutes,
    billable: t.billable,
    hourlyRate: t.hourlyRate,
    invoiced: t.invoiced,
  };
}

// --- Budgets ---

export const budgetPeriods = [
  { value: "monthly", label: "Monthly" },
  { value: "weekly", label: "Weekly" },
  { value: "yearly", label: "Yearly" },
];

export function budgetPeriodLabel(value: string): string {
  return budgetPeriods.find((p) => p.value === value)?.label ?? "Monthly";
}

export function budgetStatusMeta(status: string): { label: string; chip: string; bar: string } {
  switch (status) {
    case "over":
      return { label: "Over budget", chip: "chip-bad", bar: "bg-bad" };
    case "warning":
      return { label: "Near limit", chip: "chip-warn", bar: "bg-warn" };
    default:
      return { label: "On track", chip: "chip-ok", bar: "bg-ok" };
  }
}

export function formatPercent(value: number | null | undefined): string {
  const p = Math.max(0, Number(value) || 0);
  const rounded = Math.round(p * 10) / 10;
  return `${rounded % 1 === 0 ? rounded.toFixed(0) : rounded.toFixed(1)}%`;
}

export const budgetWarningOptions = [
  { value: 50, label: "50%" },
  { value: 60, label: "60%" },
  { value: 70, label: "70%" },
  { value: 80, label: "80% (default)" },
  { value: 90, label: "90%" },
];

export function emptyBudgetInput(overrides: Partial<BudgetInput> = {}): BudgetInput {
  return {
    id: 0,
    name: "",
    categoryId: 0,
    period: "monthly",
    amount: 0,
    rollover: false,
    warningPct: 80,
    enabled: true,
    ...overrides,
  };
}

export function budgetToInput(b: Budget): BudgetInput {
  return {
    id: b.id,
    name: b.name,
    categoryId: b.categoryId,
    period: b.period,
    amount: b.amount,
    rollover: b.rollover ?? false,
    warningPct: b.warningPct || 80,
    enabled: b.enabled,
  };
}

// --- Recurring money, bills and subscriptions ---

export const ruleFrequencies = [
  { value: "weekly", label: "Weekly" },
  { value: "monthly", label: "Monthly" },
  { value: "quarterly", label: "Quarterly" },
  { value: "yearly", label: "Yearly" },
];

export function frequencyLabel(value: string): string {
  return ruleFrequencies.find((f) => f.value === value)?.label ?? value;
}

export function emptyRecurringRuleInput(overrides: Partial<RecurringRuleInput> = {}): RecurringRuleInput {
  return {
    id: 0,
    name: "",
    kind: "expense",
    amount: 0,
    categoryId: 0,
    clientId: 0,
    accountLabel: "",
    notesMd: "",
    frequency: "monthly",
    nextDate: "",
    endDate: "",
    autoPost: true,
    isSubscription: false,
    reminderDays: 3,
    active: true,
    ...overrides,
  };
}

export function recurringRuleToInput(r: RecurringRule): RecurringRuleInput {
  return {
    id: r.id,
    name: r.name,
    kind: r.kind,
    amount: r.amount,
    categoryId: r.categoryId,
    clientId: r.clientId,
    accountLabel: r.accountLabel,
    notesMd: r.notesMd,
    frequency: r.frequency,
    nextDate: r.nextDate,
    endDate: r.endDate,
    autoPost: r.autoPost,
    isSubscription: r.isSubscription,
    reminderDays: r.reminderDays,
    active: r.active,
  };
}

export function daysUntilLabel(days: number | null | undefined): string {
  const d = Number(days) || 0;
  if (d < 0) return `${Math.abs(d)}d overdue`;
  if (d === 0) return "Today";
  if (d === 1) return "Tomorrow";
  return `In ${d} days`;
}

export function currentMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}
