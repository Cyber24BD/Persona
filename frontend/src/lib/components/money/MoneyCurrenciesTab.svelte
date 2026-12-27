<script lang="ts">
  import { untrack } from "svelte";
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Settings, Currency, ExchangeRate, RateSyncResult, ConvertResult } from "../../../../bindings/persona/internal/modules/money/models";
  import { money, moneyInputValue, shortDate } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { ArrowLeftRight, CloudDownload, Plus, Save, Trash2 } from "lucide-svelte";

  let {
    refreshKey = 0,
    settings = null,
    currencies = [],
    baseCurrency = "USD",
    onRefresh,
  }: {
    refreshKey?: number;
    settings: Settings | null;
    currencies: Currency[];
    baseCurrency?: string;
    onRefresh: () => void;
  } = $props();

  let baseCurrencyField = $state(untrack(() => settings?.baseCurrency || baseCurrency));
  let autoRates = $state(untrack(() => settings?.autoRatesEnabled ?? true));
  let settingsBusy = $state(false);
  let settingsError = $state("");
  let syncBusy = $state(false);
  let lastSync = $state<RateSyncResult | null>(null);

  let rates = $state<ExchangeRate[]>([]);
  let ratesLoading = $state(true);
  let ratesError = $state("");
  let rateBase = $state(untrack(() => settings?.baseCurrency || baseCurrency));
  let rateQuote = $state("");
  let rateValue = $state<number>(0);
  let rateBusy = $state(false);

  let addingCurrency = $state(false);
  let newCode = $state("");
  let newName = $state("");
  let newSymbol = $state("");
  let newDecimals = $state(2);
  let currencyBusy = $state(false);
  let deletingCurrency = $state<Currency | null>(null);
  let deletingRate = $state<ExchangeRate | null>(null);
  let deleteBusy = $state(false);

  let convertAmount = $state<number>(100);
  let convertFrom = $state(untrack(() => settings?.baseCurrency || baseCurrency));
  let convertTo = $state("EUR");
  let convertResult = $state<ConvertResult | null>(null);
  let convertSeq = 0;

  let req = 0;
  const currencyCodes = $derived(currencies.map((c) => c.code));
  const codeOptions = $derived.by(() => {
    const codes = [...currencyCodes];
    if (convertTo && !codes.includes(convertTo)) codes.push(convertTo);
    return codes;
  });

  async function loadRates() {
    req++;
    const mine = req;
    ratesError = "";
    try {
      const res = await MoneyService.ListRates();
      if (mine !== req) return;
      rates = res ?? [];
      if (!rateQuote) rateQuote = currencyCodes.find((c) => c !== (rateBase || baseCurrency)) || "";
    } catch (e) {
      if (mine === req) ratesError = errorMessage(e);
    } finally {
      if (mine === req) ratesLoading = false;
    }
  }

  $effect(() => {
    void refreshKey;
    void loadRates();
  });

  $effect(() => {
    const s = settings;
    if (!s) return;
    baseCurrencyField = s.baseCurrency;
    autoRates = s.autoRatesEnabled;
  });

  $effect(() => {
    const amt = Number(convertAmount) || 0;
    const from = convertFrom;
    const to = convertTo;
    void refreshKey;
    if (!from || !to) {
      convertResult = null;
      return;
    }
    convertSeq++;
    const mine = convertSeq;
    void MoneyService.ConvertCurrency({ amount: amt, from, to })
      .then((res) => {
        if (mine === convertSeq) convertResult = res;
      })
      .catch(() => {
        if (mine === convertSeq) convertResult = null;
      });
  });

  async function saveSettings() {
    if (settingsBusy) return;
    settingsBusy = true;
    settingsError = "";
    try {
      const res = await MoneyService.SaveMoneySettings({ baseCurrency: baseCurrencyField, autoRatesEnabled: autoRates });
      baseCurrencyField = res.baseCurrency;
      autoRates = res.autoRatesEnabled;
      rateBase = res.baseCurrency;
      convertFrom = res.baseCurrency;
      toasts.success(`Base currency set to ${res.baseCurrency}`);
      await loadRates();
      onRefresh();
    } catch (e) {
      settingsError = errorMessage(e);
    } finally {
      settingsBusy = false;
    }
  }

  async function syncRates() {
    if (syncBusy) return;
    syncBusy = true;
    try {
      const res = await MoneyService.SyncRates();
      lastSync = res;
      if (res.error) toasts.error(`Rate sync: ${res.error}`);
      else toasts.success(`Rates synced · ${res.updated} updated${res.skipped ? `, ${res.skipped} kept` : ""}`);
      await loadRates();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      syncBusy = false;
    }
  }

  async function saveRate() {
    if (rateBusy) return;
    if (!rateBase || !rateQuote || rateBase === rateQuote) {
      toasts.error("Choose two different currencies.");
      return;
    }
    if (!(Number(rateValue) > 0)) {
      toasts.error("Enter a rate above zero.");
      return;
    }
    rateBusy = true;
    try {
      const saved = await MoneyService.SaveRate({ id: 0, baseCode: rateBase, quoteCode: rateQuote, rate: Number(rateValue) });
      toasts.success(`Manual rate saved: 1 ${saved.baseCode} = ${saved.rate} ${saved.quoteCode}`);
      rateValue = 0;
      await loadRates();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      rateBusy = false;
    }
  }

  async function removeRate() {
    if (!deletingRate || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteRate(deletingRate.id);
      toasts.success("Rate deleted");
      deletingRate = null;
      await loadRates();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function createCurrency() {
    if (currencyBusy) return;
    if (!newCode.trim() || !newName.trim()) {
      toasts.error("Code and name are required.");
      return;
    }
    currencyBusy = true;
    try {
      const saved = await MoneyService.CreateCurrency({ code: newCode.trim().toUpperCase(), name: newName.trim(), symbol: newSymbol.trim() || newCode.trim().toUpperCase(), decimals: Number(newDecimals) || 0 });
      toasts.success(`${saved.code} added`);
      addingCurrency = false;
      newCode = "";
      newName = "";
      newSymbol = "";
      newDecimals = 2;
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      currencyBusy = false;
    }
  }

  async function removeCurrency() {
    if (!deletingCurrency || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteCurrency(deletingCurrency.code);
      toasts.success(`${deletingCurrency.code} deleted`);
      deletingCurrency = null;
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
      deletingCurrency = null;
    } finally {
      deleteBusy = false;
    }
  }

  function swapConvert() {
    const f = convertFrom;
    convertFrom = convertTo;
    convertTo = f;
  }
</script>

<div class="space-y-4">
  <div class="grid gap-4 lg:grid-cols-2">
    <!-- Base settings -->
    <section class="card p-5">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Reporting currency</h2>
          <p class="text-[11px] text-muted">Wallets, budgets and transactions keep their own currencies</p>
        </div>
        <button class="btn-ghost btn-sm" onclick={syncRates} disabled={syncBusy}><CloudDownload size={13} /> {syncBusy ? "Syncing…" : "Sync rates"}</button>
      </div>
      <div class="mt-4 grid gap-3 sm:grid-cols-2">
        <label class="block">
          <span class="label">Base currency</span>
          <select class="input" bind:value={baseCurrencyField}>
            {#each currencies as c (c.code)}<option value={c.code}>{c.code} · {c.name}</option>{/each}
          </select>
        </label>
        <div>
          <span class="label">Auto rates</span>
          <label class="flex h-[42px] items-center gap-2 rounded-lg border border-line bg-surface px-3 text-[12.5px] text-ink2">
            <input type="checkbox" bind:checked={autoRates} /> Fetch rates in background
          </label>
        </div>
      </div>
      <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
        <div class="text-[11px] text-muted">
          {#if settings?.lastRateSyncAt}
            Last sync {shortDate(settings.lastRateSyncAt.slice(0, 10), true)} · {settings.lastRateSyncStatus || "—"}{#if settings.lastRateSyncError} · {settings.lastRateSyncError}{/if}
          {:else}
            Manual rates always override auto rates.
          {/if}
        </div>
        <button class="btn-accent btn-sm" onclick={saveSettings} disabled={settingsBusy}><Save size={13} /> {settingsBusy ? "Saving…" : "Save"}</button>
      </div>
      {#if settingsError}<p class="mt-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{settingsError}</p>{/if}
      {#if lastSync?.providers?.length}<p class="mt-2 text-[11px] text-muted">Providers: {lastSync.providers.join(", ")} · {lastSync.updated} updated, {lastSync.skipped} kept manual/unknown</p>{/if}
    </section>

    <!-- Converter -->
    <section class="card p-5">
      <h2 class="text-sm font-semibold tracking-[-0.01em]">Convert</h2>
      <p class="text-[11px] text-muted">Manual direct → auto direct → inverse → multi-hop cross rates</p>
      <div class="mt-4 grid grid-cols-[1fr_auto_1fr] items-end gap-2">
        <label class="block">
          <span class="label">From</span>
          <select class="input" bind:value={convertFrom}>
            {#each codeOptions as code}<option value={code}>{code}</option>{/each}
          </select>
        </label>
        <button class="icon-btn mb-0.5" aria-label="Swap currencies" onclick={swapConvert}><ArrowLeftRight size={15} /></button>
        <label class="block">
          <span class="label">To</span>
          <select class="input" bind:value={convertTo}>
            {#each codeOptions as code}<option value={code}>{code}</option>{/each}
          </select>
        </label>
      </div>
      <label class="mt-3 block">
        <span class="label">Amount ({convertFrom})</span>
        <input class="input num" type="number" step="0.01" inputmode="decimal" value={moneyInputValue(convertAmount)} oninput={(e) => (convertAmount = Number((e.currentTarget as HTMLInputElement).value) || 0)} />
      </label>
      <div class="mt-3 rounded-xl border border-line bg-surface2/30 p-4">
        {#if convertResult?.rateMissing}
          <div class="text-[12.5px] font-medium text-warn">No rate from {convertFrom} to {convertTo}</div>
          <div class="mt-1 text-[11px] text-muted">Add a manual rate or sync automatic rates.</div>
        {:else if convertResult}
          <div class="num text-[26px] font-semibold leading-none text-ink">{money(convertResult.converted, convertResult.to)}</div>
          <div class="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-muted">
            <span class="chip chip-neutral">1 {convertResult.from} = {convertResult.rate.toPrecision(6)} {convertResult.to}</span>
            <span class="chip {convertResult.source.includes('manual') ? 'chip-violet' : convertResult.source === 'same' ? 'chip-neutral' : 'chip-info'}">{convertResult.source.replaceAll("_", " ")}</span>
            {#if convertResult.path}<span class="font-mono text-[10.5px]">{convertResult.path}</span>{/if}
          </div>
        {:else}
          <div class="text-[12px] text-muted">Enter an amount to convert.</div>
        {/if}
      </div>
    </section>
  </div>

  <div class="grid gap-4 lg:grid-cols-[1.25fr_1fr]">
    <!-- Currencies -->
    <section class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-5 py-3.5">
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Currencies</h2>
          <p class="text-[11px] text-muted">{currencies.length} available · custom codes supported</p>
        </div>
        <button class="btn-secondary btn-sm" onclick={() => (addingCurrency = !addingCurrency)}><Plus size={13} /> Add currency</button>
      </div>
      {#if addingCurrency}
        <div class="grid gap-2 border-b border-line bg-surface2/30 p-4 sm:grid-cols-5">
          <label class="block"><span class="label">Code</span><input class="input !py-2 uppercase" bind:value={newCode} maxlength="6" placeholder="XTS" /></label>
          <label class="block sm:col-span-2"><span class="label">Name</span><input class="input !py-2" bind:value={newName} placeholder="Test coin" /></label>
          <label class="block"><span class="label">Symbol</span><input class="input !py-2" bind:value={newSymbol} placeholder="T" maxlength="16" /></label>
          <div class="flex items-end gap-1.5">
            <label class="block w-[70px]"><span class="label">Dec.</span><input class="input num !py-2 !px-2" type="number" min="0" max="4" bind:value={newDecimals} /></label>
            <button class="btn-accent btn-sm mb-0.5" onclick={createCurrency} disabled={currencyBusy}>Add</button>
          </div>
        </div>
      {/if}
      <div class="max-h-[460px] divide-y divide-line overflow-y-auto">
        {#each currencies as c (c.code)}
          <div class="flex items-center gap-3 px-5 py-2.5">
            <span class="flex h-7 w-8 shrink-0 items-center justify-center rounded-md bg-surface2 font-mono text-[11px] font-semibold text-ink2">{c.code}</span>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5"><span class="min-w-0 break-words text-[12.5px] font-medium leading-snug text-ink" title={c.name}>{c.name}</span>{#if c.isBase}<span class="chip chip-accent">Base</span>{/if}</div>
              <div class="mt-0.5 line-clamp-2 break-words text-[10.5px] leading-snug text-muted">{c.symbol} · {c.decimals} decimals · {c.isBase ? "reporting currency" : c.rateSource === "missing" ? "no rate yet" : `1 ${c.code} = ${c.baseRate.toPrecision(5)} ${baseCurrency} · ${c.rateSource.replaceAll("_", " ")}`}</div>
            </div>
            {#if !c.isBase}
              <button class="icon-btn !h-7 !w-7 hover:!border-bad/40 hover:!text-bad" aria-label="Delete currency {c.code}" onclick={() => (deletingCurrency = c)}><Trash2 size={12} /></button>
            {/if}
          </div>
        {/each}
      </div>
    </section>

    <!-- Rates -->
    <section class="card overflow-hidden">
      <div class="border-b border-line px-5 py-3.5">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Exchange rates</h2>
        <p class="text-[11px] text-muted">1 baseCode = rate × quoteCode · manual wins</p>
      </div>
      <div class="grid gap-2 border-b border-line bg-surface2/30 p-4 sm:grid-cols-[1fr_1fr_0.8fr_auto]">
        <label class="block"><span class="label">From</span><select class="input !py-2 !text-[12px]" bind:value={rateBase}>{#each currencyCodes as code}<option value={code}>{code}</option>{/each}</select></label>
        <label class="block"><span class="label">To</span><select class="input !py-2 !text-[12px]" bind:value={rateQuote}>{#each currencyCodes as code}<option value={code}>{code}</option>{/each}</select></label>
        <label class="block"><span class="label">Rate</span><input class="input num !py-2" type="number" min="0" step="0.000001" inputmode="decimal" value={moneyInputValue(rateValue) || ""} oninput={(e) => (rateValue = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" /></label>
        <div class="flex items-end"><button class="btn-accent btn-sm mb-0.5 w-full sm:w-auto" onclick={saveRate} disabled={rateBusy}>{rateBusy ? "Saving…" : "Save manual"}</button></div>
      </div>
      {#if ratesError}<p class="px-5 py-3 text-[12px] text-bad">{ratesError}</p>
      {:else if ratesLoading && rates.length === 0}<p class="px-5 py-5 text-center text-[12px] text-muted">Loading rates…</p>
      {:else if rates.length === 0}<p class="px-5 py-6 text-center text-[12px] text-muted">No rates yet. Save a manual rate or sync automatic ones.</p>
      {:else}
        <div class="max-h-[420px] divide-y divide-line overflow-y-auto">
          {#each rates as r (r.id)}
            <div class="flex items-center gap-3 px-5 py-2.5">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-mono text-[12px] font-semibold text-ink">{r.baseCode} → {r.quoteCode}</span>
                  <span class="chip {r.source === 'manual' ? 'chip-violet' : 'chip-info'}">{r.source}</span>
                </div>
                <div class="num truncate text-[10.5px] text-muted">1 {r.baseCode} = {r.rate.toPrecision(7)} {r.quoteCode} · inverse {r.inverseRate.toPrecision(6)}{r.fetchedAt ? ` · fetched ${shortDate(r.fetchedAt.slice(0, 10), true)}` : ""}</div>
              </div>
              <button class="icon-btn !h-7 !w-7 hover:!border-bad/40 hover:!text-bad" aria-label="Delete rate" onclick={() => (deletingRate = r)}><Trash2 size={12} /></button>
            </div>
          {/each}
        </div>
      {/if}
    </section>
  </div>
</div>

{#if deletingCurrency}
  <ConfirmDialog
    title="Delete currency?"
    message={`${deletingCurrency.code} · ${deletingCurrency.name}. Only unused non-base currencies can be removed.`}
    confirmLabel="Delete currency"
    busy={deleteBusy}
    onconfirm={removeCurrency}
    onclose={() => (deletingCurrency = null)}
  />
{/if}
{#if deletingRate}
  <ConfirmDialog
    title="Delete exchange rate?"
    message={`1 ${deletingRate.baseCode} = ${deletingRate.rate} ${deletingRate.quoteCode} (${deletingRate.source}). Base-currency snapshots will be recalculated.`}
    confirmLabel="Delete rate"
    busy={deleteBusy}
    onconfirm={removeRate}
    onclose={() => (deletingRate = null)}
  />
{/if}
