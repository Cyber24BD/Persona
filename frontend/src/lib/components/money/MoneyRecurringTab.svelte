<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import MoneyRecurringModal from "./MoneyRecurringModal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { RecurringRule, Wallet, Category, Budget, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { money, shortDate, subscriptionCycleLabel, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { BellRing, Pause, Pencil, Play, Plus, RefreshCw, Repeat, Search, Trash2, TrendingDown, TrendingUp } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    categories = [],
    budgets = [],
    currencies = [],
    baseCurrency = "USD",
    onRefresh,
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    categories: Category[];
    budgets: Budget[];
    currencies?: Currency[];
    baseCurrency?: string;
    onRefresh: () => void;
  } = $props();

  let rules = $state<RecurringRule[]>([]);
  let loading = $state(true);
  let error = $state("");
  let search = $state("");
  let kindFilter = $state("all");
  let activeFilter = $state("all");
  let modal = $state<{ rule: RecurringRule | null } | null>(null);
  let deleting = $state<RecurringRule | null>(null);
  let deleteBusy = $state(false);
  let busyId = $state<number | null>(null);
  let runBusy = $state(false);
  let req = 0;

  const activeWallets = $derived(wallets.filter((w) => !w.archived));
  const filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return rules.filter((r) => {
      if (kindFilter !== "all" && r.kind !== kindFilter) return false;
      if (activeFilter === "active" && !r.active) return false;
      if (activeFilter === "paused" && r.active) return false;
      if (q && !`${r.name} ${r.notes} ${r.walletName} ${r.categoryName}`.toLowerCase().includes(q)) return false;
      return true;
    });
  });
  const base = $derived(baseCurrency || "USD");
  const monthlyIncome = $derived(rules.filter((r) => r.active && r.kind === "income").reduce((s, r) => s + r.monthlyBase, 0));
  const monthlyExpense = $derived(rules.filter((r) => r.active && r.kind === "expense").reduce((s, r) => s + r.monthlyBase, 0));
  const activeCount = $derived(rules.filter((r) => r.active).length);
  const nextRule = $derived.by(() => {
    const active = rules.filter((r) => r.active).sort((a, b) => a.nextDate.localeCompare(b.nextDate));
    return active[0] ?? null;
  });

  async function load() {
    req++;
    const mine = req;
    error = "";
    try {
      const res = await MoneyService.ListRecurringRules({ kind: "", active: "", search: "" });
      if (mine !== req) return;
      rules = res ?? [];
    } catch (e) {
      if (mine === req) error = errorMessage(e);
    } finally {
      if (mine === req) loading = false;
    }
  }

  $effect(() => {
    void refreshKey;
    void load();
  });

  async function afterChange() {
    await load();
    onRefresh();
  }

  async function runDue() {
    if (runBusy) return;
    runBusy = true;
    try {
      const n = await MoneyService.ProcessDueRecurringRulesNow();
      toasts.success(n === 0 ? "No recurring rules due" : `${n} recurring occurrence${n === 1 ? "" : "s"} posted`);
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      runBusy = false;
    }
  }

  async function postNow(r: RecurringRule) {
    if (busyId != null) return;
    busyId = r.id;
    try {
      const res = await MoneyService.PostRecurringRule(r.id, todayISO());
      toasts.success(`Posted ${money(res.transaction.amount, res.transaction.currency)} · next ${shortDate(res.rule.nextDate)}`);
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyId = null;
    }
  }

  async function toggleActive(r: RecurringRule) {
    if (busyId != null) return;
    busyId = r.id;
    try {
      await MoneyService.SetRecurringRuleActive(r.id, !r.active);
      toasts.success(r.active ? "Rule paused" : "Rule resumed");
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyId = null;
    }
  }

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteRecurringRule(deleting.id);
      toasts.success("Recurring rule deleted");
      deleting = null;
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }
</script>

