import type {
  Budget,
  BudgetInput,
  BudgetStatus,
  Category,
  CategoryInput,
  PlanItem,
  PlanItemInput,
  RecurringRule,
  RecurringRuleInput,
  Settings,
  Subscription,
  SubscriptionInput,
  Transaction,
  TransactionInput,
  Wallet,
  WalletInput,
  TransferInput,
  CurrencyInput,
  RateInput,
} from "../../bindings/persona/internal/modules/money/models";

export const walletKinds = [
  { id: "cash", label: "Cash" },
  { id: "bank", label: "Bank" },
  { id: "card", label: "Card" },
  { id: "savings", label: "Savings" },
  { id: "ewallet", label: "E-wallet" },
  { id: "investment", label: "Investment" },
  { id: "loan", label: "Loan / credit" },
  { id: "other", label: "Other" },
];

export const budgetPeriods = [
  { id: "once", label: "Once" },
  { id: "daily", label: "Daily" },
  { id: "weekly", label: "Weekly" },
  { id: "monthly", label: "Monthly" },
  { id: "yearly", label: "Yearly" },
  { id: "custom", label: "Every N days" },
];

export const subscriptionCycles = [
  { id: "weekly", label: "Weekly" },
  { id: "monthly", label: "Monthly" },
  { id: "quarterly", label: "Quarterly" },
  { id: "semiannual", label: "Every 6 months" },
  { id: "yearly", label: "Yearly" },
  { id: "custom", label: "Custom days" },
];

export const recurringFrequencies = [
  { id: "daily", label: "Every N days (daily)" },
  { id: "weekly", label: "Weekly" },
  { id: "monthly", label: "Monthly" },
  { id: "quarterly", label: "Quarterly" },
  { id: "semiannual", label: "Every 6 months" },
  { id: "yearly", label: "Yearly" },
  { id: "custom", label: "Custom days" },
];

export const palette = ["#4f46e5", "#ef7d3b", "#0f7a7a", "#b83a6b", "#6d3fc0", "#157f52", "#2856b8", "#a35f05", "#64748b", "#e11d48"];

export function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

