<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { PlanItem, PlanItemInput, Wallet, Category, Budget, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetsForTransaction, categoryLabel, categoryOptions, defaultPlanItemInput, money, moneyInputValue, planItemToInput, planStatusMeta, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    item = null,
    defaults = null,
    wallets = [],
    categories = [],
    budgets = [],
    currencies = [],
    baseCurrency = "USD",
    onclose,
    onsaved,
  }: {
    item?: PlanItem | null;
    defaults?: Partial<PlanItemInput> | null;
    wallets: Wallet[];
    categories: Category[];
    budgets: Budget[];
    currencies?: Currency[];
    baseCurrency?: string;
    onclose: () => void;
    onsaved: (p: PlanItem) => void | Promise<void>;
  } = $props();

  function initial(): PlanItemInput {
    if (item) return planItemToInput(item);
    return { ...defaultPlanItemInput(baseCurrency, 0, todayISO()), ...(defaults ?? {}) };
  }
  let form = $state<PlanItemInput>(initial());
  let busy = $state(false);
  let error = $state("");
  const cats = $derived(categoryOptions(categories, form.kind));
  const budgetOptions = $derived(budgetsForTransaction(budgets, form.kind));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : wallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (form.currency && !codes.includes(form.currency)) codes.push(form.currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });

  function setKind(kind: string) {
    form.kind = kind;
    if (form.budgetId) {
      const b = budgets.find((x) => x.id === form.budgetId);
      if (!b || b.kind !== kind) form.budgetId = 0;
    }
    const c = categories.find((x) => x.id === form.categoryId);
    if (c && c.kind !== "both" && c.kind !== kind) form.categoryId = 0;
  }

  function setWallet(id: number) {
    form.walletId = id;
    const w = wallets.find((x) => x.id === id);
    if (w) form.currency = w.currency;
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!form.title.trim()) {
      error = "Title is required.";
      return;
    }
    if (!(Number(form.amount) > 0)) {
      error = "Enter an amount.";
      return;
    }
    busy = true;
    try {
      const payload: PlanItemInput = {
        ...form,
        title: form.title.trim(),
        amount: Number(form.amount),
        walletId: Number(form.walletId) || 0,
        categoryId: Number(form.categoryId) || 0,
        budgetId: Number(form.budgetId) || 0,
        status: item?.status === "done" ? "done" : form.status || "planned",
      };
      const saved = item ? await MoneyService.UpdatePlanItem(payload) : await MoneyService.CreatePlanItem(payload);
      toasts.success(item ? "Plan updated" : "Plan item added");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={item ? "Edit plan item" : "Plan income or expense"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid grid-cols-2 gap-2">
      <button type="button" class="btn {form.kind === 'expense' ? 'border border-bad/30 bg-badsoft text-bad' : 'btn-secondary'}" onclick={() => setKind("expense")}>Expense</button>
      <button type="button" class="btn {form.kind === 'income' ? 'border border-ok/30 bg-oksoft text-ok' : 'btn-secondary'}" onclick={() => setKind("income")}>Income</button>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block sm:col-span-2">
        <span class="label">Title</span>
        <input class="input" bind:value={form.title} placeholder="e.g. Groceries, Client payout" maxlength="200" />
      </label>
      <label class="block">
        <span class="label">Amount</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.amount)} oninput={(e) => (form.amount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" />
      </label>
      <label class="block">
        <span class="label">Currency</span>
        <select class="input" bind:value={form.currency}>
          {#each currencyCodes as code}<option value={code}>{code}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Date</span>
        <input class="input" type="date" bind:value={form.date} />
      </label>
      <label class="block">
        <span class="label">Wallet <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <select class="input" value={form.walletId} onchange={(e) => setWallet(Number((e.currentTarget as HTMLSelectElement).value))}>
          <option value={0}>Default wallet</option>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Category</span>
        <select class="input" bind:value={form.categoryId}>
          <option value={0}>Uncategorized</option>
          {#each cats as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{categoryLabel(c)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Budget <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <select class="input" bind:value={form.budgetId}>
          <option value={0}>None</option>
          {#each budgetOptions as b (b.id)}<option value={b.id}>{b.name} · {money(b.amount, b.currency)}</option>{/each}
        </select>
      </label>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[64px] resize-y" bind:value={form.notes} rows="2" placeholder="Optional"></textarea>
    </label>
    {#if item?.status === "done"}
      <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted"><span class="chip {planStatusMeta("done").chip} mr-1.5">Posted</span>Actual ledger transaction is already linked; edit the transaction to change what was really spent.</div>
    {/if}
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{money(Number(form.amount) || 0, form.currency)} · {form.date}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : item ? "Save item" : "Add to plan"}</button>
    </div>
  {/snippet}
</Modal>
