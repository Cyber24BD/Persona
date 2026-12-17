<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProjectFormModal from "../components/ProjectFormModal.svelte";
  import ProjectDetail from "./ProjectDetail.svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Project } from "../../../bindings/persona/internal/modules/projects/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import { projectIcon, projectStatusMeta } from "../projectStyle";
  import { todayISO, formatDay } from "../tasks";
  import { FolderKanban, Plus, Search, Pin, Pencil, Trash2, Archive, ArchiveRestore, Calendar, ListChecks, RefreshCw } from "lucide-svelte";

  let status = $state("");
  let search = $state("");
  let projects = $state<Project[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let showForm = $state(false);
  let editing = $state<Project | null>(null);
  let deleting = $state<Project | null>(null);
  let deleteBusy = $state(false);
  let searchTimer: ReturnType<typeof setTimeout> | undefined;

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      projects = (await ProjectsService.ListProjects({ status, search: search.trim() })) ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) projects = [];
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "projects" || e.module === "todos") void load(true);
    });
    return () => {
      off();
      clearTimeout(searchTimer);
    };
  });

  function onSearchInput() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void load(true), 250);
  }

  async function togglePin(p: Project) {
    try {
      await ProjectsService.UpdateProject({
        id: p.id,
        name: p.name,
        descriptionMd: p.descriptionMd,
        color: p.color,
        icon: p.icon,
        status: p.status,
        startDate: p.startDate,
        dueDate: p.dueDate,
        clientId: p.clientId,
        pinned: !p.pinned,
      });
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function setArchived(p: Project, archive: boolean) {
    try {
      await ProjectsService.SetProjectStatus(p.id, archive ? "archived" : "active");
      toasts.success(archive ? "Project archived" : "Project restored");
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
      await ProjectsService.DeleteProject(deleting.id);
      deleting = null;
      toasts.success(`"${name}" deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  const hasFilter = $derived(status !== "" || search.trim() !== "");
</script>

{#if app.projectId != null}
  {#key app.projectId}
    <ProjectDetail projectId={app.projectId} />
  {/key}
{:else}
  <PageHeader eyebrow="Plan" title="Projects & Kanban" subtitle="Boards, cards and progress for your work.">
    {#snippet actions()}
      <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
        <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
      </button>
      <button class="btn-accent" onclick={() => (showForm = true)}>
        <Plus size={15} /> New project
      </button>
    {/snippet}
  </PageHeader>

  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] flex-1 sm:max-w-[300px]">
      <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !py-1.5 !pl-8 !text-[13px]"
        placeholder="Search projects…"
        value={search}
        oninput={(e) => {
          search = (e.currentTarget as HTMLInputElement).value;
          onSearchInput();
        }}
        aria-label="Search projects"
      />
    </div>
    <select
      class="input !w-auto !py-1.5 !text-[13px]"
      value={status}
      aria-label="Filter by status"
      onchange={(e) => {
        status = (e.currentTarget as HTMLSelectElement).value;
        void load(true);
      }}
    >
      <option value="">Active &amp; open</option>
      <option value="active">Active</option>
      <option value="paused">Paused</option>
      <option value="completed">Completed</option>
      <option value="archived">Archived</option>
      <option value="all">All</option>
    </select>
  </div>

  {#if loading && projects.length === 0}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each Array(3) as _, i (i)}
        <div class="card h-[190px] animate-pulse bg-surface2/40"></div>
      {/each}
    </div>
  {:else if error && projects.length === 0}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <p class="text-[13px] text-ink">Could not load projects: {error}</p>
      <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
    </section>
  {:else if projects.length === 0}
    <section class="card">
      {#if hasFilter}
        <EmptyState icon={FolderKanban} title="No projects match" hint="Try a different search or status filter." tone={toneTiles.accent}>
          {#snippet action()}
            <button class="btn-secondary btn-sm" onclick={() => { status = ""; search = ""; void load(true); }}>Clear filters</button>
          {/snippet}
        </EmptyState>
      {:else}
        <EmptyState
          icon={FolderKanban}
          title="No projects yet"
          hint="Create a project to get a kanban board with columns, cards, due dates and progress."
          tone={toneTiles.accent}
        >
          {#snippet action()}
            <button class="btn-accent" onclick={() => (showForm = true)}>
              <Plus size={15} /> New project
            </button>
          {/snippet}
        </EmptyState>
      {/if}
    </section>
  {:else}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each projects as p (p.id)}
        {@const PIcon = projectIcon(p.icon)}
        {@const meta = projectStatusMeta(p.status)}
        {@const dueYear = p.dueDate && p.dueDate.slice(0, 4) !== todayISO().slice(0, 4)}
        <div
          class="card group relative flex cursor-pointer flex-col p-4 transition hover:border-linestrong focus:outline-none focus-visible:ring-2 focus-visible:ring-accent/50"
          role="button"
          tabindex="0"
          aria-label={`Open project ${p.name}`}
          onclick={() => app.openProject(p.id)}
          onkeydown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              app.openProject(p.id);
            }
          }}
        >
          <div class="flex items-start gap-3">
            <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg" style="background:{`${p.color}22`};color:{p.color}">
              <PIcon size={18} />
            </span>
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <h3 class="truncate text-[14px] font-semibold tracking-[-0.01em]">{p.name}</h3>
                {#if p.pinned}<Pin size={12} class="shrink-0 text-accent" />{/if}
              </div>
              <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                <span class={meta.chip}>{meta.label}</span>
                {#if p.dueDate}
                  <span class="chip-neutral"><Calendar size={11} /> {formatDay(p.dueDate, Boolean(dueYear))}</span>
                {/if}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-0.5 opacity-0 transition focus-within:opacity-100 group-hover:opacity-100">
              <button class="btn-ghost !h-7 !w-7 !px-0" title={p.pinned ? "Unpin" : "Pin"} aria-label={p.pinned ? "Unpin project" : "Pin project"} onclick={(e) => { e.stopPropagation(); void togglePin(p); }}>
                <Pin size={13} class={p.pinned ? "text-accent" : ""} />
              </button>
              <button class="btn-ghost !h-7 !w-7 !px-0" title="Edit project" aria-label="Edit project" onclick={(e) => { e.stopPropagation(); editing = p; }}>
                <Pencil size={13} />
              </button>
              {#if p.status === "archived"}
                <button class="btn-ghost !h-7 !w-7 !px-0" title="Restore project" aria-label="Restore project" onclick={(e) => { e.stopPropagation(); void setArchived(p, false); }}>
                  <ArchiveRestore size={13} />
                </button>
              {:else}
                <button class="btn-ghost !h-7 !w-7 !px-0" title="Archive project" aria-label="Archive project" onclick={(e) => { e.stopPropagation(); void setArchived(p, true); }}>
                  <Archive size={13} />
                </button>
              {/if}
              <button class="btn-ghost !h-7 !w-7 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete project" aria-label="Delete project" onclick={(e) => { e.stopPropagation(); deleting = p; }}>
                <Trash2 size={13} />
              </button>
            </div>
          </div>

          {#if p.descriptionMd}
            <p class="mt-3 line-clamp-2 text-[12px] leading-relaxed text-muted">{p.descriptionMd}</p>
          {/if}

          <div class="mt-auto pt-4">
            <div class="flex items-center justify-between text-[11px] text-muted">
              <span>Progress</span>
              <span class="num font-semibold text-ink2">{p.progress}%</span>
            </div>
            <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
              <div class="h-full rounded-full transition-all" style="width:{p.progress}%;background:{p.color}"></div>
            </div>
            <div class="mt-2.5 flex items-center gap-3 text-[11px] text-muted">
              <span class="inline-flex items-center gap-1"><ListChecks size={12} /> {p.taskCount} tasks</span>
              <span>{p.doneCount} done</span>
              {#if p.openCount > 0}<span>{p.openCount} open</span>{/if}
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if showForm}
    <ProjectFormModal onclose={() => (showForm = false)} onsaved={() => void load(true)} />
  {/if}
  {#if editing}
    <ProjectFormModal project={editing} onclose={() => (editing = null)} onsaved={() => void load(true)} />
  {/if}
  {#if deleting}
    <ConfirmDialog
      title="Delete project"
      message={`Delete "${deleting.name}" and its ${deleting.taskCount} tasks? This cannot be undone.`}
      confirmLabel="Delete project"
      busy={deleteBusy}
      onclose={() => (deleting = null)}
      onconfirm={confirmDelete}
    />
  {/if}
{/if}
