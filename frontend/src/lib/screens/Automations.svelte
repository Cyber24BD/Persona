<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import AutomationFormModal from "../components/AutomationFormModal.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import type { Automation, AutomationRun } from "../../../bindings/persona/internal/ai/models";
  import { toneTiles } from "../nav";
  import { onAutomationChanged, onAutomationResult, onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    automationToInput,
    deliveryChipClass,
    deliveryLabels,
    formatRunTime,
    policyLabel,
    runStatusChip,
    runStatusLabel,
    scheduleLabel,
  } from "../automations";
  import {
    Bot,
    ChevronDown,
    ChevronRight,
    CircleAlert,
    Clock,
    History,
    Loader2,
    Pencil,
    Play,
    Plus,
    RefreshCw,
    ShieldCheck,
    Trash2,
  } from "lucide-svelte";

  let automations = $state<Automation[]>([]);
  let latestRunById = $state<Record<number, AutomationRun>>({});
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let formOpen = $state(false);
  let editing = $state<Automation | null>(null);
  let deleteTarget = $state<Automation | null>(null);
  let deleting = $state(false);
  let runningId = $state<number | null>(null);
  let togglingId = $state<number | null>(null);
  let expandedId = $state<number | null>(null);
  let runsById = $state<Record<number, AutomationRun[]>>({});
  let runsLoadingId = $state<number | null>(null);
  let runsErrorById = $state<Record<number, string>>({});
  const AUTO_PAGE = 10;
  let autoLimit = $state(AUTO_PAGE);
  let loadSeq = 0;
  let runsLoadSeq = 0;

  const visibleAutomations = $derived(automations.slice(0, autoLimit));
  const remainingAutomations = $derived(Math.max(0, automations.length - visibleAutomations.length));

  onMount(() => {
    void load();
    const offChanged = onAutomationChanged((e) => {
      void load(true);
      if (expandedId != null && (e.action === "run" || e.id === expandedId || e.runId != null)) {
        void loadRuns(expandedId, true);
      }
    });
    const offResult = onAutomationResult(() => {
      void load(true);
      if (expandedId != null) void loadRuns(expandedId, true);
    });
    // AI/MCP tools report automation and AI-data changes through persona:changed
    // (module "ai"), including undo and Clear Data.
    const offPersona = onChanged((e) => {
      if (e.module === "ai") {
        void load(true);
        if (expandedId != null) void loadRuns(expandedId, true);
      }
    });
    return () => {
      offChanged();
      offResult();
      offPersona();
    };
  });

  async function load(silent = false) {
    const seq = ++loadSeq;
    if (silent) refreshing = true;
    else loading = true;
    if (!silent) error = "";
    try {
      const list = (await AIService.ListAutomations()) ?? [];
      let recent: AutomationRun[] = [];
      try {
        recent = (await AIService.ListAutomationRuns(0, 100)) ?? [];
      } catch {
        recent = [];
      }
      if (seq !== loadSeq) return;
      automations = list;
      autoLimit = AUTO_PAGE;
      const latest: Record<number, AutomationRun> = {};
      for (const r of recent) {
        if (!latest[r.automationId]) latest[r.automationId] = r;
      }
      latestRunById = latest;
    } catch (e) {
      if (seq !== loadSeq) return;
      error = errorMessage(e);
      if (!silent) {
        automations = [];
        latestRunById = {};
      }
    } finally {
      if (seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  async function loadRuns(id: number, silent = false) {
    const seq = ++runsLoadSeq;
    if (!silent) runsLoadingId = id;
    try {
      const runs = (await AIService.ListAutomationRuns(id, 20)) ?? [];
      runsById = { ...runsById, [id]: runs };
      const nextErrors = { ...runsErrorById };
      delete nextErrors[id];
      runsErrorById = nextErrors;
    } catch (e) {
      runsErrorById = { ...runsErrorById, [id]: errorMessage(e) };
    } finally {
      if (seq === runsLoadSeq && runsLoadingId === id) runsLoadingId = null;
    }
  }

  async function toggleRuns(a: Automation) {
    if (expandedId === a.id) {
      expandedId = null;
      return;
    }
    expandedId = a.id;
    await loadRuns(a.id);
  }

  function openCreate() {
    editing = null;
    formOpen = true;
  }

  function openEdit(a: Automation) {
    editing = a;
    formOpen = true;
  }

  function closeForm() {
    formOpen = false;
    editing = null;
  }

  function onSaved() {
    formOpen = false;
    editing = null;
    void load(true);
    if (expandedId != null) void loadRuns(expandedId, true);
  }

  async function runNow(a: Automation) {
    if (runningId != null) return;
    const previousRunId = latestRunById[a.id]?.id ?? 0;
    runningId = a.id;
    try {
      await AIService.RunAutomationNow(a.id);
      await load(true);
      if (expandedId === a.id) await loadRuns(a.id, true);
    } catch (e) {
      // The backend returns an error for failed runs too, but the run row is
      // still saved. Only toast errors that happened before a run was created;
      // finished runs are reported by the automation:result listener.
      await load(true);
      const latest = latestRunById[a.id]?.id ?? 0;
      if (latest <= previousRunId) toasts.error(errorMessage(e));
      if (expandedId === a.id) await loadRuns(a.id, true);
    } finally {
      runningId = null;
    }
  }

  async function toggleEnabled(a: Automation) {
    if (togglingId === a.id) return;
    togglingId = a.id;
    try {
      const saved = await AIService.SaveAutomation({ ...automationToInput(a), enabled: !a.enabled });
      toasts.success(saved.enabled ? "Automation enabled" : "Automation paused");
      automations = automations.map((x) => (x.id === saved.id ? saved : x));
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      togglingId = null;
    }
  }

  async function confirmDelete() {
    const target = deleteTarget;
    if (!target || deleting) return;
    deleting = true;
    try {
      await AIService.DeleteAutomation(target.id);
      toasts.success("Automation deleted");
      deleteTarget = null;
      if (expandedId === target.id) expandedId = null;
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleting = false;
    }
  }
</script>

<PageHeader
  eyebrow="Intelligence"
  title="Automations"
  subtitle="Scheduled AI jobs that read or update your workspace and deliver results to notifications, Today or your journal."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void load(true)} disabled={refreshing}>
      <RefreshCw size={15} class={refreshing ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={openCreate}>
      <Plus size={15} /> New automation
    </button>
  {/snippet}
</PageHeader>

<div class="space-y-4">
  <div class="card flex items-start gap-3 p-3.5">
    <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.violet}"><Bot size={15} /></span>
    <p class="min-w-0 flex-1 text-[12px] leading-relaxed text-muted">
      <span class="font-medium text-ink">How automations work.</span>
      They run inside Persona on their schedule while the app is open. Read-only automations can only use read tools;
      auto-approve automations can also create and update records through audited, undoable tools. Delete tools are
      never allowed. Results are stored in run history and can notify you, appear on Today, or be saved as a journal draft.
    </p>
  </div>

  {#if loading && automations.length === 0}
    <div class="space-y-3">
      {#each Array(3) as _, i (i)}
        <div class="card space-y-3 p-4">
          <div class="h-4 w-1/3 animate-pulse rounded bg-surface2"></div>
          <div class="h-3 w-2/3 animate-pulse rounded bg-surface2"></div>
          <div class="h-3 w-1/2 animate-pulse rounded bg-surface2"></div>
        </div>
      {/each}
    </div>
  {:else if error && automations.length === 0}
    <div class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <div class="flex items-center gap-2.5 text-[13px] text-ink">
        <CircleAlert size={17} class="shrink-0 text-bad" />
        <span>Could not load automations: {error}</span>
      </div>
      <button class="btn-secondary btn-sm" onclick={() => void load()}>Try again</button>
    </div>
  {:else if automations.length === 0}
    <div class="card">
      <EmptyState
        icon={Bot}
        title="No automations yet"
        hint="Create a scheduled AI job such as a morning brief, a weekly review draft or a reminder to follow up on stale tasks."
        tone={toneTiles.violet}
      >
        {#snippet action()}
          <button class="btn-accent btn-sm" onclick={openCreate}><Plus size={14} /> New automation</button>
        {/snippet}
      </EmptyState>
    </div>
  {:else}
    {#if error}
      <p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
    <div class="space-y-3">
      {#each visibleAutomations as a (a.id)}
        {@const latest = latestRunById[a.id]}
        {@const chips = deliveryLabels(a)}
        <div class="card overflow-hidden">
          <div class="p-4">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <h3 class="min-w-0 max-w-full truncate text-[14px] font-semibold tracking-[-0.01em] text-ink" title={a.name}>{a.name}</h3>
                  {#if a.enabled}
                    <span class="chip-ok">Enabled</span>
                  {:else}
                    <span class="chip-neutral">Paused</span>
                  {/if}
                  <span class={a.approvalPolicy === "auto_approve" ? "chip-warn" : "chip-info"}>
                    <ShieldCheck size={10} /> {policyLabel(a.approvalPolicy)}
                  </span>
                </div>
                <p class="mt-1 line-clamp-2 text-[12px] leading-relaxed text-muted">{a.prompt}</p>
                <div class="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                  <span class="inline-flex items-center gap-1"><Clock size={12} class="shrink-0" /> {scheduleLabel(a)}</span>
                  <span class="hidden text-muted/50 min-[420px]:inline">·</span>
                  <span>
                    {#if !a.enabled}
                      Paused
                    {:else if a.nextRunAt}
                      Next run {a.nextRunAt}
                    {:else}
                      Next run pending
                    {/if}
                  </span>
                </div>
                <div class="mt-2 flex flex-wrap items-center gap-1.5">
                  {#each chips as chip (chip)}
                    <span class={deliveryChipClass(chip)}>{chip}</span>
                  {/each}
                  {#if a.model}
                    <span class="chip-neutral max-w-full truncate font-mono">{a.model}</span>
                  {/if}
                  {#if latest}
                    <span class={runStatusChip(latest.status)}>
                      Last run {runStatusLabel(latest.status)} · {formatRunTime(latest.finishedAt || latest.startedAt)}
                    </span>
                  {:else}
                    <span class="chip-neutral">No runs yet</span>
                  {/if}
                </div>
              </div>
              <div class="flex w-full flex-wrap items-center gap-1.5 min-[560px]:w-auto">
                <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void runNow(a)} disabled={runningId != null}>
                  {#if runningId === a.id}
                    <Loader2 size={13} class="animate-spin" /> Running…
                  {:else}
                    <Play size={13} /> Run now
                  {/if}
                </button>
                <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => openEdit(a)}>
                  <Pencil size={13} /> Edit
                </button>
                <button
                  class="btn-ghost !h-8 !px-2 !text-xs"
                  onclick={() => void toggleEnabled(a)}
                  disabled={togglingId === a.id}
                  title={a.enabled ? "Pause this automation" : "Enable this automation"}
                  aria-label={a.enabled ? `Pause ${a.name}` : `Enable ${a.name}`}
                >
                  {togglingId === a.id ? "…" : a.enabled ? "Pause" : "Enable"}
                </button>
                <button
                  class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad"
                  onclick={() => (deleteTarget = a)}
                  aria-label={`Delete ${a.name}`}
                  title="Delete automation"
                >
                  <Trash2 size={13} />
                </button>
              </div>
            </div>
          </div>
          <div class="border-t border-line bg-surface2/30">
            <button
              class="flex w-full items-center justify-between gap-2 px-4 py-2 text-left text-[11.5px] font-medium text-muted transition hover:text-ink"
              onclick={() => void toggleRuns(a)}
              aria-expanded={expandedId === a.id}
            >
              <span class="inline-flex items-center gap-1.5">
                <History size={13} /> Recent runs{runsById[a.id] ? ` (${runsById[a.id].length})` : ""}
              </span>
              {#if expandedId === a.id}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
            </button>
            {#if expandedId === a.id}
              <div class="border-t border-line bg-surface px-4 py-3">
                {#if runsLoadingId === a.id && !runsById[a.id]}
                  <div class="flex items-center gap-2 text-xs text-muted">
                    <Loader2 size={13} class="animate-spin" /> Loading runs…
                  </div>
                {:else if runsErrorById[a.id]}
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <p class="text-xs text-bad">Could not load runs: {runsErrorById[a.id]}</p>
                    <button class="btn-secondary btn-sm" onclick={() => void loadRuns(a.id)}>Try again</button>
                  </div>
                {:else if (runsById[a.id] ?? []).length === 0}
                  <p class="text-xs leading-relaxed text-muted">No runs yet. Use Run now to test it, or wait for the schedule.</p>
                {:else}
                  <div class="space-y-2">
                    {#each runsById[a.id] ?? [] as r (r.id)}
                      <div class="rounded-lg border border-line bg-bg/40 p-3">
                        <div class="flex flex-wrap items-center gap-1.5">
                          <span class={runStatusChip(r.status)}>{runStatusLabel(r.status)}</span>
                          <span class="chip-neutral">{r.trigger === "schedule" ? "Scheduled" : "Manual"}</span>
                          <span class="text-[11px] text-muted">{formatRunTime(r.finishedAt || r.startedAt)}</span>
                          {#if r.toolCalls > 0}
                            <span class="chip-neutral">{r.toolCalls} tool {r.toolCalls === 1 ? "call" : "calls"}</span>
                          {/if}
                          {#if r.acknowledged}
                            <span class="chip-neutral">Dismissed</span>
                          {/if}
                        </div>
                        {#if r.error}
                          <p class="mt-2 whitespace-pre-wrap break-words rounded-md border border-bad/25 bg-badsoft px-2.5 py-2 text-[12px] leading-relaxed text-bad">{r.error}</p>
                        {/if}
                        {#if r.outputMd}
                          <div class="mt-2 max-h-72 overflow-y-auto overflow-x-hidden rounded-md border border-line bg-surface px-3 py-2">
                            <MarkdownView content={r.outputMd} className="ai-markdown" />
                          </div>
                        {:else if !r.error && r.status === "running"}
                          <p class="mt-2 text-[12px] text-muted">Still running…</p>
                        {/if}
                      </div>
                    {/each}
                  </div>
                {/if}
              </div>
            {/if}
          </div>
        </div>
      {/each}
      {#if remainingAutomations > 0}
        <button class="btn-secondary btn-sm w-full !justify-center" onclick={() => (autoLimit += AUTO_PAGE)}>
          Show more automations ({remainingAutomations} remaining)
        </button>
      {/if}
    </div>
  {/if}
</div>

{#if formOpen}
  <AutomationFormModal automation={editing} onclose={closeForm} onsaved={onSaved} />
{/if}

{#if deleteTarget}
  <ConfirmDialog
    title="Delete automation"
    message={`Delete "${deleteTarget.name}" and all of its run history? This cannot be undone.`}
    confirmLabel="Delete automation"
    busy={deleting}
    onconfirm={confirmDelete}
    onclose={() => {
      if (!deleting) deleteTarget = null;
    }}
  />
{/if}
