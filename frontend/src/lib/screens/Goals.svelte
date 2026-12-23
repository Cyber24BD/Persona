<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import StatCard from "../components/StatCard.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import Modal from "../components/Modal.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProjectTagInput from "../components/ProjectTagInput.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import * as GoalsService from "../../../bindings/persona/goalsservice";
  import type { Goal, GoalInput, Milestone, MilestoneInput, Summary } from "../../../bindings/persona/internal/modules/goals/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { todayISO, addDays, dayDiff, formatDay } from "../tasks";
  import {
    Target,
    Plus,
    RefreshCw,
    CalendarDays,
    Pencil,
    Trash2,
    Search,
    Check,
    Circle,
    Trophy,
    Flag,
    ListChecks,
    X,
  } from "lucide-svelte";

  const periods = [
    { value: "quarter", label: "Quarter" },
    { value: "month", label: "Month" },
    { value: "year", label: "Year" },
    { value: "custom", label: "Custom" },
  ];
  const colors = ["#4f46e5", "#0f7a7a", "#157f52", "#a35f05", "#b83a6b", "#6d3fc0", "#2856b8", "#64748b"];

  function periodLabel(p: string): string {
    return periods.find((x) => x.value === p)?.label ?? "Custom";
  }

  function statusMeta(status: string): { label: string; chip: string } {
    switch (status) {
      case "completed":
        return { label: "Completed", chip: "chip-ok" };
      case "paused":
        return { label: "Paused", chip: "chip-warn" };
      case "archived":
        return { label: "Archived", chip: "chip-neutral" };
      default:
        return { label: "Active", chip: "chip-accent" };
    }
  }

  function progressTone(p: number): string {
    if (p >= 100) return "bg-ok";
    if (p >= 66) return "bg-teal";
    if (p >= 33) return "bg-accent";
    return "bg-warn";
  }

  function formatCreated(iso: string | null | undefined): string {
    const d = (iso ?? "").slice(0, 10);
    return d ? formatDay(d, true) : "—";
  }

  function dueLabel(date: string): { text: string; tone: string } | null {
    if (!date) return null;
    const diff = dayDiff(date, todayISO());
    if (diff < 0) return { text: `${-diff}d overdue`, tone: "text-bad" };
    if (diff === 0) return { text: "Due today", tone: "text-warn" };
    if (diff === 1) return { text: "Due tomorrow", tone: "text-warn" };
    if (diff <= 30) return { text: `Due in ${diff}d`, tone: "text-muted" };
    return { text: `Due ${formatDay(date, date.slice(0, 4) !== todayISO().slice(0, 4))}`, tone: "text-muted" };
  }

  let goals = $state<Goal[]>([]);
  let summary = $state<Summary | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let search = $state("");
  let filterStatus = $state("current");
  let filterCategory = $state("");
  let filterPeriod = $state("");
  let filtersReady = false;

  let detailGoal = $state<Goal | null>(null);
  let detailLoading = $state(false);
  let progressDraft = $state(0);
  let newMilestoneTitle = $state("");
  let newMilestoneDate = $state("");
  let milestoneBusy = $state(false);

  let formOpen = $state(false);
  let editingId = $state(0);
  let editingHasMilestones = $state(false);
  let saving = $state(false);
  let formError = $state("");
  let fTitle = $state("");
  let fDescription = $state("");
  let fCategory = $state("");
  let fPeriod = $state("quarter");
  let fStartDate = $state("");
  let fTargetDate = $state("");
  let fStatus = $state("active");
  let fProgress = $state(0);
  let fColor = $state("#4f46e5");
  let fTags = $state<string[]>([]);

  let deleteTarget = $state<Goal | null>(null);
  let deleting = $state(false);

  const categoryOptions = $derived.by(() => {
    const set = new Set<string>();
    for (const c of summary?.byCategory ?? []) {
      if (c.category) set.add(c.category);
    }
    for (const g of goals) {
      if (g.category) set.add(g.category);
    }
    if (filterCategory) set.add(filterCategory);
    return [...set].sort((a, b) => a.localeCompare(b));
  });

  const activeGoals = $derived(goals.filter((g) => g.status === "active"));

  async function loadGoals() {
    error = "";
    try {
      goals = (await GoalsService.ListGoals({
        status: filterStatus,
        category: filterCategory,
        period: filterPeriod,
        tag: "",
        search: search.trim(),
      })) ?? [];
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function loadSummary() {
    try {
      summary = await GoalsService.Summary(todayISO());
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function refresh(silent = false) {
    if (!silent) refreshing = true;
    await Promise.all([loadGoals(), loadSummary()]);
    if (!silent) refreshing = false;
  }

  function emptyFilters() {
    search = "";
    filterStatus = "current";
    filterCategory = "";
    filterPeriod = "";
  }

  async function openDetail(id: number) {
    detailLoading = true;
    try {
      const g = await GoalsService.GetGoal(id);
      detailGoal = g;
      progressDraft = g.progress;
      newMilestoneTitle = "";
      newMilestoneDate = "";
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      detailLoading = false;
    }
  }

  async function reloadDetail() {
    if (!detailGoal) return;
    try {
      const g = await GoalsService.GetGoal(detailGoal.id);
      detailGoal = g;
      progressDraft = g.progress;
    } catch {
      detailGoal = null;
    }
  }

  function clearForm() {
    editingId = 0;
    editingHasMilestones = false;
    formError = "";
    fTitle = "";
    fDescription = "";
    fCategory = "";
    fPeriod = "quarter";
    fStartDate = todayISO();
    fTargetDate = addDays(todayISO(), 90);
    fStatus = "active";
    fProgress = 0;
    fColor = "#4f46e5";
    fTags = [];
  }

  function openCreate() {
    clearForm();
    formOpen = true;
  }

  function openEdit(g: Goal) {
    editingId = g.id;
    editingHasMilestones = g.milestoneTotal > 0;
    formError = "";
    fTitle = g.title;
    fDescription = g.descriptionMd ?? "";
    fCategory = g.category ?? "";
    fPeriod = g.period || "custom";
    fStartDate = g.startDate ?? "";
    fTargetDate = g.targetDate ?? "";
    fStatus = g.status || "active";
    fProgress = g.progress ?? 0;
    fColor = g.color || "#4f46e5";
    fTags = [...(g.tags ?? [])];
    detailGoal = null;
    formOpen = true;
  }

  async function saveForm() {
    if (saving) return;
    if (!fTitle.trim()) {
      formError = "Give the goal a title.";
      return;
    }
    saving = true;
    formError = "";
    const input: GoalInput = {
      id: editingId,
      title: fTitle.trim(),
      descriptionMd: fDescription.trim(),
      category: fCategory.trim(),
      period: fPeriod,
      startDate: fStartDate,
      targetDate: fTargetDate,
      status: fStatus,
      progress: Math.max(0, Math.min(100, Math.round(fProgress))),
      color: fColor,
      tags: [...fTags],
    };
    try {
      if (editingId > 0) {
        const updated = await GoalsService.UpdateGoal(input);
        toasts.success("Goal updated");
        formOpen = false;
        await refresh(true);
        await openDetail(updated.id);
      } else {
        await GoalsService.CreateGoal(input);
        toasts.success("Goal created");
        formOpen = false;
        await refresh(true);
      }
    } catch (e) {
      formError = errorMessage(e);
    } finally {
      saving = false;
    }
  }

  async function toggleMilestone(m: Milestone) {
    if (!detailGoal || milestoneBusy) return;
    milestoneBusy = true;
    try {
      await GoalsService.UpdateMilestone({
        id: m.id,
        goalId: m.goalId,
        title: m.title,
        done: !m.done,
        dueDate: m.dueDate ?? "",
        position: m.position,
      });
      await reloadDetail();
      await loadGoals();
      await loadSummary();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      milestoneBusy = false;
    }
  }

  async function addMilestone() {
    if (!detailGoal || milestoneBusy) return;
    const title = newMilestoneTitle.trim();
    if (!title) return;
    milestoneBusy = true;
    try {
      await GoalsService.AddMilestone({
        id: 0,
        goalId: detailGoal.id,
        title,
        done: false,
        dueDate: newMilestoneDate,
        position: 0,
      });
      newMilestoneTitle = "";
      newMilestoneDate = "";
      await reloadDetail();
      await loadGoals();
      await loadSummary();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      milestoneBusy = false;
    }
  }

  async function removeMilestone(m: Milestone) {
    if (milestoneBusy) return;
    milestoneBusy = true;
    try {
      await GoalsService.DeleteMilestone(m.id);
      await reloadDetail();
      await loadGoals();
      await loadSummary();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      milestoneBusy = false;
    }
  }

  async function applyProgress() {
    if (!detailGoal) return;
    try {
      await GoalsService.SetGoalProgress(detailGoal.id, Math.round(progressDraft));
      toasts.success("Progress updated");
      await reloadDetail();
      await loadGoals();
      await loadSummary();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDelete() {
    const target = deleteTarget;
    if (!target || deleting) return;
    deleting = true;
    try {
      await GoalsService.DeleteGoal(target.id);
      toasts.success("Goal deleted");
      deleteTarget = null;
      if (detailGoal?.id === target.id) detailGoal = null;
      await refresh(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleting = false;
    }
  }

  let filtersTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    void search;
    void filterStatus;
    void filterCategory;
    void filterPeriod;
    if (!filtersReady) return;
    if (filtersTimer) clearTimeout(filtersTimer);
    filtersTimer = setTimeout(() => void loadGoals(), 220);
    return () => {
      if (filtersTimer) clearTimeout(filtersTimer);
    };
  });

  onMount(() => {
    filtersReady = true;
    void Promise.all([loadGoals(), loadSummary()]).finally(() => (loading = false));
    const off = onChanged((e) => {
      if (e.module !== "goals") return;
      void refresh(true);
      if (detailGoal) void reloadDetail();
    });
    return () => off();
  });
</script>

<PageHeader
  eyebrow="Plan"
  title="Goals"
  subtitle="Set meaningful outcomes, break them into milestones, and watch progress build over time."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void refresh()} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={openCreate}>
      <Plus size={15} /> New goal
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-5">
  <section class="grid grid-cols-2 gap-4 lg:grid-cols-4">
    <StatCard eyebrow="Active goals" icon={Target} value={summary?.active ?? 0} tone="accent">
      {#snippet sub()}
        {(summary?.paused ?? 0)} paused · {(summary?.total ?? 0)} total
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Completed" icon={Trophy} value={summary?.completed ?? 0} tone="ok">
      {#snippet sub()}
        {summary?.archived ?? 0} archived
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Average progress" icon={ListChecks} value={summary?.averageProgress != null ? `${summary.averageProgress}%` : "–"} tone="teal">
      {#snippet sub()}
        Across active goals
      {/snippet}
    </StatCard>
    <StatCard eyebrow="Due soon" icon={Flag} value={summary?.dueSoon ?? 0} tone="warn">
      {#snippet sub()}
        {#if (summary?.overdue ?? 0) > 0}
          <span class="font-medium text-bad">{summary?.overdue} overdue</span>
        {:else}
          No overdue goals
        {/if}
      {/snippet}
    </StatCard>
  </section>

  <!-- Filters -->
  <section class="card flex flex-wrap items-center gap-2 p-2.5">
    <div class="relative min-w-[180px] flex-1">
      <Search size={13} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-8 !py-1 !pl-8 text-xs"
        bind:value={search}
        placeholder="Search goals, categories or descriptions…"
        aria-label="Search goals"
      />
    </div>
    <select class="input !h-8 !w-[132px] !py-1 text-xs" bind:value={filterStatus} aria-label="Filter by status">
      <option value="current">Current</option>
      <option value="active">Active</option>
      <option value="completed">Completed</option>
      <option value="paused">Paused</option>
      <option value="archived">Archived</option>
      <option value="all">All statuses</option>
    </select>
    <select class="input !h-8 !w-[140px] !py-1 text-xs" bind:value={filterCategory} aria-label="Filter by category">
      <option value="">All categories</option>
      {#each categoryOptions as c (c)}
        <option value={c}>{c}</option>
      {/each}
    </select>
    <select class="input !h-8 !w-[124px] !py-1 text-xs" bind:value={filterPeriod} aria-label="Filter by period">
      <option value="">All periods</option>
      {#each periods as p (p.value)}
        <option value={p.value}>{p.label}</option>
      {/each}
    </select>
    {#if search || filterStatus !== "current" || filterCategory || filterPeriod}
      <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={emptyFilters}><X size={12} /> Clear</button>
    {/if}
  </section>

  {#if error}
    <div class="card border-bad/30 p-4 text-[13px] text-bad">{error}</div>
  {/if}

  {#if loading}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each Array(6) as _, i (i)}
        <div class="h-44 animate-pulse rounded-[10px] border border-line bg-surface"></div>
      {/each}
    </div>
  {:else if goals.length === 0}
    <div class="card p-4 sm:p-5">
      <EmptyState
        icon={Target}
        title={search || filterCategory || filterPeriod || filterStatus !== "current" ? "No goals match these filters" : "Set your first goal"}
        hint={search || filterCategory || filterPeriod || filterStatus !== "current" ? "Clear filters or adjust the search." : "Pick a meaningful outcome, add a target date and break it into milestones so momentum is visible every day."}
        tone="bg-accentsoft text-accent"
      >
        {#snippet action()}
          {#if search || filterCategory || filterPeriod || filterStatus !== "current"}
            <button class="btn-secondary btn-sm" onclick={emptyFilters}>Clear filters</button>
          {:else}
            <button class="btn-accent btn-sm" onclick={openCreate}><Plus size={13} /> Create a goal</button>
          {/if}
        {/snippet}
      </EmptyState>
    </div>
  {:else}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each goals as g (g.id)}
        {@const meta = statusMeta(g.status)}
        {@const due = dueLabel(g.targetDate)}
        <button
          type="button"
          class="card group flex min-w-0 flex-col overflow-hidden p-0 text-left transition hover:border-linestrong hover:shadow-pop"
          onclick={() => void openDetail(g.id)}
          aria-label={`Open goal ${g.title}`}
        >
          <div class="h-1.5 w-full" style="background:{g.color}"></div>
          <div class="flex flex-1 flex-col p-4">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="chip {meta.chip}">{meta.label}</span>
              <span class="chip-neutral">{periodLabel(g.period)}</span>
              {#if g.category}<span class="chip-neutral">{g.category}</span>{/if}
            </div>
            <h2 class="mt-2.5 line-clamp-2 text-[14px] font-semibold leading-snug tracking-[-0.01em] text-ink">{g.title}</h2>
            {#if g.descriptionMd}
              <p class="mt-1 line-clamp-2 text-[12px] leading-relaxed text-muted">{g.descriptionMd}</p>
            {/if}
            <div class="mt-auto pt-4">
              <div class="mb-1.5 flex items-center justify-between gap-2 text-[11px]">
                <span class="text-muted">
                  {#if g.milestoneTotal > 0}{g.milestoneDone}/{g.milestoneTotal} milestones{:else}Progress{/if}
                </span>
                <span class="font-semibold tabular-nums text-ink">{g.progress}%</span>
              </div>
              <div class="h-2 w-full overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full transition-all {progressTone(g.progress)}" style="width:{Math.max(0, Math.min(100, g.progress))}%"></div>
              </div>
              <div class="mt-2.5 flex flex-wrap items-center justify-between gap-2 text-[11px]">
                {#if due}
                  <span class="inline-flex items-center gap-1 {due.tone}"><CalendarDays size={11} /> {due.text}</span>
                {:else}
                  <span class="text-muted">No target date</span>
                {/if}
                {#if (g.tags ?? []).length > 0}
                  <span class="truncate text-muted">{(g.tags ?? []).slice(0, 2).map((t) => `#${t}`).join(" ")}</span>
                {/if}
              </div>
            </div>
          </div>
        </button>
      {/each}
    </div>
  {/if}
</div>

{#if detailLoading && !detailGoal}
  <div class="fixed inset-0 z-40 flex items-center justify-center bg-ink/20 text-[12px] text-muted">Loading goal…</div>
{/if}

{#if detailGoal}
  {@const meta = statusMeta(detailGoal.status)}
  {@const due = dueLabel(detailGoal.targetDate)}
  <Modal title={detailGoal.title} subtitle={`${periodLabel(detailGoal.period)}${detailGoal.category ? " · " + detailGoal.category : ""} · ${meta.label}`} onclose={() => (detailGoal = null)} wide>
    <div class="space-y-4">
      <div class="flex flex-wrap items-center gap-2">
        <span class="chip {meta.chip}">{meta.label}</span>
        {#if due}<span class="chip-neutral"><CalendarDays size={11} /> {due.text}</span>{/if}
        {#each detailGoal.tags ?? [] as t (t)}
          <span class="chip-neutral">#{t}</span>
        {/each}
        <div class="ml-auto flex flex-wrap items-center gap-2">
          <button class="btn-secondary btn-sm" onclick={() => detailGoal && openEdit(detailGoal)}><Pencil size={13} /> Edit</button>
          <button class="btn-danger" onclick={() => (deleteTarget = detailGoal)}><Trash2 size={13} /> Delete</button>
        </div>
      </div>

      <div>
        <div class="mb-1.5 flex items-center justify-between text-[12px]">
          <span class="font-medium text-ink2">
            {#if detailGoal.milestoneTotal > 0}Milestone progress ({detailGoal.milestoneDone}/{detailGoal.milestoneTotal}){:else}Progress{/if}
          </span>
          <span class="font-semibold tabular-nums text-ink">{detailGoal.progress}%</span>
        </div>
        <div class="h-2.5 w-full overflow-hidden rounded-full bg-surface2">
          <div class="h-full rounded-full {progressTone(detailGoal.progress)}" style="width:{Math.max(0, Math.min(100, detailGoal.progress))}%"></div>
        </div>
        {#if detailGoal.milestoneTotal === 0}
          <div class="mt-2.5 flex flex-wrap items-center gap-2">
            <input type="range" min="0" max="100" step="5" class="h-2 min-w-[160px] flex-1 accent-[var(--accent)]" bind:value={progressDraft} aria-label="Manual goal progress" />
            <span class="w-10 text-right text-xs tabular-nums text-muted">{progressDraft}%</span>
            <button class="btn-secondary btn-sm" onclick={() => void applyProgress()} disabled={progressDraft === detailGoal.progress}>Apply</button>
          </div>
        {/if}
      </div>

      {#if detailGoal.descriptionMd}
        <div class="rounded-lg border border-line bg-surface2/30 p-3 text-[13px]">
          <MarkdownView content={detailGoal.descriptionMd} />
        </div>
      {/if}

      <div>
        <div class="mb-2 flex items-center justify-between gap-2">
          <span class="label !mb-0">Milestones</span>
          {#if detailGoal.milestoneTotal > 0}<span class="text-[11px] text-muted">Completing all milestones completes the goal</span>{/if}
        </div>
        {#if (detailGoal.milestones ?? []).length === 0}
          <p class="rounded-lg border border-dashed border-line px-3 py-2.5 text-[12px] text-muted">No milestones yet. Break this goal into small, checkable steps.</p>
        {:else}
          <div class="space-y-1.5">
            {#each detailGoal.milestones ?? [] as m (m.id)}
              <div class="flex items-center gap-2 rounded-lg border border-line bg-surface px-2.5 py-2">
                <button
                  type="button"
                  class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md border transition {m.done ? 'border-ok bg-oksoft text-ok' : 'border-line text-muted hover:border-linestrong hover:text-ink'}"
                  aria-label={m.done ? `Reopen ${m.title}` : `Complete ${m.title}`}
                  aria-pressed={m.done}
                  disabled={milestoneBusy}
                  onclick={() => void toggleMilestone(m)}
                >
                  {#if m.done}<Check size={13} />{:else}<Circle size={13} />{/if}
                </button>
                <div class="min-w-0 flex-1">
                  <div class="truncate text-[13px] {m.done ? 'text-muted line-through' : 'text-ink'}">{m.title}</div>
                  {#if m.dueDate}<div class="text-[11px] text-muted">Due {formatDay(m.dueDate, m.dueDate.slice(0, 4) !== todayISO().slice(0, 4))}</div>{/if}
                </div>
                <button class="icon-btn !h-7 !w-7 shrink-0" aria-label={`Delete milestone ${m.title}`} disabled={milestoneBusy} onclick={() => void removeMilestone(m)}>
                  <Trash2 size={12} />
                </button>
              </div>
            {/each}
          </div>
        {/if}
        <form
          class="mt-2.5 grid gap-2 sm:grid-cols-[minmax(0,1fr)_145px_auto]"
          onsubmit={(e) => {
            e.preventDefault();
            void addMilestone();
          }}
        >
          <input class="input !h-9 text-xs" bind:value={newMilestoneTitle} placeholder="Add a milestone…" aria-label="New milestone title" />
          <input class="input !h-9 text-xs" type="date" bind:value={newMilestoneDate} aria-label="New milestone due date" />
          <button type="submit" class="btn-secondary btn-sm !h-9" disabled={!newMilestoneTitle.trim() || milestoneBusy}>
            <Plus size={13} /> Add
          </button>
        </form>
      </div>
    </div>
    {#snippet footer()}
      <div class="text-[11px] text-muted">Created {formatCreated(detailGoal?.createdAt)}</div>
      <button class="btn-secondary" onclick={() => (detailGoal = null)}>Close</button>
    {/snippet}
  </Modal>
{/if}

{#if formOpen}
  <Modal title={editingId > 0 ? "Edit goal" : "New goal"} subtitle="Describe the outcome, choose a period and break it into milestones later." onclose={saving ? () => {} : () => (formOpen = false)} wide>
    <form class="space-y-3.5" onsubmit={(e) => { e.preventDefault(); void saveForm(); }}>
      <div>
        <label class="label" for="goal-title">Title</label>
        <input id="goal-title" class="input" bind:value={fTitle} maxlength="200" placeholder="For example: Launch Persona 1.0" />
      </div>
      <div>
        <label class="label" for="goal-desc">Description (Markdown, optional)</label>
        <textarea id="goal-desc" class="input min-h-[72px] resize-y leading-relaxed" bind:value={fDescription} placeholder="Why this matters and what done looks like…"></textarea>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="goal-category">Category</label>
          <input id="goal-category" class="input" bind:value={fCategory} maxlength="60" placeholder="Work, Health, Growth…" list="goal-category-list" />
          <datalist id="goal-category-list">
            {#each categoryOptions as c (c)}<option value={c}></option>{/each}
          </datalist>
        </div>
        <div>
          <label class="label" for="goal-period">Period</label>
          <div class="inline-flex w-full items-center gap-1 rounded-[9px] border border-line bg-surface2/60 p-1" role="group" aria-label="Goal period">
            {#each periods as p (p.value)}
              <button
                type="button"
                class="min-h-8 flex-1 rounded-[7px] px-2 text-[11.5px] font-medium transition {fPeriod === p.value ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
                aria-pressed={fPeriod === p.value}
                onclick={() => (fPeriod = p.value)}
              >{p.label}</button>
            {/each}
          </div>
        </div>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="goal-start">Start date</label>
          <input id="goal-start" class="input !h-9 text-xs" type="date" bind:value={fStartDate} />
        </div>
        <div>
          <label class="label" for="goal-target">Target date</label>
          <input id="goal-target" class="input !h-9 text-xs" type="date" bind:value={fTargetDate} />
        </div>
      </div>
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <span class="label">Status</span>
          <select class="input !h-9 text-xs" bind:value={fStatus} aria-label="Goal status">
            <option value="active">Active</option>
            <option value="paused">Paused</option>
            <option value="completed">Completed</option>
            <option value="archived">Archived</option>
          </select>
        </div>
        <div>
          <span class="label">Color</span>
          <div class="flex flex-wrap items-center gap-1.5 pt-1">
            {#each colors as c (c)}
              <button
                type="button"
                class="h-7 w-7 rounded-full border-2 transition {fColor.toLowerCase() === c ? 'scale-110 border-ink' : 'border-transparent hover:border-line'}"
                style="background:{c}"
                aria-label={`Color ${c}`}
                aria-pressed={fColor.toLowerCase() === c}
                onclick={() => (fColor = c)}
              ></button>
            {/each}
          </div>
        </div>
      </div>
      {#if editingHasMilestones}
        <p class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted">This goal has milestones, so progress is calculated from completed milestones. Edit status, dates, category and details here.</p>
      {:else}
        <div>
          <div class="mb-1 label flex items-center justify-between"><span>Progress</span><span class="font-semibold normal-case tracking-normal text-ink">{fProgress}%</span></div>
          <input class="h-2 w-full accent-[var(--accent)]" type="range" min="0" max="100" step="5" bind:value={fProgress} aria-label="Goal progress" />
        </div>
      {/if}
      <div>
        <span class="label">Tags</span>
        <ProjectTagInput bind:tags={fTags} id="goal-tags" placeholder="Add a tag and press Enter…" />
      </div>
      {#if formError}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{formError}</p>{/if}
      <div class="flex items-center justify-end gap-2 border-t border-line pt-3">
        <button type="button" class="btn-secondary" onclick={() => (formOpen = false)} disabled={saving}>Cancel</button>
        <button type="submit" class="btn-accent" disabled={saving}>{saving ? "Saving…" : editingId > 0 ? "Save goal" : "Create goal"}</button>
      </div>
    </form>
  </Modal>
{/if}

{#if deleteTarget}
  <ConfirmDialog
    title="Delete goal?"
    message={`Delete "${deleteTarget.title}" and all of its milestones? This cannot be undone.`}
    confirmLabel="Delete goal"
    busy={deleting}
    onconfirm={confirmDelete}
    onclose={() => (deleteTarget = null)}
  />
{/if}