<div class="space-y-4">
  <div class="card grid gap-px overflow-hidden bg-line sm:grid-cols-2 xl:grid-cols-4">
    <div class="bg-surface px-5 py-4">
      <div class="flex items-center gap-1.5 eyebrow"><TrendingUp size={12} /> Recurring income</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none text-ok">{money(monthlyIncome, base)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Normalized per month · {base}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="flex items-center gap-1.5 eyebrow"><TrendingDown size={12} /> Recurring expenses</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none text-bad">{money(monthlyExpense, base)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Normalized per month · {base}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Recurring net</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none {monthlyIncome - monthlyExpense < 0 ? 'text-bad' : 'text-ink'}">{money(monthlyIncome - monthlyExpense, base)}</div>
      <div class="mt-1.5 text-[11px] text-muted">{activeCount} active rule{activeCount === 1 ? "" : "s"}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Next due</div>
      {#if nextRule}
        <div class="num mt-2 text-[22px] font-semibold leading-none {nextRule.daysUntilDue <= 2 ? 'text-warn' : 'text-ink'}">{shortDate(nextRule.nextDate)}</div>
        <div class="mt-1.5 truncate text-[11px] text-muted">{nextRule.name} · {money(nextRule.amount, nextRule.currency)} · {(nextRule.daysUntilDue ?? 0) <= 0 ? "due today" : `in ${nextRule.daysUntilDue}d`}</div>
      {:else}
        <div class="num mt-2 text-[22px] font-semibold leading-none text-muted">—</div>
        <div class="mt-1.5 text-[11px] text-muted">Nothing scheduled</div>
      {/if}
    </div>
  </div>

  <div class="card flex flex-wrap items-center gap-2 p-4">
    <div class="relative min-w-[180px] flex-1">
      <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !py-2 !pl-9" placeholder="Search recurring rules…" bind:value={search} />
    </div>
    <div class="flex flex-wrap items-center gap-1.5">
      {#each [["all", "All"], ["income", "Income"], ["expense", "Expense"]] as [id, label]}
        <button class="btn-sm btn {kindFilter === id ? 'border border-accent/35 bg-accentsoft text-ink' : 'btn-secondary'}" onclick={() => (kindFilter = id)}>{label}</button>
      {/each}
      <select class="input !w-auto !py-1.5 !text-[12px]" bind:value={activeFilter}>
        <option value="all">Any status</option>
        <option value="active">Active</option>
        <option value="paused">Paused</option>
      </select>
    </div>
    <button class="btn-ghost btn-sm" onclick={runDue} disabled={runBusy}><RefreshCw size={13} /> {runBusy ? "Running…" : "Run due"}</button>
    <button class="btn-accent btn-sm" onclick={() => (modal = { rule: null })}><Plus size={13} /> New rule</button>
  </div>

  {#if error}
    <div class="card flex items-center justify-between gap-3 border-bad/25 p-4 text-[12.5px] text-bad"><span>{error}</span><button class="btn-secondary btn-sm" onclick={() => load()}>Retry</button></div>
  {/if}

  {#if loading && rules.length === 0}
    <div class="card px-5 py-12 text-center text-[12.5px] text-muted">Loading recurring rules…</div>
  {:else if filtered.length === 0}
    <div class="card px-5 py-12 text-center">
      <span class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-accentsoft text-accent"><Repeat size={20} /></span>
      <p class="mt-3 text-[13px] font-medium text-ink">{rules.length === 0 ? "No recurring income or expenses yet" : "Nothing in this filter"}</p>
      {#if rules.length === 0}<p class="mt-1 text-[12px] text-muted">Salary, rent, utility bills and allowances can auto-post on schedule or be posted with one tap.</p><button class="btn-accent btn-sm mt-4" onclick={() => (modal = { rule: null })}><Plus size={13} /> New recurring rule</button>{/if}
    </div>
  {:else}
    <div class="grid gap-4 lg:grid-cols-2">
      {#each filtered as r (r.id)}
        <section class="card p-5 {r.active ? '' : 'opacity-70'}" style="border-left:3px solid {r.color || (r.kind === 'income' ? '#157f52' : '#b4291f')}">
          <div class="flex items-start justify-between gap-3">
            <div class="flex min-w-0 items-center gap-2.5">
              {#if r.categoryId > 0}
                <MoneyCategoryIcon icon={r.categoryIcon} color={r.categoryColor || r.color || "#4f46e5"} size={16} tile={36} rounded="rounded-[11px]" />
              {:else}
                <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl" style="background:{(r.color || '#4f46e5')}1f;color:{r.color || '#4f46e5'}"><Repeat size={16} /></span>
              {/if}
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-1.5">
                  <h3 class="line-clamp-2 break-words text-[14px] font-semibold leading-snug text-ink" title={r.name}>{r.name}</h3>
                  <span class="chip {r.kind === 'income' ? 'chip-ok' : 'chip-bad'}">{r.kind}</span>
                  {#if !r.active}<span class="chip chip-neutral">Paused</span>{/if}
                  {#if r.autoPost}<span class="chip chip-violet">Auto-post</span>{/if}
                  {#if r.notify && r.active}<span class="chip chip-teal"><BellRing size={10} /> Reminder</span>{/if}
                </div>
                <p class="mt-0.5 line-clamp-2 break-words text-[11px] leading-snug text-muted" title={`${subscriptionCycleLabel(r.frequency, r.intervalCount, r.customDays)}${r.walletName ? ` · ${r.walletName}` : ""}${r.categoryName ? ` · ${r.categoryName}` : ""}${r.budgetName ? ` · ${r.budgetName}` : ""}`}>{subscriptionCycleLabel(r.frequency, r.intervalCount, r.customDays)}{r.walletName ? ` · ${r.walletName}` : ""}{r.categoryName ? ` · ${r.categoryName}` : ""}{r.budgetName ? ` · ${r.budgetName}` : ""}</p>
              </div>
            </div>
            <div class="shrink-0 text-right">
              <div class="num text-[22px] font-semibold leading-none {r.kind === 'income' ? 'text-ok' : 'text-ink'}">{r.kind === "income" ? "+" : "−"}{money(r.amount, r.currency)}</div>
              {#if r.currency !== base}<div class="num mt-1 text-[10.5px] text-muted">{money(r.monthlyBase, base)}/mo</div>{/if}
            </div>
          </div>

          <div class="mt-4 grid gap-2 sm:grid-cols-2">
            <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2">
              <div class="text-[10.5px] text-muted">Next due</div>
              <div class="num mt-0.5 text-[12.5px] font-medium text-ink">{shortDate(r.nextDate, true)}</div>
              <div class="text-[10.5px] {(r.daysUntilDue ?? 0) <= 2 ? 'text-warn' : 'text-muted'}">{!r.active ? "Paused" : (r.daysUntilDue ?? 0) <= 0 ? "Due today" : `in ${r.daysUntilDue} day${r.daysUntilDue === 1 ? "" : "s"}`}{r.endDate ? ` · ends ${shortDate(r.endDate)}` : ""}</div>
            </div>
            <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2">
              <div class="text-[10.5px] text-muted">Last posted</div>
              <div class="num mt-0.5 text-[12.5px] font-medium text-ink">{r.lastPostedDate ? shortDate(r.lastPostedDate, true) : "Never"}</div>
              <div class="truncate text-[10.5px] text-muted">{r.notify ? `Remind ${r.reminderDays}d before` : "Reminders off"}</div>
            </div>
          </div>

          <div class="mt-4 flex flex-wrap items-center gap-2">
            <button class="btn-accent btn-sm" onclick={() => postNow(r)} disabled={busyId === r.id}><Play size={12} /> {busyId === r.id ? "Posting…" : "Post now"}</button>
            <button class="btn-secondary btn-sm" onclick={() => toggleActive(r)} disabled={busyId === r.id}>{#if r.active}<Pause size={12} /> Pause{:else}<Play size={12} /> Resume{/if}</button>
            <div class="ml-auto flex items-center gap-1">
              <button class="icon-btn !h-8 !w-8" aria-label="Edit recurring rule" onclick={() => (modal = { rule: r })}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete recurring rule" onclick={() => (deleting = r)}><Trash2 size={13} /></button>
            </div>
          </div>
          {#if r.notes}<p class="mt-2 rounded-lg bg-surface2/40 px-3 py-2 text-[11.5px] leading-relaxed text-muted">{r.notes}</p>{/if}
        </section>
      {/each}
    </div>
  {/if}
</div>

{#if modal}
  <MoneyRecurringModal
    rule={modal.rule}
    wallets={activeWallets}
    {categories}
    {budgets}
    {currencies}
    {baseCurrency}
    onclose={() => (modal = null)}
    onsaved={() => void afterChange()}
  />
{/if}
{#if deleting}
  <ConfirmDialog
    title="Delete recurring rule?"
    message={`${deleting.name}. Transactions already posted stay in the ledger; future auto-posts and reminders stop.`}
    confirmLabel="Delete rule"
    busy={deleteBusy}
    onconfirm={remove}
    onclose={() => (deleting = null)}
  />
{/if}
