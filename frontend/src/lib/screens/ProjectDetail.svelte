<script lang="ts">
  import { onMount, tick } from "svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import PromptModal from "../components/PromptModal.svelte";
  import ColumnModal from "../components/ColumnModal.svelte";
  import ProjectFormModal from "../components/ProjectFormModal.svelte";
  import TaskModal from "../components/TaskModal.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import type { Project, Column } from "../../../bindings/persona/internal/modules/projects/models";
  import type { ProjectWorkspace } from "../../../bindings/persona/models";
  import type { Task, TaskInput } from "../../../bindings/persona/internal/modules/todos/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import { projectIcon, tint, projectStatusMeta } from "../projectStyle";
  import { priorityMeta, dueInfo, dueChipClass, todayISO, emptyTaskInput, formatTimestamp, repeatLabel } from "../tasks";
  import {
    ArrowLeft,
    Plus,
    Pencil,
    Trash2,
    Pin,
    Archive,
    ArchiveRestore,
    Calendar,
    ListChecks,
    MessageSquare,
    Check,
    ChevronLeft,
    ChevronRight,
    GripVertical,
    Repeat,
    Activity,
    RefreshCw,
  } from "lucide-svelte";

  let { projectId }: { projectId: number } = $props();

  let ws = $state<ProjectWorkspace | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let tab = $state<"board" | "list" | "about">("board");
  let selectedBoardId = $state(0);
  let today = $state(todayISO());
  let allProjects = $state<Project[]>([]);
  let knownTags = $state<string[]>([]);

  let showEditProject = $state(false);
  let confirmDeleteProject = $state(false);
  let projectBusy = $state(false);

  let boardPrompt = $state<{ mode: "new" | "rename" } | null>(null);
  let columnPrompt = $state(false);
  let editingColumn = $state<Column | null>(null);
  let deletingColumn = $state<Column | null>(null);
  let deletingBoard = $state(false);

  let taskModal = $state<{ taskId: number | null; defaults: Partial<TaskInput> } | null>(null);

  let dragId = $state<number | null>(null);
  let dropCol = $state<number | null>(null);
  let dropIndex = $state<number | null>(null);

  let refocusCardId: number | null = null;
  let addingCol = $state<number | null>(null);
  let newCardTitle = $state("");
  let addCardInput: HTMLInputElement | undefined = $state();

  interface BoardColumn {
    column: Column;
    cards: Task[];
  }

  const project = $derived(ws?.project ?? null);
  const columns = $derived.by<BoardColumn[]>(() => (ws?.columns ?? []).map((c) => ({ column: c.column, cards: c.cards ?? [] })));
  const boards = $derived(ws?.boards ?? []);
  const activities = $derived(ws?.activities ?? []);
  const Icon = $derived(projectIcon(project?.icon ?? "folder"));
  const tabs: { id: "board" | "list" | "about"; label: string }[] = [
    { id: "board", label: "Board" },
    { id: "list", label: "List" },
    { id: "about", label: "About" },
  ];

  onMount(() => {
    void load();
    void loadLists();
    const off = onChanged((e) => {
      if (e.module === "projects" || e.module === "todos") {
        void load(true);
        void loadLists();
      }
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const data = await ProjectsService.GetWorkspace(projectId, selectedBoardId);
      ws = data;
      selectedBoardId = data.board?.id ?? 0;
      today = todayISO();
    } catch (e) {
      error = errorMessage(e);
      if (!silent) ws = null;
    } finally {
      loading = false;
      refreshing = false;
    }
    if (refocusCardId != null) {
      const id = refocusCardId;
      await tick();
      document.querySelector<HTMLElement>(`[data-card-id="${id}"]`)?.focus();
      setTimeout(() => {
        if (refocusCardId === id) refocusCardId = null;
      }, 300);
    }
  }

  async function loadLists() {
    try {
      allProjects = (await ProjectsService.ListProjects({ status: "all", search: "" })) ?? [];
    } catch {
      // keep the previous list
    }
    try {
      knownTags = (await TodosService.ListTags()) ?? [];
    } catch {
      // keep the previous list
    }
  }

  function selectBoard(id: number) {
    if (selectedBoardId === id) return;
    selectedBoardId = id;
    void load(true);
  }

  async function togglePin() {
    if (!project) return;
    try {
      await ProjectsService.UpdateProject({
        id: project.id,
        name: project.name,
        descriptionMd: project.descriptionMd,
        color: project.color,
        icon: project.icon,
        status: project.status,
        startDate: project.startDate,
        dueDate: project.dueDate,
        clientId: project.clientId,
        pinned: !project.pinned,
      });
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function setArchived(archive: boolean) {
    if (!project) return;
    try {
      await ProjectsService.SetProjectStatus(project.id, archive ? "archived" : "active");
      toasts.success(archive ? "Project archived" : "Project restored");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function deleteProject() {
    if (!project || projectBusy) return;
    projectBusy = true;
    try {
      const name = project.name;
      await ProjectsService.DeleteProject(project.id);
      toasts.success(`"${name}" deleted`);
      app.closeProject();
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmDeleteProject = false;
    } finally {
      projectBusy = false;
    }
  }

  async function submitBoardPrompt(name: string) {
    if (!ws) return;
    if (boardPrompt?.mode === "new") {
      const created = await ProjectsService.CreateBoard(projectId, name);
      boardPrompt = null;
      selectedBoardId = created.id;
      await load(true);
    } else if (ws.board?.id) {
      await ProjectsService.UpdateBoard(ws.board.id, name);
      boardPrompt = null;
      await load(true);
    }
  }

  async function submitColumnPrompt(name: string) {
    if (!ws?.board?.id) return;
    await ProjectsService.CreateColumn(ws.board.id, name, 0);
    columnPrompt = false;
    toasts.success("Column added");
    await load(true);
  }

  async function confirmDeleteColumn() {
    const col = deletingColumn;
    deletingColumn = null;
    if (!col) return;
    try {
      await ProjectsService.DeleteColumn(col.id);
      toasts.success("Column deleted");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDeleteBoard() {
    if (!ws?.board?.id) return;
    deletingBoard = false;
    try {
      await ProjectsService.DeleteBoard(ws.board.id);
      selectedBoardId = 0;
      toasts.success("Board deleted");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function moveColumn(index: number, delta: number) {
    const boardId = ws?.board?.id;
    if (!boardId) return;
    const ids = columns.map((c) => c.column.id);
    const target = index + delta;
    if (target < 0 || target >= ids.length) return;
    [ids[index], ids[target]] = [ids[target], ids[index]];
    try {
      await ProjectsService.ReorderColumns(boardId, ids);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function openTask(id: number) {
    taskModal = { taskId: id, defaults: {} };
  }

  function openCreate(columnId = 0) {
    taskModal = { taskId: null, defaults: { projectId, columnId } };
  }

  async function toggleComplete(card: Task) {
    try {
      if (card.status === "done") await TodosService.UncompleteTask(card.id);
      else await TodosService.CompleteTask(card.id);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function startAddCard(colId: number) {
    addingCol = colId;
    newCardTitle = "";
    await tick();
    addCardInput?.focus();
  }

  function closeAddCard() {
    addingCol = null;
    newCardTitle = "";
  }

  async function addCard(colId: number) {
    const title = newCardTitle.trim();
    if (!title) return;
    try {
      await TodosService.CreateTask(emptyTaskInput({ title, projectId, columnId: colId }));
      newCardTitle = "";
      await load(true);
      await tick();
      addCardInput?.focus();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function onAddCardKey(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      if (addingCol != null) void addCard(addingCol);
    } else if (e.key === "Escape") {
      e.preventDefault();
      closeAddCard();
    }
  }

  // --- Drag and drop ---

  function clearDrag() {
    dragId = null;
    dropCol = null;
    dropIndex = null;
  }

  function onDragStart(e: DragEvent, task: Task) {
    dragId = task.id;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", String(task.id));
    }
  }

  function siblingIndex(cards: Task[], taskId: number, excludeId: number | null): number {
    let idx = 0;
    for (const c of cards) {
      if (c.id === excludeId) continue;
      if (c.id === taskId) return idx;
      idx++;
    }
    return idx;
  }

  function onCardDragOver(e: DragEvent, colId: number, card: Task, cards: Task[]) {
    if (dragId == null || dragId === card.id) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const before = e.clientY < rect.top + rect.height / 2;
    const sIdx = siblingIndex(cards, card.id, dragId);
    dropCol = colId;
    dropIndex = before ? sIdx : sIdx + 1;
  }

  function onColumnDragOver(e: DragEvent, colId: number, cards: Task[]) {
    if (dragId == null) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dropCol = colId;
    dropIndex = cards.filter((c) => c.id !== dragId).length;
  }

  function onDrop(e: DragEvent, colId: number) {
    e.preventDefault();
    e.stopPropagation();
    const id = dragId;
    const index = dropIndex;
    clearDrag();
    if (id == null || index == null) return;
    void moveTask(id, colId, index);
  }

  async function moveTask(id: number, columnId: number, position: number) {
    try {
      await TodosService.MoveTask(id, columnId, position);
      refocusCardId = id;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function onCardKeydown(e: KeyboardEvent, colId: number, card: Task) {
    if (e.key === "Enter") {
      e.preventDefault();
      openTask(card.id);
      return;
    }
    const colIdx = columns.findIndex((c) => c.column.id === colId);
    const col = columns[colIdx];
    if (!col) return;
    const cards = col.cards;
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      const targetIdx = e.key === "ArrowLeft" ? colIdx - 1 : colIdx + 1;
      if (targetIdx < 0 || targetIdx >= columns.length) return;
      e.preventDefault();
      const target = columns[targetIdx];
      const pos = target.cards.filter((c) => c.id !== card.id).length;
      await moveTask(card.id, target.column.id, pos);
    } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
      e.preventDefault();
      const visualIdx = cards.findIndex((c) => c.id === card.id);
      if (visualIdx < 0) return;
      const siblingCount = cards.length - 1;
      const next = e.key === "ArrowUp" ? visualIdx - 1 : visualIdx + 1;
      const clamped = Math.max(0, Math.min(siblingCount, next));
      if (clamped === visualIdx) return;
      await moveTask(card.id, colId, clamped);
    }
  }

  async function moveFromList(card: Task, columnId: number) {
    if (card.columnId === columnId) return;
    const target = columns.find((c) => c.column.id === columnId);
    if (!target) return;
    const pos = target.cards.filter((c) => c.id !== card.id).length;
    await moveTask(card.id, columnId, pos);
  }
</script>

<div class="mb-6">
  <nav class="mb-2 text-[12px] text-muted" aria-label="Breadcrumb">
    <button class="transition hover:text-ink" onclick={() => app.closeProject()}>Projects</button>
    <span class="mx-1.5">/</span>
    <span class="text-ink2">{project?.name ?? "Project"}</span>
  </nav>
  <div class="flex flex-wrap items-start justify-between gap-4">
    <div class="flex min-w-0 flex-1 items-start gap-3">
      <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl" style="background:{tint(project?.color ?? '#4f46e5')};color:{project?.color ?? '#4f46e5'}">
        <Icon size={22} />
      </span>
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="page-title">{project?.name ?? "Project"}</h1>
          {#if project}
            {@const meta = projectStatusMeta(project.status)}
            <span class={meta.chip}>{meta.label}</span>
          {/if}
          {#if project}
            <button class="btn-ghost !h-7 !px-2" title={project.pinned ? "Unpin project" : "Pin project"} onclick={togglePin}>
              <Pin size={14} class={project.pinned ? "text-accent" : ""} /> {project.pinned ? "Pinned" : "Pin"}
            </button>
          {/if}
        </div>
        {#if project?.descriptionMd}
          <p class="page-sub line-clamp-2">{project.descriptionMd}</p>
        {/if}
      </div>
    </div>
    <div class="flex shrink-0 flex-wrap items-center gap-2">
      <button class="btn-secondary" onclick={() => load(true)} disabled={refreshing} title="Refresh">
        <RefreshCw size={14} class={refreshing ? "animate-spin" : ""} />
      </button>
      <button class="btn-secondary" onclick={() => (showEditProject = true)} disabled={!project}>
        <Pencil size={14} /> Edit
      </button>
      {#if project?.status === "archived"}
        <button class="btn-secondary" onclick={() => setArchived(false)}>
          <ArchiveRestore size={14} /> Restore
        </button>
      {:else}
        <button class="btn-secondary" onclick={() => setArchived(true)} disabled={!project}>
          <Archive size={14} /> Archive
        </button>
      {/if}
      <button class="btn-secondary !text-bad hover:!border-bad/40 hover:!bg-badsoft" onclick={() => (confirmDeleteProject = true)} disabled={!project}>
        <Trash2 size={14} /> Delete
      </button>
    </div>
  </div>
</div>

{#if loading && !ws}
  <div class="space-y-4">
    <div class="h-12 w-full animate-pulse rounded-lg bg-surface2"></div>
    <div class="flex gap-4">
      {#each Array(3) as _, i (i)}
        <div class="h-64 w-[292px] shrink-0 animate-pulse rounded-[10px] bg-surface2"></div>
      {/each}
    </div>
  </div>
{:else if error && !ws}
  <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
    <p class="text-[13px] text-ink">Could not load this project: {error}</p>
    <div class="flex items-center gap-2">
      <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
      <button class="btn-ghost" onclick={() => app.closeProject()}><ArrowLeft size={14} /> All projects</button>
    </div>
  </section>
{:else if ws && project}
  <!-- Meta row -->
  <div class="mb-5 flex flex-wrap items-center gap-x-5 gap-y-2">
    <div class="flex min-w-[180px] flex-1 items-center gap-3">
      <div class="h-2 flex-1 overflow-hidden rounded-full bg-surface2">
        <div class="h-full rounded-full transition-all" style="width:{project.progress}%;background:{project.color}"></div>
      </div>
      <span class="num text-[12px] font-semibold text-ink2">{project.progress}%</span>
    </div>
    <span class="inline-flex items-center gap-1.5 text-[12px] text-muted">
      <ListChecks size={13} /> {project.taskCount} tasks · {project.doneCount} done
    </span>
    {#if project.dueDate}
      {@const pdi = dueInfo(project.dueDate, today, project.status === "completed" || project.status === "archived")}
      <span class={dueChipClass(pdi)}>
        <Calendar size={11} /> {pdi.label === "Today" ? "Due today" : `Due ${pdi.label}`}
      </span>
    {/if}
  </div>

  <!-- Tabs -->
  <div class="mb-4 flex items-center gap-1 border-b border-line">
    {#each tabs as t (t.id)}
      <button
        class="relative px-3 py-2 text-[13px] font-medium transition {tab === t.id ? 'text-ink' : 'text-muted hover:text-ink'}"
        aria-pressed={tab === t.id}
        onclick={() => (tab = t.id)}
      >
        {t.label}
        {#if tab === t.id}<span class="absolute inset-x-2 -bottom-px h-0.5 rounded-full bg-accent"></span>{/if}
      </button>
    {/each}
  </div>

  {#if tab === "board"}
    <!-- Board selector -->
    <div class="mb-3 flex flex-wrap items-center gap-2">
      {#each boards as b (b.id)}
        <button
          class="rounded-lg border px-3 py-1.5 text-[12px] font-medium transition {ws.board?.id === b.id ? 'border-accent/40 bg-accentsoft text-ink' : 'border-line bg-surface text-ink2 hover:border-linestrong'}"
          aria-pressed={ws.board?.id === b.id}
          onclick={() => selectBoard(b.id)}
        >
          {b.name}
        </button>
      {/each}
      <button class="btn-ghost !h-8" title="Add board" onclick={() => (boardPrompt = { mode: "new" })}>
        <Plus size={14} /> Board
      </button>
      {#if ws.board?.id}
        <span class="mx-1 h-4 w-px bg-line"></span>
        <button class="btn-ghost !h-8 !px-2" title="Rename board" aria-label="Rename board" onclick={() => (boardPrompt = { mode: "rename" })}>
          <Pencil size={13} />
        </button>
        <button
          class="btn-ghost !h-8 !px-2 hover:!bg-badsoft hover:!text-bad"
          title="Delete board"
          aria-label="Delete board"
          disabled={boards.length <= 1}
          onclick={() => (deletingBoard = true)}
        >
          <Trash2 size={13} />
        </button>
      {/if}
      <button class="btn-secondary btn-sm ml-auto" onclick={() => (columnPrompt = true)}>
        <Plus size={14} /> Add column
      </button>
    </div>

    <!-- Columns -->
    <div class="-mx-1 flex items-start gap-3 overflow-x-auto px-1 pb-3">
      {#each columns as col, i (col.column.id)}
        <div
          class="flex min-w-[236px] max-w-[292px] flex-1 basis-[252px] flex-col rounded-[10px] border border-line bg-surface2/50"
          role="group"
          aria-label={col.column.name}
          ondragover={(e) => onColumnDragOver(e, col.column.id, col.cards)}
          ondrop={(e) => onDrop(e, col.column.id)}
        >
          <div class="group/col relative flex items-center gap-1.5 border-b border-line px-3 py-2.5">
            <span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-md {col.column.isDone ? 'bg-oksoft text-ok' : 'bg-surface text-muted'}">
              {#if col.column.isDone}<Check size={12} />{:else}<span class="h-1.5 w-1.5 rounded-full bg-current"></span>{/if}
            </span>
            <h3 class="min-w-0 flex-1 truncate text-[12px] font-semibold uppercase tracking-[0.08em] text-ink2">{col.column.name}</h3>
            {#if col.column.wipLimit > 0}
              <span class={col.cards.length > col.column.wipLimit ? "chip-bad" : "chip-neutral"}>{col.cards.length}/{col.column.wipLimit}</span>
            {:else}
              <span class="chip-neutral num">{col.cards.length}</span>
            {/if}
            <div class="absolute right-1.5 top-1/2 flex -translate-y-1/2 items-center gap-0.5 rounded-md border border-line bg-surface px-0.5 shadow-sm opacity-0 transition focus-within:opacity-100 group-hover/col:opacity-100">
              <button class="btn-ghost !h-6 !w-6 !px-0" title="Move column left" aria-label="Move column left" disabled={i === 0} onclick={() => moveColumn(i, -1)}>
                <ChevronLeft size={13} />
              </button>
              <button class="btn-ghost !h-6 !w-6 !px-0" title="Move column right" aria-label="Move column right" disabled={i === columns.length - 1} onclick={() => moveColumn(i, 1)}>
                <ChevronRight size={13} />
              </button>
              <button class="btn-ghost !h-6 !w-6 !px-0" title="Edit column" aria-label="Edit column" onclick={() => (editingColumn = col.column)}>
                <Pencil size={12} />
              </button>
              <button class="btn-ghost !h-6 !w-6 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete column" aria-label="Delete column" onclick={() => (deletingColumn = col.column)}>
                <Trash2 size={12} />
              </button>
            </div>
          </div>

          <div class="flex min-h-[72px] flex-col gap-2 p-2">
            {#each col.cards as card (card.id)}
              {@const sIdx = siblingIndex(col.cards, card.id, dragId)}
              {#if dragId != null && card.id !== dragId && dropCol === col.column.id && dropIndex === sIdx}
                <div class="h-0.5 rounded-full bg-accent"></div>
              {/if}
              {@const di = dueInfo(card.dueDate, today, card.status === "done")}
              <div
                class="group/card relative rounded-lg border border-line bg-surface p-3 shadow-card transition hover:border-linestrong focus:outline-none focus:ring-2 focus:ring-accent/50 {dragId === card.id ? 'opacity-40' : ''} {card.status === 'done' ? 'bg-surface2/40' : ''}"
                draggable="true"
                role="button"
                tabindex="0"
                data-card-id={card.id}
                aria-label={`Card ${card.title}`}
                ondragstart={(e) => onDragStart(e, card)}
                ondragend={clearDrag}
                ondragover={(e) => onCardDragOver(e, col.column.id, card, col.cards)}
                ondrop={(e) => onDrop(e, col.column.id)}
                onclick={() => openTask(card.id)}
                onkeydown={(e) => onCardKeydown(e, col.column.id, card)}
              >
                <div class="flex items-start gap-1.5">
                  <span class="mt-0.5 hidden shrink-0 cursor-grab text-muted focus-within:block group-hover/card:block" title="Drag to move">
                    <GripVertical size={13} />
                  </span>
                  <div class="min-w-0 flex-1">
                    <div class="text-[13px] font-medium leading-snug {card.status === 'done' ? 'text-muted line-through' : 'text-ink'}">{card.title}</div>
                    {#if card.tags && card.tags.length > 0}
                      <div class="mt-2 flex flex-wrap gap-1">
                        {#each card.tags.slice(0, 3) as tag (tag)}
                          <span class="chip-neutral">{tag}</span>
                        {/each}
                        {#if card.tags.length > 3}<span class="chip-neutral">+{card.tags.length - 3}</span>{/if}
                      </div>
                    {/if}
                    <div class="mt-2 flex flex-wrap items-center gap-1.5 empty:hidden">
                      {#if card.priority > 0}
                        {@const pm = priorityMeta(card.priority)}
                        <span class={pm.chip}>{pm.label}</span>
                      {/if}
                      {#if card.dueDate}
                        <span class={dueChipClass(di)}><Calendar size={11} /> {di.label}</span>
                      {/if}
                      {#if card.checklistTotal > 0}
                        <span class="inline-flex items-center gap-1 text-[11px] text-muted"><ListChecks size={12} /> {card.checklistDone}/{card.checklistTotal}</span>
                      {/if}
                      {#if card.commentCount > 0}
                        <span class="inline-flex items-center gap-1 text-[11px] text-muted"><MessageSquare size={12} /> {card.commentCount}</span>
                      {/if}
                      {#if card.repeatRule && card.repeatRule !== "none"}
                        <span class="inline-flex items-center gap-1 text-[11px] text-muted" title={`Repeats ${repeatLabel(card.repeatRule).toLowerCase()}`}><Repeat size={12} /></span>
                      {/if}
                    </div>
                  </div>
                </div>
              </div>
            {/each}
            {#if dragId != null && dropCol === col.column.id && dropIndex === col.cards.filter((c) => c.id !== dragId).length}
              <div class="h-0.5 rounded-full bg-accent"></div>
            {/if}

            {#if addingCol === col.column.id}
              <div class="rounded-lg border border-line bg-surface p-2 shadow-card">
                <input
                  bind:this={addCardInput}
                  bind:value={newCardTitle}
                  class="w-full bg-transparent text-[13px] text-ink outline-none placeholder:text-muted/70"
                  placeholder="Card title, Enter to add"
                  aria-label="New card title"
                  onkeydown={onAddCardKey}
                />
                <div class="mt-1.5 flex items-center justify-between">
                  <button class="btn-ghost !h-6" onclick={closeAddCard}>Cancel</button>
                  <button class="btn-accent !h-7 !px-2.5 !text-xs" disabled={!newCardTitle.trim()} onclick={() => addingCol != null && addCard(addingCol)}>Add</button>
                </div>
              </div>
            {:else}
              <button class="flex w-full items-center gap-1.5 rounded-md px-1.5 py-1.5 text-left text-[12px] font-medium text-muted transition hover:bg-surface hover:text-ink" onclick={() => startAddCard(col.column.id)}>
                <Plus size={13} /> Add card
              </button>
            {/if}
          </div>
        </div>
      {/each}

    </div>
    <p class="mt-1 text-[11px] text-muted">Drag cards to move them. Focus a card and use the arrow keys to move it; press Enter to open it.</p>
  {:else if tab === "list"}
    {#if columns.every((c) => c.cards.length === 0)}
      <section class="card">
        <EmptyState icon={ListChecks} title="No cards yet" hint="Add cards on the Board tab. They show here as a grouped list." tone={toneTiles.accent}>
          {#snippet action()}
            <button class="btn-secondary btn-sm" onclick={() => (tab = "board")}>Open board</button>
          {/snippet}
        </EmptyState>
      </section>
    {:else}
      <div class="space-y-4">
        {#each columns as col (col.column.id)}
          <section class="card overflow-hidden">
            <div class="flex items-center gap-2 border-b border-line px-4 py-2.5">
              <span class="flex h-5 w-5 items-center justify-center rounded-md {col.column.isDone ? 'bg-oksoft text-ok' : 'bg-surface2 text-muted'}">
                {#if col.column.isDone}<Check size={12} />{:else}<span class="h-1.5 w-1.5 rounded-full bg-current"></span>{/if}
              </span>
              <h3 class="text-[12px] font-semibold uppercase tracking-[0.08em] text-ink2">{col.column.name}</h3>
              <span class="chip-neutral num">{col.cards.length}</span>
            </div>
            {#if col.cards.length === 0}
              <div class="px-4 py-3 text-[12px] text-muted">No cards in this column.</div>
            {:else}
              <div class="overflow-x-auto">
                <table class="w-full min-w-[560px]">
                  <tbody>
                    {#each col.cards as card (card.id)}
                      {@const di = dueInfo(card.dueDate, today, card.status === "done")}
                      <tr class="border-t border-line first:border-t-0 hover:bg-surface2/50">
                        <td class="w-9 px-4 py-2.5 align-middle">
                          <button
                            class="flex h-[17px] w-[17px] items-center justify-center rounded-full border transition {card.status === 'done' ? 'border-ok bg-oksoft text-ok' : 'border-linestrong text-transparent hover:border-ok hover:text-ok'}"
                            aria-label={card.status === "done" ? "Reopen card" : "Complete card"}
                            onclick={() => toggleComplete(card)}
                          >
                            <Check size={11} />
                          </button>
                        </td>
                        <td class="py-2.5 pr-3 align-middle">
                          <button class="text-left text-[13px] font-medium {card.status === 'done' ? 'text-muted line-through' : 'text-ink hover:text-accent'}" onclick={() => openTask(card.id)}>
                            {card.title}
                          </button>
                          {#if card.tags && card.tags.length > 0}
                            <span class="ml-2 inline-flex flex-wrap gap-1 align-middle">
                              {#each card.tags as tag (tag)}<span class="chip-neutral">{tag}</span>{/each}
                            </span>
                          {/if}
                        </td>
                        <td class="w-24 px-3 py-2.5 align-middle">
                          {#if card.priority > 0}
                            {@const pm = priorityMeta(card.priority)}
                            <span class={pm.chip}>{pm.label}</span>
                          {/if}
                        </td>
                        <td class="w-28 px-3 py-2.5 align-middle">
                          {#if card.dueDate}<span class={dueChipClass(di)}><Calendar size={11} /> {di.label}</span>{/if}
                        </td>
                        <td class="w-36 px-3 py-2.5 align-middle">
                          <select
                            class="input !py-1 !text-xs"
                            value={card.columnId}
                            aria-label={`Move ${card.title} to column`}
                            onchange={(e) => moveFromList(card, Number((e.currentTarget as HTMLSelectElement).value))}
                          >
                            {#each columns as c (c.column.id)}
                              <option value={c.column.id}>{c.column.name}</option>
                            {/each}
                          </select>
                        </td>
                        <td class="w-10 px-2 py-2.5 align-middle">
                          <button class="btn-ghost !h-7 !w-7 !px-0" title="Open card" aria-label={`Open ${card.title}`} onclick={() => openTask(card.id)}>
                            <Pencil size={13} />
                          </button>
                        </td>
                      </tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            {/if}
          </section>
        {/each}
      </div>
    {/if}
  {:else}
    <!-- About tab -->
    <div class="grid gap-5 lg:grid-cols-5">
      <section class="card p-5 lg:col-span-3">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Description</h2>
        {#if project.descriptionMd}
          <p class="mt-3 whitespace-pre-wrap text-[13px] leading-relaxed text-ink2">{project.descriptionMd}</p>
        {:else}
          <p class="mt-3 text-[13px] text-muted">No description yet. Use Edit to add one.</p>
        {/if}
      </section>
      <section class="card p-5 lg:col-span-2">
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Details</h2>
        <dl class="mt-3 space-y-2.5 text-[12px]">
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Status</dt>
            <dd><span class={projectStatusMeta(project.status).chip}>{projectStatusMeta(project.status).label}</span></dd>
          </div>
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Start date</dt>
            <dd class="text-ink2">{project.startDate || "—"}</dd>
          </div>
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Due date</dt>
            <dd class="text-ink2">{project.dueDate || "—"}</dd>
          </div>
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Boards</dt>
            <dd class="text-ink2">{boards.length}</dd>
          </div>
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Created</dt>
            <dd class="text-ink2">{formatTimestamp(project.createdAt)}</dd>
          </div>
          <div class="flex items-center justify-between gap-3">
            <dt class="text-muted">Updated</dt>
            <dd class="text-ink2">{formatTimestamp(project.updatedAt)}</dd>
          </div>
        </dl>
      </section>
      <section class="card p-5 lg:col-span-5">
        <div class="flex items-center gap-2">
          <Activity size={14} class="text-muted" />
          <h2 class="text-sm font-semibold tracking-[-0.01em]">Activity</h2>
        </div>
        {#if activities.length === 0}
          <p class="mt-3 text-[13px] text-muted">No activity yet.</p>
        {:else}
          <ul class="mt-3 space-y-2.5">
            {#each activities as a (a.id)}
              <li class="flex items-start gap-2.5 text-[12px]">
                <span class="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-accent/70"></span>
                <span class="flex-1 text-ink2">{a.message}</span>
                <span class="shrink-0 text-muted">{formatTimestamp(a.createdAt)}</span>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    </div>
  {/if}

  <!-- Modals -->
  {#if showEditProject}
    <ProjectFormModal project={project} onclose={() => (showEditProject = false)} onsaved={() => { showEditProject = false; void load(true); void loadLists(); }} />
  {/if}
  {#if confirmDeleteProject}
    <ConfirmDialog
      title="Delete project"
      message={`Delete "${project.name}" and its ${project.taskCount} tasks? This cannot be undone.`}
      confirmLabel="Delete project"
      busy={projectBusy}
      onclose={() => (confirmDeleteProject = false)}
      onconfirm={deleteProject}
    />
  {/if}
  {#if boardPrompt}
    <PromptModal
      title={boardPrompt.mode === "new" ? "New board" : "Rename board"}
      label="Board name"
      value={boardPrompt.mode === "rename" ? (ws?.board?.name ?? "") : ""}
      placeholder="For example: Sprint 1"
      confirmLabel={boardPrompt.mode === "new" ? "Create board" : "Save"}
      onclose={() => (boardPrompt = null)}
      onsubmit={submitBoardPrompt}
    />
  {/if}
  {#if columnPrompt}
    <PromptModal
      title="New column"
      label="Column name"
      placeholder="For example: Review"
      confirmLabel="Create column"
      onclose={() => (columnPrompt = false)}
      onsubmit={submitColumnPrompt}
    />
  {/if}
  {#if editingColumn}
    <ColumnModal column={editingColumn} onclose={() => (editingColumn = null)} onsaved={() => { editingColumn = null; void load(true); }} />
  {/if}
  {#if deletingColumn}
    <ConfirmDialog
      title="Delete column"
      message={`Delete the column "${deletingColumn.name}"? Its cards move to the first other column.`}
      confirmLabel="Delete column"
      onclose={() => (deletingColumn = null)}
      onconfirm={confirmDeleteColumn}
    />
  {/if}
  {#if deletingBoard}
    <ConfirmDialog
      title="Delete board"
      message={`Delete the board "${ws?.board?.name ?? ""}"? Its cards move to another board of this project.`}
      confirmLabel="Delete board"
      onclose={() => (deletingBoard = false)}
      onconfirm={confirmDeleteBoard}
    />
  {/if}
  {#if taskModal}
    <TaskModal
      taskId={taskModal.taskId}
      defaults={taskModal.defaults}
      projects={allProjects}
      knownTags={knownTags}
      onclose={() => (taskModal = null)}
      onchanged={() => {
        void load(true);
        void loadLists();
      }}
    />
  {/if}
{/if}