export function todayISO(): string {
  const d = new Date();
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function nowClock(): string {
  const d = new Date();
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function addDaysISO(iso: string, days: number): string {
  const parts = iso.split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return iso;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  d.setDate(d.getDate() + days);
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function monthStartISO(iso = todayISO()): string {
  return iso.slice(0, 8) + "01";
}

export function monthEndISO(iso = todayISO()): string {
  const [y, m] = iso.split("-").map(Number);
  const d = new Date(y, m, 0);
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function yearStartISO(iso = todayISO()): string {
  return iso.slice(0, 5) + "01-01";
}

export function shortDate(iso: string | null | undefined, withYear = false): string {
  if (!iso) return "—";
  const parts = iso.slice(0, 10).split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return iso;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  return d.toLocaleDateString("en-US", { month: "short", day: "numeric", ...(withYear ? { year: "numeric" } : {}) });
}

export function longDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  const parts = iso.slice(0, 10).split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return iso;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  return d.toLocaleDateString("en-US", { weekday: "short", month: "short", day: "numeric", year: "numeric" });
}

/** Formats an amount in any currency code, falling back gracefully for custom codes. */
export function money(v: number | null | undefined, currency = "USD", compact = false): string {
  const n = Number.isFinite(Number(v)) ? Number(v) : 0;
  const code = (currency || "USD").toUpperCase();
  try {
    return new Intl.NumberFormat("en-US", {
      style: "currency",
      currency: code,
      notation: compact ? "compact" : "standard",
      maximumFractionDigits: compact ? 1 : undefined,
    }).format(n);
  } catch {
    const sign = n < 0 ? "-" : "";
    const abs = Math.abs(n);
    const body = compact ? new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 }).format(abs) : abs.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
    return `${sign}${code} ${body}`;
  }
}

export function signedMoney(v: number, currency = "USD"): string {
  const sign = v > 0 ? "+" : "";
  return `${sign}${money(v, currency)}`;
}

export function moneyInputValue(v: number | null | undefined): string {
  if (v === null || v === undefined || !Number.isFinite(Number(v))) return "";
  return String(Math.round(Number(v) * 100) / 100);
}

export interface BudgetMeta {
  label: string;
  chip: string;
  bar: string;
  text: string;
}

export function budgetStatusMeta(status: string): BudgetMeta {
  switch (status) {
    case "over":
      return { label: "Over", chip: "chip-bad", bar: "bg-bad", text: "text-bad" };
    case "warning":
      return { label: "Near limit", chip: "chip-warn", bar: "bg-warn", text: "text-warn" };
    case "reached":
      return { label: "Reached", chip: "chip-ok", bar: "bg-ok", text: "text-ok" };
    case "ahead":
      return { label: "Ahead", chip: "chip-teal", bar: "bg-teal", text: "text-teal" };
    case "scheduled":
      return { label: "Upcoming", chip: "chip-info", bar: "bg-info", text: "text-info" };
    case "ended":
      return { label: "Ended", chip: "chip-neutral", bar: "bg-muted", text: "text-muted" };
    case "disabled":
      return { label: "Off", chip: "chip-neutral", bar: "bg-muted", text: "text-muted" };
    default:
      return { label: "Active", chip: "chip-ok", bar: "bg-ok", text: "text-ok" };
  }
}

export function budgetPeriodLabel(b: Pick<Budget, "period" | "periodDays">): string {
  switch (b.period) {
    case "once":
      return "One-off";
    case "custom":
      return `Every ${b.periodDays || 1}d`;
    case "daily":
      return "Daily";
    case "weekly":
      return "Weekly";
    case "yearly":
      return "Yearly";
    default:
      return "Monthly";
  }
}

export function budgetWindowText(b: BudgetStatus): string {
  const base = b.windowStart === b.windowEnd ? shortDate(b.windowStart) : `${shortDate(b.windowStart)} – ${shortDate(b.windowEnd)}`;
  if (b.startTime && b.endTime) return `${base} · ${b.startTime}–${b.endTime}`;
  if (b.startTime) return `${base} · from ${b.startTime}`;
  return base;
}

export function subscriptionCycleLabel(cycle: string, interval = 1, customDays = 0): string {
  const count = interval > 0 ? interval : 1;
  const unit: Record<string, string> = { daily: "day", weekly: "week", monthly: "month", quarterly: "quarter", semiannual: "6 months", yearly: "year", custom: "days" };
  if (cycle === "custom") return `every ${(customDays || 30) * count} days`;
  if (count === 1) return cycle === "daily" ? "every day" : `every ${unit[cycle] ?? cycle}`;
  return `every ${count} ${unit[cycle] ?? cycle}s`;
}

export function subscriptionStatusMeta(status: string): { label: string; chip: string } {
  switch (status) {
    case "paused":
      return { label: "Paused", chip: "chip-warn" };
    case "cancelled":
      return { label: "Cancelled", chip: "chip-neutral" };
    case "ended":
      return { label: "Ended", chip: "chip-neutral" };
    default:
      return { label: "Active", chip: "chip-ok" };
  }
}

export function planStatusMeta(status: string): { label: string; chip: string } {
  if (status === "done") return { label: "Posted", chip: "chip-ok" };
  if (status === "skipped") return { label: "Skipped", chip: "chip-neutral" };
  return { label: "Planned", chip: "chip-info" };
}

export function defaultTransactionInput(wallets: Wallet[], categories: Category[], kind = "expense", walletId = 0): TransactionInput {
  const wid = walletId || wallets[0]?.id || 0;
  const wallet = wallets.find((w) => w.id === wid);
  const cat = categories.find((c) => !c.archived && (c.kind === kind || c.kind === "both"));
  return {
    id: 0,
    kind,
    date: todayISO(),
    amount: 0,
    currency: wallet?.currency || "USD",
    walletId: wid,
    categoryId: cat?.id || 0,
    budgetId: 0,
    merchant: "",
    notesMd: "",
  };
}

export function transactionToInput(t: Transaction): TransactionInput {
  return {
    id: t.id,
    kind: t.kind,
    date: t.date,
    amount: t.amount,
    currency: t.currency,
    walletId: t.walletId,
    categoryId: t.categoryId,
    budgetId: t.budgetId,
    merchant: t.merchant,
    notesMd: t.notesMd,
  };
}

export function defaultWalletInput(currency = "USD"): WalletInput {
  return {
    id: 0,
    name: "",
    kind: "cash",
    currency,
    openingBalance: 0,
    institution: "",
    color: "#4f46e5",
    icon: "",
    includeInTotal: true,
    archived: false,
    notes: "",
    sortOrder: 0,
  };
}

export function walletToInput(w: Wallet): WalletInput {
  return {
    id: w.id,
    name: w.name,
    kind: w.kind,
    currency: w.currency,
    openingBalance: w.openingBalance,
    institution: w.institution,
    color: w.color,
    icon: w.icon,
    includeInTotal: w.includeInTotal,
    archived: w.archived,
    notes: w.notes,
    sortOrder: w.sortOrder,
  };
}

export function defaultCategoryInput(kind = "expense", parentId = 0): CategoryInput {
  return { id: 0, name: "", kind, parentId, color: kind === "income" ? "#22c55e" : "#64748b", icon: "", sortOrder: 0, archived: false };
}

export function categoryToInput(c: Category): CategoryInput {
  return { id: c.id, name: c.name, kind: c.kind, parentId: c.parentId, color: c.color, icon: c.icon, sortOrder: c.sortOrder, archived: c.archived };
}

export function defaultBudgetInput(currency = "USD", categoryId = 0, walletId = 0, period = "monthly"): BudgetInput {
  return {
    id: 0,
    name: "",
    amount: 0,
    currency,
    kind: "expense",
    categoryId,
    includeChildren: categoryId > 0,
    walletId,
    period,
    periodDays: period === "custom" ? 14 : 0,
    startDate: todayISO(),
    endDate: period === "once" ? todayISO() : "",
    startTime: "",
    endTime: "",
    rollover: false,
    warningPct: 80,
    autoShow: true,
    color: "#4f46e5",
    icon: "",
    notes: "",
    enabled: true,
  };
}

export function budgetToInput(b: Budget): BudgetInput {
  return {
    id: b.id,
    name: b.name,
    amount: b.amount,
    currency: b.currency,
    kind: b.kind,
    categoryId: b.categoryId,
    includeChildren: b.includeChildren,
    walletId: b.walletId,
    period: b.period,
    periodDays: b.periodDays,
    startDate: b.startDate,
    endDate: b.endDate,
    startTime: b.startTime,
    endTime: b.endTime,
    rollover: b.rollover,
    warningPct: b.warningPct,
    autoShow: b.autoShow,
    color: b.color,
    icon: b.icon,
    notes: b.notes,
    enabled: b.enabled,
  };
}

export function defaultSubscriptionInput(currency = "USD", walletId = 0): SubscriptionInput {
  return {
    id: 0,
    name: "",
    amount: 0,
    currency,
    cycle: "monthly",
    intervalCount: 1,
    customDays: 0,
    nextBillingDate: addDaysISO(todayISO(), 30),
    startDate: todayISO(),
    endDate: "",
    cancelByDate: "",
    reminderDays: 3,
    autoRenew: true,
    autoPost: false,
    notifyBeforeEnd: true,
    status: "active",
    walletId,
    categoryId: 0,
    url: "",
    notes: "",
    color: "#0f7a7a",
    icon: "",
  };
}

export function subscriptionToInput(s: Subscription): SubscriptionInput {
  return {
    id: s.id,
    name: s.name,
    amount: s.amount,
    currency: s.currency,
    cycle: s.cycle,
    intervalCount: s.intervalCount,
    customDays: s.customDays,
    nextBillingDate: s.nextBillingDate,
    startDate: s.startDate,
    endDate: s.endDate,
    cancelByDate: s.cancelByDate,
    reminderDays: s.reminderDays,
    autoRenew: s.autoRenew,
    autoPost: s.autoPost,
    notifyBeforeEnd: s.notifyBeforeEnd,
    status: s.status,
    walletId: s.walletId,
    categoryId: s.categoryId,
    url: s.url,
    notes: s.notes,
    color: s.color,
    icon: s.icon,
  };
}

export function defaultRecurringInput(currency = "USD", walletId = 0): RecurringRuleInput {
  return {
    id: 0,
    name: "",
    kind: "expense",
    amount: 0,
    currency,
    walletId,
    categoryId: 0,
    budgetId: 0,
    frequency: "monthly",
    intervalCount: 1,
    customDays: 0,
    startDate: todayISO(),
    nextDate: todayISO(),
    endDate: "",
    autoPost: true,
    reminderDays: 2,
    notify: true,
    active: true,
    notes: "",
    color: "#4f46e5",
    icon: "",
  };
}

export function recurringToInput(r: RecurringRule): RecurringRuleInput {
  return {
    id: r.id,
    name: r.name,
    kind: r.kind,
    amount: r.amount,
    currency: r.currency,
    walletId: r.walletId,
    categoryId: r.categoryId,
    budgetId: r.budgetId,
    frequency: r.frequency,
    intervalCount: r.intervalCount,
    customDays: r.customDays,
    startDate: r.startDate,
    nextDate: r.nextDate,
    endDate: r.endDate,
    autoPost: r.autoPost,
    reminderDays: r.reminderDays,
    notify: r.notify,
    active: r.active,
    notes: r.notes,
    color: r.color,
    icon: r.icon,
  };
}

export function defaultPlanItemInput(currency = "USD", walletId = 0, date = todayISO()): PlanItemInput {
  return { id: 0, date, kind: "expense", title: "", amount: 0, currency, walletId, categoryId: 0, budgetId: 0, notes: "", status: "planned" };
}

export function planItemToInput(p: PlanItem): PlanItemInput {
  return { id: p.id, date: p.date, kind: p.kind, title: p.title, amount: p.amount, currency: p.currency, walletId: p.walletId, categoryId: p.categoryId, budgetId: p.budgetId, notes: p.notes, status: p.status };
}

export function defaultTransferInput(wallets: Wallet[]): TransferInput {
  return { id: 0, date: todayISO(), fromWalletId: wallets[0]?.id || 0, toWalletId: wallets[1]?.id || 0, fromAmount: 0, toAmount: 0, fee: 0, notes: "" };
}

export function defaultCurrencyInput(): CurrencyInput {
  return { code: "", name: "", symbol: "", decimals: 2 };
}

export function defaultRateInput(base = "USD"): RateInput {
  return { id: 0, baseCode: base, quoteCode: "", rate: 0 };
}

export function defaultSettingsInput(s: Settings | null, base = "USD"): { baseCurrency: string; autoRatesEnabled: boolean } {
  return { baseCurrency: s?.baseCurrency || base, autoRatesEnabled: s?.autoRatesEnabled ?? true };
}

export function categoryLabel(c: Category): string {
  return c.path || c.name;
}

export function categoryOptions(categories: Category[], kind = ""): Category[] {
  return categories.filter((c) => !c.archived && (!kind || c.kind === kind || c.kind === "both" || kind === "both"));
}

export function budgetsForTransaction(budgets: Budget[], kind: string): Budget[] {
  return budgets.filter((b) => b.enabled && b.kind === kind);
}

/** Small deterministic date label for plan day headers. */
export function planDayLabel(iso: string): { weekday: string; day: string; month: string } {
  const parts = iso.split("-").map(Number);
  const d = new Date(parts[0] || 2026, (parts[1] || 1) - 1, parts[2] || 1);
  return {
    weekday: d.toLocaleDateString("en-US", { weekday: "short" }),
    day: pad2(d.getDate()),
    month: d.toLocaleDateString("en-US", { month: "short" }),
  };
}
