<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Budget, MoneyCategory } from "../../../bindings/persona/internal/modules/business/models";
  import { budgetPeriods, budgetToInput, budgetWarningOptions, emptyBudgetInput } from "../business";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    budget = null,
    categories,
    onclose,
    onsaved,
  }: {
    budget?: Budget | null;
    categories: MoneyCategory[];
    onclose: () => void;
    onsaved?: (b: Budget) => void;
  } = $props();

  const initial = untrack(() => budget);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? budgetToInput(initial) : emptyBudgetInput()));

  let name = $state(base.name);
  let categoryId = $state(base.categoryId);
  let period = $state(base.period || "monthly");
  let amount = $state(base.amount);
  let rollover = $state(base.rollover ?? false);
  let warningPct = $state(base.warningPct || 80);
  let enabled = $state(base.enabled);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    const value = Number(amount) || 0;
    if (value <= 0) {
      error = "Amount must be more than zero.";
      return;
    }
    const warn = Math.round(Number(warningPct) || 80);
    if (warn < 50 || warn > 99) {
      error = "Warning threshold must be between 50 and 99.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        name: name.trim(),
        categoryId: Number(categoryId) || 0,
        period,
        amount: Math.round(value * 100) / 100,
        rollover,
        warningPct: warn,
        enabled,
      };
      const saved = isEdit ? await BusinessService.UpdateBudget(payload) : await BusinessService.CreateBudget(payload);
      toasts.success(isEdit ? "Budget saved" : "Budget created");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit budget" : "New budget"}
  subtitle="Set a spending limit for all expenses or one category, with an optional rollover and custom warning threshold."
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="budget-category">Category</label>
        <select id="budget-category" class="input" bind:value={categoryId}>
          <option value={0}>Overall (all expenses)</option>
          {#each categories as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="budget-name">Name</label>
        <input
          id="budget-name"
          class="input"
          bind:value={name}
          maxlength="200"
          placeholder={Number(categoryId) > 0 ? "Defaults to category name" : "Overall budget"}
        />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="budget-amount">Limit</label>
        <input id="budget-amount" type="number" min="0.01" step="0.01" class="input" bind:value={amount} />
      </div>
      <div>
        <label class="label" for="budget-period">Period</label>
        <select id="budget-period" class="input" bind:value={period}>
          {#each budgetPeriods as p (p.value)}
            <option value={p.value}>{p.label}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="budget-warning">Warning threshold</label>
        <select id="budget-warning" class="input" bind:value={warningPct}>
          {#each budgetWarningOptions as opt (opt.value)}
            <option value={opt.value}>{opt.label}</option>
          {/each}
          {#if ![50, 60, 70, 80, 90].includes(Number(warningPct))}
            <option value={warningPct}>{warningPct}%</option>
          {/if}
        </select>
        <p class="mt-1 text-[11px] text-muted">Status turns amber at this percentage and red over 100%. Alerts fire once per period.</p>
      </div>
      <label class="flex items-center gap-2 self-start rounded-lg border border-line bg-surface2/40 px-3 py-2.5 text-[12.5px] text-ink2">
        <input type="checkbox" bind:checked={rollover} />
        <span>
          <span class="block font-medium text-ink">Roll over unspent budget</span>
          <span class="block text-[11px] text-muted">Unspent amount from prior periods carries into this one (a deficit resets it).</span>
        </span>
      </label>
    </div>

    <p class="text-[11.5px] leading-relaxed text-muted">
      Monthly budgets track the calendar month. Weekly budgets track the Monday–Sunday week (current week for this month, otherwise the
      last day of the selected month). Yearly budgets track the calendar year. Only one budget per category and period is allowed.
    </p>

    <label class="flex items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12.5px] text-ink2">
      <input type="checkbox" bind:checked={enabled} />
      <span>Enabled (shown on the budget dashboard)</span>
    </label>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="hidden sm:block"></div>
    <div class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-2">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="button" class="btn-accent" onclick={save} disabled={busy}>
        {busy ? "Saving…" : isEdit ? "Save budget" : "Create budget"}
      </button>
    </div>
  {/snippet}
</Modal>
