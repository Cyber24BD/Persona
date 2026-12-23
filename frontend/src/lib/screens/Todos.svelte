<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import TaskModal from "../components/TaskModal.svelte";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Task, TaskFilter, TaskInput } from "../../../bindings/persona/internal/modules/todos/models";
  import type { Project } from "../../../bindings/persona/internal/modules/projects/models";
  import { toneTiles } from "../nav";
  import { onChanged } from "../api/events";
  import { focus } from "../stores/focus.svelte";
  import { emptySessionInput } from "../focus";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    todayISO,
    addDays,
    dayDiff,
    dueInfo,
    dueChipClass,
    priorityMeta,
    priorities,
    emptyTaskInput,
    taskToInput,
    repeatLabel,
    formatTimestamp,
  } from "../tasks";
  import { ListChecks, Plus, Search, Check, Calendar, Repeat, Pencil, Trash2, RefreshCw, Timer, Loader2 } from "lucide-svelte";

  type TabId = "today" | "upcoming" | "inbox" | "all" | "completed";

  const tabs: { id: TabId; label: string }[] = [
    { id: "today", label: "Today" },
    { id: "upcoming", label: "Upcoming" },
    { id: "inbox", label: "Inbox" },
    { id: "all", label: "All" },
    { id: "completed", label: "Completed" },
  ];

  interface Group {
    key: string;
    label: string;
    color?: string;
    tasks: Task[];
  }

  let tab = $state<TabId>("today");
  let projectId = $state(0);
  let priority = $state(0);
  let tag = $state("");
  let search = $state("");
  let tasks = $state<Task[]>([]);
  let projects = $state<Project[]>([]);
  let tags = $state<string[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");

  let quickTitle = $state("");
  let quickBusy = $state(false);
  let focusBusyId = $state<number | null>(null);

  let modal = $state<{ taskId: number | null; defaults: Partial<TaskInput> } | null>(null);
  let deleting = $state<Task | null>(null);
  let deleteBusy = $state(false);
  let confirmClear = $state(false);
  let clearBusy = $state(false);

  let editingId = $state<number | null>(null);
  let editTitle = $state("");

  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  let clickTimer: ReturnType<typeof setTimeout> | undefined;

  const hasFilters = $derived(projectId !== 0 || priority !== 0 || tag !== "" || search.trim() !== "");
  const quickPlaceholder = $derived(
    tab === "today" ? "Add a todo for today… (Enter)" : tab === "upcoming" ? "Add a todo for tomorrow… (Enter)" : "Add a todo… (Enter)",
  );

  const groups = $derived.by<Group[]>(() => {
    const today = todayISO();
    if (tab === "today") {
      const overdue = tasks.filter((x) => x.dueDate && dayDiff(x.dueDate, today) < 0);
      const dueToday = tasks.filter((x) => x.dueDate === today);
      const out: Group[] = [];
      if (overdue.length > 0) out.push({ key: "overdue", label: "Overdue", tasks: overdue });
      if (dueToday.length > 0) out.push({ key: "today", label: "Today", tasks: dueToday });
      return out;
    }
    if (tab === "upcoming") {
      const tomorrow = addDays(today, 1);
      const tm = tasks.filter((x) => x.dueDate === tomorrow);
      const later = tasks.filter((x) => x.dueDate !== tomorrow);
      const out: Group[] = [];
      if (tm.length > 0) out.push({ key: "tomorrow", label: "Tomorrow", tasks: tm });
      if (later.length > 0) out.push({ key: "week", label: "Next 7 days", tasks: later });
      return out;
    }
    if (tab === "all") {
      const out: Group[] = [];
      const seen = new Set<number>();
      for (const p of projects) {
        const list = tasks.filter((x) => x.projectId === p.id);
        if (list.length > 0) {
          out.push({ key: `p-${p.id}`, label: p.name, color: p.color, tasks: list });
          seen.add(p.id);
        }
      }
      const rest = tasks.filter((x) => !seen.has(x.projectId));
      if (rest.length > 0) out.push({ key: "none", label: "No project", tasks: rest });
      return out;
    }
    if (tasks.length === 0) return [];
    return [{ key: tab, label: "", tasks }];
  });

  const emptyTitle = $derived(
    hasFilters
      ? "No todos match"
      : tab === "today"
        ? "Nothing due today"
        : tab === "upcoming"
          ? "Nothing in the next 7 days"
          : tab === "inbox"
            ? "Inbox is empty"
            : tab === "completed"
              ? "No completed tasks yet"
              : "No open todos",
  );
  const emptyHint = $derived(
    hasFilters
      ? "Try different filters or clear them."
      : tab === "today"
        ? "Tasks due today and overdue items show here. Add one above."
        : tab === "upcoming"
          ? "Tasks due in the next 7 days show here."
          : tab === "inbox"
            ? "Undated todos without a project show here."
            : tab === "completed"
              ? "Tick a todo to complete it. Completed tasks are listed here."
              : "Add a todo above. You can link it to a project and give it a due date.",
  );

  onMount(() => {
    void load();
    void loadLists();
    const offFocus = focus.attach();
    const off = onChanged((e) => {
      if (e.module === "todos" || e.module === "projects") {
        void load(true);
        void loadLists();
      }
    });
    return () => {
      off();
      offFocus();
      clearTimeout(searchTimer);
      clearTimeout(clickTimer);
    };
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    const filter: TaskFilter = {
      view: tab,
      projectId: Number(projectId) || 0,
      boardId: 0,
      columnId: 0,
      tag,
      priority: Number(priority) || 0,
      search: search.trim(),
      today: todayISO(),
    };
    try {
      tasks = (await TodosService.ListTasks(filter)) ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) tasks = [];
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  async function loadLists() {
    try {
      projects = (await ProjectsService.ListProjects({ status: "all", search: "", category: "", tag: "" })) ?? [];
    } catch {
      // keep the previous list
    }
    try {
      tags = (await TodosService.ListTags()) ?? [];
    } catch {
      // keep the previous list
    }
    if (tag && !tags.includes(tag)) tag = "";
  }

  function selectTab(id: TabId) {
    if (tab === id) return;
    tab = id;
    editingId = null;
    void load();
  }

  function debounceSearch() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void load(true), 250);
  }

  function clearFilters() {
    projectId = 0;
    priority = 0;
    tag = "";
    search = "";
    void load(true);
  }

  async function quickAdd() {
    const title = quickTitle.trim();
    if (!title || quickBusy) return;
    quickBusy = true;
    let dueDate = "";
    if (tab === "today") dueDate = todayISO();
    else if (tab === "upcoming") dueDate = addDays(todayISO(), 1);
    const input = emptyTaskInput({
      title,
      dueDate,
      projectId: Number(projectId) > 0 ? Number(projectId) : 0,
      priority: Number(priority) > 0 ? Number(priority) : 0,
    });
    try {
      await TodosService.CreateTask(input);
      quickTitle = "";
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      quickBusy = false;
    }
  }

  function openTask(id: number) {
    modal = { taskId: id, defaults: {} };
  }

  function openCreate() {
    let dueDate = "";
    if (tab === "today") dueDate = todayISO();
    else if (tab === "upcoming") dueDate = addDays(todayISO(), 1);
    modal = {
      taskId: null,
      defaults: { dueDate, projectId: Number(projectId) > 0 ? Number(projectId) : 0, priority: Number(priority) > 0 ? Number(priority) : 0 },
    };
  }

  async function startFocusTask(t: Task) {
    if (focusBusyId != null) return;
    focusBusyId = t.id;
    try {
      const sess = await focus.start(
        emptySessionInput({
          label: t.title.slice(0, 200),
          taskId: t.id,
          projectId: t.projectId > 0 ? t.projectId : 0,
          // 0 applies the saved default focus length and break length.
          plannedMin: 0,
          breakMin: 0,
        }),
      );
      toasts.success(`Focus started — ${sess.plannedMin} min for "${t.title}"`);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      focusBusyId = null;
    }
  }

  async function toggleComplete(t: Task) {
    try {
      if (t.status === "done") {
        await TodosService.UncompleteTask(t.id);
        toasts.success("Task reopened");
      } else {
        await TodosService.CompleteTask(t.id);
        toasts.success(t.repeatRule && t.repeatRule !== "none" ? "Task completed; next one added" : "Task completed");
      }
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function onTitleClick(t: Task) {
    clearTimeout(clickTimer);
    clickTimer = setTimeout(() => openTask(t.id), 210);
  }

  function startEdit(t: Task) {
    clearTimeout(clickTimer);
    editingId = t.id;
    editTitle = t.title;
  }

  function onTitleDblClick(e: MouseEvent, t: Task) {
    e.preventDefault();
    startEdit(t);
  }

  function focusOnMount(node: HTMLInputElement) {
    node.focus();
    node.select();
  }

  async function saveEdit(t: Task) {
    if (editingId !== t.id) return;
    const title = editTitle.trim();
    editingId = null;
    if (!title || title === t.title) return;
    try {
      await TodosService.UpdateTask(taskToInput(t, { title }));
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function onEditKey(e: KeyboardEvent, t: Task) {
    if (e.key === "Enter") {
      e.preventDefault();
      (e.currentTarget as HTMLInputElement).blur();
    } else if (e.key === "Escape") {
      editingId = null;
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await TodosService.DeleteTask(deleting.id);
      deleting = null;
      toasts.success("Task deleted");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function clearCompleted() {
    if (clearBusy) return;
    clearBusy = true;
    try {
      const n = await TodosService.ClearCompleted();
      confirmClear = false;
      toasts.success(n === 1 ? "1 completed task deleted" : `${n} completed tasks deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      clearBusy = false;
    }
  }
</script>

<PageHeader eyebrow="Plan" title="Todos" subtitle="Everything to do, with or without a project.">
  {#snippet actions()}
    {#if tab === "completed" && tasks.length > 0}
      <button class="btn-ghost !text-bad hover:!bg-badsoft" onclick={() => (confirmClear = true)}>
        <Trash2 size={14} /> Clear completed
      </button>
    {/if}
    <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={openCreate}>
      <Plus size={15} /> New todo
    </button>
  {/snippet}
</PageHeader>

<div class="mb-3 flex flex-wrap items-center justify-between gap-3 border-b border-line">
  <div class="flex max-w-full items-center gap-1 overflow-x-auto [-webkit-overflow-scrolling:touch]" role="tablist" aria-label="Todo views">
    {#each tabs as tb (tb.id)}
      <button
        role="tab"
        aria-selected={tab === tb.id}
        class="relative shrink-0 whitespace-nowrap px-3 py-2 text-[13px] font-medium transition {tab === tb.id ? 'text-ink' : 'text-muted hover:text-ink'}"
        onclick={() => selectTab(tb.id)}
      >
        {tb.label}
        {#if tab === tb.id}<span class="absolute inset-x-2 -bottom-px h-0.5 rounded-full bg-accent"></span>{/if}
      </button>
    {/each}
  </div>
  <div class="flex flex-wrap items-center gap-2 pb-2">
    <div class="relative">
      <Search size={13} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-9 !w-[150px] !py-1.5 !pl-7 !text-xs"
        placeholder="Search todos…"
        value={search}
        aria-label="Search todos"
        oninput={(e) => {
          search = (e.currentTarget as HTMLInputElement).value;
          debounceSearch();
        }}
      />
    </div>
    <select
      class="input !h-9 !w-auto max-w-full !min-w-0 !py-1.5 !text-xs"
      value={projectId}
      aria-label="Filter by project"
      onchange={(e) => {
        projectId = Number((e.currentTarget as HTMLSelectElement).value);
        void load(true);
      }}
    >
      <option value={0}>All projects</option>
      {#each projects as p (p.id)}
        <option value={p.id}>{p.name}</option>
      {/each}
    </select>
    <select
      class="input !h-9 !w-auto max-w-full !min-w-0 !py-1.5 !text-xs"
      value={priority}
      aria-label="Filter by priority"
      onchange={(e) => {
        priority = Number((e.currentTarget as HTMLSelectElement).value);
        void load(true);
      }}
    >
      <option value={0}>Any priority</option>
      {#each priorities.slice(1) as p (p.value)}
        <option value={p.value}>{p.label}</option>
      {/each}
    </select>
    <select
      class="input !h-9 !w-auto max-w-full !min-w-0 !py-1.5 !text-xs"
      value={tag}
      aria-label="Filter by tag"
      onchange={(e) => {
        tag = (e.currentTarget as HTMLSelectElement).value;
        void load(true);
      }}
    >
      <option value="">Any tag</option>
      {#each tags as t (t)}
        <option value={t}>{t}</option>
      {/each}
    </select>
    {#if hasFilters}
      <button class="btn-ghost" onclick={clearFilters}>Clear</button>
    {/if}
  </div>
</div>

{#if tab !== "completed"}
  <div class="card mb-5 flex items-center gap-2 p-2.5">
    <Plus size={16} class="ml-1.5 shrink-0 text-muted" />
    <input
      class="min-h-9 flex-1 bg-transparent px-1 text-[13px] text-ink outline-none placeholder:text-muted/70"
      bind:value={quickTitle}
      placeholder={quickPlaceholder}
      aria-label="Add a todo"
      onkeydown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          void quickAdd();
        }
      }}
    />
    <button class="btn-accent btn-sm" disabled={!quickTitle.trim() || quickBusy} onclick={quickAdd}>Add</button>
  </div>
{/if}

{#if loading && tasks.length === 0}
  <div class="space-y-2">
    {#each Array(4) as _, i (i)}
      <div class="card h-[62px] animate-pulse bg-surface2/40"></div>
    {/each}
  </div>
{:else if error && tasks.length === 0}
  <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
    <p class="text-[13px] text-ink">Could not load todos: {error}</p>
    <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
  </section>
{:else if tasks.length === 0}
  <section class="card">
    <EmptyState icon={ListChecks} title={emptyTitle} hint={emptyHint} tone={toneTiles.info}>
      {#snippet action()}
        {#if hasFilters}
          <button class="btn-secondary btn-sm" onclick={clearFilters}>Clear filters</button>
        {:else if tab !== "completed"}
          <button class="btn-accent btn-sm" onclick={openCreate}><Plus size={14} /> New todo</button>
        {/if}
      {/snippet}
    </EmptyState>
  </section>
{:else}
  <div class="space-y-4">
    {#each groups as g (g.key)}
      <section class="card overflow-hidden">
        {#if g.label}
          <div class="flex items-center gap-2 border-b border-line bg-surface2/40 px-4 py-2">
            {#if g.color}<span class="h-2 w-2 rounded-full" style="background:{g.color}"></span>{/if}
            <h2 class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">{g.label}</h2>
            <span class="chip-neutral num">{g.tasks.length}</span>
          </div>
        {/if}
        {#each g.tasks as t (t.id)}
          {@const prio = priorityMeta(t.priority)}
          {@const di = dueInfo(t.dueDate, todayISO(), t.status === "done")}
          <div class="group flex items-start gap-2 border-t border-line px-3 py-2 transition first:border-t-0 hover:bg-surface2/40 sm:px-4">
            <button
              class="-ml-1 -mt-1 flex h-9 w-9 shrink-0 items-center justify-center min-[900px]:h-8 min-[900px]:w-8"
              aria-label={t.status === "done" ? "Reopen task" : "Complete task"}
              aria-pressed={t.status === "done"}
              onclick={() => toggleComplete(t)}
            >
              <span
                class="flex h-[18px] w-[18px] items-center justify-center rounded-full border transition {t.status === 'done'
                  ? 'border-ok bg-oksoft text-ok'
                  : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
              >
                <Check size={11} />
              </span>
            </button>
            <div class="min-w-0 flex-1">
              {#if editingId === t.id}
                <input
                  class="w-full rounded border border-linestrong bg-surface px-1.5 py-0.5 text-[13px] font-medium text-ink outline-none focus:border-accent"
                  bind:value={editTitle}
                  use:focusOnMount
                  aria-label="Edit title"
                  onblur={() => saveEdit(t)}
                  onkeydown={(e) => onEditKey(e, t)}
                />
              {:else}
                <button
                  class="block min-h-8 w-full py-1 text-left text-[13px] font-medium leading-snug {t.status === 'done' ? 'text-muted line-through' : 'text-ink hover:text-accent'}"
                  title="Click to open, double-click to edit the title"
                  onclick={() => onTitleClick(t)}
                  ondblclick={(e) => onTitleDblClick(e, t)}
                >
                  {t.title}
                </button>
              {/if}
              {#if t.descriptionMd}
                <p class="mt-0.5 line-clamp-1 text-[12px] text-muted">{t.descriptionMd}</p>
              {/if}
              <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                {#if t.projectName}
                  <span class="inline-flex items-center gap-1 rounded-md bg-surface2 px-1.5 py-0.5 text-[11px] font-medium leading-4 text-ink2">
                    <span class="h-1.5 w-1.5 rounded-full" style="background:{t.projectColor || '#4f46e5'}"></span>{t.projectName}
                  </span>
                {/if}
                {#if t.priority > 0}<span class={prio.chip}>{prio.label}</span>{/if}
                {#if t.dueDate}<span class={dueChipClass(di)}><Calendar size={11} /> {di.label}</span>{/if}
                {#if t.repeatRule && t.repeatRule !== "none"}
                  <span class="chip-neutral" title={`Repeats ${repeatLabel(t.repeatRule).toLowerCase()}`}><Repeat size={11} /> {repeatLabel(t.repeatRule)}</span>
                {/if}
                {#if t.checklistTotal > 0}
                  <span class="chip-neutral"><ListChecks size={11} /> {t.checklistDone}/{t.checklistTotal}</span>
                {/if}
                {#each t.tags ?? [] as tg (tg)}
                  <span class="chip-neutral">#{tg}</span>
                {/each}
                {#if t.status === "done" && t.completedAt}
                  <span class="text-[11px] text-muted">Done {formatTimestamp(t.completedAt)}</span>
                {/if}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition focus-within:opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100">
              {#if t.status !== "done"}
                <button
                  class="btn-ghost !h-9 !w-9 !px-0 min-[900px]:!h-8 min-[900px]:!w-8 {focus.active?.taskId === t.id ? '!text-violet' : ''}"
                  title={focus.active?.taskId === t.id ? "Focus session active for this task" : "Start a focus session for this task"}
                  aria-label={`Start focus for ${t.title}`}
                  disabled={focusBusyId === t.id}
                  onclick={() => void startFocusTask(t)}
                >
                  {#if focusBusyId === t.id}<Loader2 size={13} class="animate-spin" />{:else}<Timer size={13} />{/if}
                </button>
              {/if}
              <button
                class="btn-ghost !h-9 !w-9 !px-0 min-[900px]:!h-8 min-[900px]:!w-8"
                title="Edit title inline"
                aria-label="Edit title inline"
                onclick={() => startEdit(t)}
              >
                <Pencil size={13} />
              </button>
              <button
                class="btn-ghost !h-9 !w-9 !px-0 hover:!bg-badsoft hover:!text-bad min-[900px]:!h-8 min-[900px]:!w-8"
                title="Delete task"
                aria-label="Delete task"
                onclick={() => (deleting = t)}
              >
                <Trash2 size={13} />
              </button>
            </div>
          </div>
        {/each}
      </section>
    {/each}
  </div>
{/if}

{#if modal}
  <TaskModal
    taskId={modal.taskId}
    defaults={modal.defaults}
    projects={projects}
    knownTags={tags}
    onclose={() => (modal = null)}
    onchanged={() => {
      void load(true);
      void loadLists();
    }}
  />
{/if}

{#if deleting}
  <ConfirmDialog
    title="Delete task"
    message={`Delete "${deleting.title}"? This cannot be undone.`}
    confirmLabel="Delete task"
    busy={deleteBusy}
    onclose={() => (deleting = null)}
    onconfirm={confirmDelete}
  />
{/if}

{#if confirmClear}
  <ConfirmDialog
    title="Clear completed"
    message="Delete all completed tasks? This cannot be undone."
    confirmLabel="Clear completed"
    busy={clearBusy}
    onclose={() => (confirmClear = false)}
    onconfirm={clearCompleted}
  />
{/if}
