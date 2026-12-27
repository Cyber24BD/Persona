<script lang="ts">
  import { untrack } from "svelte";
  import MoneyTrendChart from "./MoneyTrendChart.svelte";
  import MoneyDonut from "./MoneyDonut.svelte";
  import MoneyHeatmap from "./MoneyHeatmap.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Analysis, AnalysisFilter, CategorySpend, Wallet, Category, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { addDaysISO, money, monthEndISO, monthStartISO, shortDate, signedMoney, todayISO, yearStartISO } from "../../money";
  import { errorMessage } from "../../format";
  import { ArrowDownRight, ArrowUpRight, ChartColumn, TrendingDown, TrendingUp, X } from "lucide-svelte";

  let {
    refreshKey = 0,
    wallets = [],
    categories = [],
    currencies = [],
    baseCurrency = "USD",
  }: {
    refreshKey?: number;
    wallets: Wallet[];
    categories: Category[];
    currencies?: Currency[];
    baseCurrency?: string;
  } = $props();

  function lastMonthRange(): { from: string; to: string } {
    const today = todayISO();
    const first = monthStartISO(today);
    const [y, m] = first.split("-").map(Number);
    const prevEnd = new Date(y, m - 1, 0);
    const prevStart = new Date(y, m - 2, 1);
    const fmt = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    return { from: fmt(prevStart), to: fmt(prevEnd) };
  }

  let rangePreset = $state("month");
  let from = $state(monthStartISO());
  let to = $state(monthEndISO());
  let granularity = $state("auto");
  let currency = $state(untrack(() => baseCurrency || "USD"));
  let kind = $state("expense");
  let walletId = $state(0);
  let categoryId = $state(0);
  let includeSubcategories = $state(true);
  let analysis = $state<Analysis | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let seq = 0;

  const activeWallets = $derived(wallets.filter((w) => !w.archived));
  const catOptions = $derived(kind === "income" ? categories.filter((c) => !c.archived && (c.kind === "income" || c.kind === "both")) : kind === "expense" ? categories.filter((c) => !c.archived && (c.kind === "expense" || c.kind === "both")) : categories.filter((c) => !c.archived));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : activeWallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (currency && !codes.includes(currency)) codes.push(currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });

  function setRange(preset: string) {
    rangePreset = preset;
    const today = todayISO();
    if (preset === "month") {
      from = monthStartISO(today);
      to = monthEndISO(today);
    } else if (preset === "last") {
      const r = lastMonthRange();
      from = r.from;
      to = r.to;
    } else if (preset === "30") {
      from = addDaysISO(today, -29);
      to = today;
    } else if (preset === "90") {
      from = addDaysISO(today, -89);
      to = today;
    } else if (preset === "year") {
      from = yearStartISO(today);
      to = today;
    }
  }

  function filter(): AnalysisFilter {
    return {
      from,
      to,
      granularity: granularity === "auto" ? "" : granularity,
      currency: currency || baseCurrency,
      kind,
      walletId: Number(walletId) || 0,
      categoryId: Number(categoryId) || 0,
      includeSubcategories,
      budgetId: 0,
    };
  }

  async function load() {
    seq++;
    const mine = seq;
    error = "";
    if (!analysis) loading = true;
    else refreshing = true;
    try {
      const res = await MoneyService.GetMoneyAnalysis(filter());
      if (mine !== seq) return;
      analysis = res;
    } catch (e) {
      if (mine !== seq) return;
      error = errorMessage(e);
    } finally {
      if (mine === seq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  $effect(() => {
    const f = from;
    const t = to;
    const g = granularity;
    const c = currency || baseCurrency;
    const k = kind;
    const w = walletId;
    const cat = categoryId;
    const inc = includeSubcategories;
    void refreshKey;
    void [f, t, g, c, k, w, cat, inc];
    void load();
  });

  function pickKind(next: string) {
    kind = next;
    if (categoryId) {
      const cat = categories.find((c) => c.id === categoryId);
      if (cat && cat.kind !== "both" && next && cat.kind !== next) categoryId = 0;
    }
  }

  function drill(id: number) {
    if (id <= 0) return;
    categoryId = id;
    includeSubcategories = true;
  }

  function clearDrill() {
    categoryId = 0;
  }

  const versionKey = $derived(analysis ? `${analysis.from}|${analysis.to}|${analysis.currency}|${kind}|${analysis.granularity}|${categoryId}|${walletId}` : "none");

  interface FlatCategory extends CategorySpend {
    level: number;
  }
  function flatten(nodes: CategorySpend[] | null | undefined, level = 0): FlatCategory[] {
    const out: FlatCategory[] = [];
    for (const n of nodes ?? []) {
      out.push({ ...n, level });
      if (n.children?.length) out.push(...flatten(n.children, level + 1));
    }
    return out;
  }
  const catRows = $derived(flatten(analysis?.filteredCategory ? [analysis.filteredCategory] : analysis?.categories ?? []));
  const maxCatAmount = $derived(catRows.reduce((m, c) => Math.max(m, c.amount), 0) || 1);
  const donutSlices = $derived((analysis?.categories ?? []).slice(0, 6).map((c) => ({ label: c.name, amount: c.amount, color: c.color })));
  const weekdayMax = $derived((analysis?.weekdays ?? []).reduce((m, w) => Math.max(m, w.average, w.amount), 0) || 1);
  const merchantMax = $derived((analysis?.merchants ?? []).reduce((m, x) => Math.max(m, x.amount), 0) || 1);
  const trendPoints = $derived((analysis?.series ?? []).map((p) => ({ label: p.label, income: p.income, expense: p.expense, net: p.net })));

  function deltaText(v: number, invert = false): { text: string; cls: string; up: boolean } {
    const up = v >= 0;
    const good = invert ? !up : up;
    return { text: `${up ? "+" : ""}${v.toFixed(1)}%`, cls: Math.abs(v) < 0.05 ? "text-muted" : good ? "text-ok" : "text-bad", up };
  }
</script>

<div class="space-y-4">
  <!-- Filters -->
  <div class="card p-4">
    <div class="flex flex-wrap items-end gap-2.5">
      <div>
        <span class="label">Range</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each [["month", "This month"], ["last", "Last month"], ["30", "30d"], ["90", "90d"], ["year", "This year"]] as [id, label]}
            <button class="btn-sm btn {rangePreset === id ? 'border border-accent/35 bg-accentsoft text-ink' : 'btn-secondary'}" onclick={() => setRange(id)}>{label}</button>
          {/each}
        </div>
      </div>
      <label class="block">
        <span class="label">From</span>
        <input class="input !py-2 !text-[12px]" type="date" bind:value={from} onchange={() => (rangePreset = "custom")} />
      </label>
      <label class="block">
        <span class="label">To</span>
        <input class="input !py-2 !text-[12px]" type="date" bind:value={to} onchange={() => (rangePreset = "custom")} />
      </label>
      <label class="block">
        <span class="label">Granularity</span>
        <select class="input !py-2 !text-[12px]" bind:value={granularity}>
          <option value="auto">Auto</option>
          <option value="day">Day</option>
          <option value="week">Week</option>
          <option value="month">Month</option>
        </select>
      </label>
      <label class="block">
        <span class="label">Currency</span>
        <select class="input !py-2 !text-[12px]" bind:value={currency}>
          {#each currencyCodes as code}<option value={code}>{code}</option>{/each}
        </select>
      </label>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <div class="flex rounded-lg border border-line bg-surface2/40 p-0.5">
          <button class="btn-sm btn {kind === 'expense' ? 'bg-surface text-ink shadow-sm' : '!text-muted hover:!text-ink'}" onclick={() => pickKind("expense")}>Expense</button>
          <button class="btn-sm btn {kind === 'income' ? 'bg-surface text-ink shadow-sm' : '!text-muted hover:!text-ink'}" onclick={() => pickKind("income")}>Income</button>
          <button class="btn-sm btn {kind === '' ? 'bg-surface text-ink shadow-sm' : '!text-muted hover:!text-ink'}" onclick={() => pickKind("")}>Both</button>
        </div>
      </div>
    </div>
    <div class="mt-2.5 flex flex-wrap items-center gap-2">
      <select class="input !w-auto !py-1.5 !text-[12px]" bind:value={walletId}>
        <option value={0}>All wallets</option>
        {#each activeWallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
      </select>
      <select class="input !w-auto !py-1.5 !text-[12px]" bind:value={categoryId}>
        <option value={0}>All categories</option>
        {#each catOptions as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{c.path || c.name}</option>{/each}
      </select>
      {#if categoryId > 0}
        <label class="flex items-center gap-1.5 text-[12px] text-ink2"><input type="checkbox" bind:checked={includeSubcategories} /> Include subcategories</label>
        <button class="btn-ghost btn-sm" onclick={clearDrill}><X size={12} /> Clear drill-down</button>
      {/if}
      {#if refreshing}<span class="ml-auto text-[11px] text-muted">Updating…</span>{/if}
    </div>
    {#if error}<p class="mt-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>

  {#if loading && !analysis}
    <div class="card animate-pulse px-5 py-16 text-center text-[12.5px] text-muted">Crunching numbers…</div>
  {:else if analysis}
    {#key versionKey}
      <div class="space-y-4 money-in">
        <!-- KPI strip -->
        <div class="card grid gap-px overflow-hidden bg-line sm:grid-cols-2 xl:grid-cols-4">
          <div class="bg-surface px-5 py-4">
            <div class="flex items-center gap-1.5 eyebrow"><TrendingUp size={12} /> Income</div>
            <div class="num mt-2 text-[24px] font-semibold leading-none text-ok">{money(analysis.income, analysis.currency)}</div>
            <div class="mt-1.5 flex items-center gap-1.5 text-[11px] text-muted"><span class="{deltaText(analysis.incomeChangePct).cls} inline-flex items-center gap-0.5">{#if deltaText(analysis.incomeChangePct).up}<ArrowUpRight size={11} />{:else}<ArrowDownRight size={11} />{/if}{deltaText(analysis.incomeChangePct).text}</span> vs prev {money(analysis.previousIncome, analysis.currency)}</div>
          </div>
          <div class="bg-surface px-5 py-4">
            <div class="flex items-center gap-1.5 eyebrow"><TrendingDown size={12} /> Expense</div>
            <div class="num mt-2 text-[24px] font-semibold leading-none text-bad">{money(analysis.expense, analysis.currency)}</div>
            <div class="mt-1.5 flex items-center gap-1.5 text-[11px] text-muted"><span class="{deltaText(analysis.expenseChangePct, true).cls} inline-flex items-center gap-0.5">{#if deltaText(analysis.expenseChangePct, true).up}<ArrowUpRight size={11} />{:else}<ArrowDownRight size={11} />{/if}{deltaText(analysis.expenseChangePct, true).text}</span> vs prev {money(analysis.previousExpense, analysis.currency)}</div>
          </div>
          <div class="bg-surface px-5 py-4">
            <div class="eyebrow">Net</div>
            <div class="num mt-2 text-[24px] font-semibold leading-none {analysis.net < 0 ? 'text-bad' : 'text-ink'}">{signedMoney(analysis.net, analysis.currency)}</div>
            <div class="mt-1.5 text-[11px] text-muted">{analysis.transactionCount} transaction{analysis.transactionCount === 1 ? "" : "s"} · {analysis.expenseCount} expense{analysis.expenseCount === 1 ? "" : "s"}</div>
          </div>
          <div class="bg-surface px-5 py-4">
            <div class="eyebrow">Savings rate</div>
            <div class="num mt-2 text-[24px] font-semibold leading-none {analysis.savingsRate < 0 ? 'text-bad' : analysis.savingsRate >= 20 ? 'text-ok' : 'text-ink'}">{analysis.income > 0 ? `${analysis.savingsRate.toFixed(1)}%` : "—"}</div>
            <div class="mt-1.5 text-[11px] text-muted">Avg spend/day {money(analysis.averageDailySpend, analysis.currency)}</div>
          </div>
        </div>

        <!-- Trend -->
        <section class="card min-w-0 p-5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Flow over time</h2>
              <p class="text-[11px] text-muted">{analysis.granularity} buckets · {shortDate(analysis.from, true)} – {shortDate(analysis.to, true)} · {analysis.currency}</p>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="chip chip-neutral">{analysis.series?.length ?? 0} buckets</span>
              {#if analysis.averageExpense > 0}<span class="chip chip-neutral">Avg expense {money(analysis.averageExpense, analysis.currency)}</span>{/if}
            </div>
          </div>
          <div class="mt-3">
            <MoneyTrendChart series={trendPoints} currency={analysis.currency} />
          </div>
        </section>

        <!-- Categories deep dive + donut -->
        <div class="grid gap-4 lg:grid-cols-[1.45fr_1fr]">
          <section class="card min-w-0 p-5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 class="text-sm font-semibold tracking-[-0.01em]">{analysis.filteredCategory ? `${analysis.filteredCategory.name} breakdown` : "Category breakdown"}</h2>
                <p class="text-[11px] text-muted">Click a category to drill into its subcategories{kind === "" ? " · income + expense" : ""}</p>
              </div>
              {#if categoryId > 0}<button class="btn-ghost btn-sm" onclick={clearDrill}><X size={12} /> Clear</button>{/if}
            </div>
            {#if catRows.length === 0}
              <p class="mt-4 text-[12px] text-muted">No category activity in this window.</p>
            {:else}
              <div class="mt-4 space-y-2">
                {#each catRows as c (c.categoryId + "-" + c.level + "-" + (c.path || c.name))}
                  <button
                    type="button"
                    class="group block w-full rounded-lg px-2 py-1.5 text-left transition {c.categoryId > 0 ? 'hover:bg-surface2/60' : 'cursor-default'}"
                    style="padding-left:{Math.min(c.level, 5) * 16 + 8}px"
                    onclick={() => drill(c.categoryId)}
                    disabled={c.categoryId <= 0}
                  >
                    <div class="flex items-center gap-2">
                      <span class="h-2.5 w-2.5 shrink-0 rounded-full" style="background:{c.color}"></span>
                      <span class="min-w-0 flex-1 truncate text-[12.5px] {c.level === 0 ? 'font-semibold text-ink' : 'font-medium text-ink2'}" title={c.name}>{c.name}{#if c.hasChildren && c.categoryId > 0}<span class="ml-1.5 text-[10px] font-normal text-muted">▸ {c.children?.length}</span>{/if}</span>
                      <span class="num shrink-0 text-[12px] font-semibold text-ink">{money(c.amount, analysis.currency)}</span>
                      <span class="w-10 shrink-0 text-right text-[10.5px] tabular-nums text-muted">{c.sharePct.toFixed(1)}%</span>
                    </div>
                    <div class="mt-1 flex items-center gap-2">
                      <div class="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-surface2">
                        <div class="money-grow-bar h-full rounded-full" style="width:{Math.min(100, (c.amount / maxCatAmount) * 100)}%;background:{c.color};animation-delay:{Math.min(c.level * 60, 180)}ms"></div>
                      </div>
                      <span class="shrink-0 text-[10px] text-muted">{c.count} txn{c.count === 1 ? "" : "s"} · avg {money(c.average, analysis.currency)}</span>
                    </div>
                  </button>
                {/each}
              </div>
            {/if}
          </section>
          <section class="card min-w-0 p-5">
            <h2 class="text-sm font-semibold tracking-[-0.01em]">Share of total</h2>
            <p class="text-[11px] text-muted">Top categories</p>
            <div class="mt-4">
              <MoneyDonut slices={donutSlices} currency={analysis.currency} centerLabel={kind === "income" ? "Earned" : kind === "" ? "Total" : "Spent"} />
            </div>
            {#if analysis.largestExpense}
              {@const le = analysis.largestExpense}
              <div class="mt-4 rounded-xl border border-line bg-surface2/30 p-3">
                <div class="eyebrow">Largest single expense</div>
                <div class="mt-1 flex items-center justify-between gap-2">
                  <span class="min-w-0 truncate text-[12px] font-medium text-ink" title={le.merchant || le.categoryName || "Expense"}>{le.merchant || le.categoryName || "Expense"}</span>
                  <span class="num shrink-0 text-[12px] font-semibold text-ink">{money(le.amount, le.currency)}</span>
                </div>
                <div class="mt-0.5 text-[10.5px] text-muted">{shortDate(le.date, true)} · {le.categoryPath || "Uncategorized"} · {le.walletName}</div>
              </div>
            {/if}
          </section>
        </div>

        <!-- Weekdays + merchants + wallet flows -->
        <div class="grid gap-4 lg:grid-cols-3">
          <section class="card min-w-0 p-5">
            <h2 class="text-sm font-semibold tracking-[-0.01em]">By weekday</h2>
            <p class="text-[11px] text-muted">Average per day of week</p>
            <div class="mt-4 space-y-2">
              {#each analysis.weekdays ?? [] as w (w.weekday)}
                <div class="flex items-center gap-2">
                  <span class="w-8 shrink-0 text-[11px] font-medium text-muted">{w.label}</span>
                  <div class="h-2.5 min-w-0 flex-1 overflow-hidden rounded-full bg-surface2">
                    <div class="money-grow-bar h-full rounded-full bg-accent" style="width:{Math.min(100, (w.average / weekdayMax) * 100)}%;animation-delay:{w.weekday * 45}ms"></div>
                  </div>
                  <span class="num w-[76px] shrink-0 text-right text-[11px] font-medium text-ink">{money(w.average, analysis.currency)}</span>
                </div>
              {/each}
            </div>
          </section>
          <section class="card min-w-0 p-5">
            <h2 class="text-sm font-semibold tracking-[-0.01em]">Top merchants</h2>
            <p class="text-[11px] text-muted">Where the money went</p>
            {#if (analysis.merchants ?? []).length === 0}
              <p class="mt-4 text-[12px] text-muted">Add merchant names to see them ranked here.</p>
            {:else}
              <div class="mt-4 space-y-2.5">
                {#each analysis.merchants ?? [] as m, i (m.name)}
                  <div>
                    <div class="flex items-center gap-2 text-[12px]">
                      <span class="num w-4 shrink-0 text-[10px] text-muted">{i + 1}</span>
                      <span class="min-w-0 flex-1 truncate font-medium text-ink" title={m.name}>{m.name}</span>
                      <span class="num shrink-0 font-medium text-ink">{money(m.amount, analysis.currency)}</span>
                      <span class="w-9 shrink-0 text-right text-[10.5px] tabular-nums text-muted">{m.sharePct.toFixed(0)}%</span>
                    </div>
                    <div class="mt-1 ml-6 h-1.5 overflow-hidden rounded-full bg-surface2">
                      <div class="money-grow-bar h-full rounded-full bg-teal" style="width:{Math.min(100, (m.amount / merchantMax) * 100)}%;animation-delay:{i * 50}ms"></div>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </section>
          <section class="card min-w-0 p-5">
            <h2 class="text-sm font-semibold tracking-[-0.01em]">Wallet flows</h2>
            <p class="text-[11px] text-muted">Balance today · flow in range</p>
            {#if (analysis.walletFlows ?? []).length === 0}
              <p class="mt-4 text-[12px] text-muted">No wallet activity in this window.</p>
            {:else}
              <div class="mt-4 space-y-3">
                {#each analysis.walletFlows as wf (wf.walletId)}
                  {@const bal = money(wf.balance, wf.currency)}
                  {@const inc = money(wf.income, analysis.currency)}
                  {@const out = money(wf.expense, analysis.currency)}
                  <div class="min-w-0 rounded-xl border border-line bg-surface2/30 p-3">
                    <div class="flex min-w-0 items-start justify-between gap-3">
                      <div class="flex min-w-0 flex-1 items-center gap-2">
                        <span class="h-2.5 w-2.5 shrink-0 rounded-full" style="background:{wf.color}"></span>
                        <span class="min-w-0 truncate text-[12.5px] font-medium text-ink" title={wf.name}>{wf.name}</span>
                        <span class="shrink-0 rounded-md bg-surface px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-[0.06em] text-muted">{wf.currency}</span>
                      </div>
                      <span class="num min-w-0 max-w-[58%] truncate text-right text-[12px] font-semibold {wf.balance < 0 ? 'text-bad' : 'text-ink'}" title={bal}>{bal}</span>
                    </div>
                    <div class="mt-2.5 grid gap-1.5" style="grid-template-columns:repeat(auto-fit,minmax(132px,1fr))">
                      <div class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-line/70 bg-surface px-2.5 py-1.5">
                        <span class="shrink-0 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">In</span>
                        <span class="num min-w-0 truncate text-right text-[11.5px] font-semibold text-ok" title={inc}>{inc}</span>
                      </div>
                      <div class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-line/70 bg-surface px-2.5 py-1.5">
                        <span class="shrink-0 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Out</span>
                        <span class="num min-w-0 truncate text-right text-[11.5px] font-semibold text-bad" title={out}>{out}</span>
                      </div>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </section>
        </div>

        <!-- Heatmap + insights -->
        <div class="grid gap-4 lg:grid-cols-[1.15fr_1fr]">
          <section class="card min-w-0 p-5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 class="text-sm font-semibold tracking-[-0.01em]">Daily intensity</h2>
                <p class="text-[11px] text-muted">Last up to 366 days of the range · darker = more</p>
              </div>
              <div class="flex items-center gap-1 text-[10px] text-muted">Low <span class="heat-chip heat-0"></span><span class="heat-chip heat-1"></span><span class="heat-chip heat-2"></span><span class="heat-chip heat-3"></span><span class="heat-chip heat-4"></span> High</div>
            </div>
            <div class="mt-4">
              <MoneyHeatmap cells={analysis.heatmap ?? []} currency={analysis.currency} />
            </div>
          </section>
          <section class="card min-w-0 p-5">
            <h2 class="text-sm font-semibold tracking-[-0.01em]">Insights</h2>
            <p class="text-[11px] text-muted">Data-backed observations</p>
            {#if (analysis.insights ?? []).length === 0}
              <p class="mt-4 text-[12px] text-muted">Add more transactions to unlock insights.</p>
            {:else}
              <div class="mt-4 space-y-2">
                {#each analysis.insights ?? [] as ins, i (ins.kind + i)}
                  <div class="flex items-start gap-2.5 rounded-xl border border-line bg-surface2/30 p-3">
                    <span class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-md {ins.tone === 'bad' ? 'bg-badsoft text-bad' : ins.tone === 'warn' ? 'bg-warnsoft text-warn' : ins.tone === 'good' ? 'bg-oksoft text-ok' : 'bg-infosoft text-info'}">
                      {#if ins.kind === "savings" || ins.kind === "trend"}<TrendingUp size={12} />{:else}<ChartColumn size={12} />{/if}
                    </span>
                    <div class="min-w-0">
                      <div class="text-[12px] font-semibold text-ink">{ins.title}</div>
                      <div class="mt-0.5 text-[11.5px] leading-relaxed text-muted">{ins.detail}</div>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </section>
        </div>
      </div>
    {/key}
  {/if}
</div>

<style>
  .money-in {
    animation: money-in 380ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  .money-grow-bar {
    transform-origin: left center;
    animation: money-bar-in 650ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
    transition: width 500ms ease;
  }
  .heat-chip {
    display: inline-block;
    width: 9px;
    height: 9px;
    border-radius: 2px;
  }
  .heat-0 {
    background: var(--surface-2);
  }
  .heat-1 {
    background: color-mix(in srgb, var(--accent) 22%, var(--surface-2));
  }
  .heat-2 {
    background: color-mix(in srgb, var(--accent) 45%, var(--surface-2));
  }
  .heat-3 {
    background: color-mix(in srgb, var(--accent) 70%, var(--surface-2));
  }
  .heat-4 {
    background: var(--accent);
  }
  @keyframes money-in {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @keyframes money-bar-in {
    from {
      transform: scaleX(0);
    }
    to {
      transform: scaleX(1);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .money-in,
    .money-grow-bar {
      animation: none;
    }
  }
</style>
