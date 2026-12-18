<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import { displayTitle, emptyNoteFilter, linkModuleLabel } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { FolderKanban, ListChecks, NotebookPen, Check, LoaderCircle } from "lucide-svelte";

  let {
    noteId,
    onclose,
    onsaved,
  }: {
    noteId: number;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  type Tab = "projects" | "todos" | "notes";
  interface Option {
    module: Tab;
    id: number;
    label: string;
    sub: string;
  }

  let tab = $state<Tab>("projects");
  let query = $state("");
  let loading = $state(true);
  let busy = $state(false);
  let error = $state("");
  let selected = $state<Option | null>(null);
  let projects = $state<Option[]>([]);
  let tasks = $state<Option[]>([]);
  let noteOptions = $state<Option[]>([]);

  const tabs: { id: Tab; label: string; icon: typeof FolderKanban }[] = [
    { id: "projects", label: "Projects", icon: FolderKanban },
    { id: "todos", label: "Tasks", icon: ListChecks },
    { id: "notes", label: "Notes", icon: NotebookPen },
  ];

  const options = $derived.by<Option[]>(() => {
    const source = tab === "projects" ? projects : tab === "todos" ? tasks : noteOptions;
    const q = query.trim().toLowerCase();
    if (!q) return source;
    return source.filter((o) => o.label.toLowerCase().includes(q) || o.sub.toLowerCase().includes(q));
  });

  onMount(() => {
    void load();
  });

  async function load() {
    loading = true;
    error = "";
    try {
      const [projs, tsks, notes] = await Promise.all([
        ProjectsService.ListProjects({ status: "", search: "", category: "", tag: "" }),
        TodosService.ListTasks({
          view: "all",
          projectId: 0,
          boardId: 0,
          columnId: 0,
          tag: "",
          priority: 0,
          search: "",
          today: "",
        }),
        NotesService.ListNotes(emptyNoteFilter({ view: "all" })),
      ]);
      projects = (projs ?? []).map((p) => ({
        module: "projects",
        id: p.id,
        label: p.name,
        sub: p.status || "project",
      }));
      tasks = (tsks ?? []).map((t) => ({
        module: "todos",
        id: t.id,
        label: t.title,
        sub: t.projectName || "Standalone task",
      }));
      noteOptions = (notes ?? [])
        .filter((n) => n.id !== noteId)
        .map((n) => ({
          module: "notes",
          id: n.id,
          label: displayTitle(n),
          sub: n.type === "brainstorm" ? "Brainstorm board" : "Note",
        }));
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  function setTab(next: Tab) {
    tab = next;
    selected = null;
    query = "";
  }

  async function submit() {
    if (!selected || busy) return;
    busy = true;
    error = "";
    try {
      await NotesService.AddNoteLink(noteId, selected.module, selected.id, selected.label);
      toasts.success(`Linked to ${linkModuleLabel(selected.module).toLowerCase()} "${selected.label}"`);
      onsaved?.();
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title="Link to a record"
  subtitle="Attach a project, task or another note to this note."
  onclose={busy ? () => {} : onclose}
  wide
>
  <div class="space-y-3">
    <div class="flex items-center gap-1 rounded-lg border border-line bg-surface2/50 p-0.5" role="tablist" aria-label="Record type">
      {#each tabs as t (t.id)}
        {@const TIcon = t.icon}
        <button
          type="button"
          role="tab"
          aria-selected={tab === t.id}
          class="inline-flex h-8 flex-1 items-center justify-center gap-1.5 rounded-md px-2 text-xs font-medium transition {tab === t.id ? 'bg-surface text-ink shadow-card' : 'text-muted hover:text-ink'}"
          onclick={() => setTab(t.id)}
        >
          <TIcon size={14} /> {t.label}
        </button>
      {/each}
    </div>

    <input
      class="input !py-2 !text-[13px]"
      placeholder="Filter by name…"
      aria-label="Filter records"
      bind:value={query}
      use:focusOnMount
    />

    <div class="max-h-[260px] min-h-[160px] overflow-y-auto rounded-lg border border-line bg-surface">
      {#if loading}
        <div class="flex items-center justify-center gap-2 py-10 text-[12px] text-muted">
          <LoaderCircle size={15} class="animate-spin" /> Loading records…
        </div>
      {:else if error && options.length === 0}
        <p class="px-3 py-4 text-[12px] text-bad">{error}</p>
      {:else if options.length === 0}
        <p class="px-3 py-6 text-center text-[12px] text-muted">
          {tab === "projects" ? "No projects found." : tab === "todos" ? "No open tasks found." : "No other notes found."}
        </p>
      {:else}
        <div class="divide-y divide-line">
          {#each options as o (`${o.module}-${o.id}`)}
            <button
              type="button"
              class="flex w-full items-center gap-2.5 px-3 py-2 text-left transition {selected?.module === o.module && selected?.id === o.id ? 'bg-rosesoft' : 'hover:bg-surface2'}"
              aria-pressed={selected?.module === o.module && selected?.id === o.id}
              onclick={() => (selected = o)}
            >
              <span class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border {selected?.module === o.module && selected?.id === o.id ? 'border-rose bg-rose text-white' : 'border-linestrong'}">
                {#if selected?.module === o.module && selected?.id === o.id}<Check size={11} />{/if}
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[13px] font-medium text-ink">{o.label}</span>
                <span class="block truncate text-[11px] text-muted">{o.sub} · #{o.id}</span>
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    {#if error && options.length > 0}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </div>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={submit} disabled={!selected || busy}>
        {busy ? "Linking…" : "Add link"}
      </button>
    </div>
  {/snippet}
</Modal>
