<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import * as DataService from "../../../bindings/persona/dataservice";
  import type { ClearCategory, ClearResult } from "../../../bindings/persona/internal/app/models";
  import { app } from "../stores/app.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import type { IconComponent } from "../nav";
  import {
    ArrowLeft,
    ArrowRight,
    Briefcase,
    CalendarDays,
    ChartColumn,
    Check,
    CloudUpload,
    Database,
    Flame,
    FolderKanban,
    GraduationCap,
    KeyRound,
    ListChecks,
    NotebookPen,
    Paperclip,
    Plug,
    Presentation,
    RefreshCw,
    ScrollText,
    Settings as SettingsIcon,
    ShieldAlert,
    Sparkles,
    Tags,
    Trash2,
    TriangleAlert,
  } from "lucide-svelte";

  const icons: Record<string, IconComponent> = {
    projects: FolderKanban,
    todos: ListChecks,
    habits: Flame,
    notes: NotebookPen,
    skills: GraduationCap,
    schedule: CalendarDays,
    business: Briefcase,
    whiteboards: Presentation,
    ai_chats: Sparkles,
    ai_automations: Sparkles,
    ai_providers: Sparkles,
    mcp: Plug,
    reports: ChartColumn,
    tags: Tags,
    logs: ScrollText,
    attachments: Paperclip,
    secrets: KeyRound,
    settings: SettingsIcon,
  };

  let categories = $state<ClearCategory[]>([]);
  let selected = $state<Record<string, boolean>>({});
  let loading = $state(true);
  let refreshing = $state(false);
  let clearing = $state(false);
  let error = $state("");
  let confirmOpen = $state(false);
  let lastResult = $state<ClearResult | null>(null);

  const active = $derived(categories.filter((c) => selected[c.key]));
  const selectedCount = $derived(active.length);
  const selectedItems = $derived(active.reduce((n, c) => n + (c.count || 0), 0));
  const allSelected = $derived(categories.length > 0 && categories.every((c) => selected[c.key]));
  const lastCategoryCount = $derived(lastResult?.categories?.length ?? 0);
  const lastRemoved = $derived(lastResult?.removed ?? 0);
  const lastFiles = $derived(lastResult?.files ?? 0);
  const lastSecrets = $derived(lastResult?.secrets ?? 0);

  const confirmMessage = $derived.by(() => {
    if (selectedCount === 0) return "";
    const labels = active.map((c) => c.label);
    const preview = labels.length > 6 ? `${labels.slice(0, 6).join(", ")} and ${labels.length - 6} more` : labels.join(", ");
    return `Permanently delete ${selectedItems} ${selectedItems === 1 ? "item" : "items"} from this device: ${preview}? This cannot be undone.`;
  });

  onMount(() => {
    void load();
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    try {
      const list = (await DataService.ClearCategories()) ?? [];
      categories = list;
      const keep: Record<string, boolean> = {};
      for (const c of list) {
        if (selected[c.key]) keep[c.key] = true;
      }
      selected = keep;
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  function toggle(key: string) {
    selected = { ...selected, [key]: !selected[key] };
  }

  function toggleAll() {
    if (allSelected) {
      selected = {};
      return;
    }
    const next: Record<string, boolean> = {};
    for (const c of categories) next[c.key] = true;
    selected = next;
  }

  function clearSelection() {
    selected = {};
  }

  function askClear() {
    if (selectedCount === 0) {
      toasts.error("Choose at least one category to clear");
      return;
    }
    confirmOpen = true;
  }

  async function confirmClear() {
    if (clearing || selectedCount === 0) return;
    clearing = true;
    try {
      const keys = active.map((c) => c.key);
      const res = await DataService.ClearData(keys);
      const catCount = res.categories?.length ?? 0;
      lastResult = res;
      toasts.success(
        `Cleared ${res.removed} ${res.removed === 1 ? "item" : "items"} from ${catCount} ${catCount === 1 ? "category" : "categories"}`,
      );
      confirmOpen = false;
      selected = {};
      await load(true);
      await app.loadStatus();
    } catch (e) {
      toasts.error(errorMessage(e));
      confirmOpen = false;
      await load(true);
    } finally {
      clearing = false;
    }
  }
</script>

<PageHeader
  eyebrow="Settings"
  title="Clear all data"
  subtitle="Danger zone. Pick exactly which data groups to delete from this device. Deleted data cannot be recovered."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => app.navigate("settings")}>
      <ArrowLeft size={15} /> Back to Settings
    </button>
    <button class="btn-secondary" onclick={() => app.navigate("backup")}>
      <CloudUpload size={15} /> Back up first
    </button>
    <button class="btn-secondary !px-2.5" title="Refresh counts" aria-label="Refresh counts" onclick={() => load(true)} disabled={refreshing || loading}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} />
    </button>
  {/snippet}
</PageHeader>

<div class="mb-4 flex items-start gap-2.5 rounded-xl border border-bad/30 bg-badsoft/60 px-4 py-3">
  <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-bad/15 text-bad"><TriangleAlert size={15} /></span>
  <div class="min-w-0">
    <div class="text-[12.5px] font-semibold text-bad">This cannot be undone</div>
    <p class="mt-0.5 text-[12px] leading-relaxed text-ink2">
      Selected data is permanently removed from this device, including stored attachment files and saved secrets. Other categories stay untouched. Create a backup first from Backup &amp; Data if you may need this data.
    </p>
  </div>
</div>

{#if error}
  <div class="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">
    <span>{error}</span>
    <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
  </div>
{/if}

{#if lastResult}
  <div class="mb-4 flex items-start gap-2.5 rounded-xl border border-ok/30 bg-oksoft/60 px-4 py-3">
    <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-ok/15 text-ok"><Check size={15} /></span>
    <div class="min-w-0 text-[12px] leading-relaxed text-ink2">
      <div class="font-semibold text-ok">Data cleared</div>
      Removed {lastRemoved} {lastRemoved === 1 ? "record" : "records"}{#if lastFiles > 0}, {lastFiles} {lastFiles === 1 ? "file" : "files"}{/if}{#if lastSecrets > 0}, {lastSecrets} {lastSecrets === 1 ? "secret" : "secrets"}{/if}
      from {lastCategoryCount} {lastCategoryCount === 1 ? "category" : "categories"}.
    </div>
  </div>
{/if}

{#if loading && categories.length === 0}
  <div class="grid gap-3 sm:grid-cols-2">
    {#each Array(8) as _, i (i)}
      <div class="card h-[92px] animate-pulse bg-surface2/40"></div>
    {/each}
  </div>
{:else}
  <section class="card overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3 sm:px-5">
      <div class="flex items-center gap-2">
        <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-badsoft text-bad"><Database size={16} /></span>
        <div>
          <h2 class="text-sm font-semibold tracking-[-0.01em]">What do you want to delete?</h2>
          <p class="text-[11.5px] text-muted">Choose one or more data groups. Counts show what is stored right now.</p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button class="btn-secondary btn-sm" onclick={toggleAll}>
          {#if allSelected}<Check size={13} /> Clear selection{:else}<Check size={13} /> Select all{/if}
        </button>
        {#if selectedCount > 0 && !allSelected}
          <button class="btn-ghost btn-sm" onclick={clearSelection}>None</button>
        {/if}
      </div>
    </div>

    <div class="grid gap-3 p-4 sm:grid-cols-2 sm:p-5">
      {#each categories as c (c.key)}
        {@const Icon = icons[c.key] ?? Database}
        {@const on = !!selected[c.key]}
        <button
          type="button"
          class="group flex items-start gap-3 rounded-xl border p-3.5 text-left transition {on ? 'border-bad/40 bg-badsoft/50 ring-1 ring-bad/20' : 'border-line bg-surface2/30 hover:border-linestrong'}"
          aria-pressed={on}
          onclick={() => toggle(c.key)}
        >
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border {on ? 'border-bad/40 bg-bad text-white' : 'border-line bg-surface text-muted'}">
            {#if on}<Check size={14} />{:else}<Icon size={14} />{/if}
          </span>
          <span class="min-w-0 flex-1">
            <span class="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span class="text-[13px] font-semibold {on ? 'text-bad' : 'text-ink'}">{c.label}</span>
              <span class="chip-neutral num">{c.count} {c.count === 1 ? "item" : "items"}</span>
            </span>
            <span class="mt-1 block text-[11.5px] leading-relaxed text-muted">{c.description}</span>
          </span>
        </button>
      {/each}
    </div>
  </section>

  <section class="card mt-4 flex flex-wrap items-center justify-between gap-3 border-bad/30 p-4 sm:p-5">
    <div class="flex items-start gap-2.5">
      <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {selectedCount > 0 ? 'bg-badsoft text-bad' : 'bg-surface2 text-muted'}"><ShieldAlert size={15} /></span>
      <div class="min-w-0">
        <div class="text-[12.5px] font-semibold text-ink">
          {#if selectedCount === 0}
            No categories selected
          {:else}
            {selectedCount} {selectedCount === 1 ? "category" : "categories"} selected · {selectedItems} {selectedItems === 1 ? "item" : "items"} will be deleted
          {/if}
        </div>
        <p class="mt-0.5 text-[11.5px] leading-relaxed text-muted">
          {#if allSelected}
            Everything is selected, including settings, secrets and all attachments.
          {:else if selectedCount > 0}
            You will be asked to confirm before anything is deleted.
          {:else}
            Select the data groups above to enable the delete button.
          {/if}
        </p>
      </div>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      {#if selectedCount > 0}
        <button class="btn-ghost !h-9 !px-3 !text-xs" onclick={clearSelection}>
          Clear selection
        </button>
      {/if}
      <button
        class="btn !h-9 border border-bad/25 bg-bad !px-4 !text-[13px] !text-white hover:border-bad/50 disabled:cursor-not-allowed disabled:opacity-40"
        onclick={askClear}
        disabled={selectedCount === 0 || clearing}
      >
        <Trash2 size={14} /> Clear selected data
      </button>
    </div>
  </section>

  <div class="mt-4 flex items-center justify-between gap-2 text-[11.5px] text-muted">
    <button class="inline-flex min-h-8 items-center gap-1 rounded px-1 transition hover:text-ink" onclick={() => app.navigate("settings")}>
      <ArrowLeft size={12} /> Settings
    </button>
    <button class="inline-flex min-h-8 items-center gap-1 rounded px-1 transition hover:text-ink" onclick={() => app.navigate("backup")}>
      Open Backup &amp; Data <ArrowRight size={12} />
    </button>
  </div>
{/if}

{#if confirmOpen}
  <ConfirmDialog
    title="Clear selected data"
    message={confirmMessage}
    confirmLabel="Delete permanently"
    busy={clearing}
    onclose={() => {
      if (!clearing) confirmOpen = false;
    }}
    onconfirm={confirmClear}
  />
{/if}
