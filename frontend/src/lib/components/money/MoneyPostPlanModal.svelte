<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { PlanItem, PlanPostResult, Wallet } from "../../../../bindings/persona/internal/modules/money/models";
  import { money, moneyInputValue, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    item,
    wallets = [],
    onclose,
    onsaved,
  }: {
    item: PlanItem;
    wallets: Wallet[];
    onclose: () => void;
    onsaved: (res: PlanPostResult) => void | Promise<void>;
  } = $props();

  let amount = $state<number>(untrack(() => item.amount));
  let walletId = $state<number>(untrack(() => item.walletId || wallets[0]?.id || 0));
  let date = $state<string>(untrack(() => item.date || todayISO()));
  let busy = $state(false);
  let error = $state("");

  const wallet = $derived(wallets.find((w) => w.id === walletId));
  const diff = $derived((Number(amount) || 0) - item.amount);
  const diffPct = $derived(item.amount > 0 ? (diff / item.amount) * 100 : 0);
  const crossCurrency = $derived(!!wallet && wallet.currency !== item.currency);
  const label = $derived.by(() => {
    if (Math.abs(diff) < 0.0001) return { text: "Exactly as planned", chip: "chip-ok" };
    if (item.kind === "expense") {
      return diff > 0 ? { text: `Over plan by ${money(diff, item.currency)} (${diffPct.toFixed(0)}%)`, chip: "chip-bad" } : { text: `Under plan by ${money(Math.abs(diff), item.currency)} (${Math.abs(diffPct).toFixed(0)}%)`, chip: "chip-ok" };
    }
    return diff > 0 ? { text: `More than planned by ${money(diff, item.currency)}`, chip: "chip-ok" } : { text: `Less than planned by ${money(Math.abs(diff), item.currency)}`, chip: "chip-warn" };
  });

  async function post() {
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
      const res = await MoneyService.PostPlanItem({ id: item.id, actualAmount: Number(amount), walletId: Number(walletId), date });
      toasts.success(res.transaction.amount === item.amount ? "Posted as planned" : `Posted actual ${money(res.transaction.amount, res.transaction.currency)}`);
      await onsaved(res);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Post to ledger" subtitle="{item.title} · planned {money(item.amount, item.currency)}" onclose={onclose}>
  <div class="space-y-4">
    <div class="rounded-xl border border-line bg-surface2/40 p-3.5">
      <div class="flex items-center justify-between gap-2">
        <span class="chip {label.chip}">{label.text}</span>
        <span class="text-[11px] text-muted">{item.kind === "income" ? "Income" : "Expense"} · {item.date}</span>
      </div>
      <div class="mt-2 text-[11px] text-muted">Actual can be higher or lower than the plan. Both are recorded; the budget envelope updates automatically.</div>
    </div>
    <label class="block">
      <span class="label">Actual amount ({item.currency})</span>
      <input class="input num text-[18px] font-semibold" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(amount)} oninput={(e) => (amount = Number((e.currentTarget as HTMLInputElement).value) || 0)} />
      {#if crossCurrency && wallet}<p class="mt-1.5 text-[11px] text-muted">Booked to {wallet.name} ({wallet.currency}) at the live rate.</p>{/if}
    </label>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block">
        <span class="label">Wallet</span>
        <select class="input" bind:value={walletId}>
          {#each wallets.filter((w) => !w.archived) as w (w.id)}<option value={w.id}>{w.name} · {w.currency} · {money(w.balance, w.currency)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Date</span>
        <input class="input" type="date" bind:value={date} />
      </label>
    </div>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">Creates a real transaction</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={post} disabled={busy}>{busy ? "Posting…" : "Post transaction"}</button>
    </div>
  {/snippet}
</Modal>
