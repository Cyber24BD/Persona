<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import MoneyOverviewTab from "../components/money/MoneyOverviewTab.svelte";
  import MoneyTransactionsTab from "../components/money/MoneyTransactionsTab.svelte";
  import MoneyBudgetsTab from "../components/money/MoneyBudgetsTab.svelte";
  import MoneyPlanTab from "../components/money/MoneyPlanTab.svelte";
  import MoneyAccountsTab from "../components/money/MoneyAccountsTab.svelte";
  import MoneySubscriptionsTab from "../components/money/MoneySubscriptionsTab.svelte";
  import MoneyRecurringTab from "../components/money/MoneyRecurringTab.svelte";
  import MoneyInsightsTab from "../components/money/MoneyInsightsTab.svelte";
  import MoneyCategoriesTab from "../components/money/MoneyCategoriesTab.svelte";
  import MoneyCurrenciesTab from "../components/money/MoneyCurrenciesTab.svelte";
  import MoneyTransactionModal from "../components/money/MoneyTransactionModal.svelte";
  import MoneyBudgetModal from "../components/money/MoneyBudgetModal.svelte";
  import MoneyQuickSpendModal from "../components/money/MoneyQuickSpendModal.svelte";
  import MoneyWalletModal from "../components/money/MoneyWalletModal.svelte";
  import MoneyCategoryModal from "../components/money/MoneyCategoryModal.svelte";
  import * as MoneyService from "../../../bindings/persona/moneyservice";
  import type {
    Settings,
    Currency,
    Wallet,
    Category,
    Budget,
    BudgetStatus,
    BudgetSpendResult,
    Overview,
    Transaction,
    TransactionInput,
  } from "../../../bindings/persona/internal/modules/money/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { money, budgetWindowText, todayISO } from "../money";
  import {
    CalendarClock,
    CalendarRange,
    ChartColumn,
    ChartLine,
    CircleDollarSign,
    Coins,
    Landmark,
    Plus,
    ReceiptText,
    Repeat,
    Target,
    Zap,
  } from "lucide-svelte";

  type Tab = "overview" | "transactions" | "budgets" | "plan" | "accounts" | "subscriptions" | "recurring" | "insights" | "categories" | "currencies";

  const tabs: { id: Tab; label: string; icon: any }[] = [
    { id: "overview", label: "Overview", icon: ChartColumn },
    { id: "transactions", label: "Transactions", icon: ReceiptText },
    { id: "budgets", label: "Budgets", icon: Target },
    { id: "plan", label: "Plan", icon: CalendarRange },
    { id: "accounts", label: "Accounts", icon: Landmark },
    { id: "subscriptions", label: "Subscriptions", icon: Repeat },
    { id: "recurring", label: "Recurring", icon: CalendarClock },
    { id: "insights", label: "Insights", icon: ChartLine },
    { id: "categories", label: "Categories", icon: Coins },
    { id: "currencies", label: "Currencies", icon: CircleDollarSign },
  ];

  function loadTab(): Tab {
    try {
      const raw = localStorage.getItem("persona-money-tab");
      if (raw && tabs.some((t) => t.id === raw)) return raw as Tab;
    } catch {
      // storage is optional
    }
    return "overview";
  }

  let tab = $state<Tab>(loadTab());
  let coreLoading = $state(true);
  let coreRefreshing = $state(false);
  let coreError = $state("");
  let refreshKey = $state(0);

  let settings = $state<Settings | null>(null);
  let currencies = $state<Currency[]>([]);
  let wallets = $state<Wallet[]>([]);
  let categories = $state<Category[]>([]);
  let budgets = $state<Budget[]>([]);
  let budgetStatuses = $state<BudgetStatus[]>([]);
  let overview = $state<Overview | null>(null);
  let loadSeq = 0;
  let changeTimer: ReturnType<typeof setTimeout> | undefined;

  let txModal = $state<{ tx: Transaction | null; defaults: Partial<TransactionInput> | null } | null>(null);
  let budgetModal = $state<{ budget: Budget | null; defaults: any | null } | null>(null);
  let quickSpend = $state<BudgetStatus | null>(null);
  let walletModal = $state<{ wallet: Wallet | null } | null>(null);
  let categoryModal = $state<{ category: Category | null; defaults: { kind: string; parentId: number } } | null>(null);

  const baseCurrency = $derived(settings?.baseCurrency || "USD");
  const activeCurrencies = $derived(currencies ?? []);
  const activeWallets = $derived((wallets ?? []).filter((w) => !w.archived));
  const activeCategories = $derived((categories ?? []).filter((c) => !c.archived));
  const tonightBudgets = $derived((budgetStatuses ?? []).filter((b) => b.activeNow && b.autoShow));

  async function loadCore(silent = false) {
    loadSeq++;
    const mine = loadSeq;
    if (silent) coreRefreshing = true;
    else coreLoading = true;
    coreError = "";
    try {
      const [st, cur, wal, cats, bud, stats, ov] = await Promise.all([
        MoneyService.GetMoneySettings(),
        MoneyService.ListCurrencies(),
        MoneyService.ListWallets(true),
        MoneyService.ListCategories(true),
        MoneyService.ListBudgets(),
        MoneyService.BudgetStatuses(),
        MoneyService.GetMoneyOverview(),
      ]);
      if (mine !== loadSeq) return;
      settings = st;
      currencies = cur ?? [];
      wallets = wal ?? [];
      categories = cats ?? [];
      budgets = bud ?? [];
      budgetStatuses = stats ?? [];
      overview = ov;
    } catch (e) {
      if (mine !== loadSeq) return;
      coreError = errorMessage(e);
      if (silent) toasts.error(coreError);
    } finally {
      if (mine === loadSeq) {
        coreLoading = false;
        coreRefreshing = false;
      }
    }
  }

  onMount(() => {
    void loadCore();
    const off = onChanged((e) => {
      if (e.module !== "money") return;
      if (changeTimer) clearTimeout(changeTimer);
      changeTimer = setTimeout(() => {
        refreshKey += 1;
        void loadCore(true);
      }, 120);
    });
    return () => {
      off();
      loadSeq++;
      if (changeTimer) clearTimeout(changeTimer);
    };
  });

  function onRefresh() {
    refreshKey += 1;
    void loadCore(true);
  }

  async function afterModalSave() {
    refreshKey += 1;
    await loadCore(true);
  }

  function selectTab(next: Tab) {
    tab = next;
    try {
      localStorage.setItem("persona-money-tab", next);
    } catch {
      // optional
    }
  }

  function openAddTx(kind = "expense") {
    if (activeWallets.length === 0) {
      toasts.info("Add a wallet first");
      walletModal = { wallet: null };
      return;
    }
    txModal = { tx: null, defaults: { kind, date: todayISO() } };
  }

  function openEditTx(tx: Transaction) {
    txModal = { tx, defaults: null };
  }

  function openNewBudget() {
    budgetModal = { budget: null, defaults: null };
  }

  function openEditBudget(b: Budget) {
    budgetModal = { budget: b, defaults: null };
  }

  function openNewWallet() {
    walletModal = { wallet: null };
  }

  function openEditWallet(w: Wallet) {
    walletModal = { wallet: w };
  }

  function openNewCategory(kind: string, parentId: number) {
    categoryModal = { category: null, defaults: { kind, parentId } };
  }

  function openEditCategory(c: Category) {
    categoryModal = { category: c, defaults: { kind: c.kind, parentId: c.parentId } };
  }

  function onSpent(res: BudgetSpendResult) {
    void res;
    onRefresh();
  }

  function onBudgetQuick(status: BudgetStatus) {
    if (activeWallets.length === 0) {
      toasts.info("Add a wallet first");
      walletModal = { wallet: null };
      return;
    }
    quickSpend = status;
  }
