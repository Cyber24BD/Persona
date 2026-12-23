<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import { analysis } from "../stores/analysis.svelte";
  import type { Report, ReportSettings } from "../../../bindings/persona/internal/analysis/models";
  import { formatMoney, formatNumber } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    CalendarCheck,
    CalendarClock,
    Check,
    ChevronDown,
    ChevronRight,
    Download,
    FileClock,
    Loader2,
    RefreshCw,
    Save,
    Sparkles,
  } from "lucide-svelte";

  const days = ["sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"];

  let schedule = $state<ReportSettings>({
    dailyEnabled: true,
    dailyTime: "21:00",
    weeklyEnabled: true,
    weeklyTime: "18:00",
    weeklyDay: "sunday",
    autoAi: false,
    weeklyNudgeEnabled: false,
    weeklyNudgeDay: "saturday",
    weeklyNudgeTime: "17:00",
  });
  let scheduleLoaded = $state(false);
  let saving = $state(false);
  let useAI = $state(false);
  let expandedId = $state<number | null>(null);

  onMount(() => {
    void loadAll();
  });

  async function loadAll() {
    await Promise.all([analysis.loadReports(), analysis.loadSchedule()]);
    if (analysis.schedule) {
      schedule = { ...analysis.schedule };
      scheduleLoaded = true;
    }
  }

  async function saveSchedule() {
    if (saving) return;
    saving = true;
    try {
      await analysis.saveSchedule({ ...schedule });
    } finally {
      saving = false;
    }
  }

  async function generate(kind: "daily" | "weekly") {
    const report = await analysis.generate(kind, useAI);
    if (report) expandedId = report.id;
  }

  function when(iso: string): string {
    if (!iso) return "—";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  function period(r: Report): string {
    return r.periodStart === r.periodEnd ? r.periodStart : `${r.periodStart} → ${r.periodEnd}`;
  }

  function statsGrid(r: Report): { label: string; value: string }[] {
    const s = r.stats;
    const rows = [
      { label: "Tasks completed", value: formatNumber(s.tasksCompleted) },
      { label: "Tasks created", value: formatNumber(s.tasksCreated) },
      { label: "Overdue open", value: formatNumber(s.tasksOverdue) },
      { label: "Active projects", value: formatNumber(s.activeProjects) },
      { label: "Habit checks", value: `${s.habitChecksDone}/${s.habitChecksTotal} (${s.habitRate}%)` },
      { label: "Best habit streak", value: `${s.bestHabitStreak} days` },
      { label: "Income", value: formatMoney(s.income, r.currency) },
      { label: "Expenses", value: formatMoney(s.expenses, r.currency) },
      { label: "Profit", value: formatMoney(s.profit, r.currency) },
      { label: "Skill practice", value: `${formatNumber(s.skillMinutes)} min` },
      { label: "Progress change", value: `${s.skillProgress > 0 ? "+" : ""}${s.skillProgress}` },
      { label: "Time tracked", value: `${formatNumber(s.timeMinutes)} min` },
      { label: "Billable time", value: `${formatNumber(s.billableMinutes)} min` },
    ];
    if (s.journalEntries > 0 || s.averageMood > 0) {
      rows.push({ label: "Journal entries", value: formatNumber(s.journalEntries) });
      rows.push({ label: "Average mood", value: `${(s.averageMood ?? 0).toFixed(1)}/5` });
      rows.push({ label: "Average energy", value: `${(s.averageEnergy ?? 0).toFixed(1)}/5` });
    }
    if (s.goalsActive > 0 || s.goalsCompleted > 0) {
      rows.push({ label: "Active goals", value: formatNumber(s.goalsActive) });
      rows.push({ label: "Goals completed in range", value: formatNumber(s.goalsCompleted) });
    }
    return rows;
  }

  function copySummary(r: Report) {
    void navigator.clipboard
      .writeText(r.summaryMd || "")
      .then(() => toasts.success("Summary copied"))
      .catch(() => toasts.error("Could not copy to the clipboard"));
  }
</script>

<PageHeader
  eyebrow="Overview"
  title="Updates"
  subtitle="Daily and weekly progress reports. Each report stores your stats, an optional AI-written summary and can be exported as Markdown."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void loadAll()}>
      <RefreshCw size={15} /> Refresh
    </button>
  {/snippet}
</PageHeader>

