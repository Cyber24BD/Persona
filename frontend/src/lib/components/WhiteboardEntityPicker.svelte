<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import * as HabitsService from "../../../bindings/persona/habitsservice";
  import * as ScheduleService from "../../../bindings/persona/scheduleservice";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import { entityKey, moduleInfo, type PickedEntity } from "../whiteboard";
  import { formatDate } from "../format";
  import type { IconComponent } from "../nav";
  import {
    FolderKanban,
    ListChecks,
    Flame,
    GraduationCap,
    NotebookPen,
    CalendarDays,
    Briefcase,
    Search,
    Check,
    LoaderCircle,
    RefreshCw,
  } from "lucide-svelte";

  let {
    mode = "multiple",
    onpick,
    onclose,
  }: {
    mode?: "multiple" | "single";
    onpick: (items: PickedEntity[]) => void;
    onclose: () => void;
  } = $props();

  const moduleOrder = [
    "projects",
    "todos",
    "skills",
    "notes",
    "habits",
    "schedule",
    "business_client",
    "business_deal",
    "business_invoice",
    "business_product",
  ];

  const moduleIcons: Record<string, IconComponent> = {
    projects: FolderKanban,
    todos: ListChecks,
    habits: Flame,
    skills: GraduationCap,
    notes: NotebookPen,
    schedule: CalendarDays,
    business_client: Briefcase,
    business_deal: Briefcase,
    business_invoice: Briefcase,
    business_product: Briefcase,
  };

  const moduleTabs: { id: string; label: string }[] = [
    { id: "all", label: "All" },
    { id: "projects", label: "Projects" },
    { id: "todos", label: "Tasks" },
    { id: "skills", label: "Skills" },
    { id: "notes", label: "Notes" },
    { id: "habits", label: "Habits" },
    { id: "schedule", label: "Schedule" },
    { id: "business_client", label: "Clients" },
    { id: "business_deal", label: "Deals" },
    { id: "business_invoice", label: "Invoices" },
    { id: "business_product", label: "Products" },
  ];

  let items = $state<PickedEntity[]>([]);
  let loading = $state(true);
  let loadError = $state("");
  let query = $state("");
  let activeTab = $state("all");
  let selectedKeys = $state<string[]>([]);
  let requestId = 0;

  const counts = $derived.by(() => {
    const map: Record<string, number> = { all: items.length };
    for (const it of items) map[it.module] = (map[it.module] ?? 0) + 1;
    return map;
  });

  const visibleTabs = $derived(moduleTabs.filter((t) => t.id === "all" || (counts[t.id] ?? 0) > 0));

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    return items.filter((it) => {
      if (activeTab !== "all" && it.module !== activeTab) return false;
      if (!q) return true;
      return (
        it.label.toLowerCase().includes(q) ||
        (it.subtitle ?? "").toLowerCase().includes(q) ||
        moduleInfo(it.module).label.toLowerCase().includes(q)
      );
    });
  });

  const selectedItems = $derived.by(() => {
    const set = new Set(selectedKeys);
    return items.filter((it) => set.has(entityKey(it)));
  });

  async function loadEntities() {
    const req = ++requestId;
    loading = true;
    loadError = "";
    const out: PickedEntity[] = [];
    let failed = 0;

    async function run(fn: () => Promise<void>) {
      try {
        await fn();
      } catch {
        failed++;
      }
    }

    const now = new Date();
    const start = new Date(now);
    start.setMonth(start.getMonth() - 2);
    const end = new Date(now);
    end.setMonth(end.getMonth() + 6);

    await Promise.all([
      run(async () => {
        const list = (await ProjectsService.ListProjects({ status: "", search: "", category: "", tag: "" })) ?? [];
        for (const p of list) {
          out.push({
            module: "projects",
            id: p.id,
            label: p.name,
            subtitle: `Project · ${p.status || "active"}`,
          });
        }
      }),
      run(async () => {
        const list =
          (await TodosService.ListTasks({
            view: "all",
            projectId: 0,
            boardId: 0,
            columnId: 0,
            tag: "",
            priority: 0,
            search: "",
            today: "",
          })) ?? [];
        for (const t of list) {
          out.push({
            module: "todos",
            id: t.id,
            label: t.title,
            subtitle: t.projectName ? `Task · ${t.projectName}` : "Task",
          });
        }
      }),
      run(async () => {
        const list =
          (await SkillsService.ListSkills({
            status: "",
            category: "",
            search: "",
            includeArchived: false,
          })) ?? [];
        for (const s of list) {
          out.push({
            module: "skills",
            id: s.id,
            label: s.name,
            subtitle: s.category ? `Skill · ${s.category}` : "Skill",
          });
        }
      }),
      run(async () => {
        const list =
          (await NotesService.ListNotes({
            view: "all",
            notebookId: 0,
            noNotebook: false,
            tag: "",
            type: "",
            search: "",
          })) ?? [];
        for (const n of list) {
          out.push({
            module: "notes",
            id: n.id,
            label: n.title || "Untitled note",
            subtitle:
              n.type === "brainstorm"
                ? "Brainstorm board"
                : n.notebookName
                  ? `Note · ${n.notebookName}`
                  : "Note",
          });
        }
      }),
      run(async () => {
        const list = (await HabitsService.ListHabits(false)) ?? [];
        for (const h of list) {
          out.push({
            module: "habits",
            id: h.id,
            label: h.name,
            subtitle: h.kind === "avoid" ? "Habit · avoid" : "Habit",
          });
        }
      }),
      run(async () => {
        const list =
          (await ScheduleService.ListEvents({
            start: start.toISOString(),
            end: end.toISOString(),
            bookIds: null,
            includeHidden: true,
            search: "",
            category: "",
          })) ?? [];
        const seen = new Set<number>();
        for (const ev of list) {
          if (seen.has(ev.eventId)) continue;
          seen.add(ev.eventId);
          out.push({
            module: "schedule",
            id: ev.eventId,
            label: ev.title || "Untitled event",
            subtitle: `Event · ${formatDate(ev.startAt)}`,
          });
        }
      }),
      run(async () => {
        const list = (await BusinessService.ListClients({ search: "", status: "", kind: "" })) ?? [];
        for (const c of list) {
          out.push({
            module: "business_client",
            id: c.id,
            label: c.name,
            subtitle: c.company ? `Client · ${c.company}` : "Client",
          });
        }
      }),
      run(async () => {
        const list =
          (await BusinessService.ListDeals({
            stageId: 0,
            clientId: 0,
            status: "all",
            search: "",
          })) ?? [];
        for (const d of list) {
          out.push({
            module: "business_deal",
            id: d.id,
            label: d.title,
            subtitle: d.stageName ? `Deal · ${d.stageName}` : "Deal",
          });
        }
      }),
      run(async () => {
        const list =
          (await BusinessService.ListInvoices({ status: "", clientId: 0, search: "" })) ?? [];
        for (const inv of list) {
          out.push({
            module: "business_invoice",
            id: inv.id,
            label: `${inv.number}${inv.clientName ? ` · ${inv.clientName}` : ""}`,
            subtitle: `Invoice · ${inv.status}`,
          });
        }
      }),
      run(async () => {
        const list =
          (await BusinessService.ListProducts({ search: "", includeInactive: false })) ?? [];
        for (const p of list) {
          out.push({
            module: "business_product",
            id: p.id,
            label: p.name,
            subtitle: p.unit ? `Product · ${p.unit}` : "Product",
          });
        }
      }),
    ]);

    if (req !== requestId) return;
    out.sort((a, b) => {
      const mo = moduleOrder.indexOf(a.module) - moduleOrder.indexOf(b.module);
      if (mo !== 0) return mo;
      return a.label.localeCompare(b.label);
    });
    items = out;
    if (out.length === 0 && failed > 0) {
      loadError = "Could not load your workspace records. Try again.";
    }
    loading = false;
  }

  onMount(() => {
    void loadEntities();
  });

  function isSelected(it: PickedEntity): boolean {
    return selectedKeys.includes(entityKey(it));
  }

  function toggle(it: PickedEntity) {
    const key = entityKey(it);
    if (mode === "single") {
      selectedKeys = [key];
      return;
    }
    if (selectedKeys.includes(key)) {
      selectedKeys = selectedKeys.filter((k) => k !== key);
    } else {
      selectedKeys = [...selectedKeys, key];
    }
  }

  function confirm() {
    const picked = selectedItems;
    if (picked.length === 0) return;
    if (mode === "single") onpick([picked[0]]);
    else onpick(picked);
  }
