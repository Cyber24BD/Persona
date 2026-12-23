<script lang="ts">
  import { onMount } from "svelte";
  import EmptyState from "./EmptyState.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import BusinessBudgetModal from "./BusinessBudgetModal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type {
    Budget,
    BudgetStatus,
    BudgetSummary,
    MoneyCategory,
  } from "../../../bindings/persona/internal/modules/business/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import {
    budgetPeriodLabel,
    budgetStatusMeta,
    currentMonth,
    formatPercent,
    money,
    monthLabel,
  } from "../business";
  import { Plus, Pencil, Trash2, RefreshCw, Target, Wallet, CalendarDays, TrendingDown, CircleAlert } from "lucide-svelte";

  let { categories = [] }: { categories?: MoneyCategory[] } = $props();

  let month = $state(currentMonth());
  let budgets = $state<Budget[]>([]);
  let summary = $state<BudgetSummary | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let modal = $state<{ open: boolean; budget: Budget | null }>({ open: false, budget: null });
  let deleting = $state<Budget | null>(null);
  let deleteBusy = $state(false);
  const BUDGET_PAGE = 12;
  let budgetLimit = $state(BUDGET_PAGE);
  let loadSeq = 0;

  const visibleBudgets = $derived(budgets.slice(0, budgetLimit));
  const remainingBudgets = $derived(Math.max(0, budgets.length - visibleBudgets.length));

  const currency = $derived(summary?.currency || "USD");
  const statusById = $derived.by(() => {
    const map = new Map<number, BudgetStatus>();
    for (const s of summary?.budgets ?? []) map.set(s.budgetId, s);
    return map;
  });
  const overallMeta = $derived(budgetStatusMeta(summary?.overallStatus ?? "ok"));
  const isCurrentMonth = $derived(month === currentMonth());

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "business") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    const seq = ++loadSeq;
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const [list, sum] = await Promise.all([BusinessService.ListBudgets(), BusinessService.BudgetStatus(month)]);
      if (seq !== loadSeq) return;
      budgets = list ?? [];
      summary = sum ?? null;
      budgetLimit = BUDGET_PAGE;
    } catch (e) {
      if (seq !== loadSeq) return;
      error = errorMessage(e);
    } finally {
      if (seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  function shiftMonth(delta: number) {
    const [y, m] = month.split("-").map(Number);
    if (!y || !m) return;
    const d = new Date(y, m - 1 + delta, 1);
    month = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    void load(true);
  }

  function setMonth(value: string) {
    if (!value) return;
    month = value;
    void load(true);
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    const target = deleting;
    deleteBusy = true;
    try {
      await BusinessService.DeleteBudget(target.id);
      toasts.success(`Budget “${target.name}” deleted`);
      deleting = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function barWidth(percent: number): string {
    return `${Math.max(0, Math.min(100, percent))}%`;
  }
</script>

<div class="mb-5 flex flex-wrap items-end gap-2">
  <div class="flex flex-wrap items-center gap-1.5">
    <span class="text-[11px] font-semibold uppercase tracking-[0.12em] text-muted">Month</span>
    <button class="icon-btn !h-9 !w-9" aria-label="Previous month" onclick={() => shiftMonth(-1)}>‹</button>
    <input
      type="month"
      class="input !h-9 !w-auto !py-0 !text-[12.5px]"
      value={month}
      aria-label="Budget month"
      onchange={(e) => setMonth((e.currentTarget as HTMLInputElement).value)}
    />
    <button class="icon-btn !h-9 !w-9" aria-label="Next month" onclick={() => shiftMonth(1)}>›</button>
    {#if !isCurrentMonth}
      <button class="btn-ghost !text-[11.5px]" onclick={() => setMonth(currentMonth())}>This month</button>
    {/if}
  </div>
  <span class="text-[11.5px] text-muted">{monthLabel(month)} · monthly budgets cover the full calendar month</span>
  <div class="ml-auto flex items-center gap-2">
    <button class="btn-secondary btn-sm" onclick={() => load(true)} disabled={refreshing}>
      <RefreshCw size={13} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={() => (modal = { open: true, budget: null })}>
      <Plus size={15} /> New budget
    </button>
  </div>
</div>

{#if error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</div>
{/if}

{#if loading && !summary}
  <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
    {#each Array(4) as _, i (i)}
      <div class="card h-[92px] animate-pulse bg-surface2/40"></div>
    {/each}
  </div>
{:else}
  <div class="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <Target size={12} /> Budgeted
      </div>
      <div class="num mt-1.5 min-w-0 truncate text-[19px] font-semibold leading-tight text-ink sm:text-[24px]" title={money(summary?.totalBudgeted, currency)}>{money(summary?.totalBudgeted, currency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">{summary?.budgets?.length ?? 0} enabled budgets</div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <TrendingDown size={12} /> Spent
      </div>
      <div class="num mt-1.5 min-w-0 truncate text-[19px] font-semibold leading-tight text-ink sm:text-[24px]" title={money(summary?.totalSpent, currency)}>{money(summary?.totalSpent, currency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Month expenses {money(summary?.monthExpenses, currency)}</div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <Wallet size={12} /> Remaining
      </div>
      <div class="num mt-1.5 min-w-0 truncate text-[19px] font-semibold leading-tight sm:text-[24px] {(summary?.totalRemaining ?? 0) < 0 ? 'text-bad' : 'text-ok'}" title={money(summary?.totalRemaining, currency)}>
        {money(summary?.totalRemaining, currency)}
      </div>
      <div class="mt-1.5 text-[11px] text-muted">
        {summary?.overCount ?? 0} over · {summary?.warningCount ?? 0} near limit · {summary?.okCount ?? 0} on track
      </div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <CircleAlert size={12} /> Overall used
      </div>
      <div class="num mt-1.5 flex min-w-0 flex-wrap items-center gap-2 text-[21px] font-semibold leading-none text-ink sm:text-[24px]">
        {formatPercent(summary?.overallPercent)}
        <span class="{overallMeta.chip} !text-[10.5px]">{overallMeta.label}</span>
      </div>
      <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-surface2">
        <div class="h-full rounded-full {overallMeta.bar}" style={`width:${barWidth(summary?.overallPercent ?? 0)}`}></div>
      </div>
    </div>
  </div>

  {#if budgets.length === 0}
    <section class="card">
      <EmptyState
        icon={Target}
        title="No budgets yet"
        hint="Create a monthly, weekly or yearly limit for all expenses or a single category. Progress updates as you record expenses."
        tone={toneTiles.teal}
      >
        {#snippet action()}
          <button class="btn-accent" onclick={() => (modal = { open: true, budget: null })}><Plus size={15} /> New budget</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else}
    <div class="grid gap-3 lg:grid-cols-2">
      {#each visibleBudgets as b (b.id)}
        {@const st = statusById.get(b.id)}
        {@const meta = budgetStatusMeta(st?.status ?? "ok")}
        <section class="card p-4">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="min-w-0 max-w-full truncate text-[14px] font-semibold text-ink">{b.name || "Overall budget"}</span>
                <span class="chip-neutral">{budgetPeriodLabel(b.period)}</span>
                {#if b.categoryId > 0}
                  <span class="chip-neutral">
                    <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${b.categoryColor || "#64748b"}`}></span>
                    {b.categoryName || `Category #${b.categoryId}`}
                  </span>
                {:else}
                  <span class="chip-accent">Overall</span>
                {/if}
                {#if b.rollover}
                  <span class="chip-info !text-[10px]">Rollover</span>
                {/if}
                {#if !b.enabled}
                  <span class="chip-neutral">Paused</span>
                {:else if st}
                  <span class={meta.chip}>{meta.label}</span>
                {/if}
              </div>
              <div class="mt-1 text-[11.5px] break-words text-muted">
                Limit {money(b.amount, currency)} · {budgetPeriodLabel(b.period).toLowerCase()} · warns at {b.warningPct || 80}%
                {#if st && b.enabled}
                  · {st.periodStart} → {st.periodEnd}
                {/if}
              </div>
              {#if st && b.enabled && b.rollover && st.rolloverAmount > 0}
                <div class="mt-0.5 text-[11px] text-info">
                  + {money(st.rolloverAmount, currency)} rolled over · {money(st.amount, currency)} available this period
                </div>
              {/if}
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
              <button class="btn-ghost !h-8 !w-8 !px-0" aria-label={`Edit ${b.name}`} onclick={() => (modal = { open: true, budget: b })}>
                <Pencil size={14} />
              </button>
              <button
                class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad"
                aria-label={`Delete ${b.name}`}
                onclick={() => (deleting = b)}
              >
                <Trash2 size={14} />
              </button>
            </div>
          </div>

          {#if b.enabled && st}
            <div class="mt-3">
              <div class="flex flex-wrap items-baseline justify-between gap-1 text-[12px]">
                <span class="num font-semibold text-ink">
                  {money(st.spent, currency)}
                  <span class="font-normal text-muted"> / {money(st.amount, currency)}</span>
                </span>
                <span class="num text-[12px] font-semibold {st.status === 'over' ? 'text-bad' : st.status === 'warning' ? 'text-warn' : 'text-ok'}">
                  {formatPercent(st.percent)}
                </span>
              </div>
              <div class="mt-1.5 h-2 overflow-hidden rounded-full bg-surface2" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.min(100, Math.round(st.percent))}>
                <div class="h-full rounded-full transition-all {meta.bar}" style={`width:${barWidth(st.percent)}`}></div>
              </div>
              <div class="mt-1.5 flex flex-wrap items-center justify-between gap-1 text-[11px] text-muted">
                <span>
                  {#if st.remaining < 0}
                    Over by <span class="num font-medium text-bad">{money(Math.abs(st.remaining), currency)}</span>
                  {:else}
                    <span class="num font-medium text-ink2">{money(st.remaining, currency)}</span> left
                  {/if}
                </span>
                <span>{st.categoryId > 0 ? "Category expenses only" : "All expenses"}</span>
              </div>
            </div>
          {:else if !b.enabled}
            <p class="mt-3 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted">
              This budget is paused. Edit it and enable it to include it in the {monthLabel(month)} run rate.
            </p>
          {/if}
        </section>
      {/each}
    </div>
    {#if remainingBudgets > 0}
      <div class="mt-3 flex justify-center">
        <button class="btn-secondary btn-sm" onclick={() => (budgetLimit += BUDGET_PAGE)}>
          Show more budgets ({remainingBudgets} remaining)
        </button>
      </div>
    {/if}
    <p class="mt-3 flex items-center gap-1.5 text-[11px] text-muted">
      <CalendarDays size={12} /> Weekly budgets use the Monday–Sunday week containing today for the current month, or the last day of the
      selected month otherwise. Totals sum each enabled budget's own spending; rollover adds prior unspent budget to the period limit.
    </p>
  {/if}
{/if}

{#if modal.open}
  <BusinessBudgetModal
    budget={modal.budget}
    {categories}
    onclose={() => (modal = { open: false, budget: null })}
    onsaved={() => void load(true)}
  />
{/if}

{#if deleting}
  <ConfirmDialog
    title="Delete budget"
    message={`Delete “${deleting.name || "Overall budget"}”? Recorded expenses are not affected.`}
    confirmLabel="Delete budget"
    busy={deleteBusy}
    onclose={() => (deleting = null)}
    onconfirm={confirmDelete}
  />
{/if}
