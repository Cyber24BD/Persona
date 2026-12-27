<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Budget, BudgetStatus, BudgetInput } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetPeriodLabel, budgetStatusMeta, budgetToInput, budgetWindowText, money } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { Clock, Pencil, Plus, Power, Trash2, Zap } from "lucide-svelte";

  let {
    refreshKey = 0,
    budgets = [],
    statuses = [],
    onNew,
    onEdit,
    onQuickSpend,
    onRefresh,
  }: {
    refreshKey?: number;
    budgets: Budget[];
    statuses: BudgetStatus[];
    onNew: () => void;
    onEdit: (b: Budget) => void;
    onQuickSpend: (s: BudgetStatus) => void;
    onRefresh: () => void;
  } = $props();

  let filter = $state("all");
  let deleting = $state<Budget | null>(null);
  let deleteBusy = $state(false);
  let toggleBusy = $state<number | null>(null);

  const statusById = $derived(new Map<number, BudgetStatus>((statuses ?? []).map((s) => [s.id, s])));
  const rows = $derived.by(() => {
    const order = new Map<number, number>((statuses ?? []).map((s, i) => [s.id, i]));
    return (budgets ?? [])
      .map((b) => ({ budget: b, status: statusById.get(b.id) ?? null }))
      .sort((a, b) => {
        const ao = order.get(a.budget.id) ?? 9999;
        const bo = order.get(b.budget.id) ?? 9999;
        if (ao !== bo) return ao - bo;
        return a.budget.name.localeCompare(b.budget.name);
      })
      .filter(({ budget, status }) => {
        if (filter === "all") return true;
        if (filter === "disabled") return !budget.enabled;
        if (!status) return false;
        if (filter === "active") return status.activeNow || (!status.ended && status.status !== "over" && status.status !== "scheduled");
        if (filter === "upcoming") return status.upcoming || status.status === "scheduled";
        if (filter === "over") return status.status === "over" || status.status === "warning";
        if (filter === "ended") return status.ended;
        return true;
      });
  });
  const overCount = $derived((statuses ?? []).filter((s) => s.status === "over").length);
  const activeCount = $derived((statuses ?? []).filter((s) => s.activeNow).length);
  const upcomingCount = $derived((statuses ?? []).filter((s) => s.upcoming || s.status === "scheduled").length);

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteBudget(deleting.id);
      toasts.success("Budget deleted");
      deleting = null;
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function toggle(b: Budget) {
    if (toggleBusy != null) return;
    toggleBusy = b.id;
    try {
      const input: BudgetInput = { ...budgetToInput(b), enabled: !b.enabled };
      await MoneyService.UpdateBudget(input);
      toasts.success(b.enabled ? "Budget paused" : "Budget enabled");
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      toggleBusy = null;
    }
  }

  const filters = [
    { id: "all", label: "All" },
    { id: "active", label: "Active" },
    { id: "upcoming", label: "Upcoming" },
    { id: "over", label: "Near / over" },
    { id: "ended", label: "Ended" },
    { id: "disabled", label: "Off" },
  ];
</script>

