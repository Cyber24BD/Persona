<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { RecurringRule, RecurringRuleInput, Wallet, Category, Budget, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { categoryLabel, categoryOptions, defaultRecurringInput, money, moneyInputValue, palette, recurringFrequencies, recurringToInput, subscriptionCycleLabel, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    rule = null,
    wallets = [],
    categories = [],
    budgets = [],
    currencies = [],
    baseCurrency = "USD",
    onclose,
    onsaved,
  }: {
    rule?: RecurringRule | null;
    wallets: Wallet[];
    categories: Category[];
    budgets?: Budget[];
    currencies?: Currency[];
    baseCurrency?: string;
    onclose: () => void;
    onsaved: (r: RecurringRule) => void | Promise<void>;
  } = $props();

  function initial(): RecurringRuleInput {
    if (rule) return recurringToInput(rule);
    return defaultRecurringInput(baseCurrency, wallets[0]?.id || 0);
  }
  let form = $state<RecurringRuleInput>(initial());
  let busy = $state(false);
  let error = $state("");

  const cats = $derived(categoryOptions(categories, form.kind));
  const budgetsAvailable = $derived((budgets ?? []).filter((b) => b.enabled && b.kind === form.kind));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : wallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (form.currency && !codes.includes(form.currency)) codes.push(form.currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });
  const summary = $derived.by(() => {
    const amt = money(Number(form.amount) || 0, form.currency);
    const cycle = subscriptionCycleLabel(form.frequency, form.intervalCount, form.customDays);
    return `${amt} · ${cycle} · next ${form.nextDate || todayISO()}${form.autoPost ? " · auto-posts" : " · manual post"}`;
  });

  function setKind(kind: string) {
    form.kind = kind;
    const c = categories.find((x) => x.id === form.categoryId);
    if (c && c.kind !== "both" && c.kind !== kind) form.categoryId = 0;
    const b = (budgets ?? []).find((x) => x.id === form.budgetId);
    if (b && b.kind !== kind) form.budgetId = 0;
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!form.name.trim()) {
      error = "Rule name is required.";
      return;
    }
    if (!(Number(form.amount) > 0)) {
      error = "Enter an amount above zero.";
      return;
    }
    if (!form.nextDate) {
      error = "Next date is required.";
      return;
    }
    busy = true;
    try {
      const payload: RecurringRuleInput = {
        ...form,
        name: form.name.trim(),
        amount: Number(form.amount),
        intervalCount: Math.max(1, Number(form.intervalCount) || 1),
        customDays: Number(form.customDays) || 0,
        reminderDays: Number(form.reminderDays) || 0,
        walletId: Number(form.walletId) || 0,
        categoryId: Number(form.categoryId) || 0,
        budgetId: Number(form.budgetId) || 0,
      };
      const saved = rule ? await MoneyService.UpdateRecurringRule(payload) : await MoneyService.CreateRecurringRule(payload);
      toasts.success(rule ? "Recurring rule updated" : "Recurring rule added");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={rule ? "Edit recurring rule" : "New recurring rule"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid grid-cols-2 gap-2">
      <button type="button" class="btn {form.kind === 'expense' ? 'border border-bad/30 bg-badsoft text-bad' : 'btn-secondary'}" onclick={() => setKind("expense")}>Expense</button>
      <button type="button" class="btn {form.kind === 'income' ? 'border border-ok/30 bg-oksoft text-ok' : 'btn-secondary'}" onclick={() => setKind("income")}>Income</button>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block sm:col-span-2">
        <span class="label">Name</span>
        <input class="input" bind:value={form.name} placeholder="e.g. Salary, Rent, Internet bill" maxlength="200" />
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
        <span class="label">Frequency</span>
        <select class="input" bind:value={form.frequency}>
          {#each recurringFrequencies as f (f.id)}<option value={f.id}>{f.label}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Every N cycles</span>
        <input class="input num" type="number" min="1" max="99" bind:value={form.intervalCount} />
      </label>
      {#if form.frequency === "custom"}
        <label class="block">
          <span class="label">Custom frequency days</span>
          <input class="input num" type="number" min="1" max="3660" bind:value={form.customDays} />
        </label>
      {/if}
      <label class="block">
        <span class="label">Starts</span>
        <input class="input" type="date" bind:value={form.startDate} />
      </label>
      <label class="block">
        <span class="label">Next date</span>
        <input class="input" type="date" bind:value={form.nextDate} />
      </label>
      <label class="block">
        <span class="label">Ends <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" type="date" bind:value={form.endDate} />
      </label>
      <label class="block">
        <span class="label">Wallet</span>
        <select class="input" bind:value={form.walletId}>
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
          {#each budgetsAvailable as b (b.id)}<option value={b.id}>{b.name} · {money(b.amount, b.currency)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Remind before (days)</span>
        <input class="input num" type="number" min="0" max="60" bind:value={form.reminderDays} />
      </label>
    </div>
    <div class="flex flex-wrap gap-x-4 gap-y-2 text-[12.5px] text-ink2">
      <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.autoPost} /> Auto-post when due</label>
      <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.notify} /> Upcoming reminder</label>
      {#if rule}<label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.active} /> Active</label>{/if}
    </div>
    <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted">{summary}{form.endDate ? ` · until ${form.endDate}` : ""}</div>
    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap gap-2">
        {#each palette as c}
          <button type="button" class="h-7 w-7 rounded-full border-2 transition {form.color === c ? 'scale-110 border-ink' : 'border-transparent hover:scale-105'}" style="background:{c}" aria-label="Color {c}" onclick={() => (form.color = c)}></button>
        {/each}
      </div>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[64px] resize-y" bind:value={form.notes} rows="2" placeholder="Optional"></textarea>
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{form.kind === "income" ? "Recurring income" : "Recurring expense"}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : rule ? "Save rule" : "Add rule"}</button>
    </div>
  {/snippet}
</Modal>
