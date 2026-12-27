<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import StatCard from "../components/StatCard.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import TaskModal from "../components/TaskModal.svelte";
  import HabitSlipModal from "../components/HabitSlipModal.svelte";
  import HabitUrgeModal from "../components/HabitUrgeModal.svelte";
  import AutomationTodayBanner from "../components/AutomationTodayBanner.svelte";
  import FocusTimerCard from "../components/FocusTimerCard.svelte";
  import DependencyWarningsCard from "../components/DependencyWarningsCard.svelte";
  import MoneyQuickSpendModal from "../components/money/MoneyQuickSpendModal.svelte";
  import * as TodayService from "../../../bindings/persona/todayservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import type { TodayView } from "../../../bindings/persona/models";
  import type { Task, TaskInput } from "../../../bindings/persona/internal/modules/todos/models";
  import type { Habit, TodayEntry } from "../../../bindings/persona/internal/modules/habits/models";
  import type { Project } from "../../../bindings/persona/internal/modules/projects/models";
  import type { BudgetStatus, BudgetSpendResult, Wallet as MoneyWallet } from "../../../bindings/persona/internal/modules/money/models";
  import * as MoneyService from "../../../bindings/persona/moneyservice";
  import { app } from "../stores/app.svelte";
  import { toneTiles } from "../nav";
  import { onChanged } from "../api/events";
  import { errorMessage, formatMoney } from "../format";
  import { budgetStatusMeta, budgetWindowText, money as moneyFmt, shortDate } from "../money";
  import { toasts } from "../toast.svelte";
  import { todayISO, addDays, dueInfo, dueChipClass, priorityMeta, emptyTaskInput, formatDay } from "../tasks";
  import { minutesToTime } from "../planner";
  import { projectIcon, tint } from "../projectStyle";
  import { habitIcon, habitTint, habitTargetText, habitValueText, habitProgress, habitStep, dayTargetValue, formatDuration, formatPoints } from "../habits";
  import { occurrenceColor, formatTimeShort } from "../schedule";
  import { moodChipClass, moodEmoji, moodLabel } from "../journal";
  import {
    FolderKanban,
    ListChecks,
    Flame,
    Wallet,
    RefreshCw,
    Database,
    Server,
    HardDrive,
    ArrowUpRight,
    Zap,
    BookOpen,
    Target,
    Activity,
    CircleDot,
    CircleAlert,
    Check,
    Calendar,
    CalendarDays,
    CalendarClock,
    Plus,
    Minus,
    Sparkles,
    ShieldAlert,
    Waves,
    Repeat,
    Clock,
  } from "lucide-svelte";

  interface FocusGroup {
    key: string;
    name: string;
    color: string;
    tasks: Task[];
  }

  function isoWeek(d: Date): number {
    const date = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
    const day = date.getUTCDay() || 7;
    date.setUTCDate(date.getUTCDate() + 4 - day);
    const yearStart = new Date(Date.UTC(date.getUTCFullYear(), 0, 1));
    return Math.ceil(((date.getTime() - yearStart.getTime()) / 86400000 + 1) / 7);
  }

  const now = new Date();
  const dateLine = `${new Intl.DateTimeFormat("en-US", { weekday: "long", day: "numeric", month: "long", year: "numeric" }).format(now)} · week ${isoWeek(now)}`;
  const status = $derived(app.status);

  let view = $state<TodayView | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let today = $state(todayISO());
  let quickTitle = $state("");
  let quickBusy = $state(false);
  let modal = $state<{ taskId: number | null; defaults: Partial<TaskInput> } | null>(null);
  let allProjects = $state<Project[]>([]);
  let knownTags = $state<string[]>([]);
  let habitBusy = $state<number | null>(null);
  let habitSlipModal = $state<{ habit: Habit } | null>(null);
  let habitUrgeModal = $state<{ habit: Habit } | null>(null);
  let moneySpend = $state<BudgetStatus | null>(null);
  let moneyWallets = $state<MoneyWallet[]>([]);
  let loadSeq = 0;
  let changeTimer: ReturnType<typeof setTimeout> | undefined;

  const focusGroups = $derived.by<FocusGroup[]>(() => {
    const out: FocusGroup[] = [];
    for (const t of view?.focus ?? []) {
      const key = t.projectId > 0 ? `p-${t.projectId}` : "none";
      let g = out.find((x) => x.key === key);
      if (!g) {
        g = {
          key,
          name: t.projectId > 0 ? t.projectName || "Project" : "No project",
          color: t.projectId > 0 ? t.projectColor || "#4f46e5" : "#777a80",
          tasks: [],
        };
        out.push(g);
      }
      g.tasks.push(t);
    }
    return out;
  });

  onMount(() => {
    void load();
    void loadLists();
    if (!app.status && !app.statusLoading) void app.loadStatus();
    const off = onChanged((e) => {
      if (e.module === "todos" || e.module === "projects" || e.module === "habits" || e.module === "schedule" || e.module === "journal" || e.module === "goals" || e.module === "planner" || e.module === "focus" || e.module === "money") {
        // A single focus completion emits focus, business, habits and planner
        // events together; coalesce bursts into one reload.
        scheduleReload();
      }
    });
    return () => {
      off();
      loadSeq++;
      if (changeTimer) clearTimeout(changeTimer);
    };
  });

  function scheduleReload() {
    if (changeTimer) clearTimeout(changeTimer);
    changeTimer = setTimeout(() => {
      changeTimer = undefined;
      void load(true);
      void loadLists();
    }, 160);
  }

  async function load(silent = false) {
    if (changeTimer) {
      clearTimeout(changeTimer);
      changeTimer = undefined;
    }
    const seq = ++loadSeq;
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    today = todayISO();
    try {
      const next = await TodayService.GetToday(today);
      if (seq !== loadSeq) return;
      view = next;
    } catch (e) {
      if (seq !== loadSeq) return;
      error = errorMessage(e);
      if (!silent) view = null;
    } finally {
      if (seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  async function loadLists() {
    try {
      allProjects = (await ProjectsService.ListProjects({ status: "all", search: "", category: "", tag: "" })) ?? [];
    } catch {
      // keep the previous list
    }
    try {
      knownTags = (await TodosService.ListTags()) ?? [];
    } catch {
      // keep the previous list
    }
    try {
      moneyWallets = ((await MoneyService.ListWallets(false)) ?? []).filter((w) => !w.archived);
    } catch {
      // money is optional on Today
    }
  }

  const showMoneyCard = $derived.by(() => {
    const m = view?.money;
    if (!m) return false;
    return (m.activeBudgets?.length ?? 0) > 0 || (m.upcomingSubscriptions?.length ?? 0) > 0 || m.netWorth !== 0 || m.monthIncome !== 0 || m.monthExpense !== 0 || m.planNext7Expense !== 0;
  });

  function openMoneyBudget(status: BudgetStatus) {
    if (moneyWallets.length === 0) {
      toasts.info("Add a wallet in Money first");
      app.navigate("money");
      return;
    }
    moneySpend = status;
  }

  async function moneySpent(res: BudgetSpendResult) {
    void res;
    await load(true);
  }

  async function quickAdd() {
    const title = quickTitle.trim();
    if (!title || quickBusy) return;
    quickBusy = true;
    try {
      await TodosService.CreateTask(emptyTaskInput({ title, dueDate: todayISO() }));
      quickTitle = "";
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      quickBusy = false;
    }
  }

  async function toggleComplete(t: Task) {
    try {
      await TodosService.CompleteTask(t.id);
      toasts.success(t.repeatRule && t.repeatRule !== "none" ? "Task completed; next one added" : "Task completed");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function openCreate() {
    modal = { taskId: null, defaults: { dueDate: todayISO() } };
  }

  function openTask(id: number) {
    modal = { taskId: id, defaults: {} };
  }

  async function toggleHabit(e: TodayEntry) {
    const h = e.habit;
    if (habitBusy != null) return;
    habitBusy = h.id;
    const date = todayISO();
    try {
      if (h.kind === "avoid") {
        const clean = e.logged && e.log.value >= 1 && !e.stats.todaySlipped;
        if (clean) await HabitsService.DeleteHabitLog(h.id, date);
        else await HabitsService.SetHabitLog({ habitId: h.id, date, value: 1, note: e.log?.note ?? "", mood: e.log?.mood ?? 0 });
      } else if (h.targetType === "weekly") {
        const doneToday = e.logged && e.log.value >= 1;
        if (doneToday) await HabitsService.DeleteHabitLog(h.id, date);
        else await HabitsService.SetHabitLog({ habitId: h.id, date, value: 1, note: "", mood: 0 });
      } else {
        if (e.done) await HabitsService.DeleteHabitLog(h.id, date);
        else await HabitsService.SetHabitLog({ habitId: h.id, date, value: 1, note: e.log?.note ?? "", mood: e.log?.mood ?? 0 });
      }
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      habitBusy = null;
    }
  }

  function openHabitSlip(e: TodayEntry) {
    habitSlipModal = { habit: e.habit };
  }

  function openHabitUrge(e: TodayEntry) {
    habitUrgeModal = { habit: e.habit };
  }

  async function habitInc(e: TodayEntry, delta: number) {
    const h = e.habit;
    if (habitBusy != null) return;
    habitBusy = h.id;
    try {
      const l = await HabitsService.IncrementHabitLog(h.id, todayISO(), delta);
      if (delta > 0 && !e.done && l && l.value >= dayTargetValue(h)) {
        toasts.success(`${h.name} done for today`);
      }
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      habitBusy = null;
    }
  }
</script>

<PageHeader eyebrow="Overview" title="Today" subtitle="{dateLine} · Tasks, projects and progress in one place.">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-secondary" onclick={() => app.openQuickCapture()} title="Type one sentence to create a todo, event, habit or note (Ctrl+Shift+Space)">
      <Zap size={15} class="text-accent" /> Smart capture
    </button>
    <button class="btn-accent" onclick={openCreate}>
      <Plus size={15} /> Quick add
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-5">
  <!-- Quick add bar -->
  <div class="card flex items-center gap-2 p-2.5">
    <span class="chip-info ml-1.5 shrink-0"><ListChecks size={12} /> Task</span>
    <input
      class="min-h-9 min-w-0 flex-1 bg-transparent px-1 text-[13px] text-ink outline-none placeholder:text-muted/70"
      bind:value={quickTitle}
      placeholder="Add a task for today… (Enter)"
      aria-label="Add a task for today"
      onkeydown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          void quickAdd();
        }
      }}
    />
    <button class="btn-accent btn-sm" disabled={!quickTitle.trim() || quickBusy} onclick={quickAdd}>Add</button>
  </div>

  <AutomationTodayBanner />

  <!-- Focus / Pomodoro timer -->
  <FocusTimerCard />

  <!-- Blocked task / dependency warnings -->
  <DependencyWarningsCard />

  <!-- KPI grid -->
  <section class="grid grid-cols-2 gap-4 lg:grid-cols-4">
    <StatCard eyebrow="Active projects" icon={FolderKanban} value={view?.activeProjects ?? 0} tone="accent">
      {#snippet sub()}
        {#if (view?.pausedProjects ?? 0) > 0}{view?.pausedProjects} paused{/if}{#if (view?.pausedProjects ?? 0) > 0 && (view?.openTodos ?? 0) > 0} · {/if}{#if (view?.openTodos ?? 0) > 0}{view?.openTodos} open todos{/if}{#if !(view?.pausedProjects ?? 0) && !(view?.openTodos ?? 0)}No open work yet{/if}
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Todos due today" icon={ListChecks} value={view?.dueToday ?? 0} tone="info">
      {#snippet sub()}
        {#if (view?.overdue ?? 0) > 0}
          <span class="font-medium text-bad">{view?.overdue} overdue</span>
        {:else}
          No overdue items
        {/if}
        · {view?.completedToday ?? 0} done today
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Best habit streak" icon={Flame} value={view?.bestStreak ?? 0} tone="ok">
      {#snippet sub()}
        {#if (view?.habitsTotal ?? 0) > 0}{view?.habitsDone} of {view?.habitsTotal} done today{:else}No habits yet{/if}
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Income this month" icon={Wallet} value={formatMoney(view?.incomeThisMonth ?? 0, view?.currency ?? "USD")} tone="warn">
      {#snippet sub()}
        {#if (view?.expensesThisMonth ?? 0) > 0}
          {formatMoney(view?.expensesThisMonth ?? 0, view?.currency ?? "USD")} expenses · {formatMoney(view?.profitThisMonth ?? 0, view?.currency ?? "USD")} net
        {:else if (view?.incomeThisMonth ?? 0) > 0}
          No expenses logged this month
        {:else}
          No income logged this month
        {/if}
      {/snippet}
    </StatCard>
  </section>

  <!-- Personal money snapshot -->
  {#if showMoneyCard && view?.money}
    {@const mm = view.money}
    {@const mb = mm.baseCurrency || "USD"}
    <section class="card p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.ok}"><Wallet size={15} /></span>
          <div>
            <h2 class="text-sm font-semibold tracking-[-0.01em]">Money</h2>
            <p class="text-[11px] text-muted">{moneyFmt(mm.netWorth, mb)} net worth · {moneyFmt(mm.monthNet, mb)} net this month</p>
          </div>
        </div>
        <button class="btn-secondary btn-sm shrink-0" onclick={() => app.navigate("money")}>
          Open Money <ArrowUpRight size={13} />
        </button>
      </div>
      <div class="mt-3 grid gap-3 lg:grid-cols-[0.9fr_1.2fr_0.9fr]">
        <div class="grid grid-cols-2 gap-2 lg:grid-cols-1">
          <div class="rounded-xl border border-line bg-surface2/30 px-3 py-2.5">
            <div class="text-[10px] font-medium text-muted">Net worth</div>
            <div class="num mt-1 text-[16px] font-semibold text-ink">{moneyFmt(mm.netWorth, mb)}</div>
          </div>
          <div class="rounded-xl border border-line bg-surface2/30 px-3 py-2.5">
            <div class="text-[10px] font-medium text-muted">Next 7 days out</div>
            <div class="num mt-1 text-[16px] font-semibold text-bad">{moneyFmt(mm.planNext7Expense, mb)}</div>
          </div>
        </div>
        <div class="min-w-0 rounded-xl border border-line bg-surface2/30 p-3">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] font-semibold text-ink2">Active budgets</span>
            <button class="btn-ghost btn-sm !h-6 !px-1.5" onclick={() => app.navigate("money")}>All <ArrowUpRight size={11} /></button>
          </div>
          {#if (mm.activeBudgets ?? []).length === 0}
            <p class="mt-2 text-[11.5px] text-muted">No auto-show budget is active right now.</p>
          {:else}
            <div class="mt-2 space-y-2">
              {#each (mm.activeBudgets ?? []).slice(0, 3) as b (b.id)}
                {@const meta = budgetStatusMeta(b.status)}
                <div class="flex min-w-0 items-start gap-2">
                  <span class="mt-1 h-2 w-2 shrink-0 rounded-full" style="background:{b.color || '#4f46e5'}"></span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="min-w-0 break-words text-[12px] font-medium leading-snug text-ink" title={b.name}>{b.name}</span>
                      <span class="chip {meta.chip}">{meta.label}</span>
                      {#if b.activeNow}<span class="chip chip-accent">Now</span>{/if}
                    </div>
                    <div class="mt-0.5 break-words text-[10px] leading-snug text-muted">{moneyFmt(b.spent, b.currency)} of {moneyFmt(b.effectiveAmount || b.amount, b.currency)} · {budgetWindowText(b)}</div>
                  </div>
                  <button class="btn-accent btn-sm !h-7 !px-2 shrink-0" onclick={() => openMoneyBudget(b)}><Zap size={12} /> Log</button>
                </div>
              {/each}
            </div>
          {/if}
        </div>
        <div class="min-w-0 rounded-xl border border-line bg-surface2/30 p-3">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] font-semibold text-ink2">Upcoming renewals</span>
            <button class="btn-ghost btn-sm !h-6 !px-1.5" onclick={() => app.navigate("money")}>Manage <ArrowUpRight size={11} /></button>
          </div>
          {#if (mm.upcomingSubscriptions ?? []).length === 0}
            <p class="mt-2 text-[11.5px] text-muted">{moneyFmt(mm.subscriptionMonthly, mb)}/mo tracked.</p>
          {:else}
            <div class="mt-2 space-y-2">
              {#each (mm.upcomingSubscriptions ?? []).slice(0, 3) as sub (sub.id)}
                <div class="flex min-w-0 items-start gap-2">
                  <span class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-tealsoft text-teal"><Repeat size={12} /></span>
                  <div class="min-w-0 flex-1">
                    <div class="line-clamp-2 break-words text-[12px] font-medium leading-snug text-ink" title={sub.name}>{sub.name}</div>
                    <div class="mt-0.5 break-words text-[10px] leading-snug text-muted">{shortDate(sub.nextBillingDate)} · cancel by {shortDate(sub.cancelDeadline)}</div>
                  </div>
                  <span class="num shrink-0 whitespace-nowrap text-[11.5px] font-medium text-ink">{moneyFmt(sub.amount, sub.currency)}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </section>
  {/if}

  <div class="grid gap-5 lg:grid-cols-5">
    <!-- Today's focus -->
    <section class="card lg:col-span-3">
      <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.info}"><ListChecks size={15} /></span>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Today's focus</h2>
          {#if (view?.focus ?? []).length > 0}<span class="chip-neutral num">{(view?.focus ?? []).length}</span>{/if}
        </div>
        <button class="btn-ghost" onclick={() => app.navigate("todos")}>All todos <ArrowUpRight size={13} /></button>
      </div>

      {#if loading && !view}
        <div class="space-y-2 p-5">
          {#each Array(3) as _, i (i)}
            <div class="h-7 w-full animate-pulse rounded bg-surface2"></div>
          {/each}
        </div>
      {:else if error && !view}
        <div class="flex flex-wrap items-center justify-between gap-3 p-5">
          <p class="text-[13px] text-ink">Could not load today: {error}</p>
          <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
        </div>
      {:else if (view?.focus ?? []).length === 0}
        <EmptyState icon={ListChecks} title="Nothing due today" hint="Tasks due today and overdue items show here. Add one, or check the Todos screen." tone={toneTiles.info}>
          {#snippet action()}
            <button class="btn-accent btn-sm" onclick={openCreate}><Plus size={14} /> Add task</button>
          {/snippet}
        </EmptyState>
      {:else}
        <div>
          {#each focusGroups as g (g.key)}
            <div class="flex items-center gap-2 border-b border-line bg-surface2/40 px-5 py-2">
              <span class="h-2 w-2 rounded-full" style="background:{g.color}"></span>
              <span class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">{g.name}</span>
              <span class="text-[11px] text-muted/80">{g.tasks.length}</span>
            </div>
            {#each g.tasks as t (t.id)}
              {@const di = dueInfo(t.dueDate, today)}
              {@const pm = priorityMeta(t.priority)}
              <div class="group flex items-start gap-2.5 border-b border-line px-5 py-2 hover:bg-surface2/40 last:border-b-0">
                <span class="flex h-8 w-4 shrink-0 items-center justify-center">
                  {#if di.late}<span class="h-3.5 w-1 rounded-full bg-bad" title="Overdue"></span>{/if}
                </span>
                <button
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-transparent transition"
                  aria-label={`Complete ${t.title}`}
                  onclick={() => toggleComplete(t)}
                >
                  <span class="flex h-[18px] w-[18px] items-center justify-center rounded-full border border-linestrong transition group-hover:border-ok group-hover:text-ok">
                    <Check size={11} />
                  </span>
                </button>
                <div class="min-w-0 flex-1">
                  <button class="block min-h-8 w-full min-w-8 truncate py-1 text-left text-[13px] font-medium text-ink transition hover:text-accent" onclick={() => openTask(t.id)}>
                    {t.title}
                  </button>
                  {#if t.priority > 0 || t.dueDate}
                    <div class="flex flex-wrap items-center gap-1.5 pb-1">
                      {#if t.priority > 0}<span class={pm.chip}>{pm.label}</span>{/if}
                      {#if t.dueDate}<span class={dueChipClass(di)}><Calendar size={11} /> {di.label}</span>{/if}
                    </div>
                  {/if}
                </div>
                <button class="btn-ghost !h-8 !w-8 !px-0 opacity-100 transition focus-within:opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100" title="Open task" aria-label={`Open ${t.title}`} onclick={() => openTask(t.id)}>
                  <ArrowUpRight size={13} />
                </button>
              </div>
            {/each}
          {/each}
          <button class="flex w-full items-center gap-1.5 px-5 py-3 text-left text-[12px] font-medium text-muted transition hover:bg-surface2/40 hover:text-ink" onclick={openCreate}>
            <Plus size={13} /> Add task
          </button>
        </div>
      {/if}
    </section>

    <!-- Today's habits -->
    <section class="card lg:col-span-2">
      <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.ok}"><Flame size={15} /></span>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Habits</h2>
          {#if (view?.habitsTotal ?? 0) > 0}<span class="chip-neutral num">{view?.habitsDone}/{view?.habitsTotal}</span>{/if}
        </div>
        <button class="btn-ghost" onclick={() => app.navigate("habits")}>Habits <ArrowUpRight size={13} /></button>
      </div>

      {#if loading && !view}
        <div class="space-y-2 p-5">
          {#each Array(3) as _, i (i)}
            <div class="h-7 w-full animate-pulse rounded bg-surface2"></div>
          {/each}
        </div>
      {:else if (view?.habits ?? []).length === 0}
        <EmptyState icon={Flame} title="No habits yet" hint="Add daily check-ins, count or duration targets, weekly goals and habits to avoid." tone={toneTiles.ok}>
          {#snippet action()}
            <button class="btn-accent btn-sm" onclick={() => app.navigate("habits")}><Plus size={14} /> Go to Habits</button>
          {/snippet}
        </EmptyState>
      {:else}
        <div>
          {#each view?.habits ?? [] as e (e.habit.id)}
            {@const h = e.habit}
            {@const HIcon = habitIcon(h.icon)}
            {@const slipped = h.kind === "avoid" && e.stats.todaySlipped}
            {@const clean = h.kind === "avoid" && e.logged && e.log.value >= 1 && !slipped}
            {@const weeklyToday = h.targetType === "weekly" && e.logged && e.log.value >= 1}
            <div class="flex items-center gap-2.5 border-b border-line px-4 py-2.5 last:border-b-0">
              <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg" style="background:{habitTint(h.color)};color:{h.color}">
                <HIcon size={14} />
              </span>
              <div class="min-w-0 flex-1">
                <button
                  class="block min-h-8 min-w-8 max-w-full truncate py-1 text-left text-[13px] font-medium transition hover:text-accent {slipped ? 'text-ink underline decoration-bad decoration-2 underline-offset-4' : 'text-ink'}"
                  onclick={() => app.openHabit(h.id)}
                >
                  {h.name}
                </button>
                <div class="mt-0.5 truncate text-[11px] text-muted">
                  {#if h.kind === "avoid"}
                    {#if slipped}
                      <span class="font-medium text-bad">Slipped today</span>
                      {#if e.stats.slipsToday > 0}<span class="num"> · {e.stats.slipsToday}× · {formatDuration(e.stats.slipMinutesToday)} · {formatPoints(e.stats.harmToday)} pts</span>{/if}
                    {:else if clean}Stayed clean
                    {:else if e.stats.totalSlips > 0}{formatPoints(e.stats.totalHarm)} harm pts · {e.stats.currentStreak} clean days
                    {:else}{habitTargetText(h)}{/if}
                  {:else if h.targetType === "weekly"}
                    {e.stats.thisWeek} / {h.timesPerWeek} {h.timesPerWeek === 1 ? "time" : "times"} this week
                  {:else if h.targetType === "count" || h.targetType === "duration"}
                    {habitValueText(h, e)}
                  {:else}
                    {habitTargetText(h)}
                  {/if}
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-1.5">
                {#if h.kind === "avoid"}
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-full border transition {clean ? 'border-transparent text-white' : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
                    style={clean ? `background:${h.color}` : ""}
                    aria-label={clean ? `Undo stayed clean for ${h.name}` : `Mark ${h.name} stayed clean`}
                    title={slipped ? "Remove today's slips first" : clean ? "Undo stayed clean" : "Mark stayed clean"}
                    aria-pressed={clean}
                    disabled={habitBusy === h.id || slipped}
                    onclick={() => toggleHabit(e)}
                  >
                    <Check size={13} />
                  </button>
                  <button
                    class="btn-ghost !h-8 !px-2 !text-[11px] {slipped ? 'text-bad' : 'hover:!bg-badsoft hover:!text-bad'}"
                    title="Log a slip with time, duration and trigger"
                    disabled={habitBusy === h.id}
                    onclick={() => openHabitSlip(e)}
                  >
                    <ShieldAlert size={12} /> Slip
                  </button>
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-full border border-linestrong text-muted transition hover:border-ok hover:text-ok"
                    title="Log an urge you resisted"
                    aria-label={`Log an urge you resisted for ${h.name}`}
                    disabled={habitBusy === h.id}
                    onclick={() => openHabitUrge(e)}
                  >
                    <Waves size={13} />
                  </button>
                {:else if h.targetType === "check"}
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-full border transition {e.done ? 'border-transparent text-white' : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
                    style={e.done ? `background:${h.color}` : ""}
                    aria-label={e.done ? `Undo ${h.name} for today` : `Check in ${h.name} for today`}
                    aria-pressed={e.done}
                    disabled={habitBusy === h.id}
                    onclick={() => toggleHabit(e)}
                  >
                    <Check size={13} />
                  </button>
                {:else if h.targetType === "weekly"}
                  <div class="h-1.5 w-14 overflow-hidden rounded-full bg-surface2 sm:w-16">
                    <div class="h-full rounded-full transition-all" style="width:{Math.round(habitProgress(e) * 100)}%;background:{h.color}"></div>
                  </div>
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-full border transition {weeklyToday ? 'border-transparent text-white' : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
                    style={weeklyToday ? `background:${h.color}` : ""}
                    aria-label={weeklyToday ? `Undo ${h.name} for today` : `Check in ${h.name} for today`}
                    aria-pressed={weeklyToday}
                    disabled={habitBusy === h.id}
                    onclick={() => toggleHabit(e)}
                  >
                    <Check size={13} />
                  </button>
                {:else}
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-[7px] border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
                    aria-label={`Decrease ${h.name}`}
                    disabled={habitBusy === h.id || !e.logged || e.stats.todayValue <= 0}
                    onclick={() => habitInc(e, -habitStep(h))}
                  >
                    <Minus size={12} />
                  </button>
                  <div class="h-1.5 w-8 overflow-hidden rounded-full bg-surface2 sm:w-14">
                    <div class="h-full rounded-full transition-all" style="width:{Math.round(habitProgress(e) * 100)}%;background:{h.color}"></div>
                  </div>
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-[7px] border border-line bg-surface text-ink2 transition hover:border-linestrong hover:text-ink disabled:opacity-40"
                    aria-label={`Add ${h.name}`}
                    disabled={habitBusy === h.id}
                    onclick={() => habitInc(e, habitStep(h))}
                  >
                    <Plus size={12} />
                  </button>
                {/if}
              </div>
            </div>
          {/each}
          <button class="flex w-full items-center justify-between px-4 py-3 text-left text-[12px] font-medium text-muted transition hover:bg-surface2/40 hover:text-ink" onclick={() => app.navigate("habits")}>
            <span>Manage habits</span>
            <ArrowUpRight size={13} />
          </button>
        </div>
      {/if}
    </section>
  </div>

  <div class="grid gap-5 lg:grid-cols-5">
    <!-- Active projects -->
    <section class="card lg:col-span-3">
      <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.accent}"><FolderKanban size={15} /></span>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Active projects</h2>
        </div>
        <button class="btn-ghost" onclick={() => app.navigate("projects")}>All projects <ArrowUpRight size={13} /></button>
      </div>

      {#if (view?.projects ?? []).length === 0}
        <EmptyState icon={FolderKanban} title="No active projects" hint="Create a project with boards and cards to see progress here." tone={toneTiles.accent}>
          {#snippet action()}
            <button class="btn-secondary btn-sm" onclick={() => app.navigate("projects")}>Go to Projects <ArrowUpRight size={13} /></button>
          {/snippet}
        </EmptyState>
      {:else}
        <div>
          {#each view?.projects ?? [] as p (p.id)}
            {@const PIcon = projectIcon(p.icon)}
            {@const di = dueInfo(p.dueDate, today)}
            <div class="flex items-center gap-3 border-b border-line px-5 py-3 last:border-b-0">
              <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg" style="background:{tint(p.color)};color:{p.color}">
                <PIcon size={15} />
              </span>
              <div class="min-w-0 flex-1">
                <div class="flex items-center justify-between gap-2">
                  <button class="inline-flex min-h-8 min-w-8 items-center truncate py-1 text-left text-[13px] font-medium text-ink transition hover:text-accent" onclick={() => app.openProject(p.id)}>
                    {p.name}
                  </button>
                  <span class="flex shrink-0 items-center gap-2">
                    {#if p.dueDate}
                      <span class="text-[11px] {di.late ? 'font-medium text-bad' : 'text-muted'}">{di.late ? di.label : `Due ${formatDay(p.dueDate)}`}</span>
                    {/if}
                    <span class="num text-[11px] font-semibold text-ink2">{p.progress}%</span>
                  </span>
                </div>
                <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                  <div class="h-full rounded-full transition-all" style="width:{p.progress}%;background:{p.color}"></div>
                </div>
                <div class="mt-1.5 flex items-center gap-3 text-[11px] text-muted">
                  <span>{p.openCount} open</span>
                  <span>{p.doneCount} done</span>
                  {#if p.taskCount === 0}<span>No tasks yet</span>{/if}
                </div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Schedule -->
    <section class="card lg:col-span-2">
      <div class="flex items-center justify-between border-b border-line px-5 py-3.5">
        <div class="flex items-center gap-2">
          <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.teal}"><CalendarDays size={15} /></span>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Schedule</h2>
        </div>
        <button class="btn-ghost" onclick={() => app.navigate("schedule")}>Open <ArrowUpRight size={13} /></button>
      </div>
      {#if (view?.events ?? []).length === 0}
        <EmptyState icon={CalendarDays} title="Nothing scheduled today" hint="Add an event or connect an ICS calendar to see it here." tone={toneTiles.teal}>
          {#snippet action()}
            <button class="btn-secondary btn-sm" onclick={() => app.openSchedule(today, true)}>
              <Plus size={13} /> Add event
            </button>
          {/snippet}
        </EmptyState>
      {:else}
        <div>
          {#each (view?.events ?? []).slice(0, 5) as ev (ev.key)}
            <button
              class="flex w-full items-center gap-2.5 border-b border-line px-5 py-2.5 text-left transition last:border-b-0 hover:bg-surface2/50"
              onclick={() => app.navigate("schedule")}
            >
              <span class="w-[62px] shrink-0 text-[11px] font-medium tabular-nums text-muted">
                {ev.allDay ? "All day" : formatTimeShort(ev.startAt)}
              </span>
              <span class="h-2 w-2 shrink-0 rounded-full" style="background:{occurrenceColor(ev)}"></span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[13px] font-medium text-ink">{ev.title}</span>
                <span class="flex items-center gap-1.5 text-[11px] text-muted">
                  <span class="truncate">{ev.bookName}</span>
                  {#if ev.source === "ics"}<span class="chip-teal !px-1 !py-0 !text-[10px]">ICS</span>{/if}
                </span>
              </span>
            </button>
          {/each}
          {#if (view?.events ?? []).length > 5}
            <button
              class="w-full px-5 py-2 text-left text-[11.5px] font-medium text-teal hover:underline"
              onclick={() => app.navigate("schedule")}
            >
              +{(view?.events ?? []).length - 5} more today
            </button>
          {/if}
        </div>
      {/if}
    </section>
  </div>

  <!-- Daily plan preview -->
  <section class="card">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-5 py-3.5">
      <div class="flex min-w-0 items-center gap-2">
        <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {toneTiles.accent}"><CalendarClock size={15} /></span>
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Daily plan</h2>
        {#if (view?.plannerDay?.blockCount ?? 0) > 0}
          <span class="chip-neutral num">{view?.plannerDay?.doneCount ?? 0}/{view?.plannerDay?.blockCount ?? 0} done</span>
          <span class="chip-accent">{formatDuration(view?.plannerDay?.plannedMin ?? 0)} planned</span>
        {/if}
      </div>
      <button class="btn-ghost" onclick={() => app.navigate("planner")}>Open planner <ArrowUpRight size={13} /></button>
    </div>
    {#if (view?.plannerDay?.blocks ?? []).length === 0}
      <div class="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
        <div class="flex min-w-0 items-start gap-3">
          <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-accentsoft text-accent"><CalendarClock size={17} /></span>
          <div class="min-w-0">
            <div class="text-[13px] font-medium text-ink">Shape today before it shapes you</div>
            <div class="mt-0.5 text-[11.5px] text-muted">Reserve focus blocks, breaks and task time on a vertical day timeline.</div>
          </div>
        </div>
        <button class="btn-secondary btn-sm shrink-0" onclick={() => app.navigate("planner")}>
          <Plus size={13} /> Plan today
        </button>
      </div>
    {:else}
      <div class="grid gap-px bg-line sm:grid-cols-2 lg:grid-cols-3">
        {#each (view?.plannerDay?.blocks ?? []).slice(0, 6) as b (b.id)}
          <button
            type="button"
            class="group flex min-w-0 items-center gap-3 bg-surface px-5 py-2.5 text-left transition hover:bg-surface2/60"
            onclick={() => app.navigate("planner")}
          >
            <span class="w-[86px] shrink-0 text-[11px] font-medium tabular-nums text-muted">{minutesToTime(b.startMin)} – {minutesToTime(b.endMin)}</span>
            <span class="h-7 w-1 shrink-0 rounded-full" style="background:{b.color}"></span>
            <span class="min-w-0 flex-1">
              <span class="block truncate text-[12.5px] font-medium {b.done ? 'text-muted line-through' : 'text-ink'}">{b.title || "Untitled block"}</span>
              <span class="block truncate text-[10.5px] text-muted">
                {formatDuration(b.endMin - b.startMin)}{#if b.taskProjectName} · {b.taskProjectName}{/if}
              </span>
            </span>
            {#if b.done}<Check size={13} class="shrink-0 text-ok" />{/if}
          </button>
        {/each}
      </div>
      {#if (view?.plannerDay?.blocks ?? []).length > 6}
        <button class="flex w-full items-center justify-between border-t border-line px-5 py-2 text-left text-[11.5px] font-medium text-accent hover:bg-surface2/40" onclick={() => app.navigate("planner")}>
          <span>+{(view?.plannerDay?.blocks ?? []).length - 6} more blocks today</span>
          <ArrowUpRight size={12} />
        </button>
      {/if}
    {/if}
  </section>

  <!-- Goals snapshot -->
  <section class="card p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-violetsoft text-violet"><Target size={15} /></span>
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Goals</h2>
          <p class="text-[11px] text-muted">
            {view?.goalsActive ?? 0} active
            {#if (view?.goalsDueSoon ?? 0) > 0} · {(view?.goalsDueSoon ?? 0)} due within 30 days{/if}
          </p>
        </div>
      </div>
      <button class="btn-secondary btn-sm shrink-0" onclick={() => app.navigate("goals")}>
        Open Goals <ArrowUpRight size={13} />
      </button>
    </div>
    {#if (view?.goals ?? []).length > 0}
      <div class="mt-3 grid gap-2 sm:grid-cols-3">
        {#each view?.goals ?? [] as g (g.id)}
          <button
            type="button"
            class="min-w-0 rounded-xl border border-line bg-surface2/30 p-3 text-left transition hover:border-linestrong hover:bg-surface2/60"
            onclick={() => app.navigate("goals")}
          >
            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-[12px] font-medium text-ink">{g.title}</span>
              <span class="shrink-0 text-[11px] font-semibold tabular-nums text-muted">{g.progress}%</span>
            </div>
            <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-surface2">
              <div class="h-full rounded-full bg-violet" style="width:{Math.max(0, Math.min(100, g.progress))}%"></div>
            </div>
            <div class="mt-1.5 truncate text-[10.5px] text-muted">
              {g.category || "Goal"}{#if g.targetDate} · due {formatDay(g.targetDate, false)}{/if}
            </div>
          </button>
        {/each}
      </div>
    {:else}
      <p class="mt-2 text-[12px] text-muted">Set a quarterly or yearly goal and break it into milestones to see progress here.</p>
    {/if}
  </section>

  <!-- Daily journal -->
  <section class="card flex flex-wrap items-center justify-between gap-4 p-5">
    <div class="flex min-w-0 items-start gap-3">
      <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-rosesoft text-rose"><BookOpen size={18} /></span>
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Daily journal</h2>
          {#if view?.journal}
            {#if view.journal.mood > 0}
              <span class="chip {moodChipClass(view.journal.mood)}">{moodEmoji(view.journal.mood)} {moodLabel(view.journal.mood)}</span>
            {/if}
            {#if view.journal.energy > 0}<span class="chip chip-teal"><Zap size={10} /> {view.journal.energy}/5 energy</span>{/if}
          {:else}
            <span class="chip-neutral">Not written yet</span>
          {/if}
        </div>
        {#if view?.journal}
          <p class="mt-1 line-clamp-2 text-[12px] leading-relaxed text-muted">
            {view.journal.title || "Today's entry"}{#if view.journal.excerpt} · {view.journal.excerpt}{/if}
          </p>
        {:else}
          <p class="mt-1 text-[12px] leading-relaxed text-muted">
            How did today feel? Take a minute to capture your mood, gratitude and one highlight.
          </p>
        {/if}
      </div>
    </div>
    <button class="btn-secondary btn-sm shrink-0" onclick={() => app.navigate("journal")}>
      {#if view?.journal}Open entry{:else}Write today's entry{/if}
      <ArrowUpRight size={13} />
    </button>
  </section>

  <!-- Next steps -->
  <section class="card p-5">
    <h2 class="text-sm font-semibold tracking-[-0.01em]">Explore your workspace</h2>
    <div class="mt-3 grid gap-1.5 sm:grid-cols-3">
      <button class="group flex items-center gap-3 rounded-xl px-3 py-2.5 text-left text-[13px] font-medium text-ink2 transition hover:bg-surface2 hover:text-ink" onclick={() => app.navigate("notes")}>
        <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.rose}"><Sparkles size={15} /></span>
        <span class="min-w-0 flex-1">
          <span class="block truncate">Notes &amp; Brainstorm</span>
          <span class="block truncate text-[11px] font-normal text-muted">Markdown notes and idea boards</span>
        </span>
        <ArrowUpRight size={14} class="shrink-0 text-muted" />
      </button>
      <button class="group flex items-center gap-3 rounded-xl px-3 py-2.5 text-left text-[13px] font-medium text-ink2 transition hover:bg-surface2 hover:text-ink" onclick={() => app.navigate("business")}>
        <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.warn}"><Wallet size={15} /></span>
        <span class="min-w-0 flex-1">
          <span class="block truncate">Business</span>
          <span class="block truncate text-[11px] font-normal text-muted">Clients, deals, invoices and money</span>
        </span>
        <ArrowUpRight size={14} class="shrink-0 text-muted" />
      </button>
      <button class="group flex items-center gap-3 rounded-xl px-3 py-2.5 text-left text-[13px] font-medium text-ink2 transition hover:bg-surface2 hover:text-ink" onclick={() => app.navigate("ai")}>
        <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.violet}"><Sparkles size={15} /></span>
        <span class="min-w-0 flex-1">
          <span class="block truncate">AI workspace</span>
          <span class="block truncate text-[11px] font-normal text-muted">Chat with your workspace data</span>
        </span>
        <ArrowUpRight size={14} class="shrink-0 text-muted" />
      </button>
    </div>
  </section>

  <!-- System strip -->
  {#if app.statusError}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <div class="flex items-center gap-2.5 text-[13px] text-ink">
        <CircleAlert size={17} class="shrink-0 text-bad" />
        <span>Could not read app status: {app.statusError}</span>
      </div>
      <button class="btn-secondary btn-sm" onclick={() => app.loadStatus()}>Try again</button>
    </section>
  {:else if status}
    <section class="card grid gap-px overflow-hidden bg-line sm:grid-cols-2 lg:grid-cols-4">
      <div class="bg-surface px-5 py-4">
        <div class="flex items-center gap-1.5 eyebrow"><Activity size={12} /> Version</div>
        <div class="mt-1.5 font-mono text-[13px] text-ink2">{status.version} · {status.modules?.join(", ") || "no modules"}</div>
      </div>
      <div class="bg-surface px-5 py-4">
        <div class="flex items-center gap-1.5 eyebrow"><Database size={12} /> Database</div>
        <div class="mt-1.5 font-mono text-[13px] text-ink2">schema {status.schemaVersion} · SQLite</div>
      </div>
      <div class="bg-surface px-5 py-4">
        <div class="flex items-center gap-1.5 eyebrow"><Server size={12} /> Local server</div>
        {#if status.serverSupported === false}
          <div class="mt-1.5 flex items-center gap-1.5 font-mono text-[13px] text-ink2">
            <CircleDot size={13} class="text-muted" />
            Disabled on this platform
          </div>
          <div class="mt-0.5 text-[11px] text-muted">The app uses the built-in native bridge instead.</div>
        {:else}
          <div class="mt-1.5 flex items-center gap-1.5 font-mono text-[13px] text-ink2">
            <CircleDot size={13} class={status.serverRunning ? "text-ok" : "text-warn"} />
            {status.host}:{status.port} · {status.serverRunning ? "listening" : "not listening"}
          </div>
        {/if}
      </div>
      <div class="bg-surface px-5 py-4">
        <div class="flex items-center gap-1.5 eyebrow"><HardDrive size={12} /> Data folder</div>
        <div class="mt-1.5 truncate font-mono text-[12px] text-ink2" title={status.dataDir}>{status.dataDir}</div>
      </div>
    </section>
  {:else}
    <section class="card p-10 text-center text-sm text-muted">Loading app status…</section>
  {/if}
</div>

{#if modal}
  <TaskModal
    taskId={modal.taskId}
    defaults={modal.defaults}
    projects={allProjects}
    knownTags={knownTags}
    onclose={() => (modal = null)}
    onchanged={() => {
      void load(true);
      void loadLists();
    }}
  />
{/if}
{#if habitSlipModal}
  <HabitSlipModal
    habit={habitSlipModal.habit}
    date={today}
    onclose={() => (habitSlipModal = null)}
    onsaved={() => void load(true)}
  />
{/if}
{#if habitUrgeModal}
  <HabitUrgeModal
    habit={habitUrgeModal.habit}
    date={today}
    onclose={() => (habitUrgeModal = null)}
    onsaved={() => void load(true)}
  />
{/if}
{#if moneySpend}
  <MoneyQuickSpendModal status={moneySpend} wallets={moneyWallets} onclose={() => (moneySpend = null)} onsaved={moneySpent} />
{/if}
