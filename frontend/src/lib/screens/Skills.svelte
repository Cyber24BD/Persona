<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import SkillFormModal from "../components/SkillFormModal.svelte";
  import ProgressRing from "../components/ProgressRing.svelte";
  import SkillDetail from "./SkillDetail.svelte";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { Skill } from "../../../bindings/persona/internal/modules/skills/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import { skillIcon, skillTint, skillStatusMeta, skillStatuses, lastLoggedLabel, formatMinutes, targetDateInfo } from "../skills";
  import { todayISO, formatDay } from "../tasks";
  import {
    GraduationCap,
    Plus,
    Pencil,
    Trash2,
    Archive,
    ArchiveRestore,
    RefreshCw,
    Search,
    ArrowUpRight,
    CalendarDays,
    Clock,
    X,
    Target,
  } from "lucide-svelte";

  let skills = $state<Skill[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let statusFilter = $state("active");
  let categoryFilter = $state("all");
  let search = $state("");
  let today = $state(todayISO());

  let showForm = $state(false);
  let editing = $state<Skill | null>(null);
  let deleting = $state<Skill | null>(null);
  let deleteBusy = $state(false);

  const categories = $derived.by(() => {
    const set = new Set<string>();
    for (const s of skills) {
      if (s.category.trim()) set.add(s.category.trim());
    }
    return [...set].sort((a, b) => a.localeCompare(b));
  });

  const filtered = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return skills.filter((s) => {
      const isArchived = !!s.archivedAt || s.status === "archived";
      if (statusFilter === "archived") {
        if (!isArchived) return false;
      } else {
        if (isArchived) return false;
        if (statusFilter !== "active" && s.status !== statusFilter) return false;
      }
      if (categoryFilter !== "all" && s.category.toLowerCase() !== categoryFilter.toLowerCase()) return false;
      if (q) {
        const hay = `${s.name} ${s.category} ${s.descriptionMd} ${(s.tags ?? []).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  const activeCount = $derived(skills.filter((s) => !s.archivedAt && s.status !== "archived").length);
  const archivedCount = $derived(skills.length - activeCount);
  const hasFilters = $derived(statusFilter !== "active" || categoryFilter !== "all" || search.trim() !== "");

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "skills") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    today = todayISO();
    try {
      const list = await SkillsService.ListSkills({ status: "", category: "", search: "", includeArchived: true });
      skills = list ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) skills = [];
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  function clearFilters() {
    statusFilter = "active";
    categoryFilter = "all";
    search = "";
  }

  async function toggleArchived(s: Skill) {
    try {
      const want = !s.archivedAt;
      await SkillsService.SetSkillArchived(s.id, want);
      toasts.success(want ? "Skill archived" : "Skill restored");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const name = deleting.name;
      await SkillsService.DeleteSkill(deleting.id);
      deleting = null;
      toasts.success(`"${name}" deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function archivedDay(rfc: string): string {
    if (!rfc) return "";
    const d = new Date(rfc);
    if (isNaN(d.getTime())) return "";
    return formatDay(d.toISOString().slice(0, 10), true);
  }

  function cardKey(e: KeyboardEvent, id: number) {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      app.openSkill(id);
    }
  }
</script>

{#if app.skillId != null}
  {#key app.skillId}
    <SkillDetail skillId={app.skillId} onBack={() => app.closeSkill()} />
  {/key}
{:else}
  <PageHeader eyebrow="Grow" title="Skills" subtitle="What you are learning, with proof of progress.">
    {#snippet actions()}
      <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
        <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
      </button>
      <button class="btn-accent" onclick={() => (showForm = true)}>
        <Plus size={15} /> New skill
      </button>
    {/snippet}
  </PageHeader>

  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] max-w-xs flex-1">
      <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-9 !pl-8 !text-[12.5px]"
        bind:value={search}
        placeholder="Search skills, tags…"
        aria-label="Search skills"
      />
      {#if search}
        <button
          class="absolute right-0.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded text-muted hover:text-ink"
          aria-label="Clear search"
          onclick={() => (search = "")}
        >
          <X size={12} />
        </button>
      {/if}
    </div>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={statusFilter} aria-label="Filter by status">
      <option value="active">All active</option>
      {#each skillStatuses.filter((s) => s.value !== "archived") as s (s.value)}
        <option value={s.value}>{s.label}</option>
      {/each}
      <option value="archived">Archived</option>
    </select>
    <select class="input !h-9 !w-auto !py-0 !text-[12.5px]" bind:value={categoryFilter} aria-label="Filter by category">
      <option value="all">All categories</option>
      {#each categories as c (c)}
        <option value={c}>{c}</option>
      {/each}
    </select>
    {#if hasFilters}
      <button class="btn-ghost !h-8 !px-2 !text-[11.5px]" onclick={clearFilters}>Clear filters</button>
    {/if}
    <span class="ml-auto text-[11.5px] text-muted">
      {activeCount} active{archivedCount > 0 ? ` · ${archivedCount} archived` : ""}
    </span>
  </div>

  {#if loading && skills.length === 0}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each Array(3) as _, i (i)}
        <div class="card h-[210px] animate-pulse bg-surface2/40"></div>
      {/each}
    </div>
  {:else if error && skills.length === 0}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <p class="text-[13px] text-ink">Could not load skills: {error}</p>
      <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
    </section>
  {:else if skills.length === 0}
    <section class="card">
      <EmptyState
        icon={GraduationCap}
        title="No skills yet"
        hint="Add what you are learning, log practice time and progress, and keep goals, resources and certificates in one place."
        tone={toneTiles.violet}
      >
        {#snippet action()}
          <button class="btn-accent" onclick={() => (showForm = true)}>
            <Plus size={15} /> New skill
          </button>
        {/snippet}
      </EmptyState>
    </section>
  {:else if filtered.length === 0}
    <section class="card p-6 text-center">
      <p class="text-[13px] text-muted">No skills match these filters.</p>
      <button class="btn-secondary btn-sm mt-3" onclick={clearFilters}>Clear filters</button>
    </section>
  {:else}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each filtered as s (s.id)}
        {@const SIcon = skillIcon(s.icon)}
        {@const status = skillStatusMeta(s.status)}
        {@const isArchived = !!s.archivedAt || s.status === "archived"}
        {@const target = targetDateInfo(s.targetDate, s.progress)}
        <div
          class="card group flex cursor-pointer flex-col p-4 transition hover:border-linestrong {isArchived ? 'opacity-80 hover:opacity-100' : ''}"
          role="button"
          tabindex="0"
          aria-label={`Open skill ${s.name}`}
          onclick={() => app.openSkill(s.id)}
          onkeydown={(e) => cardKey(e, s.id)}
        >
          <div class="flex items-start gap-3">
            <span
              class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl {isArchived ? 'grayscale' : ''}"
              style="background:{skillTint(s.color)};color:{s.color}"
            >
              <SIcon size={19} />
            </span>
            <div class="min-w-0 flex-1">
              <h3 class="truncate text-[14px] font-semibold tracking-[-0.01em]">{s.name}</h3>
              <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                <span class={isArchived ? "chip-neutral" : status.chip}>{isArchived ? "Archived" : status.label}</span>
                <span class="chip-violet">{s.category}</span>
                {#if s.level > 0}<span class="chip-neutral num">Lv {s.level}</span>{/if}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
              <button
                class="btn-ghost !h-8 !w-8 !px-0"
                title="Edit skill"
                aria-label={`Edit ${s.name}`}
                onclick={(e) => {
                  e.stopPropagation();
                  editing = s;
                }}
              >
                <Pencil size={13} />
              </button>
              <button
                class="btn-ghost !h-8 !w-8 !px-0"
                title={isArchived ? "Restore skill" : "Archive skill"}
                aria-label={isArchived ? `Restore ${s.name}` : `Archive ${s.name}`}
                onclick={(e) => {
                  e.stopPropagation();
                  void toggleArchived(s);
                }}
              >
                {#if isArchived}<ArchiveRestore size={13} />{:else}<Archive size={13} />{/if}
              </button>
              <button
                class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad"
                title="Delete skill"
                aria-label={`Delete ${s.name}`}
                onclick={(e) => {
                  e.stopPropagation();
                  deleting = s;
                }}
              >
                <Trash2 size={13} />
              </button>
            </div>
          </div>

          <div class="mt-4 flex items-center gap-4">
            <ProgressRing value={s.progress} size={62} stroke={6} color={isArchived ? "var(--muted)" : s.color} />
            <div class="min-w-0 flex-1 space-y-1.5 text-[11.5px]">
              <div class="flex items-center gap-1.5 text-ink2">
                <Clock size={12} class="shrink-0 text-muted" />
                <span class="truncate">{lastLoggedLabel(s)}</span>
              </div>
              <div class="flex items-center gap-1.5 text-muted">
                <Target size={12} class="shrink-0" />
                <span class="num">{s.goalDoneCount}/{s.goalCount}</span>
                <span>goals</span>
                {#if s.totalMinutes > 0}
                  <span class="text-muted/60">·</span>
                  <span class="num">{formatMinutes(s.totalMinutes)}</span>
                {/if}
              </div>
              {#if s.targetDate}
                <div class="flex items-center gap-1.5">
                  <CalendarDays size={12} class="shrink-0 text-muted" />
                  <span
                    class="truncate {target.tone === 'bad' ? 'text-bad' : target.tone === 'warn' ? 'text-warn' : 'text-muted'}"
                    title={target.hint}
                  >
                    {target.label}{target.hint ? ` · ${target.hint}` : ""}
                  </span>
                </div>
              {/if}
            </div>
          </div>

          {#if (s.tags ?? []).length > 0}
            <div class="mt-3 flex flex-wrap gap-1">
              {#each (s.tags ?? []).slice(0, 4) as t (t)}
                <span class="rounded bg-surface2 px-1.5 py-0.5 text-[10px] text-muted">#{t}</span>
              {/each}
            </div>
          {/if}

          <div class="mt-3 flex items-center justify-between gap-3 border-t border-line pt-3 text-[11px] text-muted">
            {#if isArchived}
              <span>{s.archivedAt ? `Archived ${archivedDay(s.archivedAt)}` : "Archived"}</span>
            {:else if s.startDate}
              <span>Started {formatDay(s.startDate, s.startDate.slice(0, 4) !== today.slice(0, 4))}</span>
            {:else}
              <span>{s.logCount === 0 ? "No practice logged yet" : `${s.logCount} ${s.logCount === 1 ? "log" : "logs"}`}</span>
            {/if}
            <span class="inline-flex items-center gap-1 font-medium text-muted transition group-hover:text-accent">
              Open <ArrowUpRight size={12} />
            </span>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if showForm}
    <SkillFormModal onclose={() => (showForm = false)} onsaved={() => void load(true)} />
  {/if}
  {#if editing}
    <SkillFormModal skill={editing} onclose={() => (editing = null)} onsaved={() => void load(true)} />
  {/if}
  {#if deleting}
    <ConfirmDialog
      title="Delete skill"
      message={`Delete "${deleting.name}" with all of its progress logs, goals, resources, certificates and attached files? This cannot be undone.`}
      confirmLabel="Delete skill"
      busy={deleteBusy}
      onclose={() => (deleting = null)}
      onconfirm={confirmDelete}
    />
  {/if}
{/if}
