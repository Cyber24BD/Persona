<script lang="ts">
  import { untrack } from "svelte";
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import ArticleEditor from "./ArticleEditor.svelte";
  import ProjectTagInput from "./ProjectTagInput.svelte";
  import BusinessClientModal from "./BusinessClientModal.svelte";
  import { focusOnMount } from "../actions";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Project, ProjectInput } from "../../../bindings/persona/internal/modules/projects/models";
  import type { Client } from "../../../bindings/persona/internal/modules/business/models";
  import { projectColors, projectIcons, projectIcon, projectStatuses, tint } from "../projectStyle";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check, Plus, Building2 } from "lucide-svelte";

  let {
    project = null,
    onclose,
    onsaved,
  }: {
    project?: Project | null;
    onclose: () => void;
    onsaved: (p: Project) => void;
  } = $props();

  const initial = untrack(() => project);
  let name = $state(initial?.name ?? "");
  let descriptionMd = $state(initial?.descriptionMd ?? "");
  let category = $state(initial?.category ?? "General");
  let tags = $state<string[]>([...(initial?.tags ?? [])]);
  let clientId = $state(initial?.clientId ?? 0);
  let color = $state(initial?.color ?? projectColors[0]);
  let icon = $state(initial?.icon ?? "folder");
  let status = $state(initial?.status ?? "active");
  let startDate = $state(initial?.startDate ?? "");
  let dueDate = $state(initial?.dueDate ?? "");
  let pinned = $state(initial?.pinned ?? false);
  let busy = $state(false);
  let error = $state("");

  let clients = $state<Client[]>([]);
  let categories = $state<string[]>([]);
  let showNewClient = $state(false);

  const isEdit = initial != null;
  const PreviewIcon = $derived(projectIcon(icon));
  const selectedClient = $derived(clients.find((c) => c.id === clientId) ?? null);

  onMount(() => {
    void loadOptions();
  });

  async function loadOptions() {
    try {
      categories = (await ProjectsService.ListProjectCategories()) ?? [];
    } catch {
      // keep the previous list
    }
    try {
      clients = (await BusinessService.ListClients({ search: "", status: "", kind: "" })) ?? [];
    } catch {
      // keep the previous list
    }
  }

  function onClientCreated(c: Client) {
    clients = [...clients.filter((x) => x.id !== c.id), c];
    clientId = c.id;
    showNewClient = false;
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Project name is required.";
      return;
    }
    busy = true;
    error = "";
    const payload: ProjectInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      descriptionMd: descriptionMd.trim(),
      category: category.trim() || "General",
      tags: tags.map((t) => t.trim()).filter(Boolean),
      color,
      icon,
      status,
      startDate: startDate || "",
      dueDate: dueDate || "",
      clientId,
      pinned,
    };
    try {
      const saved = isEdit ? await ProjectsService.UpdateProject(payload) : await ProjectsService.CreateProject(payload);
      toasts.success(isEdit ? "Project saved" : "Project created");
      onsaved(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={isEdit ? "Edit project" : "New project"} subtitle={isEdit ? "" : "A new project starts with a board: To Do, Doing and Done."} onclose={busy ? () => {} : onclose} wide>
  <form class="space-y-4" onsubmit={save}>
    <div class="flex items-start gap-3">
      <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl" style="background:{tint(color)};color:{color}">
        <PreviewIcon size={21} />
      </span>
      <div class="min-w-0 flex-1">
        <label class="label" for="project-name">Name</label>
        <input id="project-name" class="input" bind:value={name} placeholder="For example: Website redesign" use:focusOnMount />
      </div>
    </div>

    <div>
      <div class="mb-1.5 flex items-baseline justify-between gap-2">
        <label class="label !mb-0" for="project-description">Description</label>
        <span class="text-[11px] text-muted">Article editor · images &amp; video · shown on the About tab</span>
      </div>
      <ArticleEditor
        id="project-description"
        bind:value={descriptionMd}
        minHeight={170}
        placeholder="What is this project about? Add goals, scope, links, images or embedded videos."
        ariaLabel="Project description"
      />
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="project-category">Category</label>
        <input id="project-category" class="input !py-2 !text-[13px]" list="project-category-options" bind:value={category} placeholder="General" />
        <datalist id="project-category-options">
          {#each categories as cat (cat)}
            <option value={cat}></option>
          {/each}
        </datalist>
      </div>
      <div>
        <label class="label" for="project-status">Status</label>
        <select id="project-status" class="input !py-2 !text-[13px]" value={status} onchange={(e) => (status = (e.currentTarget as HTMLSelectElement).value)}>
          {#each projectStatuses as s (s.value)}
            {#if s.value !== "archived"}
              <option value={s.value}>{s.label}</option>
            {/if}
          {/each}
        </select>
      </div>
    </div>

    <div>
      <label class="label" for="project-tags">Tags</label>
      <ProjectTagInput id="project-tags" bind:tags />
    </div>

    <div>
      <div class="mb-1.5 flex items-center justify-between gap-2">
        <label class="label !mb-0" for="project-client">Client</label>
        <button type="button" class="btn-ghost !h-8 !px-1.5" onclick={() => (showNewClient = true)}>
          <Plus size={13} /> New client
        </button>
      </div>
      <select
        id="project-client"
        class="input !py-2 !text-[13px]"
        value={clientId}
        onchange={(e) => (clientId = Number((e.currentTarget as HTMLSelectElement).value))}
      >
        <option value={0}>No client linked</option>
        {#each clients as c (c.id)}
          <option value={c.id}>{c.name}{c.company ? ` · ${c.company}` : ""}</option>
        {/each}
      </select>
      {#if selectedClient}
        <div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11px] text-muted">
          <span class="inline-flex items-center gap-1.5 font-medium text-ink2">
            <Building2 size={12} /> {selectedClient.company || selectedClient.name}
          </span>
          {#if selectedClient.email}<span>{selectedClient.email}</span>{/if}
          {#if selectedClient.phone}<span>{selectedClient.phone}</span>{/if}
        </div>
      {:else if clients.length === 0}
        <p class="mt-1.5 text-[11px] text-muted">Clients come from the Business module. Add one here or there.</p>
      {/if}
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <span class="label">Color</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each projectColors as c (c)}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
              style="background:{c};--tw-ring-color:{c}"
              aria-label={`Color ${c}`}
              aria-pressed={color === c}
              onclick={() => (color = c)}
            >
              {#if color === c}<Check size={13} class="text-white" />{/if}
            </button>
          {/each}
        </div>
      </div>
      <div>
        <span class="label">Icon</span>
        <div class="flex flex-wrap gap-1.5">
          {#each projectIcons as it (it.id)}
            {@const ItIcon = it.icon}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-lg border transition {icon === it.id ? 'border-accent/50 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
              title={it.label}
              aria-label={it.label}
              aria-pressed={icon === it.id}
              onclick={() => (icon = it.id)}
            >
              <ItIcon size={15} />
            </button>
          {/each}
        </div>
      </div>
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="project-start">Start date</label>
        <input id="project-start" type="date" class="input !px-2.5 !py-2 !text-[12px]" aria-label="Start date" bind:value={startDate} />
      </div>
      <div>
        <label class="label" for="project-due">Due date</label>
        <input id="project-due" type="date" class="input !px-2.5 !py-2 !text-[12px]" aria-label="Due date" bind:value={dueDate} />
      </div>
    </div>

    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" class="accent-[var(--accent)]" aria-label="Pin this project" bind:checked={pinned} />
      Pin this project to the top of the list
    </label>

    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>{busy ? "Saving…" : isEdit ? "Save project" : "Create project"}</button>
    </div>
  {/snippet}
</Modal>

{#if showNewClient}
  <BusinessClientModal onclose={() => (showNewClient = false)} onsaved={onClientCreated} />
{/if}
