<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneySubscriptionModal from "./MoneySubscriptionModal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Subscription, SubscriptionHistory, SubscriptionSummary, Wallet, Category, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { money, shortDate, subscriptionCycleLabel, subscriptionStatusMeta, todayISO } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { BellRing, CalendarClock, Pencil, Play, Plus, RefreshCw, Repeat, Search, Trash2 } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    categories = [],
    currencies = [],
    baseCurrency = "USD",
    onRefresh,
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    categories: Category[];
    currencies?: Currency[];
    baseCurrency?: string;
    onRefresh: () => void;
  } = $props();

  let list = $state<Subscription[]>([]);
  let summary = $state<SubscriptionSummary | null>(null);
  let loading = $state(true);
  let error = $state("");
  let search = $state("");
  let statusFilter = $state("all");
  let modal = $state<{ sub: Subscription | null } | null>(null);
  let deleting = $state<Subscription | null>(null);
  let cancelling = $state<Subscription | null>(null);
  let busyId = $state<number | null>(null);
  let deleteBusy = $state(false);
  let runBusy = $state(false);
  let historyOpen = $state<number | null>(null);
  let history = $state<Record<number, SubscriptionHistory[]>>({});
  let req = 0;

  const filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return (list ?? []).filter((s) => {
      if (statusFilter !== "all" && s.status !== statusFilter) return false;
      if (q && !`${s.name} ${s.notes} ${s.url}`.toLowerCase().includes(q)) return false;
      return true;
    });
  });
  const counts = $derived.by(() => {
    const c: Record<string, number> = { active: 0, paused: 0, cancelled: 0, ended: 0 };
    for (const s of list ?? []) c[s.status] = (c[s.status] ?? 0) + 1;
    return c;
  });

  async function load() {
    req++;
    const mine = req;
    error = "";
    try {
      const [subs, sum] = await Promise.all([MoneyService.ListSubscriptions({ status: "", search: "" }), MoneyService.SubscriptionSummary()]);
      if (mine !== req) return;
      list = subs ?? [];
      summary = sum;
    } catch (e) {
      if (mine === req) error = errorMessage(e);
    } finally {
      if (mine === req) loading = false;
    }
  }

  $effect(() => {
    void refreshKey;
    void load();
  });

  async function afterChange() {
    await load();
    onRefresh();
  }

  async function runDue() {
    if (runBusy) return;
    runBusy = true;
    try {
      const n = await MoneyService.RunSubscriptionChargesNow();
      toasts.success(n === 0 ? "No subscriptions due" : `${n} renewal${n === 1 ? "" : "s"} posted`);
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      runBusy = false;
    }
  }

  async function postCharge(s: Subscription) {
    if (busyId != null) return;
    busyId = s.id;
    try {
      const res = await MoneyService.PostSubscriptionCharge(s.id, todayISO());
      toasts.success(`Charged ${money(res.transaction.amount, res.transaction.currency)} · next ${shortDate(res.subscription.nextBillingDate)}`);
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyId = null;
    }
  }

  async function setStatus(s: Subscription, status: string) {
    if (busyId != null) return;
    busyId = s.id;
    try {
      await MoneyService.SetSubscriptionStatus(s.id, status, "");
      toasts.success(status === "active" ? "Subscription resumed" : `Subscription ${status}`);
      cancelling = null;
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyId = null;
    }
  }

  async function cancel(s: Subscription) {
    if (busyId != null) return;
    busyId = s.id;
    try {
      await MoneyService.CancelSubscription(s.id, "Cancelled before renewal");
      toasts.success(`${s.name} cancelled — no future charges`);
      cancelling = null;
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyId = null;
    }
  }

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteSubscription(deleting.id);
      toasts.success("Subscription deleted");
      deleting = null;
      await afterChange();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function toggleHistory(s: Subscription) {
    if (historyOpen === s.id) {
      historyOpen = null;
      return;
    }
    historyOpen = s.id;
    if (history[s.id]) return;
    try {
      const rows = await MoneyService.ListSubscriptionHistory(s.id, 30);
      history = { ...history, [s.id]: rows ?? [] };
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function deadlineText(s: Subscription): string {
    const d = s.daysUntilCancel ?? 0;
    if (s.cancelByDate) return `Ends/cancel by ${shortDate(s.cancelByDate)}`;
    if (d < 0) return `Cancel deadline passed ${Math.abs(d)}d ago`;
    if (d === 0) return "Cancel deadline is today";
    return `Cancel by ${shortDate(s.cancelDeadline)} · ${d}d left`;
  }

  const statuses = [
    { id: "all", label: "All" },
    { id: "active", label: "Active" },
    { id: "paused", label: "Paused" },
    { id: "cancelled", label: "Cancelled" },
    { id: "ended", label: "Ended" },
  ];
</script>

<div class="space-y-4">
  <div class="card grid gap-px overflow-hidden bg-line sm:grid-cols-2 xl:grid-cols-4">
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Monthly cost</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none text-ink">{money(summary?.monthlyBase ?? 0, summary?.baseCurrency || baseCurrency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">{summary?.activeCount ?? 0} active subscription{summary?.activeCount === 1 ? "" : "s"}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Yearly cost</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none text-ink">{money(summary?.yearlyBase ?? 0, summary?.baseCurrency || baseCurrency)}</div>
      <div class="mt-1.5 text-[11px] text-muted">Normalized to {summary?.baseCurrency || baseCurrency}</div>
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Next renewal</div>
      {#if summary?.nextRenewal}
        <div class="num mt-2 text-[22px] font-semibold leading-none text-ink">{shortDate(summary.nextRenewal.nextBillingDate)}</div>
        <div class="mt-1.5 truncate text-[11px] text-muted">{summary.nextRenewal.name} · {money(summary.nextRenewal.amount, summary.nextRenewal.currency)} · in {summary.nextRenewal.daysUntilRenewal}d</div>
      {:else}
        <div class="num mt-2 text-[22px] font-semibold leading-none text-muted">—</div>
        <div class="mt-1.5 text-[11px] text-muted">Nothing renewing</div>
      {/if}
    </div>
    <div class="bg-surface px-5 py-4">
      <div class="eyebrow">Cancel due soon</div>
      <div class="num mt-2 text-[22px] font-semibold leading-none {(summary?.cancelDueSoon ?? 0) > 0 ? 'text-warn' : 'text-ink'}">{summary?.cancelDueSoon ?? 0}</div>
      <div class="mt-1.5 text-[11px] text-muted">Deadline within 7 days</div>
    </div>
  </div>

  <div class="card flex flex-wrap items-center gap-2 p-4">
    <div class="relative min-w-[180px] flex-1">
      <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !py-2 !pl-9" placeholder="Search subscriptions…" bind:value={search} />
    </div>
    <div class="flex flex-wrap items-center gap-1.5">
      {#each statuses as st (st.id)}
        <button class="btn-sm btn {statusFilter === st.id ? 'border border-accent/35 bg-accentsoft text-ink' : 'btn-secondary'}" onclick={() => (statusFilter = st.id)}>
          {st.label}{#if st.id !== "all"} <span class="text-[10px] text-muted">{counts[st.id] ?? 0}</span>{/if}
        </button>
      {/each}
    </div>
    <button class="btn-ghost btn-sm" onclick={runDue} disabled={runBusy}><RefreshCw size={13} /> {runBusy ? "Running…" : "Run due"}</button>
    <button class="btn-accent btn-sm" onclick={() => (modal = { sub: null })}><Plus size={13} /> Track subscription</button>
  </div>

  {#if error}
    <div class="card flex items-center justify-between gap-3 border-bad/25 p-4 text-[12.5px] text-bad"><span>{error}</span><button class="btn-secondary btn-sm" onclick={() => load()}>Retry</button></div>
  {/if}

  {#if loading && list.length === 0}
    <div class="card px-5 py-12 text-center text-[12.5px] text-muted">Loading subscriptions…</div>
  {:else if filtered.length === 0}
    <div class="card px-5 py-12 text-center">
      <span class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-tealsoft text-teal"><Repeat size={20} /></span>
      <p class="mt-3 text-[13px] font-medium text-ink">{list.length === 0 ? "No subscriptions tracked" : "Nothing in this filter"}</p>
      {#if list.length === 0}<p class="mt-1 text-[12px] text-muted">Track renewals, auto-post charges, and get notified before cancellation deadlines.</p><button class="btn-accent btn-sm mt-4" onclick={() => (modal = { sub: null })}><Plus size={13} /> Track subscription</button>{/if}
    </div>
  {:else}
    <div class="grid gap-4 lg:grid-cols-2">
      {#each filtered as s (s.id)}
        {@const meta = subscriptionStatusMeta(s.status)}
        {@const urgent = s.status === "active" && s.notifyBeforeEnd && (s.daysUntilCancel ?? 99) <= 7}
        <section class="card p-5" style="border-left:3px solid {s.color || '#0f7a7a'}">
          <div class="flex items-start justify-between gap-3">
            <div class="flex min-w-0 items-center gap-2.5">
              <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl" style="background:{s.color || '#0f7a7a'}1f;color:{s.color || '#0f7a7a'}"><Repeat size={16} /></span>
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-1.5">
                  <h3 class="min-w-0 line-clamp-2 break-words text-[14px] font-semibold leading-snug text-ink" title={s.name}>{s.name}</h3>
                  <span class="chip {meta.chip}">{meta.label}</span>
                  {#if s.autoPost}<span class="chip chip-violet">Auto-post</span>{/if}
                  {#if s.notifyBeforeEnd && s.status === "active"}<span class="chip chip-teal"><BellRing size={10} /> Reminder</span>{/if}
                </div>
                <p class="mt-0.5 line-clamp-2 break-words text-[11px] leading-snug text-muted" title={`${subscriptionCycleLabel(s.cycle, s.intervalCount, s.customDays)}${s.walletName ? ` · ${s.walletName}` : ""}${s.categoryName ? ` · ${s.categoryName}` : ""}`}>{subscriptionCycleLabel(s.cycle, s.intervalCount, s.customDays)}{s.walletName ? ` · ${s.walletName}` : ""}{s.categoryName ? ` · ${s.categoryName}` : ""}</p>
              </div>
            </div>
            <div class="shrink-0 text-right">
              <div class="num text-[22px] font-semibold leading-none text-ink">{money(s.amount, s.currency)}</div>
              {#if s.currency !== (summary?.baseCurrency || baseCurrency)}<div class="num mt-1 text-[10.5px] text-muted">{money(s.monthlyBase, summary?.baseCurrency || baseCurrency)}/mo</div>{/if}
            </div>
          </div>

          <div class="mt-4 grid gap-2 sm:grid-cols-2">
            <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2">
              <div class="text-[10.5px] text-muted">Next billing</div>
              <div class="num mt-0.5 text-[12.5px] font-medium text-ink">{shortDate(s.nextBillingDate, true)}</div>
              <div class="text-[10.5px] {(s.daysUntilRenewal ?? 0) <= 3 ? 'text-warn' : 'text-muted'}">{s.status !== "active" ? meta.label : (s.daysUntilRenewal ?? 0) <= 0 ? "Due today" : `in ${s.daysUntilRenewal} day${s.daysUntilRenewal === 1 ? "" : "s"}`}{s.endDate ? ` · ends ${shortDate(s.endDate)}` : ""}</div>
            </div>
            <div class="rounded-lg border px-3 py-2 {urgent ? 'border-warn/35 bg-warnsoft/50' : 'border-line bg-surface2/30'}">
              <div class="text-[10.5px] {urgent ? 'text-warn' : 'text-muted'}">Cancel before end</div>
              <div class="num mt-0.5 text-[12.5px] font-medium {urgent ? 'text-warn' : 'text-ink'}">{s.status === "active" ? deadlineText(s) : "—"}</div>
              <div class="text-[10.5px] {urgent ? 'text-warn' : 'text-muted'}">{s.status === "active" ? (s.notifyBeforeEnd ? `Auto-notify ${s.reminderDays}d before renewal` : "Reminders muted") : (s.cancelledAt ? `Cancelled ${shortDate(s.cancelledAt)}` : meta.label)}</div>
            </div>
          </div>
          {#if urgent}
            <div class="mt-2.5 flex items-center gap-1.5 rounded-lg border border-warn/25 bg-warnsoft px-3 py-2 text-[11.5px] text-warn">
              <CalendarClock size={14} class="shrink-0" /> Action needed — cancel before {shortDate(s.cancelDeadline)} to avoid the next charge.
            </div>
          {/if}

          <div class="mt-4 flex flex-wrap items-center gap-2">
            {#if s.status === "active"}
              <button class="btn-accent btn-sm" onclick={() => postCharge(s)} disabled={busyId === s.id}><Play size={12} /> {busyId === s.id ? "Posting…" : "Log charge"}</button>
              <button class="btn-sm btn border border-bad/25 bg-badsoft !text-bad hover:border-bad/50" onclick={() => (cancelling = s)} disabled={busyId === s.id}>Cancel now</button>
              <button class="btn-secondary btn-sm" onclick={() => setStatus(s, "paused")} disabled={busyId === s.id}>Pause</button>
            {:else if s.status === "paused"}
              <button class="btn-accent btn-sm" onclick={() => setStatus(s, "active")} disabled={busyId === s.id}><Play size={12} /> Resume</button>
            {:else if s.status === "cancelled"}
              <button class="btn-secondary btn-sm" onclick={() => setStatus(s, "active")} disabled={busyId === s.id}>Reactivate</button>
            {/if}
            <button class="btn-ghost btn-sm" onclick={() => toggleHistory(s)}>{historyOpen === s.id ? "Hide history" : "History"}</button>
            <div class="ml-auto flex items-center gap-1">
              <button class="icon-btn !h-8 !w-8" aria-label="Edit subscription" onclick={() => (modal = { sub: s })}><Pencil size={13} /></button>
              <button class="icon-btn !h-8 !w-8 hover:!border-bad/40 hover:!text-bad" aria-label="Delete subscription" onclick={() => (deleting = s)}><Trash2 size={13} /></button>
            </div>
          </div>
          {#if s.url}<a class="mt-2 inline-block truncate text-[11px] text-accent hover:underline" href={s.url} target="_blank" rel="noopener noreferrer">{s.url}</a>{/if}
          {#if s.notes}<p class="mt-2 rounded-lg bg-surface2/40 px-3 py-2 text-[11.5px] leading-relaxed text-muted">{s.notes}</p>{/if}
          {#if historyOpen === s.id}
            <div class="mt-3 border-t border-line pt-3">
              {#if !history[s.id]}
                <p class="text-[11.5px] text-muted">Loading history…</p>
              {:else if history[s.id].length === 0}
                <p class="text-[11.5px] text-muted">No history yet.</p>
              {:else}
                <div class="space-y-1.5">
                  {#each history[s.id] as h (h.id)}
                    <div class="flex items-start justify-between gap-3 text-[11.5px]">
                      <span class="min-w-0 flex-1 text-ink2"><span class="chip {h.kind === 'price_change' ? 'chip-warn' : h.kind === 'charged' ? 'chip-info' : 'chip-neutral'} mr-1.5">{h.kind.replace("_", " ")}</span>{h.message}</span>
                      <span class="shrink-0 text-[10.5px] text-muted">{shortDate(h.createdAt, true)}</span>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          {/if}
        </section>
      {/each}
    </div>
  {/if}
</div>

{#if modal}
  <MoneySubscriptionModal
    subscription={modal.sub}
    {wallets}
    {categories}
    {currencies}
    {baseCurrency}
    onclose={() => (modal = null)}
    onsaved={() => void afterChange()}
  />
{/if}
{#if deleting}
  <ConfirmDialog
    title="Delete subscription?"
    message={`${deleting.name}. Charges already posted stay in the ledger; future reminders and auto-posts stop.`}
    confirmLabel="Delete"
    busy={deleteBusy}
    onconfirm={remove}
    onclose={() => (deleting = null)}
  />
{/if}
{#if cancelling}
  <ConfirmDialog
    title="Cancel subscription?"
    message={`Cancel ${cancelling.name} now before ${shortDate(cancelling.nextBillingDate)}. Future auto-posts and cancel reminders stop immediately.`}
    confirmLabel="Cancel subscription"
    busy={busyId === cancelling.id}
    onconfirm={() => {
      if (cancelling) void cancel(cancelling);
    }}
    onclose={() => (cancelling = null)}
  />
{/if}
