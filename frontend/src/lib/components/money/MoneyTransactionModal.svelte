<script lang="ts">
  import Modal from "../Modal.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Transaction, TransactionInput, Wallet, Category, Budget } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetStatusMeta, budgetsForTransaction, categoryOptions, defaultTransactionInput, money, moneyInputValue, transactionToInput } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    transaction = null,
    defaults = null,
    wallets = [],
    categories = [],
    budgets = [],
    onclose,
    onsaved,
  }: {
    transaction?: Transaction | null;
    defaults?: Partial<TransactionInput> | null;
    wallets: Wallet[];
    categories: Category[];
    budgets: Budget[];
    onclose: () => void;
    onsaved: (tx: Transaction) => void | Promise<void>;
  } = $props();

  function initial(): TransactionInput {
    if (transaction) return transactionToInput(transaction);
    const base = defaultTransactionInput(wallets, categories, defaults?.kind || "expense", defaults?.walletId || 0);
    return { ...base, ...(defaults ?? {}) };
  }

  let form = $state<TransactionInput>(initial());
  let busy = $state(false);
  let error = $state("");
  const wallet = $derived(wallets.find((w) => w.id === form.walletId));
  const cats = $derived(categoryOptions(categories, form.kind));
  const budgetsAvailable = $derived(budgetsForTransaction(budgets, form.kind));
  const selectedBudget = $derived(budgets.find((b) => b.id === form.budgetId));
  const selectedCategory = $derived(categories.find((c) => c.id === form.categoryId));

  function setKind(kind: string) {
    form.kind = kind;
    if (form.budgetId) {
      const b = budgets.find((x) => x.id === form.budgetId);
      if (!b || b.kind !== kind) form.budgetId = 0;
    }
    const chosen = categories.find((c) => c.id === form.categoryId);
    if (chosen && chosen.kind !== "both" && chosen.kind !== kind) form.categoryId = 0;
  }

  function pickWallet(id: number) {
    form.walletId = id;
    const w = wallets.find((x) => x.id === id);
    if (w) form.currency = w.currency;
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!form.walletId) {
      error = "Create a wallet first.";
      return;
    }
    if (!Number.isFinite(Number(form.amount)) || Number(form.amount) <= 0) {
      error = "Enter an amount greater than zero.";
      return;
    }
    busy = true;
    try {
      const payload: TransactionInput = { ...form, amount: Number(form.amount), walletId: Number(form.walletId), categoryId: Number(form.categoryId) || 0, budgetId: Number(form.budgetId) || 0 };
      const saved = transaction ? await MoneyService.UpdateTransaction(payload) : await MoneyService.CreateTransaction(payload);
      toasts.success(transaction ? "Transaction updated" : `${form.kind === "income" ? "Income" : "Expense"} added`);
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={transaction ? "Edit transaction" : form.kind === "income" ? "Add income" : "Add expense"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid grid-cols-2 gap-2">
      <button type="button" class="btn {form.kind === 'expense' ? 'border border-bad/30 bg-badsoft text-bad' : 'btn-secondary'}" onclick={() => setKind("expense")}>Expense</button>
      <button type="button" class="btn {form.kind === 'income' ? 'border border-ok/30 bg-oksoft text-ok' : 'btn-secondary'}" onclick={() => setKind("income")}>Income</button>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block">
        <span class="label">Amount</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" bind:value={form.amount} placeholder="0.00" />
        {#if wallet}<span class="mt-1 block text-[11px] text-muted">{wallet.name} · {wallet.currency} · {money(wallet.balance, wallet.currency)}</span>{/if}
      </label>
      <label class="block">
        <span class="label">Date</span>
        <input class="input" type="date" bind:value={form.date} />
      </label>
      <label class="block">
        <span class="label">Wallet</span>
        <select class="input" value={form.walletId} onchange={(e) => pickWallet(Number((e.currentTarget as HTMLSelectElement).value))}>
          {#if wallets.length === 0}<option value={0}>No wallets yet</option>{/if}
          {#each wallets as w (w.id)}
            <option value={w.id}>{w.name} · {w.currency}</option>
          {/each}
        </select>
      </label>
      <label class="block">
        <span class="label flex items-center gap-1.5">Category {#if selectedCategory}<MoneyCategoryIcon icon={selectedCategory.icon} color={selectedCategory.color || "#64748b"} size={11} tile={20} rounded="rounded-[6px]" />{/if}</span>
        <select class="input" bind:value={form.categoryId}>
          <option value={0}>Uncategorized</option>
          {#each cats as c (c.id)}
            <option value={c.id} data-icon={c.icon} data-color={c.color}>{c.path || c.name}</option>
          {/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Merchant / source</span>
        <input class="input" bind:value={form.merchant} placeholder="e.g. Dinner, Salary" maxlength="200" />
      </label>
      <label class="block">
        <span class="label">Budget envelope <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <select class="input" bind:value={form.budgetId}>
          <option value={0}>None</option>
          {#each budgetsAvailable as b (b.id)}
            <option value={b.id}>{b.name} · {money(b.amount, b.currency)}</option>
          {/each}
        </select>
        {#if selectedBudget}<span class="mt-1 flex items-center gap-1.5 text-[11px] text-muted"><span class="chip {budgetStatusMeta("active").chip}">{budgetStatusMeta("active").label}</span>{selectedBudget.period} envelope</span>{/if}
      </label>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[72px] resize-y" bind:value={form.notesMd} rows="2" maxlength="20000" placeholder="Optional note"></textarea>
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{form.kind === "income" ? "Money in" : "Money out"}{wallet ? ` · ${wallet.currency}` : ""}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : transaction ? "Save changes" : "Add transaction"}</button>
    </div>
  {/snippet}
</Modal>
