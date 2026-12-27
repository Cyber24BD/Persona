<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Wallet, Transfer, TransferInput } from "../../../../bindings/persona/internal/modules/money/models";
  import { defaultTransferInput, money, moneyInputValue } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    transfer = null,
    wallets = [],
    onclose,
    onsaved,
  }: {
    transfer?: Transfer | null;
    wallets: Wallet[];
    onclose: () => void;
    onsaved: (t: Transfer) => void | Promise<void>;
  } = $props();

  function initial(): TransferInput {
    if (transfer) {
      return { id: transfer.id, date: transfer.date, fromWalletId: transfer.fromWalletId, toWalletId: transfer.toWalletId, fromAmount: transfer.fromAmount, toAmount: transfer.toAmount, fee: transfer.fee, notes: transfer.notes };
    }
    return defaultTransferInput(wallets);
  }
  let form = $state<TransferInput>(initial());
  let busy = $state(false);
  let error = $state("");
  let preview = $state("");

  const fromWallet = $derived(wallets.find((w) => w.id === form.fromWalletId));
  const toWallet = $derived(wallets.find((w) => w.id === form.toWalletId));
  const autoConvert = $derived(form.toAmount === 0);

  $effect(() => {
    const from = fromWallet;
    const to = toWallet;
    const amt = Number(form.fromAmount) || 0;
    const fee = Number(form.fee) || 0;
    const auto = autoConvert;
    if (!from || !to || auto || amt <= fee || amt <= 0) {
      preview = "";
      return;
    }
    let cancelled = false;
    void MoneyService.ConvertCurrency({ amount: amt - fee, from: from.currency, to: to.currency })
      .then((res) => {
        if (cancelled) return;
        preview = res.rateMissing ? "No rate for this pair yet." : `≈ ${money(res.converted, to.currency)} at ${res.rate.toFixed(4)} (${res.source.replace("_", " ")})`;
      })
      .catch(() => {
        if (!cancelled) preview = "";
      });
    return () => {
      cancelled = true;
    };
  });

  async function save() {
    if (busy) return;
    error = "";
    if (!form.fromWalletId || !form.toWalletId) {
      error = "Choose both wallets.";
      return;
    }
    if (form.fromWalletId === form.toWalletId) {
      error = "Choose two different wallets.";
      return;
    }
    if (!(Number(form.fromAmount) > 0)) {
      error = "Enter an amount to move.";
      return;
    }
    busy = true;
    try {
      const payload: TransferInput = { ...form, fromWalletId: Number(form.fromWalletId), toWalletId: Number(form.toWalletId), fromAmount: Number(form.fromAmount), toAmount: Number(form.toAmount) || 0, fee: Number(form.fee) || 0 };
      const saved = transfer ? await MoneyService.UpdateTransfer(payload) : await MoneyService.CreateTransfer(payload);
      toasts.success(transfer ? "Transfer updated" : `Moved ${money(saved.fromAmount, saved.fromCurrency)} → ${money(saved.toAmount, saved.toCurrency)}`);
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={transfer ? "Edit transfer" : "Move money"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block">
        <span class="label">From wallet</span>
        <select class="input" bind:value={form.fromWalletId}>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency} · {money(w.balance, w.currency)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">To wallet</span>
        <select class="input" bind:value={form.toWalletId}>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency} · {money(w.balance, w.currency)}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">You send {fromWallet ? `(${fromWallet.currency})` : ""}</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.fromAmount)} oninput={(e) => (form.fromAmount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" />
      </label>
      <label class="block">
        <span class="label">Fee {fromWallet ? `(${fromWallet.currency})` : ""}</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.fee)} oninput={(e) => (form.fee = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" />
      </label>
      <label class="block">
        <span class="label">They receive {toWallet ? `(${toWallet.currency})` : ""}</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.toAmount)} oninput={(e) => (form.toAmount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="Auto convert" />
        <span class="mt-1 block text-[11px] text-muted">{autoConvert ? "0 = convert automatically at the live rate." : preview || "Custom received amount."}</span>
      </label>
      <label class="block">
        <span class="label">Date</span>
        <input class="input" type="date" bind:value={form.date} />
      </label>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[64px] resize-y" bind:value={form.notes} rows="2" placeholder="Optional"></textarea>
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">Transfers do not count as income or expense.</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Moving…" : transfer ? "Save transfer" : "Move money"}</button>
    </div>
  {/snippet}
</Modal>
