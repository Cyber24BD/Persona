<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Task, TaskInput, ChecklistItem, Comment, TaskDependencies } from "../../../bindings/persona/internal/modules/todos/models";
  import type { Project, Board } from "../../../bindings/persona/internal/modules/projects/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { priorities, repeatOptions, isoToLocalInput, localInputToISO, formatTimestamp, formatDay, todayISO, emptyTaskInput, taskToInput } from "../tasks";
  import { X, Plus, Trash2, Check, MessageSquare, Link2, Calendar } from "lucide-svelte";

  let {
    taskId = null,
    defaults = {},
    projects = [],
    knownTags = [],
    onclose,
    onchanged,
  }: {
    taskId?: number | null;
    defaults?: Partial<TaskInput>;
    projects?: Project[];
    knownTags?: string[];
    onclose: () => void;
    onchanged?: () => void;
  } = $props();

  let loading = $state(untrack(() => taskId != null));
  let busy = $state(false);
  let error = $state("");
  let task = $state<Task | null>(null);
  let input = $state<TaskInput>(untrack(() => emptyTaskInput(defaults)));
  let boards = $state<Board[]>([]);
  let boardId = $state(0);
  let reminderLocal = $state("");
  let tagDraft = $state("");
  let checklistDraft = $state("");
  let commentDraft = $state("");
  let confirmDelete = $state(false);
  let deleting = $state(false);

  let deps = $state<TaskDependencies | null>(null);
  let depsLoading = $state(false);
  let depsError = $state("");
  let depsBusy = $state(false);
  let depCandidates = $state<Task[]>([]);
  let depPick = $state(0);
  let blockedExpanded = $state(false);
  let blocksExpanded = $state(false);

  const isNew = $derived(taskId == null);
  const modalTitle = $derived(isNew ? "New task" : "Task details");
  const currentBoard = $derived(boards.find((b) => b.id === boardId) ?? null);
  const columns = $derived(currentBoard?.columns ?? []);
  const checklistItems = $derived(task?.checklist ?? []);
  const comments = $derived(task?.comments ?? []);
  const doneCount = $derived(checklistItems.filter((c) => c.done).length);
  const blockedBy = $derived(deps?.blockedBy ?? []);
  const blocks = $derived(deps?.blocks ?? []);
  const visibleBlockedBy = $derived(blockedExpanded ? blockedBy : blockedBy.slice(0, 6));
  const visibleBlocks = $derived(blocksExpanded ? blocks : blocks.slice(0, 6));
  const depChoices = $derived(
    depCandidates.filter((c) => c.id !== task?.id && !blockedBy.some((d) => d.dependsOnTaskId === c.id)),
  );

  onMount(() => {
    if (taskId != null) {
      void loadTask();
    } else if (input.projectId > 0) {
      void loadBoards(input.projectId, 0, true);
    }
  });

  async function loadTask() {
    if (taskId == null) return;
    loading = true;
    error = "";
    try {
      const t = await TodosService.GetTask(taskId);
      task = t;
      input = taskToInput(t);
      reminderLocal = isoToLocalInput(t.reminderAt);
      boardId = t.boardId;
      if (t.projectId > 0) await loadBoards(t.projectId, t.boardId, false);
      await loadDependencies(t.id, t.projectId);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  async function loadDependencies(id: number, projectId: number) {
    depsLoading = true;
    depsError = "";
    try {
      deps = await TodosService.ListTaskDependencies(id);
      if (projectId > 0) {
        const list = await TodosService.ListTasks({
          view: "project",
          projectId,
          boardId: 0,
          columnId: 0,
          tag: "",
          priority: 0,
          search: "",
          today: todayISO(),
        });
        depCandidates = list ?? [];
      } else {
        depCandidates = [];
      }
      depPick = 0;
    } catch (e) {
      depsError = errorMessage(e);
    } finally {
      depsLoading = false;
    }
  }

  async function addDependency() {
    if (!task || depsBusy || depPick <= 0) return;
    depsBusy = true;
    depsError = "";
    try {
      await TodosService.AddTaskDependency(task.id, depPick);
      depPick = 0;
      await loadDependencies(task.id, task.projectId);
      onchanged?.();
    } catch (e) {
      depsError = errorMessage(e);
    } finally {
      depsBusy = false;
    }
  }

  async function removeDependency(depId: number) {
    if (!task || depsBusy) return;
    depsBusy = true;
    depsError = "";
    try {
      await TodosService.RemoveTaskDependency(depId);
      await loadDependencies(task.id, task.projectId);
      onchanged?.();
    } catch (e) {
      depsError = errorMessage(e);
    } finally {
      depsBusy = false;
    }
  }

  async function loadBoards(projectId: number, preferBoardId: number, setFirstColumn: boolean) {
    try {
      const ws = await ProjectsService.GetWorkspace(projectId, preferBoardId);
      boards = ws.boards ?? [];
      const found = boards.find((b) => b.id === preferBoardId) ?? boards[0] ?? null;
      boardId = found ? found.id : 0;
      if (setFirstColumn) {
        const first = found?.columns?.[0];
        if (first) {
          input.columnId = first.id;
        }
      }
    } catch {
      boards = [];
      boardId = 0;
    }
  }

  async function onProjectChange() {
    boards = [];
    boardId = 0;
    input.columnId = 0;
    if (input.projectId > 0) await loadBoards(input.projectId, 0, true);
  }

  function onBoardChange() {
    const b = boards.find((x) => x.id === boardId);
    input.columnId = b?.columns?.[0]?.id ?? 0;
  }

  async function save() {
    if (busy) return;
    const clean = input.title.trim();
    if (!clean) {
      error = "Give the task a title.";
      return;
    }
    busy = true;
    error = "";
    const payload: TaskInput = {
      id: task?.id ?? 0,
      title: clean,
      descriptionMd: input.descriptionMd.trim(),
      projectId: Number(input.projectId) || 0,
      columnId: Number(input.columnId) || 0,
      startDate: input.startDate || "",
      dueDate: input.dueDate || "",
      dueTime: input.dueTime || "",
      reminderAt: localInputToISO(reminderLocal),
      priority: Number(input.priority) || 0,
      status: input.status || "open",
      repeatRule: input.repeatRule || "none",
      tags: [...(input.tags ?? [])],
    };
    try {
      if (isNew) await TodosService.CreateTask(payload);
      else await TodosService.UpdateTask(payload);
      toasts.success(isNew ? "Task created" : "Task saved");
      onchanged?.();
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }

  async function toggleComplete() {
    if (!task || busy) return;
    busy = true;
    error = "";
    const wantDone = task.status !== "done";
    try {
      const t = wantDone ? await TodosService.CompleteTask(task.id) : await TodosService.UncompleteTask(task.id);
      task = t;
      input.status = t.status;
      input.projectId = t.projectId;
      input.columnId = t.columnId;
      boardId = t.boardId;
      if (t.projectId > 0) await loadBoards(t.projectId, t.boardId, false);
      void loadDependencies(t.id, t.projectId);
      toasts.success(wantDone ? "Task completed" : "Task reopened");
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }

  async function refreshDetail() {
    if (!task) return;
    try {
      task = await TodosService.GetTask(task.id);
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function addChecklist() {
    if (!task) return;
    const title = checklistDraft.trim();
    if (!title) return;
    try {
      await TodosService.AddChecklistItem(task.id, title);
      checklistDraft = "";
      await refreshDetail();
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function toggleChecklist(item: ChecklistItem) {
    try {
      await TodosService.UpdateChecklistItem({ ...item, done: !item.done });
      await refreshDetail();
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function deleteChecklist(item: ChecklistItem) {
    try {
      await TodosService.DeleteChecklistItem(item.id);
      await refreshDetail();
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function addComment() {
    if (!task) return;
    const body = commentDraft.trim();
    if (!body) return;
    try {
      await TodosService.AddComment(task.id, body);
      commentDraft = "";
      await refreshDetail();
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function deleteComment(c: Comment) {
    try {
      await TodosService.DeleteComment(c.id);
      await refreshDetail();
      onchanged?.();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function deleteTask() {
    if (!task || deleting) return;
    deleting = true;
    try {
      await TodosService.DeleteTask(task.id);
      toasts.success("Task deleted");
      onchanged?.();
      confirmDelete = false;
      onclose();
    } catch (e) {
      error = errorMessage(e);
      confirmDelete = false;
    } finally {
      deleting = false;
    }
  }

  function addTag(raw?: string) {
    const value = (raw ?? tagDraft).trim().replace(/,$/, "").trim();
    if (!value) {
      tagDraft = "";
      return;
    }
    const tags = input.tags ?? [];
    if (!tags.some((t) => t.toLowerCase() === value.toLowerCase())) {
      input.tags = [...tags, value];
    }
    tagDraft = "";
  }

  function removeTag(name: string) {
    input.tags = (input.tags ?? []).filter((t) => t !== name);
  }

  function onTagKey(e: KeyboardEvent) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addTag();
    } else if (e.key === "Backspace" && !tagDraft) {
      const tags = input.tags ?? [];
      if (tags.length > 0) input.tags = tags.slice(0, -1);
    }
  }

  function onTagInput() {
    if (tagDraft.endsWith(",")) addTag();
  }
</script>

<Modal title={modalTitle} onclose={busy ? () => {} : onclose} wide>
  {#if loading}
    <div class="space-y-3">
      <div class="h-10 w-full animate-pulse rounded-lg bg-surface2"></div>
      <div class="h-24 w-full animate-pulse rounded-lg bg-surface2"></div>
      <div class="grid gap-3 md:grid-cols-[1fr_230px]">
        <div class="h-32 animate-pulse rounded-lg bg-surface2"></div>
        <div class="h-32 animate-pulse rounded-lg bg-surface2"></div>
      </div>
    </div>
  {:else}
    <div class="grid gap-5 md:grid-cols-[minmax(0,1fr)_230px]">
      <!-- Main column -->
      <div class="min-w-0 space-y-4">
        <div>
          <label class="label" for="task-title">Title</label>
          <input id="task-title" class="input !text-[15px] !font-semibold" bind:value={input.title} placeholder="What needs to be done?" use:focusOnMount />
          {#if task && task.status === "done"}
            <p class="mt-1.5 text-[11px] text-ok">Completed {formatTimestamp(task.completedAt)}</p>
          {/if}
        </div>

        <div>
          <label class="label" for="task-notes">Notes</label>
          <textarea id="task-notes" class="input min-h-[94px] resize-y !py-2" bind:value={input.descriptionMd} placeholder="Add notes (Markdown)…"></textarea>
        </div>

        {#if task}
          <div>
            <div class="mb-1.5 flex items-center justify-between">
              <span class="label !mb-0">Checklist</span>
              {#if checklistItems.length > 0}<span class="text-[11px] text-muted">{doneCount}/{checklistItems.length}</span>{/if}
            </div>
            {#if checklistItems.length > 0}
              <div class="mb-2 h-1.5 overflow-hidden rounded-full bg-surface2">
                <div class="h-full rounded-full bg-ok transition-all" style="width:{Math.round((doneCount / checklistItems.length) * 100)}%"></div>
              </div>
              <div class="space-y-0.5">
                {#each checklistItems as item (item.id)}
                  <div class="group flex items-center gap-1.5 rounded-lg px-1 py-0.5 hover:bg-surface2/60">
                    <button
                      type="button"
                      class="-ml-1 flex h-8 w-8 shrink-0 items-center justify-center"
                      aria-label={item.done ? "Mark item not done" : "Mark item done"}
                      onclick={() => toggleChecklist(item)}
                    >
                      <span class="flex h-[18px] w-[18px] items-center justify-center rounded border transition {item.done ? 'border-ok bg-oksoft text-ok' : 'border-linestrong text-transparent hover:border-ok'}">
                        <Check size={11} />
                      </span>
                    </button>
                    <span class="flex-1 text-[12px] leading-snug {item.done ? 'text-muted line-through' : 'text-ink'}">{item.title}</span>
                    <button type="button" class="btn-ghost !h-8 !w-8 !px-0 opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100" aria-label="Delete checklist item" onclick={() => deleteChecklist(item)}>
                      <X size={13} />
                    </button>
                  </div>
                {/each}
              </div>
            {/if}
            <div class="mt-1.5 flex items-center gap-1.5">
              <Plus size={13} class="shrink-0 text-muted" />
              <input
                class="min-h-8 min-w-0 flex-1 bg-transparent py-1 text-[12px] text-ink outline-none placeholder:text-muted/70"
                bind:value={checklistDraft}
                placeholder="Add an item and press Enter"
                aria-label="Add checklist item"
                onkeydown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void addChecklist();
                  }
                }}
              />
              {#if checklistDraft.trim()}
                <button type="button" class="btn-ghost !h-8 !px-2" onclick={() => void addChecklist()}>Add</button>
              {/if}
            </div>
          </div>

          <div>
            <div class="mb-1.5 flex items-center justify-between">
              <span class="label !mb-0">Comments</span>
              <span class="text-[11px] text-muted">{comments.length}</span>
            </div>
            {#if comments.length > 0}
              <div class="mb-2 space-y-2">
                {#each comments as c (c.id)}
                  <div class="group rounded-lg border border-line bg-surface2/40 px-2.5 py-2">
                    <div class="flex items-center justify-between gap-2">
                      <span class="text-[11px] font-medium text-ink2">
                        {c.actor === "user" ? "You" : c.actor} · <span class="font-normal text-muted">{formatTimestamp(c.createdAt)}</span>
                      </span>
                      <button type="button" class="btn-ghost !h-8 !w-8 !px-0 opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100" aria-label="Delete comment" onclick={() => deleteComment(c)}>
                        <X size={13} />
                      </button>
                    </div>
                    <p class="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{c.body}</p>
                  </div>
                {/each}
              </div>
            {/if}
            <div class="flex items-center gap-1.5">
              <MessageSquare size={13} class="shrink-0 text-muted" />
              <input
                class="min-h-8 min-w-0 flex-1 bg-transparent py-1 text-[12px] text-ink outline-none placeholder:text-muted/70"
                bind:value={commentDraft}
                placeholder="Write a comment and press Enter"
                aria-label="Add comment"
                onkeydown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void addComment();
                  }
                }}
              />
              {#if commentDraft.trim()}
                <button type="button" class="btn-ghost !h-8 !px-2" onclick={() => void addComment()}>Post</button>
              {/if}
            </div>
          </div>

          <div>
            <div class="mb-1.5 flex items-center justify-between gap-2">
              <span class="label !mb-0 inline-flex items-center gap-1.5"><Link2 size={12} class="text-muted" /> Dependencies</span>
              <span class="text-[11px] text-muted">{blockedBy.length + blocks.length}</span>
            </div>
            {#if depsLoading}
              <div class="h-12 animate-pulse rounded-lg bg-surface2"></div>
            {:else}
              <div class="space-y-2">
                {#if blockedBy.length > 0}
                  <div>
                    <p class="mb-1 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Blocked by</p>
                    <div class="flex flex-wrap gap-1.5">
                      {#each visibleBlockedBy as d (d.id)}
                        <span class="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md border border-line bg-surface2/60 py-0.5 pl-2 pr-0.5 text-[11px] text-ink2">
                          <span class="min-w-0 truncate" title={d.dependsOnTitle}>{d.dependsOnTitle}</span>
                          <span class="shrink-0 {d.dependsOnStatus === "done" ? "chip-ok" : d.dependsOnStatus === "canceled" ? "chip-neutral" : "chip-warn"}">
                            {d.dependsOnStatus === "done" ? "Done" : d.dependsOnStatus === "canceled" ? "Canceled" : "Open"}
                          </span>
                          {#if d.dependsOnDueDate}
                            <span class="chip-neutral shrink-0"><Calendar size={10} /> {formatDay(d.dependsOnDueDate, d.dependsOnDueDate.slice(0, 4) !== todayISO().slice(0, 4))}</span>
                          {/if}
                          <button
                            type="button"
                            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted transition hover:bg-badsoft hover:text-bad disabled:opacity-40"
                            title={`Remove dependency on ${d.dependsOnTitle}`}
                            aria-label={`Remove dependency on ${d.dependsOnTitle}`}
                            disabled={depsBusy}
                            onclick={() => void removeDependency(d.id)}
                          >
                            <X size={11} />
                          </button>
                        </span>
                      {/each}
                    </div>
                    {#if blockedBy.length > 6}
                      <button
                        type="button"
                        class="mt-1.5 btn-ghost !h-8 !px-2 !text-[11px]"
                        onclick={() => (blockedExpanded = !blockedExpanded)}
                      >
                        {blockedExpanded ? "Show fewer" : `Show all ${blockedBy.length} blocked-by tasks`}
                      </button>
                    {/if}
                  </div>
                {/if}
                {#if blocks.length > 0}
                  <div>
                    <p class="mb-1 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Blocks</p>
                    <div class="flex flex-wrap gap-1.5">
                      {#each visibleBlocks as d (d.id)}
                        <span class="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md border border-line bg-surface2/60 py-0.5 pl-2 pr-0.5 text-[11px] text-ink2">
                          <span class="min-w-0 truncate" title={d.taskTitle}>{d.taskTitle}</span>
                          <span class="shrink-0 {d.taskStatus === "done" ? "chip-ok" : d.taskStatus === "canceled" ? "chip-neutral" : "chip-warn"}">
                            {d.taskStatus === "done" ? "Done" : d.taskStatus === "canceled" ? "Canceled" : "Open"}
                          </span>
                          {#if d.taskDueDate}
                            <span class="chip-neutral shrink-0"><Calendar size={10} /> {formatDay(d.taskDueDate, d.taskDueDate.slice(0, 4) !== todayISO().slice(0, 4))}</span>
                          {/if}
                          <button
                            type="button"
                            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted transition hover:bg-badsoft hover:text-bad disabled:opacity-40"
                            title={`Remove dependency for ${d.taskTitle}`}
                            aria-label={`Remove dependency for ${d.taskTitle}`}
                            disabled={depsBusy}
                            onclick={() => void removeDependency(d.id)}
                          >
                            <X size={11} />
                          </button>
                        </span>
                      {/each}
                    </div>
                    {#if blocks.length > 6}
                      <button
                        type="button"
                        class="mt-1.5 btn-ghost !h-8 !px-2 !text-[11px]"
                        onclick={() => (blocksExpanded = !blocksExpanded)}
                      >
                        {blocksExpanded ? "Show fewer" : `Show all ${blocks.length} blocked tasks`}
                      </button>
                    {/if}
                  </div>
                {/if}
                {#if blockedBy.length === 0 && blocks.length === 0}
                  <p class="text-[11px] text-muted">No dependencies yet.</p>
                {/if}
                {#if task.projectId > 0}
                  <div class="flex flex-wrap items-center gap-1.5">
                    <select
                      class="input !h-8 !min-w-0 !flex-1 !py-1 !text-xs"
                      value={depPick}
                      aria-label="Add blocking task"
                      disabled={depsBusy}
                      onchange={(e) => (depPick = Number((e.currentTarget as HTMLSelectElement).value))}
                    >
                      <option value={0}>Add blocker (must finish first)…</option>
                      {#each depChoices as c (c.id)}
                        <option value={c.id}>{c.title}{c.status === "done" ? " (done)" : ""}</option>
                      {/each}
                    </select>
                    <button type="button" class="btn-secondary btn-sm" disabled={depsBusy || depPick <= 0} onclick={() => void addDependency()}>
                      <Plus size={13} /> Add
                    </button>
                  </div>
                  {#if depChoices.length === 0}
                    <p class="text-[10px] text-muted">Add more tasks to this project to link dependencies.</p>
                  {/if}
                {:else}
                  <p class="text-[10px] text-muted">Move this task into a project to add dependencies here.</p>
                {/if}
              </div>
            {/if}
            {#if depsError}
              <p class="mt-1.5 rounded-lg border border-bad/30 bg-badsoft px-2.5 py-1.5 text-[11px] text-bad">{depsError}</p>
            {/if}
          </div>
        {:else}
          <p class="rounded-lg border border-dashed border-line px-3 py-3 text-[12px] text-muted">Save the task first to add a checklist and comments.</p>
        {/if}
      </div>

      <!-- Side column -->
      <div class="space-y-3.5">
        <div>
          <label class="label" for="task-project">Project</label>
          <select
            id="task-project"
            class="input !py-2 !text-[13px]"
            value={input.projectId}
            onchange={(e) => {
              input.projectId = Number((e.currentTarget as HTMLSelectElement).value);
              void onProjectChange();
            }}
          >
            <option value={0}>No project (todo)</option>
            {#each projects as p (p.id)}
              <option value={p.id}>{p.name}</option>
            {/each}
          </select>
        </div>

        {#if input.projectId > 0}
          {#if boards.length > 1}
            <div>
              <label class="label" for="task-board">Board</label>
              <select
                id="task-board"
                class="input !py-2 !text-[13px]"
                value={boardId}
                onchange={(e) => {
                  boardId = Number((e.currentTarget as HTMLSelectElement).value);
                  onBoardChange();
                }}
              >
                {#each boards as b (b.id)}
                  <option value={b.id}>{b.name}</option>
                {/each}
              </select>
            </div>
          {/if}
          {#if columns.length > 0}
            <div>
              <label class="label" for="task-column">Column</label>
              <select
                id="task-column"
                class="input !py-2 !text-[13px]"
                value={input.columnId}
                onchange={(e) => (input.columnId = Number((e.currentTarget as HTMLSelectElement).value))}
              >
                {#each columns as c (c.id)}
                  <option value={c.id}>{c.name}{c.isDone ? " (done)" : ""}</option>
                {/each}
              </select>
            </div>
          {/if}
        {/if}

        <div class="grid grid-cols-1 gap-2 min-[360px]:grid-cols-2">
          <div class="min-w-0">
            <label class="label" for="task-start">Start date</label>
            <input id="task-start" type="date" class="input !px-2 !py-2 !text-[12px]" aria-label="Start date" bind:value={input.startDate} />
          </div>
          <div class="min-w-0">
            <label class="label" for="task-due">Due date</label>
            <input id="task-due" type="date" class="input !px-2 !py-2 !text-[12px]" aria-label="Due date" bind:value={input.dueDate} />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-2 min-[360px]:grid-cols-2">
          <div class="min-w-0">
            <label class="label" for="task-time">Time</label>
            <input id="task-time" type="time" class="input !px-2 !py-2 !text-[12px]" aria-label="Due time" bind:value={input.dueTime} />
          </div>
          <div class="min-w-0">
            <label class="label" for="task-priority">Priority</label>
            <select
              id="task-priority"
              class="input !px-2 !py-2 !text-[12px]"
              value={input.priority}
              onchange={(e) => (input.priority = Number((e.currentTarget as HTMLSelectElement).value))}
            >
              {#each priorities as p (p.value)}
                <option value={p.value}>{p.label}</option>
              {/each}
            </select>
          </div>
        </div>

        <div>
          <label class="label" for="task-reminder">Reminder</label>
          <input id="task-reminder" type="datetime-local" class="input !px-2 !py-2 !text-[12px]" aria-label="Reminder" bind:value={reminderLocal} />
          <p class="mt-1 text-[10px] text-muted">Shows a notification while Persona is open.</p>
        </div>

        <div>
          <label class="label" for="task-repeat">Repeat</label>
          <select
            id="task-repeat"
            class="input !px-2 !py-2 !text-[12px]"
            value={input.repeatRule}
            onchange={(e) => (input.repeatRule = (e.currentTarget as HTMLSelectElement).value)}
          >
            {#each repeatOptions as r (r.value)}
              <option value={r.value}>{r.label}</option>
            {/each}
          </select>
        </div>

        <div>
          <label class="label" for="task-tags">Tags</label>
          {#if (input.tags ?? []).length > 0}
            <div class="mb-1.5 flex flex-wrap gap-1.5">
              {#each input.tags ?? [] as tag (tag)}
                <span class="chip-accent">
                  {tag}
                  <button type="button" class="-my-1.5 -mr-1.5 flex h-8 w-8 items-center justify-center rounded hover:bg-accent/15" aria-label={`Remove tag ${tag}`} onclick={() => removeTag(tag)}>
                    <X size={10} />
                  </button>
                </span>
              {/each}
            </div>
          {/if}
          <input
            id="task-tags"
            class="input !h-8 !px-2 !py-1 !text-[12px]"
            bind:value={tagDraft}
            list="task-tag-list"
            placeholder="Add tag, press Enter"
            onkeydown={onTagKey}
            oninput={onTagInput}
          />
          <datalist id="task-tag-list">
            {#each knownTags as t (t)}
              <option value={t}></option>
            {/each}
          </datalist>
        </div>

        {#if task}
          <div class="border-t border-line pt-3 text-[11px] leading-relaxed text-muted">
            <div>Created {formatTimestamp(task.createdAt)}</div>
            <div>Updated {formatTimestamp(task.updatedAt)}</div>
          </div>
        {/if}
      </div>
    </div>

    {#if error}
      <p class="mt-4 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  {/if}

  {#snippet footer()}
    <div class="flex items-center gap-1">
      {#if task}
        <button type="button" class="btn-danger" onclick={() => (confirmDelete = true)} disabled={busy}>
          <Trash2 size={13} /> Delete
        </button>
      {/if}
    </div>
    <div class="flex flex-wrap items-center gap-2">
      {#if task}
        <button type="button" class="btn-secondary" onclick={toggleComplete} disabled={busy}>
          {#if task.status === "done"}
            Reopen
          {:else}
            <Check size={14} /> Complete
          {/if}
        </button>
      {/if}
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="button" class="btn-accent" onclick={save} disabled={busy || loading}>
        {busy ? "Saving…" : isNew ? "Create task" : "Save"}
      </button>
    </div>
  {/snippet}
</Modal>

{#if confirmDelete && task}
  <ConfirmDialog
    title="Delete task"
    message={`Delete "${task.title}"? This cannot be undone.`}
    confirmLabel="Delete task"
    busy={deleting}
    onclose={() => (confirmDelete = false)}
    onconfirm={deleteTask}
  />
{/if}