<div class="space-y-4">
  <div class="card flex flex-wrap items-center justify-between gap-3 p-4">
    <div class="flex flex-wrap items-center gap-2 text-[11.5px] text-muted">
      <span class="chip chip-accent"><Clock size={11} /> {activeCount} active now</span>
      <span class="chip chip-info">{upcomingCount} upcoming</span>
      {#if overCount > 0}<span class="chip chip-bad">{overCount} over</span>{/if}
    </div>
    <div class="flex flex-wrap items-center gap-1.5">
      {#each filters as f (f.id)}
        <button class="btn-sm btn {filter === f.id ? 'border border-accent/35 bg-accentsoft text-ink' : 'btn-secondary'}" onclick={() => (filter = f.id)}>{f.label}</button>
      {/each}
      <button class="btn-accent btn-sm ml-1" onclick={onNew}><Plus size={13} /> New budget</button>
    </div>
  </div>

  {#if rows.length === 0}
    <div class="card px-5 py-10 text-center">
      <p class="text-[13px] font-medium text-ink">{budgets.length === 0 ? "No budgets yet" : "Nothing in this filter"}</p>
      <p class="mt-1 text-[12px] text-muted">One-off events like Dinner, custom cycles, or rolling monthly limits.</p>
      {#if budgets.length === 0}<button class="btn-accent btn-sm mt-3" onclick={onNew}><Plus size={13} /> New budget</button>{/if}
    </div>
  {:else}
    <div class="grid gap-4 lg:grid-cols-2">
      {#each rows as row (row.budget.id)}
        {@const b = row.budget}
        {@const st = row.status}
        {@const meta = st ? budgetStatusMeta(st.status) : budgetStatusMeta("disabled")}
        {@const pct = st ? Math.min(100, Math.max(0, st.percent ?? 0)) : 0}
        <section class="card relative overflow-hidden p-5 {b.enabled ? '' : 'opacity-70'}" style="border-left:3px solid {b.color || '#4f46e5'}">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                {#if b.categoryId > 0}<MoneyCategoryIcon icon={b.categoryIcon} color={b.categoryColor || b.color || "#4f46e5"} size={13} tile={24} rounded="rounded-[8px]" />{/if}
                <h3 class="line-clamp-2 break-words text-[14px] font-semibold leading-snug text-ink" title={b.name}>{b.name}</h3>
                {#if st?.activeNow}<span class="chip chip-accent">Now</span>{/if}
                {#if st?.rolloverAmount && st.rolloverAmount > 0}<span class="chip chip-teal">+{money(st.rolloverAmount, b.currency)} rollover</span>{/if}
              </div>
              <p class="mt-0.5 break-words text-[11px] leading-snug text-muted">
                {budgetPeriodLabel(b)} · {b.kind === "income" ? "income target" : "spending limit"} · {b.categoryId ? b.categoryName : "All categories"}{b.includeChildren && b.categoryId ? " + subcategories" : ""}{b.walletId ? ` · ${b.walletName}` : ""}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <span class="chip {meta.chip}">{meta.label}</span>
              <button class="icon-btn !h-8 !w-8" aria-label={b.enabled ? "Pause budget" : "Enable budget"} title={b.enabled ? "Pause budget" : "Enable budget"} onclick={() => toggle(b)} disabled={toggleBusy === b.id}><Power size={13} /></button>
              <button class="icon-btn !h-8 !w-8" aria-label="Edit budget" onclick={() => onEdit(b)}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete budget" onclick={() => (deleting = b)}><Trash2 size={13} /></button>
            </div>
          </div>

          <div class="mt-4 flex flex-wrap items-end justify-between gap-2">
            <div>
              <div class="num text-[26px] font-semibold leading-none text-ink">{money(st?.spent ?? 0, b.currency)}</div>
              <div class="mt-1 text-[11px] text-muted">of <span class="num font-medium text-ink2">{money(st?.effectiveAmount ?? b.amount, b.currency)}</span>{st && st.rolloverAmount > 0 ? ` (${money(b.amount, b.currency)} + rollover)` : ""}</div>
            </div>
            <div class="text-right">
              {#if st}
                <div class="num text-[14px] font-semibold {st.over ? 'text-bad' : st.remaining >= 0 ? 'text-ok' : 'text-bad'}">{st.over ? `Over by ${money(Math.abs(st.remaining), b.currency)}` : `${money(st.remaining, b.currency)} left`}</div>
                <div class="mt-0.5 text-[11px] text-muted">{st.percent.toFixed(0)}% · {st.transactionCount} transaction{st.transactionCount === 1 ? "" : "s"}</div>
              {:else}
                <div class="text-[12px] text-muted">Disabled</div>
              {/if}
            </div>
          </div>
          <div class="mt-3 h-2.5 overflow-hidden rounded-full bg-surface2">
            <div class="h-full rounded-full transition-all duration-700 {meta.bar}" style="width:{pct}%"></div>
          </div>
          <div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted">
            <span>{st ? budgetWindowText(st) : "—"}{st && st.daysLeft > 0 ? ` · ${st.daysLeft}d left` : st?.ended ? " · ended" : ""}</span>
            <span>warn at {b.warningPct}%{b.rollover ? " · rollover" : ""}{b.autoShow ? " · auto-show" : ""}</span>
          </div>
          {#if st && b.enabled}
            <div class="mt-4 flex flex-wrap items-center gap-2">
              <button class="btn-accent btn-sm" onclick={() => onQuickSpend(st)}><Zap size={13} /> Log actual</button>
              <button class="btn-secondary btn-sm" onclick={() => onEdit(b)}><Pencil size={13} /> Edit</button>
              {#if b.notes}<span class="min-w-0 flex-1 truncate text-[11px] text-muted" title={b.notes}>{b.notes}</span>{/if}
            </div>
          {/if}
        </section>
      {/each}
    </div>
  {/if}

  {#if deleting}
    <ConfirmDialog
      title="Delete budget?"
      message={`${deleting.name}. Transactions and planned items keep their amounts; they just lose this envelope link.`}
      confirmLabel="Delete budget"
      busy={deleteBusy}
      onconfirm={remove}
      onclose={() => (deleting = null)}
    />
  {/if}
</div>