<div class="grid gap-4 lg:grid-cols-[minmax(0,360px)_minmax(0,1fr)]">
  <div class="space-y-4">
    <!-- Generate now -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <FileClock size={15} class="text-accent" />
        <h3 class="text-[13px] font-semibold text-ink">Generate now</h3>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        The daily report covers today. The weekly report covers Monday to Sunday of this week. Running again updates the same report.
      </p>
      <label class="mt-3 flex cursor-pointer items-start gap-2 rounded-lg border border-line bg-bg/40 px-3 py-2.5 text-xs text-ink2">
        <input type="checkbox" class="mt-0.5" aria-label="Add an AI summary" bind:checked={useAI} />
        <span>
          Add an AI summary
          <span class="block text-[11px] text-muted">Uses your default AI provider. Needs one enabled provider in AI → Providers.</span>
        </span>
      </label>
      <div class="mt-3 flex flex-wrap gap-2">
        <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void generate("daily")} disabled={analysis.generating !== null}>
          {#if analysis.generating === "daily"}<Loader2 size={13} class="animate-spin" />{:else}<Sparkles size={13} />{/if}
          Daily report
        </button>
        <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void generate("weekly")} disabled={analysis.generating !== null}>
          {#if analysis.generating === "weekly"}<Loader2 size={13} class="animate-spin" />{:else}<Sparkles size={13} />{/if}
          Weekly report
        </button>
        <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void analysis.openReview("")}>
          <CalendarCheck size={13} /> Weekly review wizard
        </button>
      </div>
    </div>

    <!-- Schedule -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <CalendarClock size={15} class="text-teal" />
        <h3 class="text-[13px] font-semibold text-ink">Schedule</h3>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Reports and reminders are created while Persona is running. A missed item runs on the next launch after its time.
      </p>
      {#if scheduleLoaded}
        <div class="mt-3 space-y-3">
          <div class="rounded-lg border border-line bg-bg/40 p-3">
            <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] font-medium text-ink">
              <input type="checkbox" aria-label="Enable daily report" bind:checked={schedule.dailyEnabled} /> Daily report
            </label>
            <div class="mt-1 flex items-center gap-2">
              <label class="text-[11px] text-muted" for="daily-time">Time</label>
              <input
                id="daily-time"
                class="input !h-9 !w-auto text-xs"
                type="time"
                aria-label="Daily report time"
                bind:value={schedule.dailyTime}
                disabled={!schedule.dailyEnabled}
              />
            </div>
          </div>
          <div class="rounded-lg border border-line bg-bg/40 p-3">
            <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12.5px] font-medium text-ink">
              <input type="checkbox" aria-label="Enable weekly report" bind:checked={schedule.weeklyEnabled} /> Weekly report
            </label>
            <div class="mt-1 flex flex-wrap items-center gap-2">
              <select class="input !h-9 !w-auto text-xs capitalize" bind:value={schedule.weeklyDay} disabled={!schedule.weeklyEnabled} aria-label="Weekly report day">
                {#each days as d (d)}
                  <option value={d} class="capitalize">{d}</option>
                {/each}
              </select>
              <input
                class="input !h-9 !w-auto text-xs"
                type="time"
                bind:value={schedule.weeklyTime}
                disabled={!schedule.weeklyEnabled}
                aria-label="Weekly report time"
              />
            </div>
          </div>
          <div class="rounded-lg border border-line bg-bg/40 p-3">
            <label class="flex min-h-8 cursor-pointer items-start gap-2 text-[12.5px] font-medium text-ink">
              <input type="checkbox" class="mt-1" aria-label="Enable weekly review reminder" bind:checked={schedule.weeklyNudgeEnabled} />
              <span>
                Weekly review reminder
                <span class="block text-[11px] font-normal leading-relaxed text-muted">A notification and in-app nudge when this week's review is still empty.</span>
              </span>
            </label>
            <div class="mt-1.5 flex flex-wrap items-center gap-2">
              <select class="input !h-9 !w-auto text-xs capitalize" bind:value={schedule.weeklyNudgeDay} disabled={!schedule.weeklyNudgeEnabled} aria-label="Weekly review reminder day">
                {#each days as d (d)}
                  <option value={d} class="capitalize">{d}</option>
                {/each}
              </select>
              <input
                class="input !h-9 !w-auto text-xs"
                type="time"
                bind:value={schedule.weeklyNudgeTime}
                disabled={!schedule.weeklyNudgeEnabled}
                aria-label="Weekly review reminder time"
              />
            </div>
          </div>
          <label class="flex min-h-8 cursor-pointer items-start gap-2 py-1 text-xs text-ink2">
            <input type="checkbox" class="mt-0.5" aria-label="Add an AI summary to scheduled reports" bind:checked={schedule.autoAi} />
            <span>
              Add an AI summary to scheduled reports
              <span class="block text-[11px] text-muted">Off means stats only. You can still add a summary when you generate by hand.</span>
            </span>
          </label>
          <button class="btn-primary !h-8 !px-3 !text-xs" onclick={() => void saveSchedule()} disabled={saving}>
            {#if saving}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
            Save schedule
          </button>
        </div>
      {:else}
        <p class="mt-3 text-xs text-muted">Loading schedule…</p>
      {/if}
    </div>
  </div>

  <!-- Timeline -->
  <div>
    <div class="mb-3 flex items-center justify-between gap-2">
      <h2 class="text-[14px] font-semibold text-ink">Timeline</h2>
      <span class="chip-neutral">{analysis.reports.length} reports</span>
    </div>
    {#if analysis.reports.length === 0}
      <div class="card p-10 text-center">
        <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-oksoft text-ok"><FileClock size={20} /></div>
        <h3 class="mt-3 text-sm font-semibold text-ink">No reports yet</h3>
        <p class="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted">
          Generate a daily or weekly report now, or wait for the schedule. Reports appear here in a timeline and can be exported as Markdown.
        </p>
      </div>
    {/if}
    <div class="space-y-3">
      {#each analysis.reports as r (r.id)}
        <div class="card overflow-hidden">
          <button
            class="flex w-full items-start justify-between gap-3 px-4 py-3 text-left transition hover:bg-surface2/40"
            onclick={() => (expandedId = expandedId === r.id ? null : r.id)}
          >
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                {#if expandedId === r.id}<ChevronDown size={14} class="text-muted" />{:else}<ChevronRight size={14} class="text-muted" />{/if}
                <span class="text-[13px] font-semibold text-ink">{r.title}</span>
                <span class={r.kind === "weekly" ? "chip-violet" : "chip-accent"}>{r.kind}</span>
                {#if r.aiSummary}<span class="chip-teal"><Sparkles size={10} /> AI summary</span>{/if}
              </div>
              <div class="mt-1 pl-5 text-[11px] text-muted">
                {period(r)} · created {when(r.createdAt)}
              </div>
              {#if r.summaryMd && expandedId !== r.id}
                <p class="mt-1.5 line-clamp-2 pl-5 text-xs leading-relaxed text-ink2">{r.summaryMd.replace(/[#*_`>-]/g, "").slice(0, 220)}</p>
              {/if}
            </div>
            <span class="shrink-0 pt-0.5 text-[11px] text-muted">{r.stats.tasksCompleted} tasks · {r.stats.habitRate}% habits</span>
          </button>

          {#if expandedId === r.id}
            <div class="border-t border-line px-4 pb-4 pt-3">
              <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                {#each statsGrid(r) as item (item.label)}
                  <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
                    <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">{item.label}</div>
                    <div class="mt-0.5 text-[12.5px] font-medium text-ink">{item.value}</div>
                  </div>
                {/each}
              </div>

              <div class="mt-3 rounded-lg border border-line bg-bg/40 p-3">
                <div class="mb-1.5 flex items-center justify-between gap-2">
                  <span class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">Summary</span>
                  {#if r.summaryMd}
                    <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => copySummary(r)}>Copy</button>
                  {/if}
                </div>
                {#if r.summaryMd}
                  <MarkdownView content={r.summaryMd} />
                {:else}
                  <p class="text-xs text-muted">No AI summary was written for this report. Generate again with “Add an AI summary” to get one.</p>
                {/if}
                {#if analysis.summaryErrors[r.id]}
                  <p class="mt-2 rounded-md border border-bad/25 bg-badsoft px-2.5 py-1.5 text-[11px] text-bad">
                    {analysis.summaryErrors[r.id]}
                  </p>
                {/if}
              </div>

              <div class="mt-3 flex flex-wrap items-center gap-2">
                <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void analysis.exportReport(r.id)}>
                  <Download size={13} /> Export Markdown
                </button>
                {#if analysis.exportPaths[r.id]}
                  <span class="min-w-0 flex-1 truncate font-mono text-[11px] text-muted" title={analysis.exportPaths[r.id]}>
                    <Check size={11} class="mr-1 inline text-ok" />{analysis.exportPaths[r.id]}
                  </span>
                {/if}
              </div>
            </div>
          {/if}
        </div>
      {/each}
    </div>
  </div>
</div>
