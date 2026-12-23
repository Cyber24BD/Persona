export type AutomationScheduleKind = "daily" | "weekdays" | "weekly" | "monthly";
export type AutomationApprovalPolicy = "read_only" | "auto_approve";

export interface AutomationScheduleFields {
  scheduleKind: string;
  timeOfDay: string;
  weekday: number;
  dayOfMonth: number;
}

export interface AutomationDeliveryFields {
  deliverNotification: boolean;
  deliverToday: boolean;
  deliverJournal: boolean;
}

export interface AutomationLike extends AutomationScheduleFields, AutomationDeliveryFields {
  id: number;
  name: string;
  prompt: string;
  providerId: number;
  model: string;
  approvalPolicy: string;
  enabled: boolean;
}

export interface AutomationInputLike extends AutomationScheduleFields, AutomationDeliveryFields {
  id: number;
  name: string;
  prompt: string;
  providerId: number;
  model: string;
  approvalPolicy: string;
  enabled: boolean;
}

export const scheduleKinds: { value: AutomationScheduleKind; label: string; hint: string }[] = [
  { value: "daily", label: "Every day", hint: "Runs every day at the chosen time." },
  { value: "weekdays", label: "Weekdays (Mon–Fri)", hint: "Runs Monday through Friday." },
  { value: "weekly", label: "Weekly", hint: "Runs once a week on the chosen weekday." },
  { value: "monthly", label: "Monthly", hint: "Runs once a month on the chosen day (or the last day of shorter months)." },
];

export const weekdayOptions: { value: number; label: string }[] = [
  { value: 0, label: "Sunday" },
  { value: 1, label: "Monday" },
  { value: 2, label: "Tuesday" },
  { value: 3, label: "Wednesday" },
  { value: 4, label: "Thursday" },
  { value: 5, label: "Friday" },
  { value: 6, label: "Saturday" },
];

export const approvalPolicies: { value: AutomationApprovalPolicy; label: string; hint: string }[] = [
  {
    value: "read_only",
    label: "Read-only",
    hint: "The automation can only read data. Write and delete tools are blocked.",
  },
  {
    value: "auto_approve",
    label: "Auto-approve writes",
    hint: "The automation can create and update records through audited tools. Delete tools are never allowed.",
  },
];

export function weekdayLabel(value: number): string {
  return weekdayOptions.find((d) => d.value === Number(value))?.label ?? "Sunday";
}

export function scheduleLabel(a: AutomationScheduleFields): string {
  const time = a.timeOfDay || "08:00";
  switch (a.scheduleKind) {
    case "daily":
      return `Every day at ${time}`;
    case "weekdays":
      return `Weekdays (Mon–Fri) at ${time}`;
    case "weekly":
      return `Every ${weekdayLabel(a.weekday)} at ${time}`;
    case "monthly": {
      const day = Math.min(31, Math.max(1, Number(a.dayOfMonth) || 1));
      if (day >= 29) return `Monthly on day ${day} (or last day) at ${time}`;
      return `Monthly on day ${day} at ${time}`;
    }
    default:
      return time;
  }
}

export function policyLabel(policy: string): string {
  return policy === "auto_approve" ? "Auto-approve writes" : "Read-only";
}

export function deliveryLabels(a: AutomationDeliveryFields): string[] {
  const out: string[] = [];
  if (a.deliverNotification) out.push("Notification");
  if (a.deliverToday) out.push("Today");
  if (a.deliverJournal) out.push("Journal");
  return out;
}

export function deliveryChipClass(label: string): string {
  if (label === "Today") return "chip-teal";
  if (label === "Journal") return "chip-violet";
  return "chip-info";
}

export function runStatusLabel(status: string): string {
  switch (status) {
    case "ok":
      return "OK";
    case "error":
      return "Error";
    case "running":
      return "Running";
    case "skipped":
      return "Skipped";
    default:
      return status || "Unknown";
  }
}

export function runStatusChip(status: string): string {
  switch (status) {
    case "ok":
      return "chip-ok";
    case "error":
      return "chip-bad";
    case "running":
      return "chip-warn";
    default:
      return "chip-neutral";
  }
}

export function formatRunTime(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function automationToInput(a: AutomationLike): AutomationInputLike {
  return {
    id: a.id,
    name: a.name,
    prompt: a.prompt,
    scheduleKind: a.scheduleKind,
    timeOfDay: a.timeOfDay,
    weekday: a.weekday,
    dayOfMonth: a.dayOfMonth,
    providerId: a.providerId,
    model: a.model,
    approvalPolicy: a.approvalPolicy,
    deliverNotification: a.deliverNotification,
    deliverToday: a.deliverToday,
    deliverJournal: a.deliverJournal,
    enabled: a.enabled,
  };
}
