<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Wallet, WalletInput, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { defaultWalletInput, moneyInputValue, palette, walletKinds, walletToInput } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    wallet = null,
    currencies = [],
    baseCurrency = "USD",
    onclose,
    onsaved,
  }: {
    wallet?: Wallet | null;
    currencies: Currency[];
    baseCurrency?: string;
    onclose: () => void;
    onsaved: (w: Wallet) => void | Promise<void>;
  } = $props();

  function initial(): WalletInput {
    if (wallet) return walletToInput(wallet);
    return { ...defaultWalletInput(baseCurrency), name: "" };
  }
  let form = $state<WalletInput>(initial());
  let busy = $state(false);
  let error = $state("");
  const lockedCurrency = $derived(!!wallet && wallet.balance !== wallet.openingBalance);

  async function save() {
    if (busy) return;
    error = "";
    if (!form.name.trim()) {
      error = "Wallet name is required.";
      return;
    }
    if (!form.currency) {
      error = "Choose a currency.";
      return;
    }
    busy = true;
    try {
      const payload: WalletInput = { ...form, name: form.name.trim(), openingBalance: Number(form.openingBalance) || 0, sortOrder: Number(form.sortOrder) || 0 };
      const saved = wallet ? await MoneyService.UpdateWallet(payload) : await MoneyService.CreateWallet(payload);
      toasts.success(wallet ? "Wallet updated" : "Wallet added");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={wallet ? "Edit wallet" : "Add wallet"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block sm:col-span-2">
        <span class="label">Name</span>
        <input class="input" bind:value={form.name} placeholder="e.g. Cash, Travel card, Bank" maxlength="200" />
      </label>
      <label class="block">
        <span class="label">Type</span>
        <select class="input" bind:value={form.kind}>
          {#each walletKinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Currency</span>
        <select class="input" bind:value={form.currency} disabled={lockedCurrency}>
          {#each currencies as c (c.code)}<option value={c.code}>{c.code} · {c.name}</option>{/each}
        </select>
        {#if lockedCurrency}<span class="mt-1 block text-[11px] text-muted">Currency is fixed after activity.</span>{/if}
      </label>
      <label class="block">
        <span class="label">Opening balance</span>
        <input class="input num" type="number" step="0.01" inputmode="decimal" value={moneyInputValue(form.openingBalance)} oninput={(e) => (form.openingBalance = Number((e.currentTarget as HTMLInputElement).value) || 0)} />
        <span class="mt-1 block text-[11px] text-muted">Can be negative for cards or loans.</span>
      </label>
      <label class="block">
        <span class="label">Institution <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" bind:value={form.institution} placeholder="Bank, mobile wallet…" maxlength="200" />
      </label>
    </div>
    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap gap-2">
        {#each palette as c}
          <button
            type="button"
            class="h-7 w-7 rounded-full border-2 transition {form.color === c ? 'scale-110 border-ink' : 'border-transparent hover:scale-105'}"
            style="background:{c}"
            aria-label="Color {c}"
            onclick={() => (form.color = c)}
          ></button>
        {/each}
      </div>
    </div>
    <div class="flex flex-wrap gap-4">
      <label class="flex items-center gap-2 text-[12.5px] text-ink2"><input type="checkbox" bind:checked={form.includeInTotal} /> Include in net worth</label>
      <label class="flex items-center gap-2 text-[12.5px] text-ink2"><input type="checkbox" bind:checked={form.archived} /> Archived</label>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[64px] resize-y" bind:value={form.notes} rows="2" placeholder="Optional"></textarea>
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{form.currency}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : wallet ? "Save wallet" : "Add wallet"}</button>
    </div>
  {/snippet}
</Modal>
