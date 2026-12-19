<script lang="ts">
  import { Check, ChevronDown, PencilLine, Plus, ShieldAlert, Trash2, Wrench, X } from "lucide-svelte";
  import type { AiApprovalEvent } from "../api/events";
  import {
    asRecord,
    formatValue,
    humanizeKey,
    isEmptyValue,
    prettyJSON,
    toolAction,
    toolTitle,
    valuesDiffer,
  } from "../aiFormat";

  let {
    approval,
    onapprove,
  }: {
    approval: AiApprovalEvent;
    onapprove: (callId: string, approve: boolean) => void;
  } = $props();

  const action = $derived(toolAction(approval.toolName));
  const title = $derived(toolTitle(approval.toolName));
  const args = $derived(asRecord(approval.args) ?? {});
  const before = $derived(asRecord(approval.before));
  const cardBorder = $derived(action === "delete" ? "border-bad/35" : "border-warn/35");
  const headerTone = $derived(action === "delete" ? "bg-badsoft/60" : "bg-warnsoft/70");

  const heading = $derived(
    action === "delete"
      ? `Approve deletion: ${title.replace(/^Delete /, "")}`
      : action === "create"
        ? `Approve: ${title}`
        : action === "update"
          ? `Approve: ${title}`
          : `Approve tool run: ${title}`,
  );

  const argRows = $derived.by(() => {
    const rows: { key: string; label: string; next: string; prev: string | null }[] = [];
    for (const [key, value] of Object.entries(args)) {
      if (isEmptyValue(value)) continue;
      const hasBefore = before !== null && Object.prototype.hasOwnProperty.call(before, key);
      const changed = hasBefore && valuesDiffer(before[key], value);
      rows.push({
        key,
        label: humanizeKey(key),
        next: formatValue(value),
        prev: changed ? formatValue(before[key]) : null,
      });
    }
    return rows;
  });

  const beforeRows = $derived.by(() => {
    if (!before) return [];
    const rows: { key: string; label: string; value: string }[] = [];
    for (const [key, value] of Object.entries(before)) {
      if (isEmptyValue(value)) continue;
      if (key.endsWith("Md") || key.endsWith("Json")) continue;
      rows.push({ key, label: humanizeKey(key), value: formatValue(value, 180) });
    }
    return rows.slice(0, 9);
  });

  const hasChanges = $derived(argRows.some((r) => r.prev !== null));
  const argsText = $derived(prettyJSON(approval.args));
  const beforeText = $derived(before ? prettyJSON(approval.before) : "");
  const confirmLabel = $derived(action === "delete" ? "Delete" : action === "create" ? "Create" : action === "update" ? "Apply changes" : "Approve");
  const confirmClass = $derived(
    action === "delete"
      ? "btn !h-9 border border-bad/35 bg-surface !px-3.5 !text-[13px] font-semibold !text-bad hover:border-bad/70 hover:bg-badsoft"
      : "btn-accent !h-9 !px-3.5 !text-[13px]",
  );
</script>

