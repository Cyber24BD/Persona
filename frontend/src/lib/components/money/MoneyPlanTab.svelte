<script lang="ts">
  import { untrack } from "svelte";
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import MoneyPlanItemModal from "./MoneyPlanItemModal.svelte";
  import MoneyPostPlanModal from "./MoneyPostPlanModal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { PlanResult, PlanItem, PlanItemInput, PlanPostResult, Wallet, Category, Budget, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { addDaysISO, money, planDayLabel, planItemToInput, planStatusMeta, shortDate, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { ArrowRight, Check, Clock, Pencil, Plus, RefreshCw, Repeat, Trash2, TriangleAlert } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    categories = [],
    budgets = [],
    currencies = [],
    baseCurrency = "USD",
    onRefresh,
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    categories: Category[];
    budgets: Budget[];
    currencies?: Currency[];
    baseCurrency?: string;
    onRefresh: () => void;
  } = $props();

  let start = $state(todayISO());
  let days = $state(14);
  let currency = $state(untrack(() => baseCurrency || "USD"));
  let plan = $state<PlanResult | null>(null);
  let loading = $state(true);
  let error = $state("");
  let seq = 0;
  let itemModal = $state<{ item: PlanItem | null; defaults: Partial<PlanItemInput> | null } | null>(null);
  let postItem = $state<PlanItem | null>(null);
  let deleting = $state<PlanItem | null>(null);
  let deleteBusy = $state(false);
  let clearOpen = $state(false);
  let clearBusy = $state(false);
  let clearingId = $state<number | null>(null);

  const activeWallets = $derived(wallets.filter((w) => !w.archived));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : activeWallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (currency && !codes.includes(currency)) codes.push(currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });
  const end = $derived(addDaysISO(start || todayISO(), Math.max(1, Number(days) || 1) - 1));
  const dayPresets = [7, 14, 30, 60, 90];

  async function loadPlan(s = start, d = days, c = currency) {
    seq++;
    const mine = seq;
    error = "";
    if (!plan) loading = true;
    try {
      const res = await MoneyService.GetPlan(s || todayISO(), Math.max(1, Math.min(180, Number(d) || 14)), c || baseCurrency);
      if (mine !== seq) return;
      plan = res;
    } catch (e) {
      if (mine !== seq) return;
      error = errorMessage(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  $effect(() => {
    const s = start;
    const d = days;
    const c = currency || baseCurrency;
    void refreshKey;
    void loadPlan(s, d, c);
  });

  function chooseDays(n: number) {
    days = Math.max(1, Math.min(180, Math.round(Number(n) || 14)));
  }

  function openNew(date = start || todayISO()) {
    const w = activeWallets[0];
    itemModal = {
      item: null,
      defaults: { date, kind: "expense", currency: currency || baseCurrency, walletId: w?.id || 0, status: "planned" },
    };
  }

  async function skipToggle(item: PlanItem) {
    if (clearingId != null) return;
    clearingId = item.id;
    try {
      const status = item.status === "skipped" ? "planned" : "skipped";
      await MoneyService.UpdatePlanItem({ ...planItemToInput(item), status });
      toasts.success(status === "skipped" ? "Skipped in projection" : "Restored to plan");
      await loadPlan();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      clearingId = null;
    }
  }

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeletePlanItem(deleting.id);
      toasts.success("Plan item deleted");
      deleting = null;
      await loadPlan();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function clearUnposted() {
    if (clearBusy) return;
    clearBusy = true;
    try {
      const n = await MoneyService.ClearPlanItems(start, end);
      toasts.success(`Cleared ${n} unposted item${n === 1 ? "" : "s"}`);
      clearOpen = false;
      await loadPlan();
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      clearBusy = false;
    }
  }

  function onPosted(res: PlanPostResult) {
    void res;
    void loadPlan();
    onRefresh();
  }
</script>

<div class="space-y-4">
  <!-- Projection strip -->
  <div class="card grid gap-px overflow-hidden bg-line sm:grid-cols-2 xl:grid-cols-5">
    <div class="bg-surface px-4 py-4">
      <div class="eyebrow">Starting</div>
      <div class="num mt-1.5 text-[20px] font-semibold text-ink">{money(plan?.startingBalance ?? 0, plan?.currency ?? currency)}</div>
      <div class="mt-0.5 text-[10.5px] text-muted">All active wallets</div>
    </div>
    <div class="bg-surface px-4 py-4">
      <div class="eyebrow">Planned in</div>
      <div class="num mt-1.5 text-[20px] font-semibold text-ok">{money(plan?.projectedIncome ?? 0, plan?.currency ?? currency)}</div>
      <div class="mt-0.5 text-[10.5px] text-muted">{plan?.itemCount ?? 0} planned items in range</div>
    </div>
    <div class="bg-surface px-4 py-4">
      <div class="eyebrow">Planned out</div>
      <div class="num mt-1.5 text-[20px] font-semibold text-bad">{money(plan?.projectedExpense ?? 0, plan?.currency ?? currency)}</div>
      <div class="mt-0.5 text-[10.5px] text-muted">Includes renewals</div>
    </div>
    <div class="bg-surface px-4 py-4">
      <div class="eyebrow">Ending</div>
      <div class="num mt-1.5 text-[20px] font-semibold {(plan?.endingBalance ?? 0) < 0 ? 'text-bad' : 'text-ink'}">{money(plan?.endingBalance ?? 0, plan?.currency ?? currency)}</div>
      <div class="mt-0.5 text-[10.5px] text-muted">{plan?.days ?? days} days · {shortDate(plan?.start ?? start)}</div>
    </div>
    <div class="bg-surface px-4 py-4">
      <div class="eyebrow">Lowest</div>
      <div class="num mt-1.5 text-[20px] font-semibold {(plan?.deficit ?? false) ? 'text-bad' : 'text-ink'}">{money(plan?.lowestBalance ?? 0, plan?.currency ?? currency)}</div>
      <div class="mt-0.5 text-[10.5px] {(plan?.deficit ?? false) ? 'text-bad' : 'text-muted'}">{plan?.lowestDate ? shortDate(plan.lowestDate) : "—"}{plan?.deficit ? " · dips below zero" : " · stays positive"}</div>
    </div>
  </div>

  <!-- Controls -->
  <div class="card p-4">
    <div class="flex flex-wrap items-end gap-3">
      <label class="block">
        <span class="label">Start</span>
        <input class="input !py-2" type="date" bind:value={start} />
      </label>
      <div>
        <span class="label">Next days</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each dayPresets as n}
            <button class="btn-sm btn {days === n ? 'border border-accent/35 bg-accentsoft text-ink' : 'btn-secondary'}" onclick={() => chooseDays(n)}>{n}d</button>
          {/each}
          <input class="input num !h-8 !w-[72px] !px-2 !py-1 !text-[12.5px]" type="number" min="1" max="180" value={days} oninput={(e) => (days = Math.max(1, Math.min(180, Number((e.currentTarget as HTMLInputElement).value) || 14)))} aria-label="Custom plan days" />
        </div>
      </div>
      <label class="block">
        <span class="label">Show in</span>
        <select class="input !py-2" bind:value={currency}>
          {#each currencyCodes as code}<option value={code}>{code}</option>{/each}
        </select>
      </label>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <button class="btn-ghost btn-sm" onclick={() => void loadPlan()} aria-label="Refresh plan"><RefreshCw size={13} /> Refresh</button>
        <button class="btn-secondary btn-sm" onclick={() => (clearOpen = true)}>Clear unposted</button>
        <button class="btn-accent btn-sm" onclick={() => openNew()}><Plus size={13} /> Plan item</button>
      </div>
    </div>
    {#if error}<p class="mt-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>

  {#if plan?.deficit}
    <div class="flex items-start gap-2.5 rounded-xl border border-bad/25 bg-badsoft px-4 py-3 text-[12.5px] text-bad">
      <TriangleAlert size={16} class="mt-0.5 shrink-0" />
      <div><span class="font-semibold">Plan dips below zero</span> on {shortDate(plan.lowestDate)} ({money(plan.lowestBalance, plan.currency)}). Adjust planned items, dates or wallets.</div>
    </div>
  {/if}

  {#if loading && !plan}
    <div class="card px-5 py-12 text-center text-[12.5px] text-muted">Building plan…</div>
  {:else if plan}
    <div class="space-y-2.5">
      {#each plan.daysList ?? [] as day (day.date)}
        {@const dl = planDayLabel(day.date)}
        {@const hasItems = (day.items?.length ?? 0) > 0 || (day.autoItems?.length ?? 0) > 0}
        <section class="card p-4 {day.date === todayISO() ? 'border-accent/35' : ''}">
          <div class="flex flex-col gap-3 sm:flex-row">
            <div class="flex shrink-0 items-center gap-2.5 sm:w-[104px] sm:flex-col sm:items-start sm:gap-0">
              <div class="flex items-baseline gap-1.5">
                <span class="num text-[22px] font-semibold leading-none text-ink">{dl.day}</span>
                <span class="text-[11px] font-medium uppercase tracking-[0.08em] text-muted">{dl.month}</span>
              </div>
              <div class="text-[10.5px] text-muted sm:mt-1">{dl.weekday}{day.date === todayISO() ? " · Today" : ""}</div>
              <button class="btn-ghost btn-sm sm:mt-2 !justify-start !px-0" onclick={() => openNew(day.date)}><Plus size={12} /> Add</button>
            </div>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="flex flex-wrap items-center gap-2 text-[11px] text-muted">
                  <span>Open <span class="num font-medium text-ink2">{money(day.opening, plan.currency)}</span></span>
                  <ArrowRight size={12} />
                  <span>Close <span class="num font-semibold {(day.closing ?? 0) < 0 ? 'text-bad' : 'text-ink'}">{money(day.closing, plan.currency)}</span></span>
                </div>
                {#if day.projectedIncome > 0 || day.projectedExpense > 0}
                  <div class="flex items-center gap-1.5">
                    {#if day.projectedIncome > 0}<span class="chip chip-ok">+{money(day.projectedIncome, plan.currency)}</span>{/if}
                    {#if day.projectedExpense > 0}<span class="chip chip-bad">−{money(day.projectedExpense, plan.currency)}</span>{/if}
                  </div>
                {/if}
              </div>

              {#if hasItems}
                <div class="mt-3 space-y-2">
                  {#each day.items ?? [] as it (it.id)}
                    {@const sm = planStatusMeta(it.status)}
                    <div class="flex min-w-0 items-start gap-2.5 rounded-lg border border-line bg-surface2/30 px-3 py-2 {it.status === 'skipped' ? 'opacity-60' : ''}">
                      {#if it.categoryId > 0}
                        <MoneyCategoryIcon icon={it.categoryIcon} color={it.categoryColor || (it.kind === "income" ? "#157f52" : "#b4291f")} size={12} tile={24} rounded="rounded-[8px]" className="mt-0.5" />
                      {:else}
                        <span class="ml-1 mt-1.5 h-2 w-2 shrink-0 rounded-full" style="background:{it.kind === 'income' ? '#157f52' : '#b4291f'}"></span>
                      {/if}
                      <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-1.5">
                          <span class="min-w-0 break-words text-[12.5px] font-medium leading-snug text-ink {it.status === 'skipped' ? 'line-through' : ''}" title={it.title}>{it.title}</span>
                          <span class="chip {sm.chip}">{sm.label}</span>
                        </div>
                        <div class="mt-0.5 line-clamp-2 break-words text-[10.5px] leading-snug text-muted" title={`${it.categoryName || "Uncategorized"}${it.walletName ? ` · ${it.walletName}` : ""}${it.budgetName ? ` · ${it.budgetName}` : ""}${it.notes ? ` · ${it.notes}` : ""}`}>{it.categoryName || "Uncategorized"}{it.walletName ? ` · ${it.walletName}` : ""}{it.budgetName ? ` · ${it.budgetName}` : ""}{it.notes ? ` · ${it.notes}` : ""}</div>
                        <div class="mt-2 flex flex-wrap items-center justify-between gap-2">
                          <div class="num shrink-0 text-[12.5px] font-semibold {it.kind === 'income' ? 'text-ok' : 'text-ink'}">{it.kind === "income" ? "+" : "−"}{money(it.amount, it.currency)}</div>
                          <div class="ml-auto flex shrink-0 items-center gap-1">
                            {#if it.status === "planned"}
                              <button class="btn-accent btn-sm !h-7 !px-2" onclick={() => (postItem = it)}><Check size={12} /> Post</button>
                              <button class="icon-btn !h-7 !w-7 !text-[14px] leading-none" title="Skip in projection" aria-label="Skip plan item" onclick={() => skipToggle(it)} disabled={clearingId === it.id}>×</button>
                            {:else if it.status === "skipped"}
                              <button class="icon-btn !h-7 !w-7" title="Restore to plan" aria-label="Restore plan item" onclick={() => skipToggle(it)} disabled={clearingId === it.id}><RefreshCw size={12} /></button>
                            {/if}
                            <button class="icon-btn !h-7 !w-7" aria-label="Edit plan item" onclick={() => (itemModal = { item: it, defaults: null })}><Pencil size={12} /></button>
                            <button class="icon-btn !h-7 !w-7 hover:!border-bad/40 hover:!text-bad" aria-label="Delete plan item" onclick={() => (deleting = it)}><Trash2 size={12} /></button>
                          </div>
                        </div>
                      </div>
                    </div>
                  {/each}
                  {#each day.autoItems ?? [] as ev (ev.kind + ev.sourceId + ev.title)}
                    {@const isRecurring = ev.kind.startsWith("recurring_")}
                    {@const isIncome = ev.kind === "recurring_income"}
                    <div class="flex min-w-0 items-start gap-2 rounded-lg border border-dashed border-line px-3 py-2">
                      <span class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-md {ev.kind === 'subscription' ? 'bg-tealsoft text-teal' : isIncome ? 'bg-oksoft text-ok' : isRecurring ? 'bg-badsoft text-bad' : 'bg-warnsoft text-warn'}">
                        {#if ev.kind === "subscription" || isRecurring}<Repeat size={12} />{:else}<Clock size={12} />{/if}
                      </span>
                      <div class="min-w-0 flex-1">
                        <div class="line-clamp-2 break-words text-[12px] font-medium leading-snug text-ink" title={ev.title}>{ev.title}</div>
                        <div class="mt-0.5 line-clamp-2 break-words text-[10.5px] leading-snug text-muted" title={`${ev.note}${ev.kind === "budget" ? ` · ${money(ev.amount, ev.currency)} envelope` : ""}`}>{ev.note}{ev.kind === "budget" ? ` · ${money(ev.amount, ev.currency)} envelope` : ""}</div>
                      </div>
                      {#if ev.kind === "subscription" && ev.amount > 0}
                        <div class="num shrink-0 text-[12px] font-medium text-bad">−{money(ev.amount, ev.currency)}</div>
                      {:else if isRecurring && ev.amount > 0}
                        <div class="num shrink-0 text-[12px] font-medium {isIncome ? 'text-ok' : 'text-bad'}">{isIncome ? "+" : "−"}{money(ev.amount, ev.currency)}</div>
                      {/if}
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </div>
        </section>
      {/each}
    </div>
  {/if}
</div>

{#if itemModal}
  <MoneyPlanItemModal
    item={itemModal.item}
    defaults={itemModal.defaults}
    {wallets}
    {categories}
    {budgets}
    {currencies}
    {baseCurrency}
    onclose={() => (itemModal = null)}
    onsaved={() => {
      void loadPlan();
      onRefresh();
    }}
  />
{/if}
{#if postItem}
  <MoneyPostPlanModal item={postItem} wallets={activeWallets} onclose={() => (postItem = null)} onsaved={onPosted} />
{/if}
{#if deleting}
  <ConfirmDialog
    title="Delete plan item?"
    message={`${deleting.title} · ${money(deleting.amount, deleting.currency)} on ${shortDate(deleting.date)}.${deleting.postedTransactionId ? " The posted transaction stays in the ledger; it just loses this plan link." : ""}`}
    confirmLabel="Delete"
    busy={deleteBusy}
    onconfirm={remove}
    onclose={() => (deleting = null)}
  />
{/if}
{#if clearOpen}
  <ConfirmDialog
    title="Clear unposted plan items?"
    message="Deletes every planned (not posted) item between {start} and {end}. Posted transactions stay."
    confirmLabel="Clear unposted"
    busy={clearBusy}
    onconfirm={clearUnposted}
    onclose={() => (clearOpen = false)}
  />
{/if}
