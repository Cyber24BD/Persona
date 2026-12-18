<script lang="ts">
  import { cloudSync } from "./state.svelte";
  import { formatBytes } from "../notes";
  import { Download, Loader2, Paperclip, RefreshCw } from "lucide-svelte";

  const pending = $derived(cloudSync.pending);
  const configured = $derived(cloudSync.status?.configured ?? false);
  const busy = $derived(
    cloudSync.fetchingAttachments || cloudSync.fetchingAttachmentId != null,
  );
</script>

<div class="card p-4">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-1.5">
      <Paperclip size={15} class="text-violet" />
      <h3 class="text-[13px] font-semibold text-ink">Attachments on this device</h3>
      {#if pending.length > 0}
        <span class="chip-warn">{pending.length} ready to sync</span>
      {:else}
        <span class="chip-ok">All synced</span>
      {/if}
    </div>
    {#if pending.length > 0}
      <button
        class="btn-secondary !h-8 !px-3 !text-xs"
        onclick={() => void cloudSync.fetchAllAttachments()}
        disabled={!configured || busy}
      >
        {#if cloudSync.fetchingAttachments}
          <Loader2 size={13} class="animate-spin" />
        {:else}
          <RefreshCw size={13} />
        {/if}
        Download all
      </button>
    {/if}
  </div>
  <p class="mt-1 text-xs leading-relaxed text-muted">
    Attachment metadata syncs right away. Files download on demand when you open a preview, or here in one batch.
    Offline or not-yet-downloaded files stay as “ready to sync” placeholders.
  </p>
  {#if pending.length === 0}
    <p class="mt-3 rounded-lg border border-dashed border-line bg-bg/40 px-3 py-2 text-[11.5px] text-muted">
      No attachment files are waiting to download on this device.
    </p>
  {:else}
    {#if !configured}
      <p class="mt-2 rounded-lg border border-warn/30 bg-warnsoft px-3 py-2 text-[11.5px] text-warn">
        Connect Cloud Sync with the same Sync Key on this device to download files.
      </p>
    {/if}
    <div class="mt-3 max-h-64 divide-y divide-line overflow-y-auto rounded-xl border border-line">
      {#each pending as att (att.id)}
        <div class="flex items-center gap-2.5 px-3 py-2">
          <div class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-violetsoft text-violet">
            <Paperclip size={13} />
          </div>
          <div class="min-w-0 flex-1">
            <div class="truncate text-[12px] font-medium text-ink">{att.fileName || "Attachment"}</div>
            <div class="text-[10.5px] text-muted">
              {att.ownerModule.replace("_", " ")} · {formatBytes(att.sizeBytes)}
            </div>
          </div>
          <button
            class="btn-secondary !h-7 !px-2.5 !text-[11px]"
            onclick={() => void cloudSync.fetchAttachment(att.id)}
            disabled={!configured || busy}
          >
            {#if cloudSync.fetchingAttachmentId === att.id}
              <Loader2 size={12} class="animate-spin" />
            {:else}
              <Download size={12} />
            {/if}
            Download
          </button>
        </div>
      {/each}
    </div>
  {/if}
</div>