<div class="overflow-hidden rounded-[10px] border bg-surface shadow-card {cardBorder}">
  <div class="flex items-start gap-2.5 px-3.5 py-3 {headerTone}">
    <div class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full {action === 'delete' ? 'bg-surface text-bad' : 'bg-surface text-warn'}">
      {#if action === "delete"}
        <Trash2 size={15} />
      {:else if action === "create"}
        <Plus size={15} />
      {:else if action === "update"}
        <PencilLine size={15} />
      {:else}
        <Wrench size={15} />
      {/if}
    </div>
    <div class="min-w-0 flex-1">
      <div class="text-[13px] font-semibold leading-snug text-ink">{heading}</div>
      <div class="mt-1 flex flex-wrap items-center gap-1.5">
        <span class={action === "delete" ? "chip-bad" : "chip-warn"}>{action === "other" ? "tool" : action}</span>
        <span class="chip-neutral">{approval.module || "general"}</span>
        <span class="font-mono text-[10.5px] text-muted">{approval.toolName}</span>
      </div>
      {#if approval.summary}
        <p class="mt-1.5 text-[12px] leading-relaxed text-ink2">{approval.summary}</p>
      {/if}
    </div>
  </div>

  <div class="px-3.5 py-3">
    {#if action === "delete"}
      {#if beforeRows.length > 0}
        <p class="mb-2 text-[11px] font-semibold uppercase tracking-[0.1em] text-bad">This record will be deleted</p>
        <dl class="grid grid-cols-[minmax(84px,auto)_minmax(0,1fr)] gap-x-3 gap-y-1.5">
          {#each beforeRows as row (row.key)}
            <dt class="text-[11.5px] font-medium text-muted">{row.label}</dt>
            <dd class="min-w-0 break-words text-[12.5px] text-ink">{row.value}</dd>
          {/each}
        </dl>
      {:else if argRows.length > 0}
        <dl class="grid grid-cols-[minmax(84px,auto)_minmax(0,1fr)] gap-x-3 gap-y-1.5">
          {#each argRows as row (row.key)}
            <dt class="text-[11.5px] font-medium text-muted">{row.label}</dt>
            <dd class="min-w-0 break-words text-[12.5px] text-ink">{row.next}</dd>
          {/each}
        </dl>
      {/if}
      <p class="mt-2.5 flex items-start gap-1.5 rounded-lg bg-badsoft/60 px-2.5 py-1.5 text-[11.5px] leading-relaxed text-bad">
        <ShieldAlert size={13} class="mt-0.5 shrink-0" />
        <span>Deletes always ask for approval, even when auto-approve is on. You can undo this from Activity &amp; tools afterwards.</span>
      </p>
    {:else if argRows.length > 0}
      {#if hasChanges}
        <p class="mb-2 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">Changes to apply</p>
      {/if}
      <dl class="grid grid-cols-[minmax(84px,auto)_minmax(0,1fr)] gap-x-3 gap-y-1.5">
        {#each argRows as row (row.key)}
          <dt class="text-[11.5px] font-medium text-muted">{row.label}</dt>
          <dd class="min-w-0 break-words text-[12.5px] text-ink">
            {#if row.prev !== null}
              <span class="text-muted line-through decoration-muted/60">{row.prev}</span>
              <span class="mx-1 text-muted" aria-hidden="true">→</span>
              <span class="font-semibold text-ink">{row.next}</span>
            {:else}
              <span>{row.next}</span>
            {/if}
          </dd>
        {/each}
      </dl>
      {#if action === "update" && !hasChanges}
        <p class="mt-2 text-[11px] text-muted">These values match the current record.</p>
      {/if}
    {:else}
      <p class="text-[12px] text-muted">This tool needs no extra details.</p>
    {/if}

    {#if argsText || beforeText}
      <details class="group mt-3 border-t border-line pt-2">
        <summary class="flex cursor-pointer list-none items-center gap-1 text-[11px] font-medium text-muted transition hover:text-ink">
          <ChevronDown size={12} class="transition group-open:rotate-180" /> View raw JSON
        </summary>
        <div class="mt-1.5 space-y-2">
          {#if argsText}
            <div>
              <div class="mb-0.5 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-muted">Arguments</div>
              <pre class="max-h-40 overflow-auto rounded-lg border border-line bg-surface2/70 px-2.5 py-2 font-mono text-[11px] leading-relaxed text-ink2">{argsText}</pre>
            </div>
          {/if}
          {#if beforeText}
            <div>
              <div class="mb-0.5 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-muted">Current record</div>
              <pre class="max-h-40 overflow-auto rounded-lg border border-line bg-surface2/70 px-2.5 py-2 font-mono text-[11px] leading-relaxed text-ink2">{beforeText}</pre>
            </div>
          {/if}
        </div>
      </details>
    {/if}
  </div>

  <div class="flex flex-wrap items-center gap-2 border-t border-line bg-surface2/40 px-3.5 py-2.5">
    <button type="button" class={confirmClass} onclick={() => onapprove(approval.callId, true)}>
      <Check size={14} /> {confirmLabel}
    </button>
    <button type="button" class="btn-secondary !h-9 !px-3.5 !text-[13px]" onclick={() => onapprove(approval.callId, false)}>
      <X size={14} /> Reject
    </button>
    <span class="ml-auto text-[11px] text-muted">Nothing changes until you approve.</span>
  </div>
</div>