</script>

<PageHeader eyebrow="Personal finance" title="Money">
  {#snippet actions()}
    {#if coreRefreshing}<span class="text-[11px] text-muted">Refreshing…</span>{/if}
    <button class="btn-secondary btn-sm" onclick={() => openAddTx("income")}><Plus size={13} /> Income</button>
    <button class="btn-accent btn-sm" onclick={() => openAddTx("expense")}><Plus size={13} /> Expense</button>
  {/snippet}
</PageHeader>

{#if coreLoading && !overview}
  <div class="card animate-pulse px-5 py-16 text-center text-[12.5px] text-muted">Opening your money workspace…</div>
{:else if coreError && !overview}
  <div class="card flex flex-wrap items-center justify-between gap-3 border-bad/25 p-5">
    <div>
      <p class="text-[13px] font-semibold text-ink">Could not load Money</p>
      <p class="mt-1 text-[12px] text-bad">{coreError}</p>
    </div>
    <button class="btn-secondary btn-sm" onclick={() => loadCore()}>Try again</button>
  </div>
{:else}
  <!-- Tabs -->
  <div class="mb-4 flex items-center gap-1 overflow-x-auto border-b border-line pb-px">
    {#each tabs as t (t.id)}
      {@const Icon = t.icon}
      <button
        class="flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2 text-[12.5px] font-medium transition {tab === t.id ? 'border-accent text-ink' : 'border-transparent text-muted hover:text-ink'}"
        onclick={() => selectTab(t.id)}
        aria-current={tab === t.id ? "page" : undefined}
      >
        <Icon size={14} />
        <span>{t.label}</span>
      </button>
    {/each}
  </div>

  <!-- Auto-show banner when a budget window is active and user is on another tab -->
  {#if tonightBudgets.length > 0 && tab !== "overview" && tab !== "budgets"}
    {@const b = tonightBudgets[0]}
    <div class="mb-4 flex min-w-0 flex-col gap-3 rounded-xl border border-warn/25 bg-warnsoft/70 px-4 py-3 sm:flex-row sm:items-center">
      <div class="flex min-w-0 flex-1 items-start gap-3 sm:items-center">
        <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-surface text-warn shadow-sm"><Zap size={15} /></span>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-1.5 text-[13px] font-semibold text-ink">
            <span class="min-w-0 break-words leading-snug" title={b.name}>{b.name}</span>
            <span class="chip chip-warn shrink-0">{b.activeNow ? "Active now" : "Upcoming"}</span>
          </div>
          <div class="mt-1 break-words text-[11px] leading-snug text-muted" title={`${money(b.spent, b.currency)} of ${money(b.effectiveAmount || b.amount, b.currency)} · ${budgetWindowText(b)}`}>{money(b.spent, b.currency)} of {money(b.effectiveAmount || b.amount, b.currency)} · {budgetWindowText(b)}{tonightBudgets.length > 1 ? ` · +${tonightBudgets.length - 1} more` : ""}</div>
        </div>
      </div>
      <div class="flex shrink-0 items-center gap-2 sm:ml-auto">
        <button class="btn-accent btn-sm min-w-0 flex-1 sm:flex-none" onclick={() => onBudgetQuick(b)}><Zap size={13} /> Log actual</button>
        <button class="btn-secondary btn-sm min-w-0 flex-1 sm:flex-none" onclick={() => selectTab("budgets")}>Budgets</button>
      </div>
    </div>
  {/if}

  <div class="money-tab-in">
    {#if tab === "overview"}
      <MoneyOverviewTab
        {overview}
        onQuickSpend={onBudgetQuick}
        onEditBudget={openEditBudget}
        onNewBudget={openNewBudget}
        onOpenTab={(next) => selectTab(next as Tab)}
      />
    {:else if tab === "transactions"}
      <MoneyTransactionsTab
        {refreshKey}
        wallets={activeWallets}
        categories={activeCategories}
        {budgets}
        {baseCurrency}
        onAdd={openAddTx}
        onEdit={openEditTx}
        {onRefresh}
      />
    {:else if tab === "budgets"}
      <MoneyBudgetsTab
        {refreshKey}
        {budgets}
        statuses={budgetStatuses}
        onNew={openNewBudget}
        onEdit={openEditBudget}
        onQuickSpend={onBudgetQuick}
        {onRefresh}
      />
    {:else if tab === "plan"}
      <MoneyPlanTab
        {refreshKey}
        wallets={activeWallets}
        categories={activeCategories}
        {budgets}
        currencies={activeCurrencies}
        {baseCurrency}
        {onRefresh}
      />
    {:else if tab === "accounts"}
      <MoneyAccountsTab
        {refreshKey}
        wallets={wallets}
        {baseCurrency}
        onNewWallet={openNewWallet}
        onEditWallet={openEditWallet}
        onOpenCurrencies={() => selectTab("currencies")}
        {onRefresh}
      />
    {:else if tab === "subscriptions"}
      <MoneySubscriptionsTab
        {refreshKey}
        wallets={activeWallets}
        categories={activeCategories}
        currencies={activeCurrencies}
        {baseCurrency}
        {onRefresh}
      />
    {:else if tab === "recurring"}
      <MoneyRecurringTab
        {refreshKey}
        wallets={activeWallets}
        categories={activeCategories}
        {budgets}
        currencies={activeCurrencies}
        {baseCurrency}
        {onRefresh}
      />
    {:else if tab === "insights"}
      <MoneyInsightsTab
        {refreshKey}
        wallets={activeWallets}
        categories={activeCategories}
        currencies={activeCurrencies}
        {baseCurrency}
      />
    {:else if tab === "categories"}
      <MoneyCategoriesTab
        {refreshKey}
        categories={categories}
        onNew={openNewCategory}
        onEdit={openEditCategory}
        {onRefresh}
      />
    {:else if tab === "currencies"}
      <MoneyCurrenciesTab
        {refreshKey}
        {settings}
        currencies={activeCurrencies}
        {baseCurrency}
        {onRefresh}
      />
    {/if}
  </div>
{/if}

{#if txModal}
  <MoneyTransactionModal
    transaction={txModal.tx}
    defaults={txModal.defaults}
    wallets={activeWallets}
    categories={activeCategories}
    {budgets}
    onclose={() => (txModal = null)}
    onsaved={afterModalSave}
  />
{/if}
{#if budgetModal}
  <MoneyBudgetModal
    budget={budgetModal.budget}
    defaults={budgetModal.defaults}
    categories={activeCategories}
    wallets={activeWallets}
    currencies={activeCurrencies}
    {baseCurrency}
    onclose={() => (budgetModal = null)}
    onsaved={afterModalSave}
  />
{/if}
{#if quickSpend}
  <MoneyQuickSpendModal
    status={quickSpend}
    wallets={activeWallets}
    onclose={() => (quickSpend = null)}
    onsaved={onSpent}
  />
{/if}
{#if walletModal}
  <MoneyWalletModal
    wallet={walletModal.wallet}
    currencies={activeCurrencies}
    {baseCurrency}
    onclose={() => (walletModal = null)}
    onsaved={afterModalSave}
  />
{/if}
{#if categoryModal}
  <MoneyCategoryModal
    category={categoryModal.category}
    categories={categories}
    defaultKind={categoryModal.defaults.kind}
    defaultParentId={categoryModal.defaults.parentId}
    onclose={() => (categoryModal = null)}
    onsaved={afterModalSave}
  />
{/if}

<style>
  .money-tab-in {
    animation: money-tab-in 260ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  @keyframes money-tab-in {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .money-tab-in {
      animation: none;
    }
  }
</style>
