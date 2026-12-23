<script lang="ts">
  import { onMount } from "svelte";
  import EmptyState from "./EmptyState.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import BusinessRecurringModal from "./BusinessRecurringModal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type {
    Client,
    MoneyCategory,
    RecurringRule,
    SubscriptionSummary,
    UpcomingBill,
  } from "../../../bindings/persona/internal/modules/business/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import { daysUntilLabel, frequencyLabel, money, recurringRuleToInput } from "../business";
  import { formatDay } from "../tasks";
  import {
    Plus,
    Pencil,
    Trash2,
    Play,
    Pause,
    RefreshCw,
    Repeat,
    Bell,
    CreditCard,
    CalendarDays,
    Clock,
    Zap,
  } from "lucide-svelte";

  let { categories = [], clients = [] }: { categories?: MoneyCategory[]; clients?: Client[] } = $props();

  let rules = $state<RecurringRule[]>([]);
  let upcoming = $state<UpcomingBill[]>([]);
  let subs = $state<SubscriptionSummary | null>(null);
  let days = $state(30);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let modal = $state<{ open: boolean; rule: RecurringRule | null }>({ open: false, rule: null });
  let deleting = $state<RecurringRule | null>(null);
  let deleteBusy = $state(false);
  let runBusy = $state(false);
  const SUB_PAGE = 8;
  const UPCOMING_PAGE = 12;
  const RULE_PAGE = 10;
  let subLimit = $state(SUB_PAGE);
  let upcomingLimit = $state(UPCOMING_PAGE);
  let ruleLimit = $state(RULE_PAGE);
  let loadSeq = 0;

  const currency = $derived(subs?.currency || "USD");
  const subscriptionItems = $derived(subs?.items ?? []);
  const visibleSubs = $derived(subscriptionItems.slice(0, subLimit));
  const remainingSubs = $derived(Math.max(0, subscriptionItems.length - visibleSubs.length));
  const visibleUpcoming = $derived(upcoming.slice(0, upcomingLimit));
  const remainingUpcoming = $derived(Math.max(0, upcoming.length - visibleUpcoming.length));
  const visibleRules = $derived(rules.slice(0, ruleLimit));
  const remainingRules = $derived(Math.max(0, rules.length - visibleRules.length));

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "business") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    const seq = ++loadSeq;
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const [ruleList, bills, summary] = await Promise.all([
        BusinessService.ListRecurringRules({ kind: "", active: "", subscriptionOnly: false, search: "" }),
        BusinessService.UpcomingBills(Number(days) || 30),
        BusinessService.SubscriptionSummary(),
      ]);
      if (seq !== loadSeq) return;
      rules = ruleList ?? [];
      upcoming = bills ?? [];
      subs = summary ?? null;
      subLimit = SUB_PAGE;
      upcomingLimit = UPCOMING_PAGE;
      ruleLimit = RULE_PAGE;
    } catch (e) {
      if (seq !== loadSeq) return;
      error = errorMessage(e);
    } finally {
      if (seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  function changeDays(e: Event) {
    days = Number((e.currentTarget as HTMLSelectElement).value) || 30;
    void load(true);
  }

  async function toggleActive(rule: RecurringRule) {
    try {
      const input = recurringRuleToInput(rule);
      input.active = !rule.active;
      await BusinessService.UpdateRecurringRule(input);
      toasts.success(rule.active ? `Paused “${rule.name}”` : `Resumed “${rule.name}”`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function runNow() {
    if (runBusy) return;
    runBusy = true;
    try {
      const n = await BusinessService.RunRecurringNow();
      toasts.success(n > 0 ? `Posted ${n} recurring ${n === 1 ? "entry" : "entries"}` : "Nothing due right now");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      runBusy = false;
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    const target = deleting;
    deleteBusy = true;
    try {
      await BusinessService.DeleteRecurringRule(target.id);
      toasts.success(`Deleted “${target.name}”`);
      deleting = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }
</script>

<div class="mb-5 flex flex-wrap items-center gap-2">
  <div class="min-w-0">
    <div class="text-[13px] font-semibold text-ink">Bills, subscriptions & recurring income</div>
    <div class="text-[11.5px] text-muted">Due occurrences post automatically once per day and remind you before they arrive.</div>
  </div>
  <div class="ml-auto flex flex-wrap items-center gap-2">
    <button class="btn-secondary btn-sm" onclick={() => load(true)} disabled={refreshing}>
      <RefreshCw size={13} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-secondary btn-sm" onclick={runNow} disabled={runBusy}>
      <Zap size={13} /> {runBusy ? "Posting…" : "Run now"}
    </button>
    <button class="btn-accent" onclick={() => (modal = { open: true, rule: null })}>
      <Plus size={15} /> New rule
    </button>
  </div>
</div>

{#if error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</div>
{/if}

{#if loading && rules.length === 0 && !subs}
  <div class="grid gap-4 lg:grid-cols-3">
    <div class="card h-[200px] animate-pulse bg-surface2/40"></div>
    <div class="card h-[200px] animate-pulse bg-surface2/40 lg:col-span-2"></div>
  </div>
{:else}
  <div class="grid gap-4 lg:grid-cols-3">
    <!-- Subscription summary -->
    <section class="card p-4">
      <div class="flex items-start justify-between gap-2">
        <div>
          <div class="eyebrow">Subscriptions</div>
          <h2 class="mt-0.5 flex items-center gap-1.5 text-[15px] font-semibold text-ink"><CreditCard size={15} class="text-violet" /> Monthly cost</h2>
        </div>
        <span class="chip-neutral">{(subs?.count ?? 0)} active</span>
      </div>
      <div class="mt-3 grid grid-cols-2 gap-2">
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Per month</div>
          <div class="num mt-0.5 min-w-0 truncate text-[17px] font-semibold text-ink" title={money(subs?.monthlyTotal, currency)}>{money(subs?.monthlyTotal, currency)}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Per year</div>
          <div class="num mt-0.5 min-w-0 truncate text-[17px] font-semibold text-ink" title={money(subs?.yearlyTotal, currency)}>{money(subs?.yearlyTotal, currency)}</div>
        </div>
      </div>
      {#if subs?.nextRenewal}
        <div class="mt-3 flex flex-wrap items-center gap-1.5 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px]">
          <CalendarDays size={13} class="shrink-0 text-muted" />
          <span class="min-w-0 truncate text-ink2">
            Next renewal: <span class="font-medium text-ink">{subs.nextRenewalName}</span> · {formatDay(subs.nextRenewal)}
          </span>
          <span class="chip-neutral ml-auto">{daysUntilLabel(subs.nextRenewalDays)}</span>
        </div>
      {/if}
      {#if (subs?.items?.length ?? 0) === 0}
        <p class="mt-3 text-[12px] leading-relaxed text-muted">
          No active subscriptions yet. Mark a recurring rule as a subscription to normalize its weekly, quarterly or yearly cost here.
        </p>
      {:else}
        <div class="mt-3 space-y-1.5">
          {#each visibleSubs as it (it.ruleId)}
            <div class="flex items-center justify-between gap-2 rounded-lg border border-line bg-surface2/30 px-2.5 py-1.5 text-[12px]">
              <span class="flex min-w-0 flex-1 items-center gap-1.5">
                <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${it.categoryColor || "#64748b"}`}></span>
                <span class="min-w-0 truncate text-ink2">{it.name}</span>
                <span class="shrink-0 text-[10.5px] text-muted">{frequencyLabel(it.frequency)}</span>
              </span>
              <span class="num shrink-0 text-right font-medium text-ink">
                {money(it.monthlyCost, currency)}<span class="text-[10.5px] font-normal text-muted">/mo</span>
              </span>
            </div>
          {/each}
          {#if remainingSubs > 0}
            <button class="btn-ghost !h-8 w-full !justify-center !text-[11px]" onclick={() => (subLimit += SUB_PAGE)}>
              Show more subscriptions ({remainingSubs} remaining)
            </button>
          {/if}
        </div>
      {/if}
    </section>

    <!-- Upcoming timeline -->
    <section class="card p-4 lg:col-span-2">
      <div class="flex flex-wrap items-end justify-between gap-2">
        <div>
          <div class="eyebrow">Timeline</div>
          <h2 class="mt-0.5 flex items-center gap-1.5 text-[15px] font-semibold text-ink"><Clock size={15} class="text-info" /> Upcoming bills</h2>
        </div>
        <div class="flex items-center gap-2">
          <label class="text-[11px] font-medium text-muted" for="bills-days">Window</label>
          <select id="bills-days" class="input !h-8 !w-auto !py-0 !text-[12px]" value={days} onchange={changeDays}>
            <option value={14}>14 days</option>
            <option value={30}>30 days</option>
            <option value={60}>60 days</option>
            <option value={90}>90 days</option>
            <option value={365}>1 year</option>
          </select>
        </div>
      </div>
      {#if upcoming.length === 0}
        <p class="py-8 text-center text-[12.5px] text-muted">
          No active rules are due in the next {days} days. Add a bill or subscription to see its schedule here.
        </p>
      {:else}
        <div class="mt-3 space-y-1.5">
          {#each visibleUpcoming as u (u.ruleId + "-" + u.dueDate)}
            <div class="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2">
              <div class="w-[64px] shrink-0">
                <div class="text-[11px] font-semibold text-ink">{formatDay(u.dueDate)}</div>
                <div class="text-[10px] {u.daysUntil === 0 ? 'text-warn' : 'text-muted'}">{daysUntilLabel(u.daysUntil)}</div>
              </div>
              <div class="min-w-0 flex-1">
                <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                  <span class="min-w-0 max-w-full truncate text-[12.5px] font-medium text-ink">{u.name}</span>
                  {#if u.isSubscription}
                    <span class="chip-violet !text-[10px]"><Repeat size={10} /> Subscription</span>
                  {/if}
                  {#if u.kind === "income"}
                    <span class="chip-ok !text-[10px]">Income</span>
                  {/if}
                  {#if !u.autoPost}
                    <span class="chip-neutral !text-[10px]">Manual</span>
                  {/if}
                </div>
                <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-muted">
                  <span>{frequencyLabel(u.frequency)}</span>
                  {#if u.categoryName}
                    <span class="inline-flex items-center gap-1">
                      <span class="h-1.5 w-1.5 rounded-full" style={`background:${u.categoryColor || "#64748b"}`}></span>
                      {u.categoryName}
                    </span>
                  {/if}
                  {#if u.reminderDays > 0}
                    <span class="inline-flex items-center gap-0.5"><Bell size={10} /> {u.reminderDays}d before</span>
                  {/if}
                </div>
              </div>
              <div class="num shrink-0 text-[13px] font-semibold {u.kind === 'income' ? 'text-ok' : 'text-ink'}">
                {u.kind === "income" ? "+" : ""}{money(u.amount, currency)}
              </div>
            </div>
          {/each}
          {#if remainingUpcoming > 0}
            <button class="btn-secondary btn-sm w-full !justify-center" onclick={() => (upcomingLimit += UPCOMING_PAGE)}>
              Show more bills ({remainingUpcoming} remaining)
            </button>
          {/if}
        </div>
      {/if}
    </section>
  </div>

  <!-- Rules management -->
  <section class="card mt-4 p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <div class="eyebrow">Automation</div>
        <h2 class="mt-0.5 text-[15px] font-semibold text-ink">Recurring rules</h2>
      </div>
      <span class="chip-neutral">{rules.length} {rules.length === 1 ? "rule" : "rules"}</span>
    </div>

    {#if rules.length === 0}
      <EmptyState
        icon={Repeat}
        title="No recurring rules yet"
        hint="Add rent, utilities, subscriptions or salary. Auto-post creates money entries when due; reminders warn you before each charge."
        tone={toneTiles.violet}
      >
        {#snippet action()}
          <button class="btn-accent" onclick={() => (modal = { open: true, rule: null })}><Plus size={15} /> New rule</button>
        {/snippet}
      </EmptyState>
    {:else}
      <div class="mt-3 space-y-2">
        {#each visibleRules as r (r.id)}
          <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2.5">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                  <span class="min-w-0 max-w-full truncate text-[13px] font-semibold text-ink">{r.name}</span>
                  <span class="{r.kind === 'income' ? 'chip-ok' : 'chip-warn'} !text-[10px]">{r.kind === "income" ? "Income" : "Expense"}</span>
                  <span class="chip-neutral !text-[10px]">{frequencyLabel(r.frequency)}</span>
                  {#if r.isSubscription}<span class="chip-violet !text-[10px]"><Repeat size={10} /> Subscription</span>{/if}
                  {#if r.active}
                    <span class="chip-ok !text-[10px]">Active</span>
                  {:else}
                    <span class="chip-neutral !text-[10px]">Paused</span>
                  {/if}
                </div>
                <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                  <span class="num font-semibold text-ink2">{money(r.amount, currency)}</span>
                  <span>·</span>
                  <span>Next {formatDay(r.nextDate)}{r.endDate ? ` · ends ${formatDay(r.endDate)}` : ""}</span>
                  {#if r.categoryName}
                    <span>·</span>
                    <span class="inline-flex items-center gap-1">
                      <span class="h-1.5 w-1.5 rounded-full" style={`background:${r.categoryColor || "#64748b"}`}></span>
                      {r.categoryName}
                    </span>
                  {/if}
                  <span>·</span>
                  <span class="inline-flex items-center gap-1"><Bell size={10} /> {r.reminderDays}d</span>
                  <span>·</span>
                  <span>{r.autoPost ? "Auto-post on" : "Manual post"}</span>
                  {#if r.lastPostedDate}
                    <span>·</span>
                    <span>Last posted {formatDay(r.lastPostedDate)}</span>
                  {/if}
                </div>
                {#if r.accountLabel || r.notesMd}
                  <div class="mt-1 truncate text-[11px] text-muted">
                    {r.accountLabel}{r.accountLabel && r.notesMd ? " · " : ""}{r.notesMd}
                  </div>
                {/if}
              </div>
              <div class="flex shrink-0 items-center gap-0.5">
                <button
                  class="btn-ghost !h-8 !px-2 !text-[11px]"
                  aria-label={r.active ? `Pause ${r.name}` : `Resume ${r.name}`}
                  onclick={() => toggleActive(r)}
                >
                  {#if r.active}<Pause size={13} /> Pause{:else}<Play size={13} /> Resume{/if}
                </button>
                <button class="btn-ghost !h-8 !w-8 !px-0" aria-label={`Edit ${r.name}`} onclick={() => (modal = { open: true, rule: r })}>
                  <Pencil size={14} />
                </button>
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label={`Delete ${r.name}`} onclick={() => (deleting = r)}>
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          </div>
        {/each}
        {#if remainingRules > 0}
          <button class="btn-secondary btn-sm w-full !justify-center" onclick={() => (ruleLimit += RULE_PAGE)}>
            Show more rules ({remainingRules} remaining)
          </button>
        {/if}
      </div>
    {/if}
  </section>
{/if}

{#if modal.open}
  <BusinessRecurringModal
    rule={modal.rule}
    {categories}
    {clients}
    onclose={() => (modal = { open: false, rule: null })}
    onsaved={() => void load(true)}
  />
{/if}

{#if deleting}
  <ConfirmDialog
    title="Delete recurring rule"
    message={`Delete “${deleting.name}”? Money entries it already posted stay in your ledger.`}
    confirmLabel="Delete rule"
    busy={deleteBusy}
    onclose={() => (deleting = null)}
    onconfirm={confirmDelete}
  />
{/if}
