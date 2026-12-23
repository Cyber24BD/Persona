<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import { analysis } from "../stores/analysis.svelte";
  import { formatMoney, formatNumber } from "../format";
  import type { HeatCell } from "../../../bindings/persona/internal/analysis/models";
  import {
    Briefcase,
    BookOpen,
    CalendarRange,
    Clock,
    Flame,
    FolderKanban,
    GraduationCap,
    ListChecks,
    RefreshCw,
    Smile,
    Target,
    Wallet,
    Zap,
  } from "lucide-svelte";
  import { moodEmoji, moodLabel, moodChipClass } from "../journal";

  const presets = [
    { id: "7d", label: "7 days" },
    { id: "30d", label: "30 days" },
    { id: "90d", label: "90 days" },
    { id: "month", label: "This month" },
    { id: "year", label: "This year" },
    { id: "all", label: "All time" },
    { id: "custom", label: "Custom" },
  ];

  onMount(() => {
    void analysis.loadAnalysis();
  });

  const data = $derived(analysis.data);
  const currency = $derived(data?.currency ?? "USD");
  const taskFlow = $derived(data?.taskFlow ?? []);
  const projects = $derived(data?.projects ?? []);
  const habits = $derived(data?.habits ?? []);
  const habitHeatmap = $derived(data?.habitHeatmap ?? []);
  const monthly = $derived(data?.monthly ?? []);
  const topClients = $derived(data?.topClients ?? []);
  const skills = $derived(data?.skills ?? []);
  const timeByProject = $derived(data?.timeByProject ?? []);
  const journal = $derived(data?.journal ?? null);
  const goals = $derived(data?.goals ?? null);
  const journalTrend = $derived((journal?.moodTrend ?? []).slice(-60));

  function moodBarClass(mood: number): string {
    if (mood >= 4) return "bg-ok";
    if (mood === 3) return "bg-teal";
    if (mood === 2) return "bg-warn";
    if (mood === 1) return "bg-bad";
    return "bg-surface2";
  }

  const taskMax = $derived(Math.max(1, ...taskFlow.map((p) => p.count)));
  const taskStep = $derived(Math.max(1, Math.ceil(taskFlow.length / 8)));

  const moneyMax = $derived(Math.max(1, ...monthly.flatMap((m) => [m.income, m.expense])));

  function barPct(value: number, max: number): string {
    if (value <= 0 || max <= 0) return "0%";
    return `${Math.max(4, Math.round((value / max) * 100))}%`;
  }

  const timeTotal = $derived(timeByProject.reduce((sum, p) => sum + p.minutes, 0));

  const timeGradient = $derived.by(() => {
    const items = timeByProject;
    if (timeTotal <= 0) return "";
    let acc = 0;
    const stops = items.map((p) => {
      const from = (acc / timeTotal) * 100;
      acc += p.minutes;
      const to = (acc / timeTotal) * 100;
      return `${p.color} ${from}% ${to}%`;
    });
    return `conic-gradient(${stops.join(", ")})`;
  });

  // --- Habit heatmap built into Monday-first week columns ---
  function parseUTCDate(raw: string): Date {
    const [y, m, d] = raw.split("-").map((x) => parseInt(x, 10));
    return new Date(Date.UTC(y, (m || 1) - 1, d || 1));
  }

  function isoDate(d: Date): string {
    return d.toISOString().slice(0, 10);
  }

  function mondayOf(d: Date): Date {
    const day = (d.getUTCDay() + 6) % 7;
    const out = new Date(d);
    out.setUTCDate(out.getUTCDate() - day);
    return out;
  }

  const heatWeeks = $derived.by(() => {
    const cells = habitHeatmap;
    if (cells.length === 0) return [] as (HeatCell | null)[][];
    const byDate = new Map(cells.map((c) => [c.date, c]));
    const first = parseUTCDate(cells[0].date);
    const last = parseUTCDate(cells[cells.length - 1].date);
    const cursor = mondayOf(first);
    const weeks: (HeatCell | null)[][] = [];
    while (cursor.getTime() <= last.getTime()) {
      const week: (HeatCell | null)[] = [];
      for (let i = 0; i < 7; i++) {
        const key = isoDate(cursor);
        week.push(byDate.get(key) ?? null);
        cursor.setUTCDate(cursor.getUTCDate() + 1);
      }
      weeks.push(week);
    }
    return weeks;
  });

  function heatClass(cell: HeatCell | null): string {
    if (!cell || cell.total <= 0) return "bg-surface2";
    const ratio = cell.done / cell.total;
    if (ratio <= 0.25) return "bg-accent/20";
    if (ratio <= 0.5) return "bg-accent/40";
    if (ratio <= 0.75) return "bg-accent/65";
    return "bg-accent";
  }

  function heatTitle(cell: HeatCell | null): string {
    if (!cell) return "";
    return `${cell.date}: ${cell.done}/${cell.total} habits done`;
  }

  function hours(minutes: number): string {
    const h = minutes / 60;
    return h >= 10 ? h.toFixed(0) + "h" : h.toFixed(1) + "h";
  }

  function monthLabel(ym: string): string {
    const [y, m] = ym.split("-").map((x) => parseInt(x, 10));
    const d = new Date(y, (m || 1) - 1, 1);
    return d.toLocaleDateString(undefined, { month: "short" });
  }
