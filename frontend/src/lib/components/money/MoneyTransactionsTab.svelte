<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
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
        <input class="input !py-2 !pl-9" placeholder="Search merchant, note, wallet, category…" bind:value={search} oninput={onSearchInput} />
      </div>
      <button class="btn-secondary btn-sm" onclick={() => onAdd("expense")}><Plus size={13} /> Expense</button>
      <button class="btn-secondary btn-sm" onclick={() => onAdd("income")}><Plus size={13} /> Income</button>
      <button class="btn-ghost btn-sm" onclick={exportCSV} disabled={exportBusy}><ArrowDownToLine size={13} /> CSV</button>
      <button class="btn-ghost btn-sm" onclick={() => fileInput?.click()} disabled={importBusy}><ArrowUpFromLine size={13} /> {importBusy ? "Importing…" : "Import"}</button>
      <input bind:this={fileInput} type="file" accept=".csv,text/csv" class="hidden" onchange={importCSV} />
    </div>
    <div class="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-6">
      <select class="input !py-2 !text-[12px]" bind:value={kind} onchange={() => reload()}>
        <option value="">All kinds</option>
        <option value="expense">Expense</option>
        <option value="income">Income</option>
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={walletId} onchange={() => reload()}>
        <option value={0}>All wallets</option>
        {#each wallets.filter((w) => !w.archived) as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={categoryId} onchange={() => reload()}>
        <option value={0}>All categories</option>
        {#each categories.filter((c) => !c.archived) as c (c.id)}<option value={c.id}>{categoryLabel(c)}</option>{/each}
      </select>
      <select class="input !py-2 !text-[12px]" bind:value={budgetId} onchange={() => reload()}>
        <option value={0}>All budgets</option>
        {#each budgets as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
      </select>
      <div class="flex gap-1.5">
        <input class="input !py-2 !px-2 !text-[11.5px]" type="date" bind:value={from} onchange={() => reload()} aria-label="From date" />
        <input class="input !py-2 !px-2 !text-[11.5px]" type="date" bind:value={to} onchange={() => reload()} aria-label="To date" />
      </div>
      <div class="flex items-center gap-1.5">
        <select class="input !py-2 !text-[12px]" bind:value={sort} onchange={() => reload()}>
          <option value="date_desc">Newest</option>
          <option value="date_asc">Oldest</option>
          <option value="amount_desc">Largest</option>
          <option value="amount_asc">Smallest</option>
        </select>
        {#if hasFilters}<button class="btn-ghost btn-sm !px-2" aria-label="Clear filters" onclick={clearFilters}><X size={14} /></button>{/if}
      </div>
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
          <div class="flex items-center gap-3 px-4 py-3 transition hover:bg-surface2/40">
            <div class="w-12 shrink-0 text-center">
              <div class="num text-[11px] font-semibold text-ink">{shortDate(t.date)}</div>
              <div class="text-[9.5px] text-muted">{t.date.slice(0, 4)}</div>
            </div>
            <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[12px] font-semibold" style="background:{color}1f;color:{color}">{(t.categoryName || t.merchant || "?").slice(0, 1).toUpperCase()}</span>
            <div class="min-w-0 flex-1">
              <div class="truncate text-[12.5px] font-medium text-ink">{t.merchant || t.categoryName || (t.kind === "income" ? "Income" : "Expense")}</div>
              <div class="truncate text-[10.5px] text-muted">
                {t.categoryPath || "Uncategorized"} · {t.walletName}{#if t.budgetName} · <span class="text-accent">{t.budgetName}</span>{/if}
              </div>
            </div>
            <div class="shrink-0 text-right">
              <div class="num text-[12.5px] font-semibold {t.kind === 'income' ? 'text-ok' : 'text-ink'}">{t.kind === "income" ? "+" : "−"}{money(t.amount, t.currency)}</div>
              {#if t.currency !== baseCurrency}<div class="num text-[10px] text-muted">{money(t.baseAmount, baseCurrency)}</div>{/if}
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button class="icon-btn !h-8 !w-8" aria-label="Edit transaction" onclick={() => onEdit(t)}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete transaction" onclick={() => (deleting = t)}><Trash2 size={13} /></button>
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
