<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyTransferModal from "./MoneyTransferModal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Wallet, Transfer } from "../../../../bindings/persona/internal/modules/money/models";
  import { money, shortDate, walletKinds } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { ArrowLeftRight, ArrowUpRight, Landmark, Pencil, Plus, Trash2, Wallet as WalletIcon } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    baseCurrency = "USD",
    onNewWallet,
    onEditWallet,
    onOpenCurrencies,
    onRefresh,
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    baseCurrency?: string;
    onNewWallet: () => void;
    onEditWallet: (w: Wallet) => void;
    onOpenCurrencies?: () => void;
    onRefresh: () => void;
  } = $props();

  let showArchived = $state(false);
  let transfers = $state<Transfer[]>([]);
  let loadingTransfers = $state(true);
  let transferError = $state("");
  let transferModal = $state<{ transfer: Transfer | null } | null>(null);
  let deletingWallet = $state<Wallet | null>(null);
  let deletingTransfer = $state<Transfer | null>(null);
  let deleteBusy = $state(false);
  let req = 0;

  const visibleWallets = $derived((wallets ?? []).filter((w) => showArchived || !w.archived).sort((a, b) => Number(a.archived) - Number(b.archived) || a.sortOrder - b.sortOrder || a.name.localeCompare(b.name)));
  const totalWallets = $derived((wallets ?? []).length);
  const netWorth = $derived((wallets ?? []).filter((w) => !w.archived && w.includeInTotal).reduce((sum, w) => sum + (w.balanceBase || 0), 0));
  const assets = $derived((wallets ?? []).filter((w) => !w.archived && w.includeInTotal && w.balanceBase > 0).reduce((sum, w) => sum + w.balanceBase, 0));
  const debts = $derived((wallets ?? []).filter((w) => !w.archived && w.includeInTotal && w.balanceBase < 0).reduce((sum, w) => sum + w.balanceBase, 0));
  const activeWallets = $derived((wallets ?? []).filter((w) => !w.archived));

  async function loadTransfers() {
    req++;
    const mine = req;
    transferError = "";
    try {
      const res = await MoneyService.ListTransfers({ walletId: 0, from: "", to: "", limit: 80 });
      if (mine !== req) return;
      transfers = res ?? [];
    } catch (e) {
      if (mine === req) transferError = errorMessage(e);
    } finally {
      if (mine === req) loadingTransfers = false;
    }
  }

  $effect(() => {
    void refreshKey;
    void loadTransfers();
  });

  async function removeWallet() {
    if (!deletingWallet || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteWallet(deletingWallet.id);
      toasts.success("Wallet deleted");
      deletingWallet = null;
      await loadTransfers();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function removeTransfer() {
    if (!deletingTransfer || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteTransfer(deletingTransfer.id);
      toasts.success("Transfer deleted");
      deletingTransfer = null;
      await loadTransfers();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function kindLabel(kind: string): string {
    return walletKinds.find((k) => k.id === kind)?.label ?? kind;
  }
</script>

<div class="space-y-4">
  <div class="card grid gap-px overflow-hidden bg-line sm:grid-cols-3">
    <div class="bg-surface px-5 py-4">
      <div class="flex items-center gap-1.5 eyebrow"><WalletIcon size={12} /> Total money</div>
      <div class="num mt-2 text-[24px] font-semibold leading-none {netWorth < 0 ? 'text-bad' : 'text-ink'}">{money(netWorth, baseCurrency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">{baseCurrency} · {totalWallets} wallet{totalWallets === 1 ? "" : "s"}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Assets</div>
      <div class="num mt-2 text-[24px] font-semibold leading-none text-ok">{money(assets, baseCurrency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Positive balances</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Debts</div>
      <div class="num mt-2 text-[24px] font-semibold leading-none {debts < 0 ? 'text-bad' : 'text-muted'}">{money(debts, baseCurrency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Cards, loans, overdrafts</div>
    </div>
  </div>

  <div class="card flex flex-wrap items-center justify-between gap-2 p-4">
    <label class="flex items-center gap-2 text-[12px] text-ink2"><input type="checkbox" bind:checked={showArchived} /> Show archived</label>
    <div class="flex flex-wrap items-center gap-2">
      {#if onOpenCurrencies}<button class="btn-ghost btn-sm" onclick={onOpenCurrencies}>Currencies &amp; rates <ArrowUpRight size={13} /></button>{/if}
      <button class="btn-secondary btn-sm" onclick={() => (transferModal = { transfer: null })} disabled={activeWallets.length < 2}><ArrowLeftRight size={13} /> Move money</button>
      <button class="btn-accent btn-sm" onclick={onNewWallet}><Plus size={13} /> Add wallet</button>
    </div>
  </div>

  {#if totalWallets === 0}
    <div class="card px-5 py-12 text-center">
      <span class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-accentsoft text-accent"><WalletIcon size={20} /></span>
      <p class="mt-3 text-[13px] font-medium text-ink">Add where your money lives</p>
      <p class="mt-1 text-[12px] text-muted">Cash, bank accounts, cards, savings, mobile wallets — any currency.</p>
      <button class="btn-accent btn-sm mt-4" onclick={onNewWallet}><Plus size={13} /> Add first wallet</button>
    </div>
  {:else}
    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {#each visibleWallets as w (w.id)}
        <section class="card relative overflow-hidden p-4 {w.archived ? 'opacity-60' : ''}" style="border-top:3px solid {w.color || '#4f46e5'}">
          <div class="flex items-start justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2.5">
              <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl" style="background:{w.color || '#4f46e5'}1f;color:{w.color || '#4f46e5'}"><Landmark size={16} /></span>
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <h3 class="min-w-0 break-words text-[13.5px] font-semibold leading-snug text-ink" title={w.name}>{w.name}</h3>
                  {#if w.archived}<span class="chip chip-neutral">Archived</span>{/if}
                </div>
                <p class="mt-0.5 break-words text-[10.5px] leading-snug text-muted">{kindLabel(w.kind)}{w.institution ? ` · ${w.institution}` : ""}{!w.includeInTotal ? " · excluded from total" : ""}</p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button class="icon-btn !h-8 !w-8" aria-label="Edit wallet" onclick={() => onEditWallet(w)}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete wallet" onclick={() => (deletingWallet = w)}><Trash2 size={13} /></button>
            </div>
          </div>
          <div class="mt-4">
            <div class="num text-[24px] font-semibold leading-none {w.balance < 0 ? 'text-bad' : 'text-ink'}">{money(w.balance, w.currency)}</div>
            <div class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10.5px] text-muted">
              <span>{w.currency}</span>
              {#if w.currency !== baseCurrency}<span>· ≈ {money(w.balanceBase, baseCurrency)}</span>{/if}
              {#if w.openingBalance !== 0}<span>· opened {money(w.openingBalance, w.currency)}</span>{/if}
            </div>
          </div>
          {#if w.notes}<p class="mt-2 line-clamp-2 text-[11px] text-muted">{w.notes}</p>{/if}
        </section>
      {/each}
    </div>
  {/if}

  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
      <div>
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Transfers</h2>
        <p class="text-[10.5px] text-muted">Moving money between wallets, never income or expense</p>
      </div>
      <button class="btn-secondary btn-sm" onclick={() => (transferModal = { transfer: null })} disabled={activeWallets.length < 2}><Plus size={13} /> Transfer</button>
    </div>
    {#if transferError}
      <p class="px-4 py-4 text-[12px] text-bad">{transferError}</p>
    {:else if loadingTransfers && transfers.length === 0}
      <p class="px-4 py-5 text-center text-[12px] text-muted">Loading…</p>
    {:else if transfers.length === 0}
      <p class="px-4 py-6 text-center text-[12px] text-muted">No transfers yet.</p>
    {:else}
      <div class="divide-y divide-line">
        {#each transfers as t (t.id)}
          <div class="flex flex-wrap items-center gap-3 px-4 py-3">
            <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-surface2 text-muted"><ArrowLeftRight size={14} /></span>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5 text-[12.5px] font-medium text-ink">
                <span class="truncate">{t.fromWalletName || "Wallet"}</span>
                <ArrowLeftRight size={12} class="text-muted" />
                <span class="truncate">{t.toWalletName || "Wallet"}</span>
              </div>
              <div class="truncate text-[10.5px] text-muted">{shortDate(t.date)} · {money(t.fromAmount, t.fromCurrency)} → {money(t.toAmount, t.toCurrency)}{t.fee > 0 ? ` · fee ${money(t.fee, t.fromCurrency)}` : ""}{t.notes ? ` · ${t.notes}` : ""}</div>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <button class="icon-btn !h-8 !w-8" aria-label="Edit transfer" onclick={() => (transferModal = { transfer: t })}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete transfer" onclick={() => (deletingTransfer = t)}><Trash2 size={13} /></button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

{#if transferModal}
  <MoneyTransferModal
    transfer={transferModal.transfer}
    wallets={activeWallets}
    onclose={() => (transferModal = null)}
    onsaved={() => {
      void loadTransfers();
      onRefresh();
    }}
  />
{/if}
{#if deletingWallet}
  <ConfirmDialog
    title="Delete wallet?"
    message={`${deletingWallet.name} (${deletingWallet.currency}). Its transactions and transfers are deleted too; budgets and subscriptions lose the wallet link. This cannot be undone.`}
    confirmLabel="Delete wallet"
    busy={deleteBusy}
    onconfirm={removeWallet}
    onclose={() => (deletingWallet = null)}
  />
{/if}
{#if deletingTransfer}
  <ConfirmDialog
    title="Delete transfer?"
    message={`${money(deletingTransfer.fromAmount, deletingTransfer.fromCurrency)} → ${money(deletingTransfer.toAmount, deletingTransfer.toCurrency)} on ${shortDate(deletingTransfer.date)}.`}
    confirmLabel="Delete transfer"
    busy={deleteBusy}
    onconfirm={removeTransfer}
    onclose={() => (deletingTransfer = null)}
  />
{/if}
