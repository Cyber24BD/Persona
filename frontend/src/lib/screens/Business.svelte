<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import StatCard from "../components/StatCard.svelte";
  import BusinessClientModal from "../components/BusinessClientModal.svelte";
  import BusinessProductModal from "../components/BusinessProductModal.svelte";
  import DealFormModal from "../components/DealFormModal.svelte";
  import DealStagesModal from "../components/DealStagesModal.svelte";
  import InvoiceFormModal from "../components/InvoiceFormModal.svelte";
  import InvoiceDetailModal from "../components/InvoiceDetailModal.svelte";
  import MoneyEntryModal from "../components/MoneyEntryModal.svelte";
  import MoneyCategoryModal from "../components/MoneyCategoryModal.svelte";
  import TimeEntryModal from "../components/TimeEntryModal.svelte";
  import BusinessBudgetsPanel from "../components/BusinessBudgetsPanel.svelte";
  import BusinessBillsPanel from "../components/BusinessBillsPanel.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type {
    Client,
    Deal,
    DealStage,
    Invoice,
    MoneyCategory,
    MoneyEntry,
    Overview,
    Product,
    TimeEntry,
  } from "../../../bindings/persona/internal/modules/business/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import {
    clientStatusMeta,
    clientStatuses,
    formatDuration,
    formatTimer,
    invoiceStatusMeta,
    invoiceStatuses,
    money,
    monthLabel,
  } from "../business";
  import { formatDay, formatTimestamp, todayISO } from "../tasks";
  import {
    Briefcase,
    Plus,
    Search,
    X,
    RefreshCw,
    Pencil,
    Trash2,
    Users,
    Target,
    Wallet,
    TrendingUp,
    TrendingDown,
    FileText,
    Clock,
    Package,
    Play,
    Square,
    ChevronLeft,
    ChevronRight,
    Paperclip,
    Mail,
    Phone,
    Layers,
    Settings2,
    Download,
  } from "lucide-svelte";

  type Tab = "overview" | "clients" | "deals" | "products" | "invoices" | "money" | "time" | "budgets" | "bills";

  const tabs: { id: Tab; label: string }[] = [
    { id: "overview", label: "Overview" },
    { id: "clients", label: "Clients" },
    { id: "deals", label: "Deals" },
    { id: "products", label: "Products" },
    { id: "invoices", label: "Invoices" },
    { id: "money", label: "Money" },
    { id: "time", label: "Time" },
    { id: "budgets", label: "Budgets" },
    { id: "bills", label: "Bills & subs" },
  ];

  let tab = $state<Tab>("overview");
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");

  let overview = $state<Overview | null>(null);
  let clients = $state<Client[]>([]);
  let stages = $state<DealStage[]>([]);
  let deals = $state<Deal[]>([]);
  let products = $state<Product[]>([]);
  let invoices = $state<Invoice[]>([]);
  let categories = $state<MoneyCategory[]>([]);
  let moneyEntries = $state<MoneyEntry[]>([]);
  let timeEntries = $state<TimeEntry[]>([]);
  let running = $state<TimeEntry | null>(null);
  let projects = $state<{ id: number; name: string }[]>([]);

  const emptyOverview: Overview = {
    currency: "USD",
    month: "",
    revenue: 0,
    expenses: 0,
    profit: 0,
    outstandingTotal: 0,
    outstandingInvoices: [],
    pipelineValue: 0,
    openDealCount: 0,
    clientCount: 0,
    activeProductCount: 0,
    topClients: [],
    monthly: [],
    timeMinutesThisMonth: 0,
    billableMinutesMonth: 0,
    uninvoicedMinutes: 0,
    recentActivity: [],
  };
  const ov = $derived.by(() => {
    const o = overview ?? emptyOverview;
    return {
      ...o,
      outstandingInvoices: o.outstandingInvoices ?? [],
      topClients: o.topClients ?? [],
      monthly: o.monthly ?? [],
      recentActivity: o.recentActivity ?? [],
    };
  });
  const currency = $derived(ov.currency || "USD");

  // --- Filters ---
  let clientSearch = $state("");
  let clientStatusFilter = $state("");
  let clientKindFilter = $state("");
  let dealSearch = $state("");
  let dealStatusFilter = $state("open");
  let productSearch = $state("");
  let productIncludeInactive = $state(false);
  let invoiceSearch = $state("");
  let invoiceStatusFilter = $state("");
  let moneyKindFilter = $state("");
  let moneyCategoryFilter = $state(0);
  let moneySearch = $state("");
  let timeSearch = $state("");

  // --- Modals ---
  let clientModal = $state<{ open: boolean; client: Client | null }>({ open: false, client: null });
  let productModal = $state<{ open: boolean; product: Product | null }>({ open: false, product: null });
  let dealModal = $state<{ open: boolean; deal: Deal | null; stageId: number }>({ open: false, deal: null, stageId: 0 });
  let stagesModal = $state(false);
  let invoiceModal = $state<{ open: boolean; invoice: Invoice | null }>({ open: false, invoice: null });
  let invoiceDetailId = $state<number | null>(null);
  let moneyModal = $state<{ open: boolean; entry: MoneyEntry | null }>({ open: false, entry: null });
  let categoriesModal = $state(false);
  let timeModal = $state<{ open: boolean; entry: TimeEntry | null }>({ open: false, entry: null });

  let deleting = $state<{ kind: "client" | "deal" | "product" | "invoice" | "money" | "time"; id: number; label: string } | null>(null);
  let deleteBusy = $state(false);
  let csvBusy = $state<"" | "invoices" | "money">("");

  // --- Timer start form ---
  let timerDesc = $state("");
  let timerProject = $state(0);
  let timerBillable = $state(true);
  let timerRate = $state(0);
  let timerBusy = $state(false);
  let nowMs = $state(Date.now());

  const runningElapsed = $derived.by(() => {
    if (!running) return 0;
    const start = new Date(running.startAt).getTime();
    if (isNaN(start)) return 0;
    return Math.max(0, Math.floor((nowMs - start) / 1000));
  });

  $effect(() => {
    const t = setInterval(() => (nowMs = Date.now()), 1000);
    return () => clearInterval(t);
  });

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "business" || e.module === "projects") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const [ovData, cl, st, pr, inv, cats, mon, te, run, projs] = await Promise.all([
        BusinessService.GetBusinessOverview(),
        BusinessService.ListClients({ search: "", status: "", kind: "" }),
        BusinessService.ListDealStages(),
        BusinessService.ListProducts({ search: "", includeInactive: true }),
        BusinessService.ListInvoices({ status: "", clientId: 0, search: "" }),
        BusinessService.ListMoneyCategories(),
        BusinessService.ListMoneyEntries({ kind: "", categoryId: 0, clientId: 0, from: "", to: "", search: "" }),
        BusinessService.ListTimeEntries({ projectId: 0, clientId: 0, from: "", to: "", billable: false, search: "" }),
        BusinessService.RunningTimer(),
        ProjectsService.ListProjects({ status: "", search: "", category: "", tag: "" }),
      ]);
      overview = ovData
        ? {
            ...ovData,
            outstandingInvoices: ovData.outstandingInvoices ?? [],
            topClients: ovData.topClients ?? [],
            monthly: ovData.monthly ?? [],
            recentActivity: ovData.recentActivity ?? [],
          }
        : null;
      clients = cl ?? [];
      stages = st ?? [];
      deals = await BusinessService.ListDeals({ stageId: 0, clientId: 0, status: "", search: "" }).then((x) => x ?? []);
      products = pr ?? [];
      invoices = inv ?? [];
      categories = cats ?? [];
      moneyEntries = mon ?? [];
      timeEntries = te ?? [];
      running = run ?? null;
      projects = (projs ?? []).map((p) => ({ id: p.id, name: p.name }));
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  async function exportInvoicesCSV() {
    if (csvBusy) return;
    csvBusy = "invoices";
    try {
      const res = await BusinessService.ExportInvoicesCSV({
        status: invoiceStatusFilter,
        clientId: 0,
        search: invoiceSearch.trim(),
      });
      toasts.success(`Exported ${res.count} invoice${res.count === 1 ? "" : "s"} to exports/${res.fileName}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      csvBusy = "";
    }
  }

  async function exportMoneyCSV() {
    if (csvBusy) return;
    csvBusy = "money";
    try {
      const res = await BusinessService.ExportMoneyCSV({
        kind: moneyKindFilter,
        categoryId: moneyCategoryFilter,
        clientId: 0,
        from: "",
        to: "",
        search: moneySearch.trim(),
      });
      toasts.success(`Exported ${res.count} money entr${res.count === 1 ? "y" : "ies"} to exports/${res.fileName}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      csvBusy = "";
    }
  }

  // --- Derived lists ---
  const filteredClients = $derived.by(() => {
    const q = clientSearch.trim().toLowerCase();
    return clients.filter((c) => {
      if (clientStatusFilter && c.status !== clientStatusFilter) return false;
      if (clientKindFilter && c.kind !== clientKindFilter) return false;
      if (q) {
        const hay = `${c.name} ${c.company} ${c.email} ${c.phone} ${c.notesMd} ${(c.tags ?? []).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const filteredDeals = $derived.by(() => {
    const q = dealSearch.trim().toLowerCase();
    return deals.filter((d) => {
      if (dealStatusFilter !== "all" && d.status !== dealStatusFilter) return false;
      if (q) {
        const hay = `${d.title} ${d.clientName} ${d.notesMd} ${d.stageName}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const filteredProducts = $derived.by(() => {
    const q = productSearch.trim().toLowerCase();
    return products.filter((p) => {
      if (!productIncludeInactive && !p.active) return false;
      if (q) {
        const hay = `${p.name} ${p.description} ${p.unit}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const filteredInvoices = $derived.by(() => {
    const q = invoiceSearch.trim().toLowerCase();
    return invoices.filter((inv) => {
      const st = inv.status;
      if (invoiceStatusFilter === "unpaid") {
        if (!(st === "sent" || st === "partially_paid" || st === "overdue")) return false;
      } else if (invoiceStatusFilter && st !== invoiceStatusFilter) {
        return false;
      }
      if (q) {
        const hay = `${inv.number} ${inv.clientName} ${inv.notesMd}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const detailInvoice = $derived(invoiceDetailId != null ? (invoices.find((i) => i.id === invoiceDetailId) ?? null) : null);

  const filteredMoney = $derived.by(() => {
    const q = moneySearch.trim().toLowerCase();
    return moneyEntries.filter((m) => {
      if (moneyKindFilter && m.kind !== moneyKindFilter) return false;
      if (moneyCategoryFilter && m.categoryId !== moneyCategoryFilter) return false;
      if (q) {
        const hay = `${m.notesMd} ${m.accountLabel} ${m.categoryName} ${m.clientName} ${m.projectName}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const moneyTotals = $derived.by(() => {
    let income = 0;
    let expense = 0;
    for (const m of filteredMoney) {
      if (m.kind === "income") income += m.amount;
      else expense += m.amount;
    }
    return { income: Math.round(income * 100) / 100, expense: Math.round(expense * 100) / 100 };
  });

  const filteredTime = $derived.by(() => {
    const q = timeSearch.trim().toLowerCase();
    if (!q) return timeEntries;
    return timeEntries.filter((t) => {
      const hay = `${t.description} ${t.projectName} ${t.taskTitle} ${t.clientName}`.toLowerCase();
      return hay.includes(q);
    });
  });

  const timeTotals = $derived.by(() => {
    let minutes = 0;
    let billableMinutes = 0;
    let amount = 0;
    for (const t of filteredTime) {
      if (t.running) continue;
      minutes += t.durationMinutes;
      if (t.billable) {
        billableMinutes += t.durationMinutes;
        amount += t.amount;
      }
    }
    return { minutes, billableMinutes, amount: Math.round(amount * 100) / 100 };
  });

  const maxMonthValue = $derived.by(() => {
    let max = 1;
    for (const m of ov.monthly) {
      max = Math.max(max, m.income, m.expense);
    }
    return max;
  });

  // --- Actions ---

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    const target = deleting;
    try {
      if (target.kind === "client") await BusinessService.DeleteClient(target.id);
      else if (target.kind === "deal") await BusinessService.DeleteDeal(target.id);
      else if (target.kind === "product") await BusinessService.DeleteProduct(target.id);
      else if (target.kind === "invoice") await BusinessService.DeleteInvoice(target.id);
      else if (target.kind === "money") await BusinessService.DeleteMoneyEntry(target.id);
      else if (target.kind === "time") await BusinessService.DeleteTimeEntry(target.id);
      deleting = null;
      toasts.success(`${target.label} deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function moveDeal(id: number, stageId: number, position: number) {
    try {
      await BusinessService.MoveDeal(id, stageId, position);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function shiftDealStage(d: Deal, dir: -1 | 1) {
    const idx = stages.findIndex((s) => s.id === d.stageId);
    const target = stages[idx + dir];
    if (!target) return;
    await moveDeal(d.id, target.id, 9999);
  }

  let dragDealId = $state<number | null>(null);

  function onDragStart(e: DragEvent, d: Deal) {
    dragDealId = d.id;
    if (e.dataTransfer) {
      e.dataTransfer.setData("text/plain", String(d.id));
      e.dataTransfer.effectAllowed = "move";
    }
  }

  function onDropColumn(e: DragEvent, stageId: number) {
    e.preventDefault();
    const raw = e.dataTransfer?.getData("text/plain") || String(dragDealId ?? "");
    const id = Number(raw) || 0;
    dragDealId = null;
    if (id) void moveDeal(id, stageId, 9999);
  }

  function onDropCard(e: DragEvent, stageId: number, targetIndex: number, target: Deal) {
    e.preventDefault();
    e.stopPropagation();
    const raw = e.dataTransfer?.getData("text/plain") || String(dragDealId ?? "");
    const id = Number(raw) || 0;
    dragDealId = null;
    if (!id || id === target.id) return;
    void moveDeal(id, stageId, targetIndex);
  }

  async function startTimer(e?: Event) {
    e?.preventDefault();
    if (timerBusy) return;
    timerBusy = true;
    try {
      await BusinessService.StartTimer({
        projectId: Number(timerProject) || 0,
        taskId: 0,
        clientId: 0,
        description: timerDesc.trim(),
        billable: timerBillable,
        hourlyRate: Math.max(0, Number(timerRate) || 0),
      });
      timerDesc = "";
      toasts.success("Timer started");
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      timerBusy = false;
    }
  }

  async function stopTimer() {
    if (!running || timerBusy) return;
    timerBusy = true;
    try {
      await BusinessService.StopTimer(running.id);
      toasts.success("Timer stopped");
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      timerBusy = false;
    }
  }

  async function toggleInvoiced(t: TimeEntry) {
    try {
      await BusinessService.SetTimeEntryInvoiced(t.id, !t.invoiced);
      toasts.success(t.invoiced ? "Marked as not invoiced" : "Marked as invoiced");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }
</script>

<PageHeader eyebrow="Work" title="Business" subtitle="Clients, deals, invoices, money and time.">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
  {/snippet}
</PageHeader>

<div class="mb-5 flex flex-wrap items-center gap-1.5 rounded-xl border border-line bg-surface p-1.5 max-[479px]:flex-nowrap max-[479px]:overflow-x-auto max-[479px]:overscroll-x-contain" role="tablist" aria-label="Business sections">
  {#each tabs as t (t.id)}
    <button
      role="tab"
      aria-selected={tab === t.id}
      class="btn-sm shrink-0 {tab === t.id ? 'bg-accentsoft font-semibold text-accent' : 'text-muted hover:bg-surface2 hover:text-ink'}"
      onclick={() => (tab = t.id)}
    >
      {t.label}
    </button>
  {/each}
</div>

{#if loading && !overview}
  <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
    {#each Array(4) as _, i (i)}
      <div class="card h-[120px] animate-pulse bg-surface2/40"></div>
    {/each}
  </div>
{:else if error && !overview}
  <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
    <p class="text-[13px] text-ink">Could not load business data: {error}</p>
    <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
  </section>
{:else if tab === "overview"}
  {#if overview}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard eyebrow={`Revenue · ${monthLabel(ov.month)}`} icon={TrendingUp} tone="ok" value={money(ov.revenue, currency)}>
        {#snippet sub()}Income recorded this month{/snippet}
      </StatCard>
      <StatCard eyebrow={`Expenses · ${monthLabel(ov.month)}`} icon={TrendingDown} tone="warn" value={money(ov.expenses, currency)}>
        {#snippet sub()}Spending recorded this month{/snippet}
      </StatCard>
      <StatCard eyebrow="Profit this month" icon={Wallet} tone="accent" value={money(ov.profit, currency)}>
        {#snippet sub()}Revenue minus expenses{/snippet}
      </StatCard>
      <StatCard eyebrow="Outstanding invoices" icon={FileText} tone="info" value={money(ov.outstandingTotal, currency)}>
        {#snippet sub()}{ov.outstandingInvoices.length} waiting for payment{/snippet}
      </StatCard>
    </div>

    <div class="mt-4 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatCard eyebrow="Pipeline value" icon={Target} tone="violet" value={money(ov.pipelineValue, currency)}>
        {#snippet sub()}{ov.openDealCount} open {ov.openDealCount === 1 ? "deal" : "deals"} (weighted by probability){/snippet}
      </StatCard>
      <StatCard eyebrow="Clients" icon={Users} tone="rose" value={ov.clientCount}>
        {#snippet sub()}{ov.activeProductCount} active {ov.activeProductCount === 1 ? "product" : "products"}{/snippet}
      </StatCard>
      <StatCard eyebrow="Time this month" icon={Clock} tone="teal" value={formatDuration(ov.timeMinutesThisMonth)}>
        {#snippet sub()}{formatDuration(ov.billableMinutesMonth)} billable{/snippet}
      </StatCard>
      <StatCard eyebrow="Uninvoiced billable time" icon={Paperclip} tone="muted" value={formatDuration(ov.uninvoicedMinutes)}>
        {#snippet sub()}Mark time as invoiced on the Time tab{/snippet}
      </StatCard>
    </div>

    <div class="mt-5 grid gap-5 xl:grid-cols-3">
      <section class="card p-5 xl:col-span-2">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <div class="eyebrow">Last 6 months</div>
            <h2 class="mt-0.5 text-[15px] font-semibold text-ink">Income vs expenses</h2>
          </div>
          <div class="flex items-center gap-3 text-[11px] text-muted">
            <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full bg-ok"></span> Income</span>
            <span class="inline-flex items-center gap-1.5"><span class="h-2 w-2 rounded-full bg-warn"></span> Expense</span>
          </div>
        </div>
        <div class="flex h-[180px] items-end gap-3">
          {#each ov.monthly as m (m.month)}
            <div class="flex h-full flex-1 flex-col justify-end gap-1.5">
              <div class="flex flex-1 items-end justify-center gap-1">
                <div
                  class="w-1/3 max-w-[22px] rounded-t bg-ok/80 transition-all"
                  style="height:{Math.max(2, Math.round((m.income / maxMonthValue) * 130))}px"
                  title={`Income ${money(m.income, currency)}`}
                ></div>
                <div
                  class="w-1/3 max-w-[22px] rounded-t bg-warn/80 transition-all"
                  style="height:{Math.max(2, Math.round((m.expense / maxMonthValue) * 130))}px"
                  title={`Expense ${money(m.expense, currency)}`}
                ></div>
              </div>
              <div class="text-center text-[10.5px] text-muted">{monthLabel(m.month)}</div>
            </div>
          {/each}
        </div>
      </section>

      <section class="card p-5">
        <div class="mb-3 flex items-center justify-between">
          <div>
            <div class="eyebrow">Receivables</div>
            <h2 class="mt-0.5 text-[15px] font-semibold text-ink">Outstanding invoices</h2>
          </div>
          <button class="btn-ghost !text-[11.5px]" onclick={() => (tab = "invoices")}>View all</button>
        </div>
        {#if ov.outstandingInvoices.length === 0}
          <p class="text-[12.5px] text-muted">No unpaid invoices. Nice.</p>
        {:else}
          <div class="space-y-1.5">
            {#each ov.outstandingInvoices as inv (inv.id)}
              <button
                class="flex w-full items-center justify-between gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2 text-left transition hover:border-linestrong"
                onclick={() => {
                  invoiceDetailId = inv.id;
                }}
              >
                <span class="min-w-0">
                  <span class="block truncate text-[12.5px] font-medium text-ink">{inv.number}</span>
                  <span class="block truncate text-[11px] text-muted">{inv.clientName || "No client"} · due {formatDay(inv.dueDate)}</span>
                </span>
                <span class="shrink-0 text-right">
                  <span class="num block text-[12.5px] font-semibold text-ink">{money(inv.balance, currency)}</span>
                  <span class="{invoiceStatusMeta(inv.status).chip} !text-[10px]">{invoiceStatusMeta(inv.status).label}</span>
                </span>
              </button>
            {/each}
          </div>
        {/if}
      </section>
    </div>

    <div class="mt-5 grid gap-5 xl:grid-cols-3">
      <section class="card p-5">
        <div class="eyebrow">All time income</div>
        <h2 class="mb-3 mt-0.5 text-[15px] font-semibold text-ink">Top clients</h2>
        {#if ov.topClients.length === 0}
          <p class="text-[12.5px] text-muted">Add income with a client link to see your best clients here.</p>
        {:else}
          <div class="space-y-2">
            {#each ov.topClients as c (c.clientId)}
              <div class="flex items-center justify-between gap-3 text-[12.5px]">
                <span class="truncate text-ink2">{c.name || `Client #${c.clientId}`}</span>
                <span class="num shrink-0 font-semibold text-ok">{money(c.income, currency)}</span>
              </div>
            {/each}
          </div>
        {/if}
      </section>

      <section class="card p-5 xl:col-span-2">
        <div class="eyebrow">Latest</div>
        <h2 class="mb-3 mt-0.5 text-[15px] font-semibold text-ink">Recent activity</h2>
        {#if ov.recentActivity.length === 0}
          <p class="text-[12.5px] text-muted">Activity appears here as you add clients, deals, invoices, money and time.</p>
        {:else}
          <div class="space-y-1.5">
            {#each ov.recentActivity as a (a.id)}
              <div class="flex items-center justify-between gap-3 rounded-lg border border-line bg-surface2/30 px-3 py-1.5 text-[12px]">
                <span class="truncate text-ink2">{a.message}</span>
                <span class="shrink-0 text-[11px] text-muted">{formatTimestamp(a.createdAt)}</span>
              </div>
            {/each}
          </div>
        {/if}
      </section>
    </div>
  {/if}

{:else if tab === "budgets"}
  <BusinessBudgetsPanel {categories} />
{:else if tab === "bills"}
  <BusinessBillsPanel {categories} {clients} />
{:else if tab === "clients"}
  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={clientSearch} placeholder="Search clients, tags…" aria-label="Search clients" />
      {#if clientSearch}
        <button class="absolute right-0.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded text-muted hover:text-ink" aria-label="Clear search" onclick={() => (clientSearch = "")}>
          <X size={12} />
        </button>
      {/if}
    </div>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={clientStatusFilter} aria-label="Filter by status">
      <option value="">All statuses</option>
      {#each clientStatuses as s (s.value)}
        <option value={s.value}>{s.label}</option>
      {/each}
    </select>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={clientKindFilter} aria-label="Filter by kind">
      <option value="">All kinds</option>
      <option value="person">Person</option>
      <option value="company">Company</option>
    </select>
    <span class="ml-auto text-[11.5px] text-muted">{filteredClients.length} {filteredClients.length === 1 ? "client" : "clients"}</span>
    <button class="btn-accent" onclick={() => (clientModal = { open: true, client: null })}>
      <Plus size={15} /> New client
    </button>
  </div>

  {#if clients.length === 0}
    <section class="card">
      <EmptyState icon={Users} title="No clients yet" hint="Add the people and companies you work with. Link them to deals, invoices, money and time." tone={toneTiles.rose}>
        {#snippet action()}
          <button class="btn-accent" onclick={() => (clientModal = { open: true, client: null })}><Plus size={15} /> New client</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else if filteredClients.length === 0}
    <section class="card p-6 text-center">
      <p class="text-[13px] text-muted">No clients match these filters.</p>
      <button class="btn-secondary btn-sm mt-3" onclick={() => { clientSearch = ""; clientStatusFilter = ""; clientKindFilter = ""; }}>Clear filters</button>
    </section>
  {:else}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each filteredClients as c (c.id)}
        {@const meta = clientStatusMeta(c.status)}
        <div class="card flex flex-col p-4">
          <div class="flex items-start gap-3">
            <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-rosesoft text-rose">
              {#if c.kind === "company"}<Briefcase size={18} />{:else}<Users size={18} />{/if}
            </span>
            <div class="min-w-0 flex-1">
              <div class="truncate text-[14px] font-semibold text-ink">{c.name}</div>
              {#if c.company}<div class="truncate text-[12px] text-muted">{c.company}</div>{/if}
              <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                <span class="{meta.chip}">{meta.label}</span>
                <span class="chip-neutral">{c.kind === "company" ? "Company" : "Person"}</span>
                {#each c.tags ?? [] as t (t)}
                  <span class="chip-neutral">#{t}</span>
                {/each}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
              <button class="btn-ghost !h-8 !w-8 !px-0" aria-label={`Edit ${c.name}`} onclick={() => (clientModal = { open: true, client: c })}>
                <Pencil size={14} />
              </button>
              <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label={`Delete ${c.name}`} onclick={() => (deleting = { kind: "client", id: c.id, label: c.name })}>
                <Trash2 size={14} />
              </button>
            </div>
          </div>
          <div class="mt-3 space-y-1 text-[12px] text-ink2">
            {#if c.email}<div class="flex items-center gap-1.5 truncate"><Mail size={12} class="shrink-0 text-muted" />{c.email}</div>{/if}
            {#if c.phone}<div class="flex items-center gap-1.5"><Phone size={12} class="shrink-0 text-muted" />{c.phone}</div>{/if}
            {#if c.website}<div class="truncate text-muted">{c.website}</div>{/if}
          </div>
          <div class="mt-3 flex items-center gap-3 border-t border-line pt-2.5 text-[11.5px] text-muted">
            <span>{c.dealCount} {c.dealCount === 1 ? "deal" : "deals"}</span>
            <span>·</span>
            <span>{c.invoiceCount} {c.invoiceCount === 1 ? "invoice" : "invoices"}</span>
          </div>
        </div>
      {/each}
    </div>
  {/if}

{:else if tab === "deals"}
  <div class="mb-4 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={dealSearch} placeholder="Search deals…" aria-label="Search deals" />
    </div>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={dealStatusFilter} aria-label="Filter deals">
      <option value="open">Open</option>
      <option value="won">Won</option>
      <option value="lost">Lost</option>
      <option value="all">All</option>
    </select>
    <span class="text-[11.5px] text-muted">Drag cards between stages, or use the arrow buttons.</span>
    <div class="ml-auto flex items-center gap-2">
      <button class="btn-secondary" onclick={() => (stagesModal = true)}>
        <Settings2 size={14} /> Stages
      </button>
      <button class="btn-accent" onclick={() => (dealModal = { open: true, deal: null, stageId: stages[0]?.id ?? 0 })}>
        <Plus size={15} /> New deal
      </button>
    </div>
  </div>

  {#if stages.length === 0}
    <section class="card p-6 text-center text-[13px] text-muted">No pipeline stages found. Refresh the screen.</section>
  {:else}
    <div class="flex gap-3 overflow-x-auto pb-2">
      {#each stages as st, si (st.id)}
        {@const list = filteredDeals.filter((d) => d.stageId === st.id)}
        <section
          class="flex w-[250px] shrink-0 flex-col rounded-xl border border-line bg-surface2/30"
          role="list"
          aria-label={`${st.name} stage`}
          ondragover={(e) => e.preventDefault()}
          ondrop={(e) => onDropColumn(e, st.id)}
        >
          <div class="flex items-center justify-between gap-2 px-3 py-2.5">
            <div class="min-w-0">
              <div class="flex items-center gap-1.5">
                <span class="truncate text-[12.5px] font-semibold text-ink">{st.name}</span>
                {#if st.isWon}<span class="chip-ok !text-[10px]">Won</span>{/if}
                {#if st.isLost}<span class="chip-bad !text-[10px]">Lost</span>{/if}
              </div>
              <div class="text-[11px] text-muted">{list.length} · {money(list.reduce((s, d) => s + d.value, 0), currency)}</div>
            </div>
            <button class="btn-ghost !h-8 !w-8 !px-0" title={`Add deal to ${st.name}`} aria-label={`Add deal to ${st.name}`} onclick={() => (dealModal = { open: true, deal: null, stageId: st.id })}>
              <Plus size={14} />
            </button>
          </div>
          <div class="flex-1 space-y-2 px-2 pb-2.5">
            {#each list as d, di (d.id)}
              <div
                class="card cursor-grab rounded-lg p-2.5 transition active:cursor-grabbing"
                role="listitem"
                draggable="true"
                ondragstart={(e) => onDragStart(e, d)}
                ondragover={(e) => e.preventDefault()}
                ondrop={(e) => onDropCard(e, st.id, di, d)}
              >
                <div class="flex items-start justify-between gap-2">
                  <button class="inline-flex min-h-8 min-w-0 flex-1 items-center text-left text-[12.5px] font-medium text-ink hover:text-accent" onclick={() => (dealModal = { open: true, deal: d, stageId: d.stageId })}>
                    {d.title}
                  </button>
                  <span class="num shrink-0 text-[12px] font-semibold text-ink2">{money(d.value, currency)}</span>
                </div>
                <div class="mt-1 truncate text-[11.5px] text-muted">{d.clientName || "No client"}</div>
                <div class="mt-2 flex flex-wrap items-center gap-1.5">
                  <span class="chip-neutral">{d.probability}%</span>
                  {#if d.expectedCloseDate}<span class="chip-neutral">{formatDay(d.expectedCloseDate)}</span>{/if}
                </div>
                <div class="mt-2 flex items-center justify-between gap-1 border-t border-line pt-1.5">
                  <div class="flex items-center gap-0.5">
                    <button class="btn-ghost !h-8 !w-8 !px-0" title="Move to previous stage" aria-label={`Move ${d.title} to previous stage`} disabled={si === 0} onclick={() => shiftDealStage(d, -1)}>
                      <ChevronLeft size={13} />
                    </button>
                    <button class="btn-ghost !h-8 !w-8 !px-0" title="Move to next stage" aria-label={`Move ${d.title} to next stage`} disabled={si === stages.length - 1} onclick={() => shiftDealStage(d, 1)}>
                      <ChevronRight size={13} />
                    </button>
                  </div>
                  <div class="flex items-center gap-0.5">
                    <button
                      class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad"
                      title="Delete deal"
                      aria-label={`Delete ${d.title}`}
                      onclick={(e) => {
                        e.stopPropagation();
                        deleting = { kind: "deal", id: d.id, label: d.title };
                      }}
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              </div>
            {:else}
              <div class="rounded-lg border border-dashed border-line px-3 py-4 text-center text-[11.5px] text-muted">No deals</div>
            {/each}
          </div>
        </section>
      {/each}
    </div>
  {/if}

{:else if tab === "products"}
  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={productSearch} placeholder="Search products…" aria-label="Search products" />
    </div>
    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
      <input type="checkbox" class="accent-[var(--accent)]" aria-label="Show inactive" bind:checked={productIncludeInactive} />
      Show inactive
    </label>
    <span class="ml-auto text-[11.5px] text-muted">{filteredProducts.length} {filteredProducts.length === 1 ? "product" : "products"}</span>
    <button class="btn-accent" onclick={() => (productModal = { open: true, product: null })}>
      <Plus size={15} /> New product
    </button>
  </div>

  {#if products.length === 0}
    <section class="card">
      <EmptyState icon={Package} title="No products yet" hint="Save your products and services with a default price. Add them to invoices in one click." tone={toneTiles.warn}>
        {#snippet action()}
          <button class="btn-accent" onclick={() => (productModal = { open: true, product: null })}><Plus size={15} /> New product</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else}
    <section class="card overflow-hidden">
      <table class="stack-table w-full border-collapse">
        <thead class="bg-surface2/60">
          <tr>
            <th class="th">Name</th>
            <th class="th">Unit</th>
            <th class="th text-right">Price</th>
            <th class="th">State</th>
            <th class="th text-right">Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredProducts as p (p.id)}
            <tr class="border-t border-line">
              <td class="td" data-label="Name">
                <div class="font-medium text-ink">{p.name}</div>
                {#if p.description}<div class="mt-0.5 line-clamp-1 text-[11.5px] text-muted">{p.description}</div>{/if}
              </td>
              <td class="td text-muted" data-label="Unit">{p.unit}</td>
              <td class="td num text-right font-medium" data-label="Price">{money(p.price, currency)}</td>
              <td class="td" data-label="State"><span class={p.active ? "chip-ok" : "chip-neutral"}>{p.active ? "Active" : "Inactive"}</span></td>
              <td class="td text-right" data-label="Actions">
                <button class="btn-ghost !h-8 !w-8 !px-0" aria-label={`Edit ${p.name}`} onclick={() => (productModal = { open: true, product: p })}><Pencil size={14} /></button>
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label={`Delete ${p.name}`} onclick={() => (deleting = { kind: "product", id: p.id, label: p.name })}><Trash2 size={14} /></button>
              </td>
            </tr>
          {:else}
            <tr><td class="td text-[12.5px] text-muted" colspan="5">No products match these filters.</td></tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

{:else if tab === "invoices"}
  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={invoiceSearch} placeholder="Search number, client…" aria-label="Search invoices" />
    </div>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={invoiceStatusFilter} aria-label="Filter invoices by status">
      <option value="">All invoices</option>
      <option value="draft">Draft</option>
      <option value="sent">Sent</option>
      <option value="unpaid">Unpaid (sent, partial, overdue)</option>
      <option value="paid">Paid</option>
      <option value="void">Void</option>
    </select>
    <span class="ml-auto text-[11.5px] text-muted">{filteredInvoices.length} {filteredInvoices.length === 1 ? "invoice" : "invoices"}</span>
    <button class="btn-secondary" onclick={() => void exportInvoicesCSV()} disabled={csvBusy !== ""} title="Export filtered invoices as CSV to the exports folder">
      <Download size={14} /> {csvBusy === "invoices" ? "Exporting…" : "CSV"}
    </button>
    <button class="btn-accent" onclick={() => (invoiceModal = { open: true, invoice: null })}>
      <Plus size={15} /> New invoice
    </button>
  </div>

  {#if invoices.length === 0}
    <section class="card">
      <EmptyState icon={FileText} title="No invoices yet" hint="Create an invoice with line items, record payments and see what is still outstanding." tone={toneTiles.info}>
        {#snippet action()}
          <button class="btn-accent" onclick={() => (invoiceModal = { open: true, invoice: null })}><Plus size={15} /> New invoice</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else}
    <section class="card overflow-hidden">
      <table class="stack-table w-full border-collapse">
        <thead class="bg-surface2/60">
          <tr>
            <th class="th">Number</th>
            <th class="th">Client</th>
            <th class="th">Issued</th>
            <th class="th">Due</th>
            <th class="th">Status</th>
            <th class="th text-right">Total</th>
            <th class="th text-right">Balance</th>
            <th class="th text-right">Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredInvoices as inv (inv.id)}
            {@const meta = invoiceStatusMeta(inv.status)}
            <tr class="cursor-pointer border-t border-line transition hover:bg-surface2/40" onclick={() => (invoiceDetailId = inv.id)}>
              <td class="td font-mono text-[12px] font-medium text-ink" data-label="Number">{inv.number}</td>
              <td class="td" data-label="Client">{inv.clientName || "—"}</td>
              <td class="td text-muted" data-label="Issued">{formatDay(inv.issueDate, true)}</td>
              <td class="td text-muted" data-label="Due">{formatDay(inv.dueDate, true)}</td>
              <td class="td" data-label="Status"><span class="{meta.chip}">{meta.label}</span></td>
              <td class="td num text-right" data-label="Total">{money(inv.total, currency)}</td>
              <td class="td num text-right font-medium {inv.balance > 0 ? "text-ink" : "text-muted"}" data-label="Balance">{money(inv.balance, currency)}</td>
              <td class="td text-right" data-label="Actions" onclick={(e) => e.stopPropagation()}>
                <button class="btn-ghost !h-8 !w-8 !px-0" aria-label={`Edit ${inv.number}`} onclick={() => (invoiceModal = { open: true, invoice: inv })}><Pencil size={14} /></button>
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label={`Delete ${inv.number}`} onclick={() => (deleting = { kind: "invoice", id: inv.id, label: `Invoice ${inv.number}` })}><Trash2 size={14} /></button>
              </td>
            </tr>
          {:else}
            <tr><td class="td text-[12.5px] text-muted" colspan="8">No invoices match these filters.</td></tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

{:else if tab === "money"}
  <div class="mb-4 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={moneySearch} placeholder="Search notes, account, client…" aria-label="Search money entries" />
    </div>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={moneyKindFilter} aria-label="Filter by kind">
      <option value="">All kinds</option>
      <option value="income">Income</option>
      <option value="expense">Expense</option>
    </select>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={moneyCategoryFilter} aria-label="Filter by category">
      <option value={0}>All categories</option>
      {#each categories as c (c.id)}
        <option value={c.id}>{c.name}</option>
      {/each}
    </select>
    <div class="ml-auto flex flex-wrap items-center gap-2">
      <button class="btn-secondary" onclick={() => void exportMoneyCSV()} disabled={csvBusy !== ""} title="Export filtered money entries as CSV to the exports folder">
        <Download size={14} /> {csvBusy === "money" ? "Exporting…" : "CSV"}
      </button>
      <button class="btn-secondary" onclick={() => (categoriesModal = true)}>
        <Layers size={14} /> Categories
      </button>
      <button class="btn-accent" onclick={() => (moneyModal = { open: true, entry: null })}>
        <Plus size={15} /> New entry
      </button>
    </div>
  </div>

  <div class="mb-4 flex flex-wrap items-center gap-4 rounded-xl border border-line bg-surface px-4 py-2.5 text-[12.5px]">
    <span class="text-muted">Filtered totals:</span>
    <span class="inline-flex items-center gap-1.5 text-ok"><TrendingUp size={13} /> {money(moneyTotals.income, currency)} income</span>
    <span class="inline-flex items-center gap-1.5 text-warn"><TrendingDown size={13} /> {money(moneyTotals.expense, currency)} expenses</span>
    <span class="font-semibold text-ink">Net {money(moneyTotals.income - moneyTotals.expense, currency)}</span>
  </div>

  {#if moneyEntries.length === 0}
    <section class="card">
      <EmptyState icon={Wallet} title="No money entries yet" hint="Record income and expenses with categories, clients, projects and optional receipts." tone={toneTiles.warn}>
        {#snippet action()}
          <button class="btn-accent" onclick={() => (moneyModal = { open: true, entry: null })}><Plus size={15} /> New entry</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else if filteredMoney.length === 0}
    <section class="card p-6 text-center">
      <p class="text-[13px] text-muted">No entries match these filters.</p>
      <button class="btn-secondary btn-sm mt-3" onclick={() => { moneyKindFilter = ""; moneyCategoryFilter = 0; moneySearch = ""; }}>Clear filters</button>
    </section>
  {:else}
    <section class="card overflow-hidden">
      <table class="stack-table w-full border-collapse">
        <thead class="bg-surface2/60">
          <tr>
            <th class="th">Date</th>
            <th class="th">Kind</th>
            <th class="th">Category</th>
            <th class="th">Details</th>
            <th class="th text-right">Amount</th>
            <th class="th text-right">Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredMoney as m (m.id)}
            <tr class="border-t border-line">
              <td class="td whitespace-nowrap text-muted" data-label="Date">{formatDay(m.date, true)}</td>
              <td class="td" data-label="Kind"><span class={m.kind === "income" ? "chip-ok" : "chip-warn"}>{m.kind === "income" ? "Income" : "Expense"}</span></td>
              <td class="td" data-label="Category">
                {#if m.categoryName}
                  <span class="inline-flex items-center gap-1.5">
                    <span class="h-2 w-2 rounded-full" style="background:{m.categoryColor || 'var(--muted)'}"></span>
                    {m.categoryName}
                  </span>
                {:else}
                  <span class="text-muted">—</span>
                {/if}
              </td>
              <td class="td" data-label="Details">
                <div class="flex flex-wrap items-center gap-1.5">
                  {#if m.clientName}<span class="chip-neutral">{m.clientName}</span>{/if}
                  {#if m.projectName}<span class="chip-neutral">{m.projectName}</span>{/if}
                  {#if m.accountLabel}<span class="text-[12px] text-muted">{m.accountLabel}</span>{/if}
                  {#if m.receiptId}<span class="chip-info" title={m.receiptFileName}><Paperclip size={11} /> Receipt</span>{/if}
                </div>
                {#if m.notesMd}<div class="mt-0.5 line-clamp-1 text-[11.5px] text-muted">{m.notesMd}</div>{/if}
              </td>
              <td class="td num text-right text-[13px] font-semibold {m.kind === 'income' ? 'text-ok' : 'text-warn'}" data-label="Amount">
                {m.kind === "income" ? "+" : "−"}{money(m.amount, currency)}
              </td>
              <td class="td text-right" data-label="Actions">
                <button class="btn-ghost !h-8 !w-8 !px-0" aria-label="Edit money entry" onclick={() => (moneyModal = { open: true, entry: m })}><Pencil size={14} /></button>
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label="Delete money entry" onclick={() => (deleting = { kind: "money", id: m.id, label: `${m.kind} of ${money(m.amount, currency)}` })}><Trash2 size={14} /></button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}

{:else if tab === "time"}
  <section class="card mb-5 p-4">
    {#if running}
      <div class="flex flex-wrap items-center gap-4">
        <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-tealsoft text-teal">
          <Clock size={18} />
        </span>
        <div class="min-w-0 flex-1">
          <div class="eyebrow">Timer running</div>
          <div class="truncate text-[14px] font-semibold text-ink">{running.description || "Untitled work"}</div>
          <div class="mt-0.5 flex flex-wrap items-center gap-2 text-[11.5px] text-muted">
            {#if running.projectName}<span>{running.projectName}</span>{/if}
            {#if running.billable}<span class="chip-neutral">Billable{running.hourlyRate > 0 ? ` · ${money(running.hourlyRate, currency)}/h` : ""}</span>{/if}
          </div>
        </div>
        <div class="num text-[26px] font-semibold tabular-nums text-ink" aria-live="off">{formatTimer(runningElapsed)}</div>
        <button class="btn !h-9 border border-bad/25 bg-badsoft !px-4 !text-[13px] !text-bad hover:border-bad/50" disabled={timerBusy} onclick={stopTimer}>
          <Square size={13} /> {timerBusy ? "Stopping…" : "Stop timer"}
        </button>
      </div>
    {:else}
      <form class="flex flex-wrap items-end gap-2" onsubmit={startTimer}>
        <div class="min-w-[200px] flex-1">
          <label class="label" for="timer-desc">Start a timer</label>
          <input id="timer-desc" class="input !h-9 !py-0 !text-[12.5px]" bind:value={timerDesc} placeholder="What are you working on?" />
        </div>
        <div>
          <label class="label" for="timer-project">Project</label>
          <select id="timer-project" class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={timerProject}>
            <option value={0}>No project</option>
            {#each projects as p (p.id)}
              <option value={p.id}>{p.name}</option>
            {/each}
          </select>
        </div>
        <div class="w-[110px]">
          <label class="label" for="timer-rate">Rate / hour</label>
          <input id="timer-rate" type="number" min="0" step="0.01" class="input !h-9 !py-0 !text-[12.5px]" bind:value={timerRate} />
        </div>
        <label class="flex h-9 cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
          <input type="checkbox" class="accent-[var(--accent)]" aria-label="Billable" bind:checked={timerBillable} />
          Billable
        </label>
        <button type="submit" class="btn-accent" disabled={timerBusy}>
          <Play size={14} /> {timerBusy ? "Starting…" : "Start"}
        </button>
      </form>
    {/if}
  </section>

  <div class="mb-4 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input class="input !h-9 !pl-8 !text-[12.5px]" bind:value={timeSearch} placeholder="Search time entries…" aria-label="Search time entries" />
    </div>
    <span class="text-[11.5px] text-muted">
      Total {formatDuration(timeTotals.minutes)} · billable {formatDuration(timeTotals.billableMinutes)} · {money(timeTotals.amount, currency)}
    </span>
    <button class="btn-accent ml-auto" onclick={() => (timeModal = { open: true, entry: null })}>
      <Plus size={15} /> New entry
    </button>
  </div>

  {#if timeEntries.length === 0}
    <section class="card">
      <EmptyState icon={Clock} title="No time tracked yet" hint="Use the timer above, or add time you worked by hand. Mark billable entries as invoiced when you bill them." tone={toneTiles.teal}>
        {#snippet action()}
          <button class="btn-accent" onclick={() => (timeModal = { open: true, entry: null })}><Plus size={15} /> New entry</button>
        {/snippet}
      </EmptyState>
    </section>
  {:else if filteredTime.length === 0}
    <section class="card p-6 text-center">
      <p class="text-[13px] text-muted">No time entries match this search.</p>
      <button class="btn-secondary btn-sm mt-3" onclick={() => (timeSearch = "")}>Clear search</button>
    </section>
  {:else}
    <section class="card overflow-hidden">
      <table class="stack-table w-full border-collapse">
        <thead class="bg-surface2/60">
          <tr>
            <th class="th">Date</th>
            <th class="th">Description</th>
            <th class="th">Project / Task</th>
            <th class="th">Client</th>
            <th class="th text-right">Duration</th>
            <th class="th text-right">Amount</th>
            <th class="th">Billing</th>
            <th class="th text-right">Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each filteredTime as t (t.id)}
            <tr class="border-t border-line {t.running ? 'bg-tealsoft/30' : ''}">
              <td class="td whitespace-nowrap text-muted" data-label="Date">
                {formatDay(t.date, true)}
                <div class="text-[11px]">{t.running ? "running" : t.startTime}</div>
              </td>
              <td class="td" data-label="Description">
                <div class="font-medium text-ink">{t.description || "—"}</div>
                {#if t.running}<span class="chip-teal mt-1">Timer running</span>{/if}
              </td>
              <td class="td text-[12px] text-ink2" data-label="Project / Task">
                {t.projectName || "—"}
                {#if t.taskTitle}<div class="text-[11px] text-muted">{t.taskTitle}</div>{/if}
              </td>
              <td class="td text-[12px]" data-label="Client">{t.clientName || "—"}</td>
              <td class="td num text-right" data-label="Duration">{t.running ? "—" : formatDuration(t.durationMinutes)}</td>
              <td class="td num text-right" data-label="Amount">{t.billable && !t.running ? money(t.amount, currency) : "—"}</td>
              <td class="td" data-label="Billing">
                <div class="flex flex-wrap items-center gap-1">
                  {#if t.billable}
                    <button
                      class="btn-sm {t.invoiced ? 'chip-ok' : 'chip-warn'} !border-0"
                      title={t.invoiced ? "Marked as invoiced. Click to undo." : "Billable and not invoiced yet. Click to mark invoiced."}
                      disabled={t.running}
                      onclick={() => toggleInvoiced(t)}
                    >
                      {t.invoiced ? "Invoiced" : "Uninvoiced"}
                    </button>
                  {:else}
                    <span class="chip-neutral">Not billable</span>
                  {/if}
                </div>
              </td>
              <td class="td text-right" data-label="Actions">
                {#if t.running}
                  <button class="btn-danger !text-ink2" onclick={stopTimer}><Square size={12} /> Stop</button>
                {:else}
                  <button class="btn-ghost !h-8 !w-8 !px-0" aria-label="Edit time entry" onclick={() => (timeModal = { open: true, entry: t })}><Pencil size={14} /></button>
                {/if}
                <button class="btn-ghost !h-8 !w-8 !px-0 hover:!text-bad" aria-label="Delete time entry" onclick={() => (deleting = { kind: "time", id: t.id, label: "Time entry" })}><Trash2 size={14} /></button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </section>
  {/if}
{/if}

<!-- Allow clients loaded inside a dialog to stay fresh. -->
{#if clientModal.open}
  <BusinessClientModal client={clientModal.client} onclose={() => (clientModal = { open: false, client: null })} onsaved={() => load(true)} />
{/if}
{#if productModal.open}
  <BusinessProductModal product={productModal.product} onclose={() => (productModal = { open: false, product: null })} onsaved={() => load(true)} />
{/if}
{#if dealModal.open}
  <DealFormModal deal={dealModal.deal} {stages} {clients} defaultStageId={dealModal.stageId} onclose={() => (dealModal = { open: false, deal: null, stageId: 0 })} onsaved={() => load(true)} />
{/if}
{#if stagesModal}
  <DealStagesModal {stages} onclose={() => (stagesModal = false)} onchanged={() => load(true)} />
{/if}
{#if invoiceModal.open}
  <InvoiceFormModal invoice={invoiceModal.invoice} {clients} products={products.filter((p) => p.active)} onclose={() => (invoiceModal = { open: false, invoice: null })} onsaved={() => load(true)} />
{/if}
{#if detailInvoice}
  <InvoiceDetailModal
    invoice={detailInvoice}
    {currency}
    onclose={() => (invoiceDetailId = null)}
    onedit={(inv) => {
      invoiceDetailId = null;
      invoiceModal = { open: true, invoice: inv };
    }}
    ondelete={(inv) => (deleting = { kind: "invoice", id: inv.id, label: `Invoice ${inv.number}` })}
    onchanged={() => load(true)}
  />
{/if}
{#if moneyModal.open}
  <MoneyEntryModal entry={moneyModal.entry} {categories} {clients} {projects} onclose={() => (moneyModal = { open: false, entry: null })} onsaved={() => load(true)} />
{/if}
{#if categoriesModal}
  <MoneyCategoryModal {categories} onclose={() => (categoriesModal = false)} onchanged={() => load(true)} />
{/if}
{#if timeModal.open}
  <TimeEntryModal entry={timeModal.entry} {clients} {projects} onclose={() => (timeModal = { open: false, entry: null })} onsaved={() => load(true)} />
{/if}

{#if deleting}
  <ConfirmDialog
    title={`Delete ${deleting.kind === "time" ? "time entry" : deleting.kind}?`}
    message={`Delete "${deleting.label}"? This cannot be undone.`}
    confirmLabel="Delete"
    busy={deleteBusy}
    onconfirm={confirmDelete}
    onclose={() => (deleting = null)}
  />
{/if}
