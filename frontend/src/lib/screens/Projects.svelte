<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProjectFormModal from "../components/ProjectFormModal.svelte";
  import ProjectDetail from "./ProjectDetail.svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Project, TagCount } from "../../../bindings/persona/internal/modules/projects/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import { projectIcon, projectStatusMeta, plainPreview } from "../projectStyle";
  import { todayISO, formatDay } from "../tasks";
  import {
    FolderKanban,
    Plus,
    Search,
    Pin,
    Pencil,
    Trash2,
    Archive,
    ArchiveRestore,
    Calendar,
    ListChecks,
    RefreshCw,
    Tag,
    Tags,
    X,
    Layers,
    Users,
    Briefcase,
    MessageSquare,
    Sparkles,
  } from "lucide-svelte";

  let status = $state("");
  let category = $state("");
  let search = $state("");
  let tagFilter = $state(app.projectListTag ?? "");
  let projects = $state<Project[]>([]);
  let categories = $state<string[]>([]);
  let allTags = $state<TagCount[]>([]);
  let relatedTags = $state<TagCount[]>([]);
  let tagSearch = $state("");
  let tagMenuOpen = $state(false);
  let tagMenuEl = $state<HTMLDivElement | undefined>();
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let showForm = $state(false);
  let editing = $state<Project | null>(null);
  let deleting = $state<Project | null>(null);
  let deleteBusy = $state(false);
  let searchTimer: ReturnType<typeof setTimeout> | undefined;

  const tagSuggestions = $derived.by(() => {
    const q = tagSearch.trim().replace(/^#/, "").toLowerCase();
    return allTags.filter((t) => !q || t.name.toLowerCase().includes(q)).slice(0, 10);
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      projects =
        (await ProjectsService.ListProjects({
          status,
          category,
          tag: tagFilter.replace(/^#/, ""),
          search: search.trim(),
        })) ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) projects = [];
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  async function loadMeta() {
    try {
      const [cats, tags] = await Promise.all([
        ProjectsService.ListProjectCategories(),
        ProjectsService.ListProjectTags(""),
      ]);
      categories = cats ?? [];
      allTags = tags ?? [];
    } catch {
      // keep previous metadata
    }
    await loadRelated();
  }

  async function loadRelated() {
    if (!tagFilter) {
      relatedTags = [];
      return;
    }
    try {
      relatedTags = (await ProjectsService.RelatedProjectTags(tagFilter)) ?? [];
    } catch {
      relatedTags = [];
    }
  }

  onMount(() => {
    if (app.projectListTag) {
      tagFilter = app.projectListTag;
      app.projectListTag = null;
    }
    void load();
    void loadMeta();
    const off = onChanged((e) => {
      if (e.module === "projects" || e.module === "todos") {
        void load(true);
        if (e.module === "projects") void loadMeta();
      }
    });
    return () => {
      off();
      clearTimeout(searchTimer);
    };
  });

  // Related-tag links from a project can open this list with a tag filter while
  // the screen component is already mounted.
  $effect(() => {
    if (app.projectId == null && app.projectListTag) {
      const next = app.projectListTag;
      app.projectListTag = null;
      tagFilter = next;
      tagSearch = "";
      tagMenuOpen = false;
      void load(true);
      void loadRelated();
    }
  });

  function onSearchInput() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void load(true), 250);
  }

  function onWindowDown(e: MouseEvent) {
    if (!tagMenuOpen) return;
    const target = e.target as Node | null;
    if (tagMenuEl && target && !tagMenuEl.contains(target)) tagMenuOpen = false;
  }

  function applyTagFilter(raw: string) {
    tagFilter = raw.trim().replace(/^#/, "");
    tagSearch = "";
    tagMenuOpen = false;
    void load(true);
    void loadRelated();
  }

  function clearFilters() {
    status = "";
    category = "";
    tagFilter = "";
    search = "";
    tagSearch = "";
    relatedTags = [];
    void load(true);
  }

  function onTagSearchKeydown(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      const pick = tagSuggestions[0];
      if (pick) applyTagFilter(pick.name);
      else if (tagSearch.trim()) applyTagFilter(tagSearch.trim());
    } else if (e.key === "Escape") {
      tagMenuOpen = false;
    }
  }

  async function togglePin(p: Project) {
    try {
      await ProjectsService.UpdateProject({
        id: p.id,
        name: p.name,
        descriptionMd: p.descriptionMd,
        category: p.category,
        tags: [...(p.tags ?? [])],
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
      await loadMeta();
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
      await loadMeta();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  const hasFilter = $derived(status !== "" || category !== "" || tagFilter !== "" || search.trim() !== "");
</script>

<svelte:window onmousedown={onWindowDown} />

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
        class="input !h-9 !py-1.5 !pl-8 !text-[13px]"
        placeholder="Search projects, tags or categories…"
        value={search}
        oninput={(e) => {
          search = (e.currentTarget as HTMLInputElement).value;
          onSearchInput();
        }}
        aria-label="Search projects"
      />
    </div>
    <select
      class="input !h-9 !w-auto !py-1.5 !text-[13px]"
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
    <select
      class="input !h-9 !w-auto !py-1.5 !text-[13px]"
      value={category}
      aria-label="Filter by category"
      onchange={(e) => {
        category = (e.currentTarget as HTMLSelectElement).value;
        void load(true);
      }}
    >
      <option value="">All categories</option>
      {#each categories as cat (cat)}
        <option value={cat}>{cat}</option>
      {/each}
    </select>
    <div class="relative" bind:this={tagMenuEl}>
      <Tag size={13} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-9 !w-[176px] !py-1.5 !pl-8 !text-[13px]"
        placeholder="Filter by tag…"
        value={tagSearch}
        autocomplete="off"
        aria-label="Filter by tag"
        onfocus={() => (tagMenuOpen = true)}
        oninput={(e) => {
          tagSearch = (e.currentTarget as HTMLInputElement).value;
          tagMenuOpen = true;
        }}
        onkeydown={onTagSearchKeydown}
      />
      {#if tagMenuOpen}
        <div class="absolute right-0 top-full z-30 mt-1 w-[220px] max-h-[260px] overflow-y-auto rounded-[8px] border border-line bg-surface p-1 shadow-pop">
          {#if tagSuggestions.length === 0}
            <p class="px-2 py-2 text-[12px] text-muted">No matching tags yet.</p>
          {:else}
            <div class="px-2 pb-1 pt-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Project tags</div>
            {#each tagSuggestions as t (t.name)}
              <button
                type="button"
                class="flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-[12px] transition hover:bg-surface2 {t.name.toLowerCase() === tagFilter.toLowerCase() ? 'bg-accentsoft text-accent' : 'text-ink2 hover:text-ink'}"
                onclick={() => applyTagFilter(t.name)}
              >
                <span class="truncate">#{t.name}</span>
                <span class="num shrink-0 text-[11px] text-muted">{t.count}</span>
              </button>
            {/each}
          {/if}
        </div>
      {/if}
    </div>
    {#if tagFilter}
      <button
        class="chip-accent !py-1.5 !px-2 transition hover:bg-accent/15"
        title="Clear tag filter"
        onclick={() => applyTagFilter("")}
      >
        <Tags size={11} /> #{tagFilter} <X size={11} />
      </button>
    {/if}
  </div>

  {#if tagFilter && relatedTags.length > 0}
    <div class="-mt-2 mb-5 flex flex-wrap items-center gap-1.5">
      <span class="inline-flex items-center gap-1 pr-1 text-[11px] font-medium text-muted">
        <Sparkles size={12} /> Related tags
      </span>
      {#each relatedTags as r (r.name)}
        <button
          class="chip-neutral min-h-8 transition hover:bg-accentsoft hover:text-accent"
          title={`Filter by #${r.name}`}
          onclick={() => applyTagFilter(r.name)}
        >
          #{r.name} <span class="num opacity-60">{r.count}</span>
        </button>
      {/each}
    </div>
  {/if}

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
        <EmptyState icon={FolderKanban} title="No projects match" hint="Try a different search, tag or category filter." tone={toneTiles.accent}>
          {#snippet action()}
            <button class="btn-secondary btn-sm" onclick={clearFilters}>Clear filters</button>
          {/snippet}
        </EmptyState>
      {:else}
        <EmptyState
          icon={FolderKanban}
          title="No projects yet"
          hint="Create a project to get a kanban board with columns, cards, tags, client details, updates and progress."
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
        {@const desc = plainPreview(p.descriptionMd)}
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
          <div class="flex flex-wrap items-start gap-3">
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
                {#if p.category}
                  <button
                    class="chip-neutral min-h-8 max-w-[132px] transition hover:bg-accentsoft hover:text-accent"
                    title={`Filter by ${p.category}`}
                    onclick={(e) => {
                      e.stopPropagation();
                      category = p.category;
                      void load(true);
                    }}
                  >
                    <Layers size={11} class="shrink-0" /> <span class="truncate">{p.category}</span>
                  </button>
                {/if}
                {#if p.dueDate}
                  <span class="chip-neutral"><Calendar size={11} /> {formatDay(p.dueDate, Boolean(dueYear))}</span>
                {/if}
              </div>
            </div>
            <div class="order-last flex w-full shrink-0 items-center justify-end gap-1 border-t border-line/60 pt-1.5 opacity-100 transition focus-within:opacity-100 min-[900px]:order-none min-[900px]:w-auto min-[900px]:justify-start min-[900px]:border-0 min-[900px]:pt-0 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100">
              <button class="btn-ghost !h-9 !w-9 !px-0" title={p.pinned ? "Unpin" : "Pin"} aria-label={p.pinned ? "Unpin project" : "Pin project"} onclick={(e) => { e.stopPropagation(); void togglePin(p); }}>
                <Pin size={14} class={p.pinned ? "text-accent" : ""} />
              </button>
              <button class="btn-ghost !h-9 !w-9 !px-0" title="Edit project" aria-label="Edit project" onclick={(e) => { e.stopPropagation(); editing = p; }}>
                <Pencil size={14} />
              </button>
              {#if p.status === "archived"}
                <button class="btn-ghost !h-9 !w-9 !px-0" title="Restore project" aria-label="Restore project" onclick={(e) => { e.stopPropagation(); void setArchived(p, false); }}>
                  <ArchiveRestore size={14} />
                </button>
              {:else}
                <button class="btn-ghost !h-9 !w-9 !px-0" title="Archive project" aria-label="Archive project" onclick={(e) => { e.stopPropagation(); void setArchived(p, true); }}>
                  <Archive size={14} />
                </button>
              {/if}
              <button class="btn-ghost !h-9 !w-9 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete project" aria-label="Delete project" onclick={(e) => { e.stopPropagation(); deleting = p; }}>
                <Trash2 size={14} />
              </button>
            </div>
          </div>

          {#if desc}
            <p class="mt-3 line-clamp-2 text-[12px] leading-relaxed text-muted">{desc}</p>
          {/if}

          {#if p.tags && p.tags.length > 0}
            <div class="mt-2.5 flex flex-wrap items-center gap-1">
              {#each p.tags.slice(0, 4) as tag (tag)}
                <button
                  class="inline-flex min-h-8 items-center gap-0.5 rounded-md bg-surface2 px-1.5 py-0.5 text-[11px] font-medium leading-4 text-muted transition hover:bg-accentsoft hover:text-accent"
                  title={`Filter by #${tag}`}
                  onclick={(e) => {
                    e.stopPropagation();
                    applyTagFilter(tag);
                  }}
                >
                  #{tag}
                </button>
              {/each}
              {#if p.tags.length > 4}
                <span class="inline-flex items-center rounded-md bg-surface2 px-1.5 py-0.5 text-[11px] leading-4 text-muted">+{p.tags.length - 4}</span>
              {/if}
            </div>
          {/if}

          <div class="mt-auto pt-4">
            <div class="flex items-center justify-between text-[11px] text-muted">
              <span>Progress</span>
              <span class="num font-semibold text-ink2">{p.progress}%</span>
            </div>
            <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-surface2">
              <div class="h-full rounded-full transition-all" style="width:{p.progress}%;background:{p.color}"></div>
            </div>
            <div class="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted">
              <span class="inline-flex items-center gap-1"><ListChecks size={12} /> {p.taskCount} tasks</span>
              <span>{p.doneCount} done</span>
              {#if p.openCount > 0}<span>{p.openCount} open</span>{/if}
            </div>
            {#if p.clientName || p.collaboratorCount > 0 || p.updateCount > 0}
              <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line/70 pt-2 text-[11px] text-muted">
                {#if p.clientName}
                  <span class="inline-flex min-w-0 items-center gap-1"><Briefcase size={12} class="shrink-0" /> <span class="truncate">{p.clientName}</span></span>
                {/if}
                {#if p.collaboratorCount > 0}
                  <span class="inline-flex items-center gap-1" title={`${p.collaboratorCount} collaborator${p.collaboratorCount === 1 ? "" : "s"}`}><Users size={12} /> {p.collaboratorCount}</span>
                {/if}
                {#if p.updateCount > 0}
                  <span class="inline-flex items-center gap-1" title={`${p.updateCount} update${p.updateCount === 1 ? "" : "s"}`}><MessageSquare size={12} /> {p.updateCount}</span>
                {/if}
              </div>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}

  {#if showForm}
    <ProjectFormModal onclose={() => (showForm = false)} onsaved={() => { void load(true); void loadMeta(); }} />
  {/if}
  {#if editing}
    <ProjectFormModal project={editing} onclose={() => (editing = null)} onsaved={() => { void load(true); void loadMeta(); }} />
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
