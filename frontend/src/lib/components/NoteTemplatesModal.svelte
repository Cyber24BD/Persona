<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import MarkdownView from "./MarkdownView.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { Note, NoteTemplate, NoteTemplateInput } from "../../../bindings/persona/internal/modules/notes/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Copy, FileText, LoaderCircle, Pencil, Plus, Save, Trash2, WandSparkles } from "lucide-svelte";

  const placeholderHelp = "Start notes faster with built-in and custom templates. Placeholders {{title}}, {{date}}, {{time}}, {{datetime}}, {{week_start}} and {{weekday}} are filled when you create a note.";
  const bodyPlaceholder = "# {{title}}\n\nDate: {{date}}\n\n## Notes\n- ";

  let {
    notebookId = 0,
    onclose,
    onuse,
  }: {
    notebookId?: number;
    onclose: () => void;
    onuse: (note: Note) => void;
  } = $props();

  let templates = $state<NoteTemplate[]>([]);
  let loading = $state(true);
  let error = $state("");
  let selectedId = $state<number | null>(null);
  let editing = $state(false);
  let draft = $state<NoteTemplateInput>(blankDraft());
  let tagsDraft = $state("");
  let saving = $state(false);
  let using = $state(false);
  let formError = $state("");
  let deleting = $state<NoteTemplate | null>(null);
  let deleteBusy = $state(false);

  const selected = $derived(templates.find((t) => t.id === selectedId) ?? null);

  const previewMd = $derived.by(() => {
    if (editing) return renderPreview(draft.bodyMd, draft.name || "Untitled template");
    if (!selected) return "";
    return renderPreview(selected.bodyMd, selected.name);
  });

  function blankDraft(): NoteTemplateInput {
    return {
      id: 0,
      name: "",
      description: "",
      icon: "file-text",
      color: "#b83a6b",
      type: "note",
      bodyMd: "",
      tags: [],
      position: 0,
    };
  }

  function renderPreview(body: string, title: string): string {
    const now = new Date();
    const y = now.getFullYear();
    const m = String(now.getMonth() + 1).padStart(2, "0");
    const d = String(now.getDate()).padStart(2, "0");
    const hh = String(now.getHours()).padStart(2, "0");
    const mm = String(now.getMinutes()).padStart(2, "0");
    const date = `${y}-${m}-${d}`;
    const offset = (now.getDay() + 6) % 7;
    const wsDate = new Date(now);
    wsDate.setDate(now.getDate() - offset);
    const ws = `${wsDate.getFullYear()}-${String(wsDate.getMonth() + 1).padStart(2, "0")}-${String(wsDate.getDate()).padStart(2, "0")}`;
    const weekday = now.toLocaleDateString(undefined, { weekday: "long" });
    return body.replace(/\{\{\s*(title|date|time|datetime|week_start|weekday)\s*\}\}/gi, (_, token: string) => {
      switch (token.toLowerCase()) {
        case "title":
          return title || "Untitled note";
        case "date":
          return date;
        case "time":
          return `${hh}:${mm}`;
        case "datetime":
          return `${date} ${hh}:${mm}`;
        case "week_start":
          return ws;
        case "weekday":
          return weekday;
        default:
          return "";
      }
    });
  }

  async function load(selectId?: number) {
    loading = true;
    error = "";
    try {
      templates = (await NotesService.ListNoteTemplates()) ?? [];
      if (selectId != null && templates.some((t) => t.id === selectId)) {
        selectedId = selectId;
      } else if (selectedId == null || !templates.some((t) => t.id === selectedId)) {
        selectedId = templates[0]?.id ?? null;
      }
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  function startNew() {
    draft = blankDraft();
    draft.position = templates.length + 1;
    tagsDraft = "";
    formError = "";
    editing = true;
    selectedId = null;
  }

  function startEdit(tpl: NoteTemplate) {
    draft = {
      id: tpl.id,
      name: tpl.name,
      description: tpl.description,
      icon: tpl.icon || "file-text",
      color: tpl.color || "#b83a6b",
      type: tpl.type || "note",
      bodyMd: tpl.bodyMd,
      tags: [...(tpl.tags ?? [])],
      position: tpl.position,
    };
    tagsDraft = (tpl.tags ?? []).join(", ");
    formError = "";
    editing = true;
  }

  function duplicate(tpl: NoteTemplate) {
    draft = {
      id: 0,
      name: `${tpl.name} copy`,
      description: tpl.description,
      icon: tpl.icon || "file-text",
      color: tpl.color || "#b83a6b",
      type: tpl.type || "note",
      bodyMd: tpl.bodyMd,
      tags: [...(tpl.tags ?? [])],
      position: templates.length + 1,
    };
    tagsDraft = (tpl.tags ?? []).join(", ");
    formError = "";
    editing = true;
    selectedId = null;
  }

  async function saveTemplate(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    if (!draft.name.trim()) {
      formError = "Template name is required";
      return;
    }
    saving = true;
    formError = "";
    try {
      const payload: NoteTemplateInput = {
        ...draft,
        name: draft.name.trim(),
        description: draft.description.trim(),
        tags: tagsDraft
          .split(",")
          .map((t) => t.trim())
          .filter(Boolean),
      };
      const saved = await NotesService.SaveNoteTemplate(payload);
      editing = false;
      toasts.success("Template saved");
      await load(saved.id);
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function useTemplate(tpl: NoteTemplate | null) {
    if (!tpl || using) return;
    using = true;
    try {
      const created = await NotesService.CreateNoteFromTemplate({
        templateId: tpl.id,
        title: "",
        notebookId,
        tags: [],
      });
      toasts.success(`Created "${tpl.name}" note`);
      onuse(created);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      using = false;
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const name = deleting.name;
      await NotesService.DeleteNoteTemplate(deleting.id);
      deleting = null;
      toasts.success(`Template "${name}" deleted`);
      await load();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  onMount(() => {
    void load();
  });
</script>

<Modal
  title="Note templates"
  subtitle={placeholderHelp}
  onclose={onclose}
  wide
>
  <div class="space-y-3">
    {#if loading}
      <div class="flex items-center justify-center gap-2 py-12 text-xs text-muted">
        <LoaderCircle size={15} class="animate-spin" /> Loading templates…
      </div>
    {:else if error}
      <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</div>
    {:else if editing}
      <form class="space-y-3" onsubmit={saveTemplate}>
        {#if formError}
          <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{formError}</div>
        {/if}
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="tpl-name">Name</label>
            <input id="tpl-name" class="input !h-9 text-xs" maxlength="120" bind:value={draft.name} placeholder="e.g. Client call notes" />
          </div>
          <div>
            <label class="label" for="tpl-desc">Description</label>
            <input id="tpl-desc" class="input !h-9 text-xs" maxlength="500" bind:value={draft.description} placeholder="Short summary shown in the template list" />
          </div>
          <div class="flex items-center gap-3">
            <div>
              <label class="mb-1 block text-[10px] uppercase tracking-[0.08em] text-muted" for="tpl-type">Type</label>
              <select id="tpl-type" class="input !h-9 !w-auto text-xs" bind:value={draft.type}>
                <option value="note">Note</option>
                <option value="brainstorm">Brainstorm board</option>
              </select>
            </div>
            <div>
              <label class="mb-1 block text-[10px] uppercase tracking-[0.08em] text-muted" for="tpl-color">Color</label>
              <input id="tpl-color" type="color" class="h-9 w-12 cursor-pointer rounded border border-line bg-surface p-0.5" bind:value={draft.color} />
            </div>
          </div>
          <div>
            <label class="label" for="tpl-tags">Default tags</label>
            <input id="tpl-tags" class="input !h-9 text-xs" bind:value={tagsDraft} placeholder="comma separated, e.g. client, calls" />
          </div>
        </div>
        <div>
          <label class="label" for="tpl-body">Template body (Markdown)</label>
          <textarea
            id="tpl-body"
            class="input min-h-[170px] resize-y font-mono text-[12px] leading-relaxed"
            bind:value={draft.bodyMd}
            placeholder={bodyPlaceholder}
          ></textarea>
        </div>
        <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2.5">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Preview</span>
            <span class="text-[10px] text-muted">{draft.type === "brainstorm" ? "Brainstorm body is optional" : "Rendered with today's date"}</span>
          </div>
          <div class="mt-2 max-h-[160px] overflow-y-auto rounded-md border border-line bg-surface px-3 py-2">
            {#if previewMd.trim()}
              <MarkdownView content={previewMd} />
            {:else}
              <p class="text-[11.5px] text-muted">No body yet.</p>
            {/if}
          </div>
        </div>
        <div class="flex flex-wrap items-center justify-end gap-2 border-t border-line pt-3">
          <button type="button" class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => (editing = false)} disabled={saving}>Cancel</button>
          <button type="submit" class="btn-accent !h-8 !px-3 !text-xs" disabled={saving}>
            {#if saving}<LoaderCircle size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
            {saving ? "Saving…" : "Save template"}
          </button>
        </div>
      </form>
    {:else if templates.length === 0}
      <div class="rounded-xl border border-dashed border-line px-4 py-10 text-center">
        <FileText size={24} class="mx-auto text-muted" />
        <p class="mt-2 text-sm font-medium text-ink">No templates yet</p>
        <button class="btn-accent mt-3" onclick={startNew}><Plus size={14} /> New template</button>
      </div>
    {:else}
      <div class="grid gap-3 sm:grid-cols-[210px_minmax(0,1fr)]">
        <div class="max-h-[50vh] space-y-1 overflow-y-auto pr-1">
          {#each templates as tpl (tpl.id)}
            <button
              type="button"
              class="flex w-full items-start gap-2 rounded-lg border px-2.5 py-2 text-left transition
                {selectedId === tpl.id ? 'border-accent bg-accentsoft/60' : 'border-transparent hover:bg-surface2'}"
              onclick={() => (selectedId = tpl.id)}
            >
              <span class="mt-0.5 h-3 w-3 shrink-0 rounded-full" style="background:{tpl.color || '#b83a6b'}"></span>
              <span class="min-w-0 flex-1">
                <span class="flex items-center gap-1.5">
                  <span class="min-w-0 flex-1 truncate text-[12.5px] font-semibold text-ink">{tpl.name}</span>
                  {#if tpl.builtIn}<span class="chip-neutral !px-1.5 !py-0 !text-[9px]">built-in</span>{/if}
                </span>
                {#if tpl.description}
                  <span class="mt-0.5 block line-clamp-2 text-[10.5px] leading-snug text-muted">{tpl.description}</span>
                {/if}
              </span>
            </button>
          {/each}
        </div>

        <div class="flex min-w-0 flex-col rounded-lg border border-line bg-surface2/20 p-3">
          {#if selected}
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="h-3 w-3 shrink-0 rounded-full" style="background:{selected.color || '#b83a6b'}"></span>
                  <h3 class="truncate text-[14px] font-semibold text-ink">{selected.name}</h3>
                  {#if selected.builtIn}<span class="chip-neutral">built-in</span>{/if}
                  {#if selected.type === "brainstorm"}<span class="chip-rose">brainstorm</span>{/if}
                </div>
                {#if selected.description}
                  <p class="mt-1 text-[11.5px] leading-relaxed text-muted">{selected.description}</p>
                {/if}
              </div>
            </div>
            {#if (selected.tags ?? []).length > 0}
              <div class="mt-2 flex flex-wrap items-center gap-1">
                {#each selected.tags ?? [] as tag (tag)}
                  <span class="chip-neutral">#{tag}</span>
                {/each}
              </div>
            {/if}
            <div class="mt-3 max-h-[240px] flex-1 overflow-y-auto rounded-md border border-line bg-surface px-3 py-2.5">
              {#if selected.type === "brainstorm" && !selected.bodyMd.trim()}
                <p class="text-[11.5px] text-muted">Creates a blank brainstorm board with these default tags.</p>
              {:else}
                <MarkdownView content={previewMd} />
              {/if}
            </div>
            <div class="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
              <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void useTemplate(selected)} disabled={using}>
                {#if using}<LoaderCircle size={13} class="animate-spin" />{:else}<WandSparkles size={13} />{/if}
                Use template
              </button>
              {#if selected.builtIn}
                <button class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={() => duplicate(selected)}>
                  <Copy size={13} /> Duplicate
                </button>
              {:else}
                <button class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={() => startEdit(selected)}>
                  <Pencil size={13} /> Edit
                </button>
                <button class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={() => duplicate(selected)}>
                  <Copy size={13} /> Duplicate
                </button>
                <button class="btn-ghost !h-8 !px-2.5 !text-[11.5px] !text-bad hover:!bg-badsoft" onclick={() => (deleting = selected)}>
                  <Trash2 size={13} /> Delete
                </button>
              {/if}
            </div>
            {#if selected.builtIn}
              <p class="mt-2 text-[10.5px] text-muted">Built-in templates are read-only. Duplicate one to customize it.</p>
            {/if}
          {/if}
        </div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">{templates.length} template{templates.length === 1 ? "" : "s"}</div>
    <div class="flex items-center gap-2">
      {#if !editing}
        <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={startNew}>
          <Plus size={13} /> New template
        </button>
      {/if}
      <button type="button" class="btn-ghost !h-8 !px-2.5 !text-[11.5px]" onclick={onclose}>Close</button>
    </div>
  {/snippet}
</Modal>

{#if deleting}
  <ConfirmDialog
    title="Delete template?"
    message={`Delete the custom template "${deleting.name}"? Existing notes are not affected.`}
    confirmLabel="Delete template"
    busy={deleteBusy}
    danger
    onconfirm={confirmDelete}
    onclose={() => (deleting = null)}
  />
{/if}