</script>

<Modal
  title={mode === "single" ? "Link a Persona record" : "Add from Persona"}
  subtitle={mode === "single"
    ? "Pick the business record, project, skill, task or note this card should follow."
    : "Drop live linked cards onto the canvas. They stay connected to the record and show its current name."}
  {onclose}
  wide
>
  <div class="space-y-3">
    <div class="flex items-center gap-2">
      <div class="relative flex-1">
        <Search size={15} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
        <input
          class="input !pl-9"
          placeholder="Search projects, tasks, skills, clients, notes…"
          bind:value={query}
          aria-label="Search workspace records"
        />
      </div>
      <button
        type="button"
        class="icon-btn"
        title="Refresh records"
        aria-label="Refresh records"
        onclick={() => void loadEntities()}
        disabled={loading}
      >
        <RefreshCw size={15} class={loading ? "animate-spin" : ""} />
      </button>
    </div>

    <div class="flex gap-1 overflow-x-auto pb-0.5">
      {#each visibleTabs as tab (tab.id)}
        <button
          type="button"
          class="min-h-8 shrink-0 rounded-full border px-3 py-1 text-[12px] font-medium transition
            {activeTab === tab.id
              ? 'border-accent/40 bg-accentsoft text-accent'
              : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
          onclick={() => (activeTab = tab.id)}
        >
          {tab.label}
          <span class="ml-1 tabular-nums opacity-60">{counts[tab.id] ?? 0}</span>
        </button>
      {/each}
    </div>

    <div class="max-h-[44vh] min-h-[220px] overflow-y-auto rounded-[10px] border border-line bg-surface2/30 p-1.5">
      {#if loading}
        <div class="flex flex-col items-center justify-center gap-2 py-14 text-muted">
          <LoaderCircle size={22} class="animate-spin" />
          <span class="text-[12px]">Loading your workspace…</span>
        </div>
      {:else if loadError}
        <div class="flex flex-col items-center justify-center gap-3 py-12 text-center">
          <p class="text-[13px] text-muted">{loadError}</p>
          <button type="button" class="btn-secondary btn-sm" onclick={() => void loadEntities()}>Try again</button>
        </div>
      {:else if filtered.length === 0}
        <div class="flex flex-col items-center justify-center gap-2 py-14 text-center text-muted">
          <Search size={20} />
          <span class="text-[13px]">
            {items.length === 0 ? "Nothing in Persona yet — create a project, task or client first." : "No records match this search."}
          </span>
        </div>
      {:else}
        <div class="grid gap-1 sm:grid-cols-2">
          {#each filtered as it (entityKey(it))}
            {@const meta = moduleInfo(it.module)}
            {@const Icon = moduleIcons[it.module] ?? Briefcase}
            {@const active = isSelected(it)}
            <button
              type="button"
              class="flex items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left transition
                {active ? 'border-accent/45 bg-surface shadow-card' : 'border-transparent hover:border-line hover:bg-surface'}"
              onclick={() => toggle(it)}
            >
              <span
                class="flex h-8 w-8 shrink-0 items-center justify-center rounded-[7px]"
                style="background:{meta.soft}; color:{meta.color}"
              >
                <Icon size={15} />
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[13px] font-medium text-ink">{it.label}</span>
                <span class="block truncate text-[11px] text-muted">{it.subtitle}</span>
              </span>
              <span
                class="flex h-5 w-5 shrink-0 items-center justify-center rounded-md border transition
                  {active ? 'border-accent bg-accent text-white' : 'border-line bg-surface text-transparent'}"
              >
                <Check size={12} strokeWidth={3} />
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if selectedKeys.length === 0}
        Nothing selected
      {:else if mode === "single"}
        {selectedItems[0]?.label ?? "1 record selected"}
      {:else}
        {selectedKeys.length} {selectedKeys.length === 1 ? "record" : "records"} selected
      {/if}
    </div>
    <div class="flex items-center gap-2">
      <button type="button" class="btn-secondary" onclick={onclose}>Cancel</button>
      <button type="button" class="btn-accent" disabled={selectedKeys.length === 0} onclick={confirm}>
        {mode === "single" ? "Link card" : selectedKeys.length > 1 ? `Add ${selectedKeys.length} cards` : "Add card"}
      </button>
    </div>
  {/snippet}
</Modal>
