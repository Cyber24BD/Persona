<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import WhiteboardCreateModal from "../components/WhiteboardCreateModal.svelte";
  import WhiteboardPreview from "../components/WhiteboardPreview.svelte";
  import WhiteboardTemplateThumb from "../components/WhiteboardTemplateThumb.svelte";
  import WhiteboardEditor from "../components/WhiteboardEditor.svelte";
  import * as Wb from "../../../bindings/persona/whiteboardservice";
  import type {
    TemplateInfo,
    WhiteboardDetail,
    WhiteboardSummary,
  } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import { onChanged } from "../api/events";
  import { app } from "../stores/app.svelte";
  import { toasts } from "../toast.svelte";
  import { errorMessage } from "../format";
  import { formatWhen, shortDescription } from "../whiteboard";
  import { toneTiles } from "../nav";
  import {
    Presentation,
    Plus,
    Search,
    Pin,
    PinOff,
    Copy,
    Trash2,
    RefreshCw,
    X,
    Link2,
    LayoutTemplate,
    Layers,
    Spline,
    Sparkles,
    Clock,
    ArrowUpRight,
  } from "lucide-svelte";

  let boards = $state<WhiteboardSummary[]>([]);
  let templates = $state<TemplateInfo[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let search = $state("");
  let pinnedOnly = $state(false);
  let showCreate = $state(false);
  let createTemplate = $state("blank");
  let deleting = $state<WhiteboardSummary | null>(null);
  let deleteBusy = $state(false);
  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  let refreshTimer: ReturnType<typeof setTimeout> | undefined;
  let loadReq = 0;

  const pinnedCount = $derived(boards.filter((b) => b.pinned).length);
  const hasFilter = $derived(search.trim() !== "" || pinnedOnly);
  const quickTemplates = $derived(templates.filter((t) => t.id !== "blank"));

  async function load(silent = false) {
    const req = ++loadReq;
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const res = (await Wb.ListWhiteboards({ search: search.trim(), pinnedOnly })) ?? [];
      if (req !== loadReq) return;
      boards = res;
    } catch (e) {
      if (req !== loadReq) return;
      error = errorMessage(e);
      if (!silent) boards = [];
    } finally {
      if (req === loadReq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  async function loadTemplates() {
    try {
      templates = (await Wb.ListWhiteboardTemplates()) ?? [];
    } catch {
      templates = [];
    }
  }

  function scheduleLoad() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void load(true), 220);
  }

  function scheduleEventRefresh() {
    clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      if (app.whiteboardId == null) void load(true);
    }, 300);
  }

  onMount(() => {
    void load();
    void loadTemplates();
    const off = onChanged((e) => {
      if (e.module === "whiteboards") scheduleEventRefresh();
    });
    return () => {
      off();
      clearTimeout(searchTimer);
      clearTimeout(refreshTimer);
    };
  });

  function clearFilters() {
    search = "";
    pinnedOnly = false;
    void load(true);
  }

  function startFromTemplate(id: string) {
    createTemplate = id;
    showCreate = true;
  }

  function onCreated(detail: WhiteboardDetail) {
    showCreate = false;
    toasts.success(`"${detail.title}" created`);
    app.openWhiteboard(detail.id);
  }

  async function togglePin(b: WhiteboardSummary) {
    try {
      await Wb.SetWhiteboardPinned(b.id, !b.pinned);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function duplicateBoard(b: WhiteboardSummary) {
    try {
      const d = await Wb.DuplicateWhiteboard(b.id);
      toasts.success(`"${d.title}" created`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const title = deleting.title;
      await Wb.DeleteWhiteboard(deleting.id);
      deleting = null;
      toasts.success(`"${title}" deleted`);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function openBoard(id: number) {
    app.openWhiteboard(id);
  }

  function cardKey(e: KeyboardEvent, id: number) {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      openBoard(id);
    }
  }

  function closeEditor() {
    app.closeWhiteboard();
    void load(true);
  }
</script>

{#if app.whiteboardId != null}
  {#key app.whiteboardId}
    <WhiteboardEditor boardId={app.whiteboardId} onclose={closeEditor} />
  {/key}
{:else}
  <PageHeader
    eyebrow="Plan"
    title="Whiteboards"
    subtitle="A professional canvas for planning, mapping ideas and connecting the work already inside Persona."
  >
    {#snippet actions()}
      <button class="btn-secondary" onclick={() => void load(true)} disabled={refreshing}>
        <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
      </button>
      <button class="btn-accent" onclick={() => startFromTemplate("blank")}>
        <Plus size={15} /> New whiteboard
      </button>
    {/snippet}
  </PageHeader>

  {#if quickTemplates.length > 0}
    <section class="mb-6">
      <div class="mb-2.5 flex flex-wrap items-center gap-2">
        <span class="flex h-6 w-6 items-center justify-center rounded-lg {toneTiles.accent}">
          <LayoutTemplate size={13} />
        </span>
        <h2 class="text-[13px] font-semibold text-ink">Start from a template</h2>
        <span class="text-[11.5px] text-muted">Ready-made planning layouts — every block stays editable</span>
      </div>
      <div class="flex gap-3 overflow-x-auto pb-1.5">
        {#each quickTemplates as tpl (tpl.id)}
          <button
            type="button"
            class="group w-[176px] shrink-0 rounded-[10px] border border-line bg-surface p-2 text-left transition hover:-translate-y-0.5 hover:border-linestrong hover:shadow-card"
            title={`New board from ${tpl.name}`}
            onclick={() => startFromTemplate(tpl.id)}
          >
            <div class="aspect-[16/10] overflow-hidden rounded-[7px] border border-line/70">
              <WhiteboardTemplateThumb id={tpl.id} accent={tpl.accent} />
            </div>
            <div class="mt-2 flex items-center justify-between gap-2 px-0.5">
              <div class="min-w-0">
                <div class="truncate text-[12.5px] font-semibold text-ink">{tpl.name}</div>
                <div class="truncate text-[10.5px] text-muted">{tpl.category}</div>
              </div>
              <span
                class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted transition group-hover:bg-accentsoft group-hover:text-accent"
              >
                <Plus size={12} />
              </span>
            </div>
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <div class="mb-5 flex flex-wrap items-center gap-2">
    <div class="relative min-w-[200px] flex-1 sm:max-w-[320px]">
      <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-9 !py-0 !pl-8 !pr-8 !text-[12.5px]"
        placeholder="Search whiteboards…"
        value={search}
        oninput={(e) => {
          search = e.currentTarget.value;
          scheduleLoad();
        }}
        aria-label="Search whiteboards"
      />
      {#if search}
        <button
          type="button"
          class="absolute right-0.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded text-muted hover:text-ink"
          aria-label="Clear search"
          onclick={() => {
            search = "";
            void load(true);
          }}
        >
          <X size={12} />
        </button>
      {/if}
    </div>
    <button
      type="button"
      class="btn-secondary btn-sm !h-9 {pinnedOnly ? '!border-accent/40 !bg-accentsoft !text-accent' : ''}"
      aria-pressed={pinnedOnly}
      onclick={() => {
        pinnedOnly = !pinnedOnly;
        void load(true);
      }}
    >
      {#if pinnedOnly}
        <PinOff size={14} />
      {:else}
        <Pin size={14} />
      {/if}
      Pinned
      {#if pinnedCount > 0}
        <span class="tabular-nums opacity-70">{pinnedCount}</span>
      {/if}
    </button>
    {#if hasFilter}
      <button class="btn-ghost !h-8 !px-2 !text-[11.5px]" onclick={clearFilters}>Clear filters</button>
    {/if}
    <span class="ml-auto text-[11.5px] text-muted">
      {boards.length} {boards.length === 1 ? "board" : "boards"}
      {#if pinnedCount > 0 && !pinnedOnly} · {pinnedCount} pinned{/if}
    </span>
  </div>

  {#if loading && boards.length === 0}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each Array(3) as _, i (i)}
        <div class="card h-[292px] animate-pulse bg-surface2/40"></div>
      {/each}
    </div>
  {:else if error && boards.length === 0}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <p class="text-[13px] text-ink">Could not load whiteboards: {error}</p>
      <button class="btn-secondary btn-sm" onclick={() => void load()}>Try again</button>
    </section>
  {:else if boards.length === 0 && !hasFilter}
    <section class="card overflow-hidden">
      <EmptyState
        icon={Presentation}
        title="Your planning canvas starts here"
        hint="Think freely on an infinite canvas, then connect blocks to your real projects, tasks, skills, notes and business records."
        tone={toneTiles.accent}
      >
        {#snippet action()}
          <div class="flex flex-wrap items-center justify-center gap-2">
            <button class="btn-accent" onclick={() => startFromTemplate("blank")}>
              <Plus size={15} /> Blank whiteboard
            </button>
            <button class="btn-secondary" onclick={() => startFromTemplate(quickTemplates[0]?.id ?? "mindmap")}>
              <Sparkles size={15} /> Use a template
            </button>
          </div>
        {/snippet}
      </EmptyState>
      <div class="grid gap-px border-t border-line bg-line sm:grid-cols-3">
        <div class="bg-surface px-5 py-4">
          <div class="flex items-center gap-2 text-[12px] font-semibold text-ink">
            <Link2 size={14} class="text-accent" /> Linked to your work
          </div>
          <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
            Drop live cards for projects, tasks, skills, notes, events and business records. They follow the source record.
          </p>
        </div>
        <div class="bg-surface px-5 py-4">
          <div class="flex items-center gap-2 text-[12px] font-semibold text-ink">
            <Layers size={14} class="text-accent" /> Build at your pace
          </div>
          <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
            Sticky notes, text, shapes, frames and curved connectors on a crisp dotted or grid canvas.
          </p>
        </div>
        <div class="bg-surface px-5 py-4">
          <div class="flex items-center gap-2 text-[12px] font-semibold text-ink">
            <LayoutTemplate size={14} class="text-accent" /> Faster with templates
          </div>
          <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
            Start from a mind map, roadmap, SWOT, retrospective or weekly plan and shape it to fit.
          </p>
        </div>
      </div>
    </section>
  {:else if boards.length === 0}
    <section class="card p-6 text-center">
      <p class="text-[13px] text-muted">No whiteboards match these filters.</p>
      <button class="btn-secondary btn-sm mt-3" onclick={clearFilters}>Clear filters</button>
    </section>
  {:else}
    <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {#each boards as b (b.id)}
        <div
          class="card group flex cursor-pointer flex-col overflow-hidden !p-0 transition hover:border-linestrong"
          role="button"
          tabindex="0"
          aria-label={`Open whiteboard ${b.title || "Untitled board"}`}
          onclick={() => openBoard(b.id)}
          onkeydown={(e) => cardKey(e, b.id)}
        >
          <div class="relative h-[172px] w-full overflow-hidden border-b border-line">
            <WhiteboardPreview
              nodes={b.previewNodes}
              edges={b.previewEdges}
              background={b.background}
              accent={b.accent}
            />
            <div class="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-2 p-2.5">
              {#if b.pinned}
                <span
                  class="pointer-events-auto inline-flex items-center gap-1 rounded-full border border-black/10 bg-white/95 px-2 py-0.5 text-[10px] font-semibold text-[#334155] shadow-sm backdrop-blur"
                >
                  <Pin size={10} /> Pinned
                </span>
              {:else}
                <span></span>
              {/if}
              <div
                class="pointer-events-auto flex items-center gap-1 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100"
              >
                <button
                  type="button"
                  class="flex h-8 w-8 items-center justify-center rounded-lg border border-black/10 bg-white/95 text-[#475569] shadow-sm backdrop-blur transition hover:text-[#1f2937]"
                  title={b.pinned ? "Unpin board" : "Pin board"}
                  aria-label={b.pinned ? `Unpin ${b.title}` : `Pin ${b.title}`}
                  aria-pressed={b.pinned}
                  onclick={(e) => {
                    e.stopPropagation();
                    void togglePin(b);
                  }}
                >
                  {#if b.pinned}<PinOff size={13} />{:else}<Pin size={13} />{/if}
                </button>
                <button
                  type="button"
                  class="flex h-8 w-8 items-center justify-center rounded-lg border border-black/10 bg-white/95 text-[#475569] shadow-sm backdrop-blur transition hover:text-[#1f2937]"
                  title="Duplicate board"
                  aria-label={`Duplicate ${b.title}`}
                  onclick={(e) => {
                    e.stopPropagation();
                    void duplicateBoard(b);
                  }}
                >
                  <Copy size={13} />
                </button>
                <button
                  type="button"
                  class="flex h-8 w-8 items-center justify-center rounded-lg border border-black/10 bg-white/95 text-[#475569] shadow-sm backdrop-blur transition hover:border-bad/40 hover:text-bad"
                  title="Delete board"
                  aria-label={`Delete ${b.title}`}
                  onclick={(e) => {
                    e.stopPropagation();
                    deleting = b;
                  }}
                >
                  <Trash2 size={13} />
                </button>
              </div>
            </div>
          </div>

          <div class="flex flex-1 flex-col p-4">
            <div class="flex items-start justify-between gap-2">
              <h3 class="truncate text-[14px] font-semibold tracking-[-0.01em]">{b.title || "Untitled board"}</h3>
              <span
                class="mt-1 h-2.5 w-2.5 shrink-0 rounded-full border border-black/10"
                style="background:{b.accent}"
                title="Board accent"
              ></span>
            </div>
            {#if b.description}
              <p class="mt-1 line-clamp-2 text-[12px] leading-relaxed text-muted">
                {shortDescription(b.description, 120)}
              </p>
            {:else}
              <p class="mt-1 text-[12px] italic text-muted/70">No description</p>
            {/if}

            <div class="mt-3 flex flex-wrap items-center gap-1.5">
              <span class="chip-neutral !text-[10.5px]">
                <Layers size={11} /> {b.nodeCount} {b.nodeCount === 1 ? "block" : "blocks"}
              </span>
              {#if b.edgeCount > 0}
                <span class="chip-neutral !text-[10.5px]">
                  <Spline size={11} /> {b.edgeCount} {b.edgeCount === 1 ? "connector" : "connectors"}
                </span>
              {/if}
              {#if b.linkCount > 0}
                <span class="chip-accent !text-[10.5px]">
                  <Link2 size={11} /> {b.linkCount} linked
                </span>
              {/if}
            </div>

            <div class="mt-3 flex items-center justify-between gap-3 border-t border-line pt-3 text-[11px] text-muted">
              <span class="inline-flex items-center gap-1">
                <Clock size={11} /> Updated {formatWhen(b.updatedAt)}
              </span>
              <span class="inline-flex items-center gap-1 font-medium text-muted transition group-hover:text-accent">
                Open <ArrowUpRight size={12} />
              </span>
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
{/if}

{#if showCreate}
  <WhiteboardCreateModal
    {templates}
    initialTemplate={createTemplate}
    oncreated={onCreated}
    onclose={() => (showCreate = false)}
  />
{/if}

{#if deleting}
  <ConfirmDialog
    title="Delete whiteboard"
    message={`Delete "${deleting.title || "Untitled board"}" and all of its blocks and connectors? This cannot be undone.`}
    confirmLabel="Delete board"
    busy={deleteBusy}
    onconfirm={confirmDelete}
    onclose={() => {
      if (!deleteBusy) deleting = null;
    }}
  />
{/if}
