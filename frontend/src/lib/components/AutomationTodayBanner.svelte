<script lang="ts">
  import { onMount } from "svelte";
  import MarkdownView from "./MarkdownView.svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import type { AutomationResult } from "../../../bindings/persona/internal/ai/models";
  import { app } from "../stores/app.svelte";
  import { onAutomationChanged, onAutomationResult, onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { formatRunTime, runStatusChip, runStatusLabel } from "../automations";
  import { ArrowUpRight, Bot, Check } from "lucide-svelte";

  let results = $state<AutomationResult[]>([]);
  let busyId = $state<number | null>(null);
  let loadSeq = 0;

  async function load() {
    const seq = ++loadSeq;
    try {
      const list = (await AIService.ListVisibleAutomationResults("")) ?? [];
      if (seq === loadSeq) results = list;
    } catch {
      // Today must never fail because of automation results; keep the last list.
    }
  }

  onMount(() => {
    void load();
    const offChanged = onAutomationChanged((e) => {
      if (e.action === "run" || e.action === "deleted" || e.action === "acknowledged" || e.action === "updated" || e.action === "created") {
        void load();
      }
    });
    const offResult = onAutomationResult((e) => {
      if (e.deliverToday) void load();
    });
    const offPersona = onChanged((e) => {
      if (e.module === "ai") void load();
    });
    return () => {
      offChanged();
      offResult();
      offPersona();
    };
  });

  async function acknowledge(r: AutomationResult) {
    if (busyId != null) return;
    busyId = r.run.id;
    ++loadSeq; // invalidate any in-flight load that predates the acknowledgment
    try {
      await AIService.AcknowledgeAutomationRun(r.run.id);
      results = results.filter((x) => x.run.id !== r.run.id);
    } catch (e) {
      toasts.error(errorMessage(e));
      void load();
    } finally {
      busyId = null;
    }
  }
</script>

{#if results.length > 0}
  <section class="card overflow-hidden" aria-label="Automation results">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3 min-[900px]:px-5">
      <div class="flex min-w-0 items-center gap-2">
        <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-violetsoft text-violet"><Bot size={15} /></span>
        <h2 class="text-sm font-semibold tracking-[-0.01em]">Automation results</h2>
        <span class="chip-violet num">{results.length}</span>
      </div>
      <button class="btn-ghost shrink-0 !h-8" onclick={() => app.navigate("automations")}>
        Open Automations <ArrowUpRight size={13} />
      </button>
    </div>
    <div class="divide-y divide-line">
      {#each results as r (r.run.id)}
        <div class="p-4 min-[900px]:px-5">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex min-w-0 flex-wrap items-center gap-1.5">
                <span class="min-w-0 max-w-full truncate text-[13px] font-semibold text-ink">{r.automationName || r.run.automationName || "Automation"}</span>
                <span class={runStatusChip(r.run.status)}>{runStatusLabel(r.run.status)}</span>
                <span class="text-[11px] text-muted">{formatRunTime(r.run.finishedAt || r.run.startedAt)}</span>
                {#if r.run.toolCalls > 0}
                  <span class="text-[11px] text-muted">· {r.run.toolCalls} tool {r.run.toolCalls === 1 ? "call" : "calls"}</span>
                {/if}
              </div>
            </div>
            <button
              class="btn-secondary !h-8 shrink-0 !px-2.5 !text-xs"
              onclick={() => void acknowledge(r)}
              disabled={busyId != null}
              title="Dismiss this result from Today"
              aria-label={`Dismiss ${r.automationName || "automation result"}`}
            >
              <Check size={13} /> {busyId === r.run.id ? "Dismissing…" : "Dismiss"}
            </button>
          </div>
          {#if r.run.error}
            <p class="mt-2 whitespace-pre-wrap break-words rounded-md border border-bad/25 bg-badsoft px-2.5 py-2 text-[12px] leading-relaxed text-bad">{r.run.error}</p>
          {/if}
          {#if r.run.outputMd}
            <div class="mt-2 max-h-56 overflow-y-auto overflow-x-hidden rounded-lg border border-line bg-bg/40 px-3 py-2">
              <MarkdownView content={r.run.outputMd} className="ai-markdown" />
            </div>
          {/if}
        </div>
      {/each}
    </div>
  </section>
{/if}
