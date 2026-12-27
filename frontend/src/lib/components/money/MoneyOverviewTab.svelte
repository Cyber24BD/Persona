<script lang="ts">
  import StatCard from "../StatCard.svelte";
  import MoneyTrendChart from "./MoneyTrendChart.svelte";
  import MoneyDonut from "./MoneyDonut.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import type { BudgetStatus, Overview } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetStatusMeta, budgetWindowText, money, shortDate, signedMoney } from "../../money";
  import { ArrowUpRight, Clock, Plus, TrendingDown, TrendingUp, Wallet, Pencil, CalendarDays, Repeat, ChartColumn, Zap } from "lucide-svelte";

  let {
    overview = null,
    onQuickSpend,
    onEditBudget,
    onNewBudget,
    onOpenTab,
  }: {
    overview: Overview | null;
    onQuickSpend: (status: BudgetStatus) => void;
    onEditBudget: (status: BudgetStatus) => void;
    onNewBudget: () => void;
    onOpenTab: (tab: string) => void;
  } = $props();

  const base = $derived(overview?.baseCurrency || "USD");
  const activeBudgets = $derived(overview?.activeBudgets ?? []);
  const wallets = $derived(overview?.wallets ?? []);
  const topCats = $derived(overview?.topCategories ?? []);
  const recent = $derived(overview?.recentTransactions ?? []);
  const subscriptions = $derived(overview?.upcomingSubscriptions ?? []);
  const daily = $derived((overview?.daily ?? []).map((p) => ({ label: shortDate(p.date), income: p.income, expense: p.expense, net: p.net })));
</script>

