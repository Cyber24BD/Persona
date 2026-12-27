<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { BudgetStatus, Wallet, BudgetSpendResult } from "../../../../bindings/persona/internal/modules/money/models";
  import { budgetStatusMeta, money, moneyInputValue, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    status,
    wallets = [],
    onclose,
    onsaved,
  }: {
    status: BudgetStatus;
    wallets: Wallet[];
    onclose: () => void;
    onsaved: (res: BudgetSpendResult) => void | Promise<void>;
  } = $props();

  let amount = $state<number>(0);
  let walletId = $state<number>(untrack(() => status.walletId || wallets[0]?.id || 0));
  let merchant = $state<string>(untrack(() => status.name));
  let notes = $state<string>("");
  let date = $state<string>(todayISO());
  let busy = $state(false);
  let error = $state("");

  const meta = $derived(budgetStatusMeta(status.status));
  const wallet = $derived(wallets.find((w) => w.id === walletId));
  const preview = $derived.by(() => {
    const amt = Number(amount) || 0;
    const effective = status.effectiveAmount || status.amount;
    const spent = status.spent + amt;
    const remaining = effective - spent;
    const percent = effective > 0 ? (spent / effective) * 100 : 0;
    const over = status.kind === "expense" && spent > effective;
    return { amt, spent, remaining, percent, over };
  });
  const crossCurrency = $derived(!!wallet && wallet.currency !== status.currency);

  function fill(mode: "remaining" | "full" | "half") {
    const effective = status.effectiveAmount || status.amount;
    if (mode === "remaining") amount = Math.max(0, Math.round((effective - status.spent) * 100) / 100);
    else if (mode === "full") amount = effective;
    else amount = Math.round(effective * 50) / 100;
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!(Number(amount) > 0)) {
      error = "Enter the actual amount.";
      return;
    }
    if (!walletId) {
      error = "Create a wallet first.";
      return;
    }
    busy = true;
    try {
      const res = await MoneyService.QuickLogBudgetSpend(status.id, Number(amount), Number(walletId), merchant.trim() || status.name, notes.trim(), date);
      toasts.success(res.budget.over ? `${status.name}: over budget by ${money(Math.abs(res.budget.remaining), status.currency)}` : `${status.name}: ${money(res.budget.remaining, status.currency)} left`);
      await onsaved(res);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Log actual" subtitle="{status.name} · {money(status.spent, status.currency)} of {money(status.effectiveAmount || status.amount, status.currency)}" onclose={onclose}>
  <div class="space-y-4">
    <div class="rounded-xl border border-line bg-surface2/40 p-3.5">
      <div class="flex items-center justify-between gap-2">
        <span class="chip {meta.chip}">{meta.label}</span>
        <span class="num text-[12px] font-medium {preview.over ? 'text-bad' : 'text-ok'}">
          {#if preview.amt > 0}
            {preview.over ? `Over by ${money(Math.abs(preview.remaining), status.currency)}` : `${money(preview.remaining, status.currency)} left`}
          {:else}
            {money(Math.max(0, status.remaining), status.currency)} left
          {/if}
        </span>
      </div>
      <div class="mt-2.5 h-2 overflow-hidden rounded-full bg-surface">
        <div class="h-full rounded-full transition-all duration-500 {preview.over ? 'bg-bad' : meta.bar}" style="width:{Math.min(100, Math.max(0, preview.percent))}%"></div>
      </div>
      <div class="mt-1.5 flex items-center justify-between text-[10.5px] tabular-nums text-muted">
        <span>{Math.round(preview.percent)}%</span>
        <span>Limit {money(status.effectiveAmount || status.amount, status.currency)}{status.rolloverAmount > 0 ? ` (incl. ${money(status.rolloverAmount, status.currency)} rollover)` : ""}</span>
      </div>
    </div>

    <div>
      <span class="label">Actual spent ({status.currency})</span>
      <input class="input num text-[18px] font-semibold" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(amount) || ""} oninput={(e) => (amount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" />
      <div class="mt-2 flex flex-wrap gap-1.5">
        <button type="button" class="btn-secondary btn-sm" onclick={() => fill("remaining")}>Full remaining</button>
        <button type="button" class="btn-secondary btn-sm" onclick={() => fill("half")}>Half</button>
        <button type="button" class="btn-secondary btn-sm" onclick={() => fill("full")}>Budget limit</button>
      </div>
      {#if crossCurrency && wallet}
        <p class="mt-1.5 text-[11px] text-muted">Charged to {wallet.name} ({wallet.currency}) at the live rate.</p>
      {/if}
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block">
        <span class="label">Wallet</span>
        <select class="input" bind:value={walletId}>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency} · {money(w.balance, w.currency)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Date</span>
        <input class="input" type="date" bind:value={date} />
      </label>
    </div>
    <label class="block">
      <span class="label">Merchant / what was it</span>
      <input class="input" bind:value={merchant} maxlength="200" />
    </label>
    <label class="block">
      <span class="label">Note</span>
      <input class="input" bind:value={notes} placeholder="Optional" maxlength="20000" />
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">High or low amounts are both recorded.</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : "Log actual"}</button>
    </div>
  {/snippet}
</Modal>