</script>

<PageHeader
  eyebrow="Intelligence"
  title="Analysis"
  subtitle="See how your habits, tasks, projects, money, skills and time are going across one date range."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void analysis.loadAnalysis()} disabled={analysis.loading}>
      <RefreshCw size={15} class={analysis.loading ? "animate-spin" : ""} /> Refresh
    </button>
  {/snippet}
</PageHeader>

<!-- Date range picker -->
<div class="card mb-4 p-3.5">
  <div class="flex flex-wrap items-center gap-2">
    <div class="mr-1 inline-flex items-center gap-1.5 text-xs font-medium text-muted">
      <CalendarRange size={14} /> Range
    </div>
    <div class="flex flex-wrap items-center gap-1 rounded-[9px] border border-line bg-surface2/70 p-1">
      {#each presets as p (p.id)}
        <button
          class="min-h-8 rounded-[7px] px-2.5 py-1.5 text-[12px] font-medium transition {analysis.preset === p.id
            ? 'bg-surface text-ink shadow-sm'
            : 'text-muted hover:text-ink'}"
          onclick={() => void analysis.setPreset(p.id)}
        >
          {p.label}
        </button>
      {/each}
    </div>
    {#if data}
      <span class="ml-auto text-[11.5px] text-muted">
        {data.from} → {data.to}
      </span>
    {/if}
  </div>
  {#if analysis.preset === "custom"}
    <div class="mt-3 flex flex-wrap items-end gap-2 border-t border-line pt-3">
      <div>
        <label class="label" for="analysis-from">From</label>
        <input id="analysis-from" class="input !h-8 !w-auto text-xs" type="date" bind:value={analysis.from} />
      </div>
      <div>
        <label class="label" for="analysis-to">To</label>
        <input id="analysis-to" class="input !h-8 !w-auto text-xs" type="date" bind:value={analysis.to} />
      </div>
      <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void analysis.loadAnalysis()} disabled={analysis.loading}>
        Apply range
      </button>
    </div>
  {/if}
</div>

{#if analysis.error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{analysis.error}</div>
{/if}

{#if !data}
  <div class="card p-10 text-center text-xs text-muted">Loading analysis…</div>
{:else}
  <!-- KPI strip -->
  <div class="mb-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <ListChecks size={12} /> Tasks completed
      </div>
      <div class="mt-1.5 text-[24px] font-semibold leading-none text-ink">{formatNumber(data.summary.tasksCompleted)}</div>
      <div class="mt-1.5 text-[11px] text-muted">
        {data.summary.tasksCreated} created · {data.summary.tasksOverdue} overdue open
      </div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <Flame size={12} /> Habit completion
      </div>
      <div class="mt-1.5 text-[24px] font-semibold leading-none text-ink">{data.summary.habitRate}%</div>
      <div class="mt-1.5 text-[11px] text-muted">
        {data.summary.habitChecksDone}/{data.summary.habitChecksTotal} checks · best streak {data.summary.bestHabitStreak}d
      </div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">
        <Wallet size={12} /> Profit
      </div>
      <div class="mt-1.5 text-[24px] font-semibold leading-none {data.summary.profit >= 0 ? 'text-ink' : 'text-bad'}">
        {formatMoney(data.summary.profit, currency)}
      </div>
      <div class="mt-1.5 text-[11px] text-muted">
        In {formatMoney(data.summary.income, currency)} · Out {formatMoney(data.summary.expenses, currency)}
      </div>
    </div>
    <div class="card p-4">
      <div class="flex items-center gap-1.5 text-[10.8px] font-semibold uppercase tracking-[0.1em] text-muted">
        <Clock size={12} /> Time tracked
      </div>
      <div class="mt-1.5 text-[24px] font-semibold leading-none text-ink">{hours(data.summary.timeMinutes)}</div>
      <div class="mt-1.5 text-[11px] text-muted">
        {hours(data.summary.billableMinutes)} billable · {formatNumber(data.summary.skillMinutes)} skill min
      </div>
    </div>
  </div>

  <!-- Journal mood & goals insights -->
  <div class="mb-4 grid gap-4 lg:grid-cols-2">
    <div class="card p-4">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-ink"><BookOpen size={14} class="text-rose" /> Journal & mood</h3>
          <p class="mt-0.5 text-xs text-muted">Mood and energy from daily entries in this range.</p>
        </div>
        {#if journal && journal.averageMood > 0}
          <span class="chip {moodChipClass(Math.round(journal.averageMood))}">
            {moodEmoji(Math.round(journal.averageMood))} {moodLabel(Math.round(journal.averageMood))} · {journal.averageMood.toFixed(1)}/5
          </span>
        {/if}
      </div>
      <div class="mt-3 flex flex-wrap items-center gap-2 text-[11.5px]">
        <span class="chip-neutral"><Smile size={11} /> {journal?.writtenDays ?? 0} days written</span>
        <span class="chip-neutral"><Zap size={11} /> avg energy {(journal?.averageEnergy ?? 0).toFixed(1)}/5</span>
      </div>
      {#if journalTrend.length === 0}
        <p class="py-8 text-center text-xs text-muted">No journal entries in this range. Write a quick check-in to see your mood trend here.</p>
      {:else}
        <div class="mt-4 flex h-28 items-end gap-1 border-b border-line" role="img" aria-label="Journal mood trend">
          {#each journalTrend as p (p.date)}
            <div class="group flex h-full min-w-[4px] flex-1 flex-col justify-end" title={`${p.date}: mood ${p.mood || "–"}/5, energy ${p.energy || "–"}/5`}>
              <div
                class="w-full rounded-t transition group-hover:opacity-80 {moodBarClass(p.mood)}"
                style={`height:${p.mood > 0 ? Math.max(6, (p.mood / 5) * 100) : 2}%`}
              ></div>
            </div>
          {/each}
        </div>
        <div class="mt-1.5 flex items-center justify-between text-[10px] text-muted">
          <span>{journalTrend[0]?.date}</span>
          <span>Last {journalTrend.length} entries in range</span>
          <span>{journalTrend[journalTrend.length - 1]?.date}</span>
        </div>
      {/if}
    </div>

    <div class="card p-4">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-ink"><Target size={14} class="text-violet" /> Goals progress</h3>
          <p class="mt-0.5 text-xs text-muted">Milestone-derived progress across all goals.</p>
        </div>
        <span class="chip-neutral">{goals?.averageProgress ?? 0}% avg active</span>
      </div>
      <div class="mt-3 grid grid-cols-2 gap-2 text-[11.5px] sm:grid-cols-4">
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Active</div>
          <div class="mt-0.5 text-[17px] font-semibold text-ink">{goals?.active ?? 0}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Done</div>
          <div class="mt-0.5 text-[17px] font-semibold text-ok">{goals?.completed ?? 0}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Due soon</div>
          <div class="mt-0.5 text-[17px] font-semibold text-warn">{goals?.dueSoon ?? 0}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Overdue</div>
          <div class="mt-0.5 text-[17px] font-semibold {goals?.overdue ? 'text-bad' : 'text-ink'}">{goals?.overdue ?? 0}</div>
        </div>
      </div>
      {#if (goals?.topGoals?.length ?? 0) === 0}
        <p class="py-6 text-center text-xs text-muted">No goals yet. Create one on the Goals screen to track progress here.</p>
      {:else}
        <div class="mt-3 space-y-2">
          {#each goals?.topGoals ?? [] as g (g.id)}
            <div>
              <div class="flex items-center justify-between gap-2 text-[12px]">
                <span class="flex min-w-0 items-center gap-1.5">
                  <span class="truncate font-medium text-ink">{g.title}</span>
                  {#if g.category}<span class="chip-neutral">{g.category}</span>{/if}
                </span>
                <span class="shrink-0 text-[11px] tabular-nums text-muted">{g.progress}%</span>
              </div>
              <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full {g.status === 'completed' ? 'bg-ok' : 'bg-violet'}" style={`width:${Math.max(0, Math.min(100, g.progress))}%`}></div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>

  <div class="grid gap-4 lg:grid-cols-2">
    <!-- Task flow -->
    <div class="card p-4">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Tasks completed per week</h3>
          <p class="mt-0.5 text-xs text-muted">Throughput across the range.</p>
        </div>
        <span class="chip-neutral">{data.summary.tasksCompleted} done</span>
      </div>
      {#if taskFlow.length === 0}
        <p class="py-8 text-center text-xs text-muted">No task data in this range.</p>
      {:else}
        <div class="mt-4 flex h-36 items-end gap-1 border-b border-line pb-0">
          {#each taskFlow as p (p.weekStart)}
            <div class="group flex h-full flex-1 flex-col justify-end" title={`Week of ${p.weekStart}: ${p.count} completed`}>
              <div class="w-full rounded-t bg-accent/75 transition group-hover:bg-accent" style={`height: ${barPct(p.count, taskMax)}`}></div>
            </div>
          {/each}
        </div>
        <div class="mt-1 flex gap-1 text-[9.5px] text-muted">
          {#each taskFlow as p, i (p.weekStart)}
            <div class="flex-1 truncate text-center">{i % taskStep === 0 ? p.label : ""}</div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Money -->
    <div class="card p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Income vs expenses by month</h3>
          <p class="mt-0.5 text-xs text-muted">From money entries in the range.</p>
        </div>
        <div class="flex items-center gap-3 text-[11px] text-muted">
          <span class="inline-flex items-center gap-1"><span class="inline-block h-2 w-2 rounded-sm bg-ok"></span> Income</span>
          <span class="inline-flex items-center gap-1"><span class="inline-block h-2 w-2 rounded-sm bg-rose"></span> Expense</span>
        </div>
      </div>
      {#if monthly.length === 0}
        <p class="py-8 text-center text-xs text-muted">No money data in this range.</p>
      {:else}
        <div class="mt-4 flex h-36 items-end gap-2 border-b border-line">
          {#each monthly as m (m.month)}
            <div class="flex h-full flex-1 items-end justify-center gap-1" title={`${m.month}: in ${formatMoney(m.income, currency)}, out ${formatMoney(m.expense, currency)}`}>
              <div class="w-1/3 rounded-t bg-ok/75" style={`height: ${barPct(m.income, moneyMax)}`}></div>
              <div class="w-1/3 rounded-t bg-rose/70" style={`height: ${barPct(m.expense, moneyMax)}`}></div>
            </div>
          {/each}
        </div>
        <div class="mt-1 flex gap-2 text-[10px] text-muted">
          {#each monthly as m (m.month)}
            <div class="flex-1 text-center">{monthLabel(m.month)}</div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Habits -->
    <div class="card p-4 lg:col-span-2">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Habits</h3>
          <p class="mt-0.5 text-xs text-muted">Completion, streaks and a daily heatmap. Darker cells mean more habits done.</p>
        </div>
        <span class="chip-neutral"><Flame size={11} /> best streak {data.summary.bestHabitStreak} days</span>
      </div>
      {#if heatWeeks.length > 0}
        <div class="mt-4 overflow-x-auto pb-1">
          <div class="flex gap-[3px]">
            {#each heatWeeks as week, wi (wi)}
              <div class="flex flex-col gap-[3px]">
                {#each week as cell, ci (ci)}
                  <div
                    class="h-[13px] w-[13px] rounded-[3px] {cell ? heatClass(cell) : 'bg-transparent'}"
                    title={heatTitle(cell)}
                  ></div>
                {/each}
              </div>
            {/each}
          </div>
        </div>
      {/if}
      {#if habits.length === 0}
        <p class="mt-4 text-xs text-muted">No habits yet. Add habits to see them here.</p>
      {:else}
        <div class="mt-4 grid gap-2 sm:grid-cols-2">
          {#each habits as h (h.id)}
            <div class="rounded-lg border border-line bg-bg/40 px-3 py-2.5">
              <div class="flex items-center justify-between gap-2">
                <div class="flex min-w-0 items-center gap-2">
                  <span class="h-2.5 w-2.5 shrink-0 rounded-full" style={`background:${h.color || "#157f52"}`}></span>
                  <span class="truncate text-[12.5px] font-medium text-ink">{h.name}</span>
                  <span class="chip-neutral">{h.targetType}</span>
                </div>
                <span class="shrink-0 text-[12px] font-semibold text-ink">{h.completionRate}%</span>
              </div>
              <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full bg-ok" style={`width:${Math.min(100, h.completionRate)}%`}></div>
              </div>
              <div class="mt-1.5 text-[11px] text-muted">
                {h.doneDays}/{h.eligibleDays} done · streak {h.currentStreak} (best {h.bestStreak})
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Projects -->
    <div class="card p-4">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Project progress</h3>
          <p class="mt-0.5 text-xs text-muted">Completed tasks against all tasks.</p>
        </div>
        <span class="chip-neutral"><FolderKanban size={11} /> {data.summary.activeProjects} active</span>
      </div>
      {#if projects.length === 0}
        <p class="py-8 text-center text-xs text-muted">No projects yet.</p>
      {:else}
        <div class="mt-3 space-y-2.5">
          {#each projects as p (p.id)}
            <div>
              <div class="flex items-center justify-between gap-2 text-xs">
                <span class="flex min-w-0 items-center gap-2">
                  <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${p.color || "#4f46e5"}`}></span>
                  <span class="truncate font-medium text-ink">{p.name}</span>
                  <span class="chip-neutral">{p.status}</span>
                </span>
                <span class="shrink-0 text-[11px] text-muted">{p.done}/{p.total} · {p.progress}%</span>
              </div>
              <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full" style={`width:${p.progress}%; background:${p.color || "#4f46e5"}`}></div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Business -->
    <div class="card p-4">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Business</h3>
          <p class="mt-0.5 text-xs text-muted">Invoices, pipeline and top clients.</p>
        </div>
        <span class="chip-neutral"><Briefcase size={11} /> business</span>
      </div>
      <div class="mt-3 grid gap-2 sm:grid-cols-2">
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2.5">
          <div class="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">Outstanding</div>
          <div class="mt-1 text-[18px] font-semibold text-ink">{formatMoney(data.outstandingTotal, currency)}</div>
          <div class="text-[11px] text-muted">{data.outstandingCount} unpaid invoice{data.outstandingCount === 1 ? "" : "s"}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2.5">
          <div class="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">Pipeline value</div>
          <div class="mt-1 text-[18px] font-semibold text-ink">{formatMoney(data.pipelineValue, currency)}</div>
          <div class="text-[11px] text-muted">weighted open deals</div>
        </div>
      </div>
      <div class="mt-3">
        <div class="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">Top clients in range</div>
        {#if topClients.length === 0}
          <p class="mt-1.5 text-xs text-muted">No client income in this range.</p>
        {:else}
          <div class="mt-1.5 space-y-1">
            {#each topClients as c, i (c.clientId)}
              <div class="flex items-center justify-between gap-2 text-xs">
                <span class="truncate text-ink2">{i + 1}. {c.name}</span>
                <span class="shrink-0 font-medium text-ink">{formatMoney(c.income, currency)}</span>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    <!-- Skills -->
    <div class="card p-4">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Skill practice</h3>
          <p class="mt-0.5 text-xs text-muted">Practice minutes and progress change in the range.</p>
        </div>
        <span class="chip-neutral"><GraduationCap size={11} /> {data.summary.skillMinutes} min</span>
      </div>
      {#if skills.length === 0}
        <p class="py-8 text-center text-xs text-muted">No skill practice logged in this range.</p>
      {:else}
        {@const maxMin = Math.max(1, ...skills.map((s) => s.minutes))}
        <div class="mt-3 space-y-2.5">
          {#each skills as s (s.id)}
            <div>
              <div class="flex items-center justify-between gap-2 text-xs">
                <span class="flex min-w-0 items-center gap-2">
                  <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${s.color || "#6d3fc0"}`}></span>
                  <span class="truncate font-medium text-ink">{s.name}</span>
                  <span class="chip-neutral">{s.progress}%</span>
                </span>
                <span class="shrink-0 text-[11px] text-muted">
                  {s.minutes} min {#if s.progressDelta !== 0}<span class={s.progressDelta > 0 ? "text-ok" : "text-warn"}>({s.progressDelta > 0 ? "+" : ""}{s.progressDelta}%)</span>{/if}
                </span>
              </div>
              <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full" style={`width:${Math.max(2, Math.round((s.minutes / maxMin) * 100))}%; background:${s.color || "#6d3fc0"}`}></div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- Time distribution -->
    <div class="card p-4 lg:col-span-2">
      <div class="flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Time distribution by project</h3>
          <p class="mt-0.5 text-xs text-muted">Tracked hours in the range, with billable share.</p>
        </div>
        <span class="chip-neutral"><Clock size={11} /> {hours(data.summary.timeMinutes)} total</span>
      </div>
      {#if timeByProject.length === 0}
        <p class="py-8 text-center text-xs text-muted">No time tracked in this range.</p>
      {:else}
        <div class="mt-4 flex flex-wrap items-center gap-6">
          <div class="relative h-36 w-36 shrink-0 rounded-full" style={timeGradient ? `background:${timeGradient}` : "background:var(--surface2)"}>
            <div class="absolute inset-[22%] flex flex-col items-center justify-center rounded-full bg-surface text-center">
              <span class="text-[15px] font-semibold text-ink">{hours(timeTotal)}</span>
              <span class="text-[10px] text-muted">tracked</span>
            </div>
          </div>
          <div class="min-w-[220px] flex-1 space-y-2">
            {#each timeByProject as p (p.projectId)}
              <div class="flex items-center justify-between gap-3 text-xs">
                <span class="flex min-w-0 items-center gap-2">
                  <span class="h-2.5 w-2.5 shrink-0 rounded-sm" style={`background:${p.color}`}></span>
                  <span class="truncate font-medium text-ink">{p.name}</span>
                </span>
                <span class="shrink-0 text-[11px] text-muted">
                  {hours(p.minutes)} · {hours(p.billableMinutes)} billable
                  {#if p.amount > 0} · <span class="font-medium text-ink2">{formatMoney(p.amount, currency)}</span>{/if}
                </span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}
