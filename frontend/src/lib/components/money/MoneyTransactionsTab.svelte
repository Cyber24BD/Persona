<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Transaction, TransactionFilter, TransactionPage, Wallet, Category, Budget } from "../../../../bindings/persona/internal/modules/money/models";
  import { categoryLabel, money, shortDate } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { readFileText } from "../../notes";
  import { ArrowDownToLine, ArrowUpFromLine, ChevronLeft, ChevronRight, Pencil, Plus, Search, Trash2, X } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    categories = [],
    budgets = [],
    baseCurrency = "USD",
    onAdd,
    onEdit,
    onRefresh,
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    categories: Category[];
    budgets: Budget[];
    baseCurrency?: string;
    onAdd: (kind: string) => void;
    onEdit: (tx: Transaction) => void;
    onRefresh: () => void;
  } = $props();

  let page = $state<TransactionPage | null>(null);
  let loading = $state(true);
  let error = $state("");
  let search = $state("");
  let kind = $state("");
  let walletId = $state(0);
  let categoryId = $state(0);
  let budgetId = $state(0);
  let from = $state("");
  let to = $state("");
  let sort = $state("date_desc");
  let limit = 50;
  let offset = $state(0);
  let req = 0;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let deleting = $state<Transaction | null>(null);
  let deleteBusy = $state(false);
  let importBusy = $state(false);
  let exportBusy = $state(false);
  let fileInput: HTMLInputElement | undefined = $state();

  const items = $derived(page?.items ?? []);
  const total = $derived(page?.total ?? 0);
  const pageEnd = $derived(Math.min(total, offset + limit));

  function filter(): TransactionFilter {
    return {
      kind,
      walletId: Number(walletId) || 0,
      categoryId: Number(categoryId) || 0,
      includeSubcategories: true,
      budgetId: Number(budgetId) || 0,
      from,
      to,
      search: search.trim(),
      currency: "",
      minAmount: 0,
      maxAmount: 0,
      sort,
      limit,
      offset,
    };
  }

  async function load(silent = false) {
    req++;
    const mine = req;
    if (!silent && !page) loading = true;
    error = "";
    try {
      const res = await MoneyService.ListTransactions(filter());
      if (mine !== req) return;
      page = res;
    } catch (e) {
      if (mine !== req) return;
      error = errorMessage(e);
    } finally {
      if (mine === req) loading = false;
    }
  }

  function reload(resetOffset = true) {
    if (resetOffset) offset = 0;
    void load(true);
    onRefresh();
  }

  $effect(() => {
    void refreshKey;
    void load(true);
  });

  function onSearchInput() {
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => reload(), 260);
  }

  function clearFilters() {
    search = "";
    kind = "";
    walletId = 0;
    categoryId = 0;
    budgetId = 0;
    from = "";
    to = "";
    sort = "date_desc";
    reload();
  }

  function go(delta: number) {
    const next = Math.max(0, Math.min(Math.max(0, total - 1), offset + delta * limit));
    if (next === offset) return;
    offset = next;
    void load(true);
  }

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteTransaction(deleting.id);
      toasts.success("Transaction deleted");
      deleting = null;
      await load(true);
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function exportCSV() {
    if (exportBusy) return;
    exportBusy = true;
    try {
      const res = await MoneyService.ExportTransactionsCSV({ ...filter(), limit: 0, offset: 0 });
      toasts.success(`Exported ${res.count} rows to exports/${res.fileName}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      exportBusy = false;
    }
  }

  async function importCSV(ev: Event) {
    const input = ev.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file || importBusy) return;
    importBusy = true;
    try {
      const raw = await readFileText(file);
      const res = await MoneyService.ImportTransactionsCSV(raw, "");
      const parts = [`${res.created} imported`];
      if (res.skipped) parts.push(`${res.skipped} skipped`);
      if (res.failed) parts.push(`${res.failed} failed`);
      if (res.failed > 0) toasts.info(`CSV: ${parts.join(", ")}${res.messages?.length ? ` · ${res.messages[0]}` : ""}`);
      else toasts.success(`CSV: ${parts.join(", ")}`);
      await load(true);
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      importBusy = false;
    }
  }

  const hasFilters = $derived(!!(search.trim() || kind || walletId || categoryId || budgetId || from || to));
</script>

<div class="space-y-4">
  <div class="card p-4">
    <div class="flex flex-wrap items-center gap-2">
      <div class="relative min-w-[180px] flex-1">
        <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
        <input class="input !py-2 !pl-9" placeholder="Search transactions…" bind:value={search} oninput={onSearchInput} />
      </div>
      <button class="btn-secondary btn-sm" onclick={() => onAdd("expense")}><Plus size={13} /> Expense</button>
      <button class="btn-secondary btn-sm" onclick={() => onAdd("income")}><Plus size={13} /> Income</button>
      <button class="btn-ghost btn-sm" onclick={exportCSV} disabled={exportBusy}><ArrowDownToLine size={13} /> CSV</button>
      <button class="btn-ghost btn-sm" onclick={() => fileInput?.click()} disabled={importBusy}><ArrowUpFromLine size={13} /> {importBusy ? "Importing…" : "Import"}</button>
      <input bind:this={fileInput} type="file" accept=".csv,text/csv" class="hidden" onchange={importCSV} />
    </div>
    <div class="mt-3 grid grid-cols-2 gap-2 xl:grid-cols-4">
      <select class="input !py-2 !text-[12px]" bind:value={kind} onchange={() => reload()} aria-label="Transaction kind">
        <option value="">All kinds</option>
        <option value="expense">Expense</option>
        <option value="income">Income</option>
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={walletId} onchange={() => reload()} aria-label="Wallet filter">
        <option value={0}>All wallets</option>
        {#each wallets.filter((w) => !w.archived) as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={categoryId} onchange={() => reload()} aria-label="Category filter">
        <option value={0}>All categories</option>
        {#each categories.filter((c) => !c.archived) as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{categoryLabel(c)}</option>{/each}
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={budgetId} onchange={() => reload()} aria-label="Budget filter">
        <option value={0}>All budgets</option>
        {#each budgets as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
      </select>
      <div class="col-span-2 grid grid-cols-2 gap-1.5">
        <input class="input min-w-0 !py-2 !px-2 !text-[11.5px]" type="date" bind:value={from} onchange={() => reload()} aria-label="From date" />
        <input class="input min-w-0 !py-2 !px-2 !text-[11.5px]" type="date" bind:value={to} onchange={() => reload()} aria-label="To date" />
      </div>
      <div class="flex min-w-0 items-center gap-1.5">
        <select class="input min-w-0 !py-2 !text-[12px]" bind:value={sort} onchange={() => reload()} aria-label="Sort transactions">
          <option value="date_desc">Newest</option>
          <option value="date_asc">Oldest</option>
          <option value="amount_desc">Largest</option>
          <option value="amount_asc">Smallest</option>
        </select>
        {#if hasFilters}<button class="icon-btn !h-9 !w-9 shrink-0 hover:!border-bad/35 hover:!text-bad" aria-label="Clear filters" title="Clear filters" onclick={clearFilters}><X size={14} /></button>{/if}
      </div>
      {#if hasFilters}
        <div class="hidden items-center justify-end text-[11px] text-muted xl:flex">
          <button class="btn-ghost btn-sm" onclick={clearFilters}><X size={12} /> Clear filters</button>
        </div>
      {/if}
    </div>
  </div>

  {#if error}
    <div class="card flex items-center justify-between gap-3 border-bad/25 p-4 text-[12.5px] text-bad"><span>{error}</span><button class="btn-secondary btn-sm" onclick={() => load()}>Retry</button></div>
  {/if}

  <div class="card overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-2.5 text-[11px] text-muted">
      <span>{#if loading && !page}Loading…{:else}{total === 0 ? "0 transactions" : `${offset + 1}–${pageEnd} of ${total}`}{/if}</span>
      <div class="flex items-center gap-1.5">
        <button class="btn-ghost btn-sm" onclick={() => go(-1)} disabled={offset <= 0 || loading}><ChevronLeft size={14} /> Prev</button>
        <button class="btn-ghost btn-sm" onclick={() => go(1)} disabled={pageEnd >= total || loading}>Next <ChevronRight size={14} /></button>
      </div>
    </div>
    {#if !loading && items.length === 0}
      <div class="px-5 py-10 text-center">
        <p class="text-[13px] font-medium text-ink">{hasFilters ? "No matching transactions" : "No transactions yet"}</p>
        <p class="mt-1 text-[12px] text-muted">{hasFilters ? "Try clearing filters." : "Add an expense or income, or import a CSV."}</p>
        {#if hasFilters}<button class="btn-secondary btn-sm mt-3" onclick={clearFilters}>Clear filters</button>{/if}
      </div>
    {:else}
      <div class="divide-y divide-line">
        {#each items as t (t.id)}
          {@const color = t.categoryColor || t.walletColor || "#4f46e5"}
          {@const title = t.merchant || t.categoryName || (t.kind === "income" ? "Income" : "Expense")}
          {@const meta = `${t.kind === "income" ? "Income" : "Expense"} · ${t.categoryPath || t.categoryName || "Uncategorized"} · ${t.walletName || "Wallet"}`}
          <div class="flex min-w-0 items-start gap-3 px-4 py-3 transition hover:bg-surface2/40">
            <MoneyCategoryIcon icon={t.categoryIcon} color={color} size={16} tile={34} rounded="rounded-[10px]" className="mt-0.5" />
            <div class="min-w-0 flex-1">
              <div class="flex min-w-0 items-start justify-between gap-3">
                <div class="min-w-0 flex-1">
                  <div class="line-clamp-2 break-words text-[13px] font-medium leading-snug text-ink" title={title}>{title}</div>
                  <div class="mt-1 line-clamp-2 break-words text-[11px] leading-snug text-muted" title={meta}>{meta}</div>
                </div>
                <div class="shrink-0 text-right">
                  <div class="num inline-flex items-baseline justify-end gap-1 text-[13px] font-semibold {t.kind === 'income' ? 'text-ok' : 'text-ink'}">
                    <span aria-hidden="true">{t.kind === "income" ? "+" : "−"}</span>
                    <span>{money(t.amount, t.currency)}</span>
                  </div>
                  {#if t.currency !== baseCurrency}<div class="num mt-0.5 text-[10px] text-muted" title={`${money(t.baseAmount, baseCurrency)} in ${baseCurrency}`}>{money(t.baseAmount, baseCurrency)}</div>{/if}
                </div>
              </div>
              <div class="mt-2 flex min-w-0 items-center justify-between gap-2">
                <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[10.5px] text-muted">
                  <span class="num whitespace-nowrap">{shortDate(t.date, true)}</span>
                  {#if t.budgetName}<span class="min-w-0 truncate text-accent" title={`Budget: ${t.budgetName}`}>Budget: {t.budgetName}</span>{/if}
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <button class="icon-btn !h-9 !w-9 sm:!h-8 sm:!w-8" aria-label="Edit transaction" title="Edit transaction" onclick={() => onEdit(t)}><Pencil size={14} /></button>
                  <button class="icon-btn !h-9 !w-9 hover:!border-bad/40 hover:!text-bad sm:!h-8 sm:!w-8" aria-label="Delete transaction" title="Delete transaction" onclick={() => (deleting = t)}><Trash2 size={14} /></button>
                </div>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#if deleting}
    <ConfirmDialog
      title="Delete transaction?"
      message={`${deleting.merchant || deleting.categoryName || "This transaction"} · ${money(deleting.amount, deleting.currency)} on ${shortDate(deleting.date)}. Wallet balance will update automatically.`}
      confirmLabel="Delete"
      busy={deleteBusy}
      onconfirm={remove}
      onclose={() => (deleting = null)}
    />
  {/if}
</div>
