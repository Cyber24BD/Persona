<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Budget, BudgetInput, Category, Currency, Wallet } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetPeriods, budgetToInput, categoryLabel, categoryOptions, defaultBudgetInput, money, moneyInputValue, palette, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    budget = null,
    defaults = null,
    categories = [],
    wallets = [],
    currencies = [],
    baseCurrency = "USD",
    onclose,
    onsaved,
  }: {
    budget?: Budget | null;
    defaults?: Partial<BudgetInput> | null;
    categories: Category[];
    wallets: Wallet[];
    currencies?: Currency[];
    baseCurrency?: string;
    onclose: () => void;
    onsaved: (b: Budget) => void | Promise<void>;
  } = $props();

  function initial(): BudgetInput {
    if (budget) return budgetToInput(budget);
    const base = defaultBudgetInput(baseCurrency, 0, 0, "monthly");
    return { ...base, ...(defaults ?? {}) };
  }
  let form = $state<BudgetInput>(initial());
  let busy = $state(false);
  let error = $state("");

  const cats = $derived(categoryOptions(categories, form.kind === "expense" ? "expense" : form.kind === "income" ? "income" : "both"));
  const selectedCategory = $derived(categories.find((c) => c.id === form.categoryId));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : wallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (form.currency && !codes.includes(form.currency)) codes.push(form.currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });
  const summary = $derived.by(() => {
    if (form.period === "once") {
      const date = form.startDate || todayISO();
      const end = form.endDate || date;
      const span = date === end ? date : `${date} → ${end}`;
      const time = form.startTime && form.endTime ? ` · ${form.startTime}–${form.endTime}` : form.startTime ? ` · from ${form.startTime}` : "";
      return `One-off · ${span}${time}`;
    }
    if (form.period === "custom") return `Every ${form.periodDays || 1} days${form.endDate ? ` · until ${form.endDate}` : ""}`;
    return `${budgetPeriods.find((p) => p.id === form.period)?.label ?? form.period}${form.endDate ? ` · until ${form.endDate}` : " · repeats"}`;
  });

  function applyPeriod(period: string) {
    form.period = period;
    if (period === "once" && !form.endDate) form.endDate = form.startDate || todayISO();
    if (period === "custom") {
      if (!form.periodDays || form.periodDays < 1) form.periodDays = 14;
      form.endDate = "";
    }
    if (period !== "once") form.endDate = "";
  }

  function preset(id: "dinner" | "monthly" | "days") {
    const today = todayISO();
    if (id === "dinner") {
      form.name = "Dinner";
      form.period = "once";
      form.startDate = today;
      form.endDate = today;
      form.startTime = "18:00";
      form.endTime = "23:00";
      form.autoShow = true;
      form.color = "#ef7d3b";
      form.warningPct = 80;
      if (!form.amount) form.amount = 50;
    } else if (id === "monthly") {
      form.period = "monthly";
      form.startDate = today;
      form.endDate = "";
      form.startTime = "";
      form.endTime = "";
      form.autoShow = false;
    } else {
      form.period = "custom";
      form.periodDays = 14;
      form.startDate = today;
      form.endDate = "";
      form.startTime = "";
      form.endTime = "";
      form.autoShow = false;
    }
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!form.name.trim()) {
      error = "Budget name is required.";
      return;
    }
    if (!(Number(form.amount) > 0)) {
      error = "Enter a budget amount.";
      return;
    }
    if (form.period === "once" && !form.endDate) form.endDate = form.startDate;
    if (form.period !== "custom") form.periodDays = 0;
    busy = true;
    try {
      const payload: BudgetInput = {
        ...form,
        name: form.name.trim(),
        amount: Number(form.amount),
        categoryId: Number(form.categoryId) || 0,
        walletId: Number(form.walletId) || 0,
        periodDays: Number(form.periodDays) || 0,
        warningPct: Number(form.warningPct) || 80,
      };
      const saved = budget ? await MoneyService.UpdateBudget(payload) : await MoneyService.CreateBudget(payload);
      toasts.success(budget ? "Budget updated" : "Budget added");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={budget ? "Edit budget" : "New budget"} onclose={onclose} wide>
  <div class="space-y-4">
    {#if !budget}
      <div class="flex flex-wrap gap-1.5">
        <button type="button" class="btn-secondary btn-sm" onclick={() => preset("dinner")}>Dinner tonight</button>
        <button type="button" class="btn-secondary btn-sm" onclick={() => preset("monthly")}>Monthly</button>
        <button type="button" class="btn-secondary btn-sm" onclick={() => preset("days")}>Next 14 days</button>
      </div>
    {/if}
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block sm:col-span-2">
        <span class="label">Name</span>
        <input class="input" bind:value={form.name} placeholder="e.g. Dinner, Groceries, Rent" maxlength="200" />
      </label>
      <label class="block">
        <span class="label">Budget amount</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.amount)} oninput={(e) => (form.amount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="50.00" />
      </label>
      <label class="block">
        <span class="label">Currency</span>
        <select class="input" bind:value={form.currency}>
          {#each currencyCodes as code}<option value={code}>{code}</option>{/each}
        </select>
      </label>
      <div class="sm:col-span-2">
        <span class="label">Type</span>
        <div class="grid grid-cols-2 gap-2">
          <button type="button" class="btn {form.kind === 'expense' ? 'border border-bad/30 bg-badsoft text-bad' : 'btn-secondary'}" onclick={() => { form.kind = 'expense'; if (selectedCategory && selectedCategory.kind === 'income') form.categoryId = 0; }}>Spending limit</button>
          <button type="button" class="btn {form.kind === 'income' ? 'border border-ok/30 bg-oksoft text-ok' : 'btn-secondary'}" onclick={() => { form.kind = 'income'; if (selectedCategory && selectedCategory.kind === 'expense') form.categoryId = 0; }}>Income target</button>
        </div>
      </div>
      <label class="block">
        <span class="label">Category <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <select class="input" bind:value={form.categoryId}>
          <option value={0}>All categories</option>
          {#each cats as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{categoryLabel(c)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Wallet <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <select class="input" bind:value={form.walletId}>
          <option value={0}>All wallets</option>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
        </select>
      </label>
      {#if form.categoryId > 0}
        <label class="flex items-center gap-2 text-[12.5px] text-ink2 sm:col-span-2"><input type="checkbox" bind:checked={form.includeChildren} /> Include all subcategories of {selectedCategory?.name ?? "this category"}</label>
      {/if}
      <label class="block">
        <span class="label">Period</span>
        <select class="input" value={form.period} onchange={(e) => applyPeriod((e.currentTarget as HTMLSelectElement).value)}>
          {#each budgetPeriods as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
        </select>
      </label>
      {#if form.period === "custom"}
        <label class="block">
          <span class="label">Cycle length (days)</span>
          <input class="input num" type="number" min="1" max="366" bind:value={form.periodDays} />
        </label>
      {:else}
        <div></div>
      {/if}
      <label class="block">
        <span class="label">{form.period === "once" ? "Event date" : "Start date"}</span>
        <input class="input" type="date" bind:value={form.startDate} />
      </label>
      <label class="block">
        <span class="label">{form.period === "once" ? "End date" : "End date (optional)"}</span>
        <input class="input" type="date" bind:value={form.endDate} />
      </label>
      <label class="block">
        <span class="label">Shows from <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" type="time" bind:value={form.startTime} />
      </label>
      <label class="block">
        <span class="label">Shows until <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" type="time" bind:value={form.endTime} />
      </label>
      <label class="block">
        <span class="label">Warn at %</span>
        <input class="input num" type="number" min="1" max="100" bind:value={form.warningPct} />
      </label>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2 pt-5 text-[12.5px] text-ink2">
        <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.rollover} disabled={form.period === "once" || form.kind === "income"} /> Roll over unused</label>
        <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.autoShow} /> Auto-show</label>
        {#if budget}<label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.enabled} /> Enabled</label>{/if}
      </div>
    </div>
    <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted">
      {summary}{form.autoShow ? " · shows automatically when active" : ""}{form.rollover ? " · unused carries forward" : ""}
    </div>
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
    <span class="text-[11px] text-muted">{money(Number(form.amount) || 0, form.currency)} · {form.kind === "income" ? "target" : "limit"}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : budget ? "Save budget" : "Create budget"}</button>
    </div>
  {/snippet}
</Modal>
