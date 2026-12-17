<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { Project, ProjectInput } from "../../../bindings/persona/internal/modules/projects/models";
  import { projectColors, projectIcons, projectIcon, projectStatuses, tint } from "../projectStyle";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check } from "lucide-svelte";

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
  let color = $state(initial?.color ?? projectColors[0]);
  let icon = $state(initial?.icon ?? "folder");
  let status = $state(initial?.status ?? "active");
  let startDate = $state(initial?.startDate ?? "");
  let dueDate = $state(initial?.dueDate ?? "");
  let pinned = $state(initial?.pinned ?? false);
  let busy = $state(false);
  let error = $state("");

  const isEdit = initial != null;
  const PreviewIcon = $derived(projectIcon(icon));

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
      color,
      icon,
      status,
      startDate: startDate || "",
      dueDate: dueDate || "",
      clientId: initial?.clientId ?? 0,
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
      <label class="label" for="project-description">Description</label>
      <textarea id="project-description" class="input min-h-[78px] resize-y !py-2" bind:value={descriptionMd} placeholder="What is this project about?"></textarea>
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <span class="label">Color</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each projectColors as c (c)}
            <button
              type="button"
              class="flex h-7 w-7 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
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

    <div class="grid gap-4 sm:grid-cols-3">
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
      <div>
        <label class="label" for="project-start">Start date</label>
        <input id="project-start" type="date" class="input !px-2.5 !py-2 !text-[12px]" bind:value={startDate} />
      </div>
      <div>
        <label class="label" for="project-due">Due date</label>
        <input id="project-due" type="date" class="input !px-2.5 !py-2 !text-[12px]" bind:value={dueDate} />
      </div>
    </div>

    <label class="flex cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" class="accent-[var(--accent)]" bind:checked={pinned} />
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