<div class="space-y-5">
  <!-- KPI row -->
  <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
    <StatCard eyebrow="Net worth" icon={Wallet} value={money(overview?.netWorth ?? 0, base)} tone="accent">
      {#snippet sub()}<span>{overview?.walletCount ?? 0} wallet{overview?.walletCount === 1 ? "" : "s"} · {base}</span>{/snippet}
    </StatCard>
    <StatCard eyebrow="Income this month" icon={TrendingUp} value={money(overview?.monthIncome ?? 0, base)} tone="ok">
      {#snippet sub()}<span class="text-ok">Today {money(overview?.todayIncome ?? 0, base)}</span>{/snippet}
    </StatCard>
    <StatCard eyebrow="Spent this month" icon={TrendingDown} value={money(overview?.monthExpense ?? 0, base)} tone="rose">
      {#snippet sub()}<span class="text-bad">Today {money(overview?.todayExpense ?? 0, base)}</span>{/snippet}
    </StatCard>
    <StatCard eyebrow="Net this month" icon={ChartColumn} value={signedMoney(overview?.monthNet ?? 0, base)} tone={(overview?.monthNet ?? 0) >= 0 ? "teal" : "warn"}>
      {#snippet sub()}<span>{overview?.transactionCount ?? 0} transactions</span>{/snippet}
    </StatCard>
  </div>

  <!-- Auto-show budgets (Dinner at night, active envelopes) -->
  <section class="card p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-warnsoft text-warn"><Clock size={15} /></span>
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Active budgets</h2>
          <p class="text-[11px] text-muted">Auto-shows when their window opens</p>
        </div>
      </div>
      <button class="btn-secondary btn-sm" onclick={onNewBudget}><Plus size={13} /> Budget</button>
    </div>
    {#if activeBudgets.length === 0}
      <div class="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-line bg-surface2/30 px-4 py-4">
        <p class="text-[12.5px] text-muted">No active envelope right now. Set a Dinner budget for tonight in seconds.</p>
        <button class="btn-accent btn-sm" onclick={onNewBudget}>Create Dinner budget</button>
      </div>
    {:else}
      <div class="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
        {#each activeBudgets as b (b.id)}
          {@const meta = budgetStatusMeta(b.status)}
          {@const pct = Math.min(100, Math.max(0, b.percent ?? 0))}
          <div class="group relative overflow-hidden rounded-xl border border-line bg-surface2/30 p-4 transition hover:border-linestrong hover:bg-surface2/60" style="border-left:3px solid {b.color || '#4f46e5'}">
            <div class="flex min-w-0 items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  {#if b.categoryId > 0}<MoneyCategoryIcon icon={b.categoryIcon} color={b.categoryColor || b.color || "#4f46e5"} size={12} tile={22} rounded="rounded-[7px]" />{/if}
                  <span class="min-w-0 break-words text-[13px] font-semibold leading-snug text-ink" title={b.name}>{b.name}</span>
                  {#if b.activeNow}<span class="chip chip-accent">Now</span>{/if}
                </div>
                <p class="mt-0.5 break-words text-[10.5px] leading-snug text-muted">{b.kind === "income" ? "Target" : "Budget"} · {budgetWindowText(b)}</p>
              </div>
              <span class="chip {meta.chip} shrink-0">{meta.label}</span>
            </div>
            <div class="mt-3 flex items-end justify-between gap-2">
              <div class="num text-[20px] font-semibold leading-none text-ink">{money(b.spent, b.currency)}</div>
              <div class="text-right text-[10.5px] text-muted">
                <div class="num">of {money(b.effectiveAmount || b.amount, b.currency)}</div>
                <div class="{meta.text} num font-medium">{b.over ? `over ${money(Math.abs(b.remaining), b.currency)}` : `${money(Math.max(0, b.remaining), b.currency)} left`}</div>
              </div>
            </div>
            <div class="mt-2.5 h-2 overflow-hidden rounded-full bg-surface">
              <div class="h-full rounded-full transition-all duration-700 {meta.bar}" style="width:{pct}%"></div>
            </div>
            <div class="mt-3 flex items-center gap-2">
              <button class="btn-accent btn-sm flex-1" onclick={() => onQuickSpend(b)}><Zap size={13} /> Log actual</button>
              <button class="icon-btn !h-8 !w-8" aria-label="Edit budget" onclick={() => onEditBudget(b)}><Pencil size={13} /></button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>

  <!-- Trend + category donut -->
  <div class="grid gap-4 lg:grid-cols-[1.55fr_1fr]">
    <section class="card min-w-0 p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">30-day cash flow</h2>
          <p class="text-[11px] text-muted">Income, spending and net in {base}</p>
        </div>
        <button class="btn-ghost btn-sm" onclick={() => onOpenTab("insights")}>Deep analysis <ArrowUpRight size={13} /></button>
      </div>
      <div class="mt-3">
        <MoneyTrendChart series={daily} currency={base} />
      </div>
    </section>
    <section class="card min-w-0 p-5">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Top spending</h2>
          <p class="text-[11px] text-muted">This month</p>
        </div>
        <button class="btn-ghost btn-sm" onclick={() => onOpenTab("insights")}>Details <ArrowUpRight size={13} /></button>
      </div>
      <div class="mt-4">
        <MoneyDonut slices={topCats.map((c) => ({ label: c.name, amount: c.amount, color: c.color }))} currency={base} centerLabel="Spent" />
      </div>
    </section>
  </div>

  <!-- Wallets / subscriptions / plan -->
  <div class="grid gap-4 lg:grid-cols-3">
    <section class="card min-w-0 p-5">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Where money is</h2>
        <button class="btn-ghost btn-sm" onclick={() => onOpenTab("accounts")}>Accounts <ArrowUpRight size={13} /></button>
      </div>
      {#if wallets.length === 0}
        <p class="mt-3 text-[12px] text-muted">Add a wallet to start tracking balances.</p>
      {:else}
        <div class="mt-3 space-y-2">
          {#each wallets.slice(0, 4) as w (w.id)}
            <div class="flex items-center gap-2.5">
              <span class="h-7 w-1.5 shrink-0 rounded-full" style="background:{w.color}"></span>
              <span class="min-w-0 flex-1">
                <span class="block line-clamp-2 break-words text-[12.5px] font-medium leading-snug text-ink" title={w.name}>{w.name}</span>
                <span class="mt-0.5 block break-words text-[10.5px] leading-snug text-muted">{w.kind} · {w.currency}</span>
              </span>
              <span class="text-right">
                <span class="num block text-[12.5px] font-semibold {w.balance < 0 ? 'text-bad' : 'text-ink'}">{money(w.balance, w.currency)}</span>
                {#if w.currency !== base}<span class="block text-[10px] text-muted">{money(w.balanceBase, base)}</span>{/if}
              </span>
            </div>
          {/each}
        </div>
        {#if wallets.length > 4}<button class="btn-ghost btn-sm mt-2" onclick={() => onOpenTab("accounts")}>+{wallets.length - 4} more wallets</button>{/if}
      {/if}
    </section>

    <section class="card min-w-0 p-5">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Subscriptions</h2>
        <button class="btn-ghost btn-sm" onclick={() => onOpenTab("subscriptions")}>Manage <ArrowUpRight size={13} /></button>
      </div>
      <div class="mt-2 flex items-baseline gap-2">
        <span class="num text-[20px] font-semibold text-ink">{money(overview?.subscriptionMonthly ?? 0, base)}</span>
        <span class="text-[11px] text-muted">/ month</span>
      </div>
      {#if subscriptions.length === 0}
        <p class="mt-2 text-[12px] text-muted">No upcoming renewals tracked.</p>
      {:else}
        <div class="mt-3 space-y-2">
          {#each subscriptions.slice(0, 4) as s (s.id)}
            {@const due = s.daysUntilRenewal ?? 0}
            <div class="flex items-center gap-2.5">
              <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-tealsoft text-teal"><Repeat size={13} /></span>
              <span class="min-w-0 flex-1">
                <span class="block line-clamp-2 break-words text-[12.5px] font-medium leading-snug text-ink" title={s.name}>{s.name}</span>
                <span class="mt-0.5 block break-words text-[10.5px] leading-snug {due <= 3 ? 'text-warn' : 'text-muted'}">{due <= 0 ? "Renews today" : `Renews in ${due}d`} · cancel by {shortDate(s.cancelDeadline)}</span>
              </span>
              <span class="num text-[12px] font-medium text-ink">{money(s.amount, s.currency)}</span>
            </div>
          {/each}
        </div>
      {/if}
    </section>

    <section class="card min-w-0 p-5">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Next 7 days</h2>
        <button class="btn-ghost btn-sm" onclick={() => onOpenTab("plan")}>Plan <ArrowUpRight size={13} /></button>
      </div>
      <div class="mt-3 grid grid-cols-2 gap-2">
        <div class="rounded-xl border border-line bg-surface2/30 p-3">
          <span class="text-[10.5px] font-medium text-muted">Planned in</span>
          <div class="num mt-1 text-[16px] font-semibold text-ok">{money(overview?.planNext7Income ?? 0, base)}</div>
        </div>
        <div class="rounded-xl border border-line bg-surface2/30 p-3">
          <span class="text-[10.5px] font-medium text-muted">Planned out</span>
          <div class="num mt-1 text-[16px] font-semibold text-bad">{money(overview?.planNext7Expense ?? 0, base)}</div>
        </div>
      </div>
      <p class="mt-2 text-[11px] text-muted">Includes planned lines and subscription renewals.</p>
      <button class="btn-secondary btn-sm mt-3 w-full" onclick={() => onOpenTab("plan")}><CalendarDays size={13} /> Open flexible plan</button>
    </section>
  </div>

  <!-- Recent transactions -->
  <section class="card overflow-hidden">
    <div class="flex items-center justify-between gap-2 border-b border-line px-5 py-3.5">
      <h2 class="text-sm font-semibold tracking-[-0.01em]">Recent transactions</h2>
      <button class="btn-ghost btn-sm" onclick={() => onOpenTab("transactions")}>All transactions <ArrowUpRight size={13} /></button>
    </div>
    {#if recent.length === 0}
      <p class="px-5 py-6 text-center text-[12.5px] text-muted">No transactions yet. Add income or an expense to begin.</p>
    {:else}
      <div class="divide-y divide-line">
        {#each recent as t (t.id)}
          {@const title = t.merchant || t.categoryName || (t.kind === "income" ? "Income" : "Expense")}
          {@const meta = `${shortDate(t.date)} · ${t.walletName || "Wallet"}${t.categoryPath ? ` · ${t.categoryPath}` : ""}${t.budgetName ? ` · ${t.budgetName}` : ""}`}
          <div class="flex min-w-0 items-center gap-3 px-4 py-3 sm:px-5">
            <MoneyCategoryIcon icon={t.categoryIcon} color={t.categoryColor || t.walletColor || "#4f46e5"} size={15} tile={32} rounded="rounded-[10px]" />
            <div class="min-w-0 flex-1">
              <div class="truncate text-[12.5px] font-medium text-ink" title={title}>{title}</div>
              <div class="mt-0.5 truncate text-[10.5px] text-muted" title={meta}>{meta}</div>
            </div>
            <div class="min-w-0 shrink-0 text-right">
              <div class="num whitespace-nowrap text-[12.5px] font-semibold {t.kind === 'income' ? 'text-ok' : 'text-ink'}">{t.kind === "income" ? "+" : "−"}{money(t.amount, t.currency)}</div>
              {#if t.currency !== base}<div class="num whitespace-nowrap text-[10px] text-muted" title={`${money(t.baseAmount, base)} in ${base}`}>{money(t.baseAmount, base)}</div>{/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>
