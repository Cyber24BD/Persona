<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { Download, Loader2, Pause, Play, Trash2 } from "lucide-svelte";
  import { errorMessage } from "../format";
  import { base64ToBlob, formatAudioTime, resolveAudioMime } from "../voice";

  interface AttachmentDataLike {
    base64: string;
    mime?: string | null;
    fileName?: string | null;
  }

  let {
    id,
    fileName,
    mime,
    sizeBytes = 0,
    pending = false,
    load,
    onDelete,
    deleting = false,
    compact = false,
  }: {
    id: number;
    fileName: string;
    mime: string;
    sizeBytes?: number;
    pending?: boolean;
    load: (id: number) => Promise<AttachmentDataLike>;
    onDelete?: () => void;
    deleting?: boolean;
    compact?: boolean;
  } = $props();

  let audioEl = $state<HTMLAudioElement | undefined>();
  let blobUrl = $state<string | null>(null);
  let loading = $state(false);
  let playing = $state(false);
  let currentTime = $state(0);
  let duration = $state(0);
  let error = $state("");

  let loadPromise: Promise<string> | null = null;
  let destroyed = false;

  const timeLabel = $derived(
    duration > 0 || currentTime > 0 ? `${formatAudioTime(currentTime)} / ${formatAudioTime(duration || 0)}` : "",
  );

  function revokeUrl() {
    if (blobUrl) {
      try {
        URL.revokeObjectURL(blobUrl);
      } catch {
        // URL already revoked.
      }
      blobUrl = null;
    }
  }

  onDestroy(() => {
    destroyed = true;
    if (audioEl) {
      try {
        audioEl.pause();
      } catch {
        // Ignore teardown errors.
      }
    }
    revokeUrl();
  });

  async function ensureLoaded(): Promise<string> {
    if (blobUrl) return blobUrl;
    if (loadPromise) return loadPromise;
    error = "";
    loading = true;
    loadPromise = (async () => {
      try {
        const data = await load(id);
        if (destroyed) return "";
        // Only allow listed audio types in the blob URL. A tampered attachment
        // row (or a non-audio file reusing an audio extension) must never turn
        // into an HTML/script blob that the browser could interpret.
        const resolvedMime = resolveAudioMime(String(data.mime || mime || ""), fileName);
        if (!resolvedMime) {
          throw new Error("Unsupported audio format.");
        }
        const blob = base64ToBlob(data.base64, resolvedMime);
        const url = URL.createObjectURL(blob);
        revokeUrl();
        blobUrl = url;
        return url;
      } catch (e) {
        if (!destroyed) error = errorMessage(e);
        throw e;
      } finally {
        loading = false;
        loadPromise = null;
      }
    })();
    return loadPromise;
  }

  async function togglePlay() {
    if (loading) return;
    error = "";
    try {
      const url = await ensureLoaded();
      if (!url || destroyed) return;
      await tick();
      const el = audioEl;
      if (!el) return;
      if (el.paused) {
        await el.play();
      } else {
        el.pause();
      }
    } catch {
      if (!error) error = "Could not play this audio memo.";
    }
  }

  async function download() {
    if (loading) return;
    error = "";
    try {
      const url = await ensureLoaded();
      if (!url || destroyed) return;
      const a = document.createElement("a");
      a.href = url;
      a.download = safeDownloadName(fileName);
      document.body.appendChild(a);
      a.click();
      a.remove();
    } catch {
      // Error already surfaced inline.
    }
  }

  function onLoadedMetadata() {
    const el = audioEl;
    if (el && Number.isFinite(el.duration) && el.duration > 0) duration = el.duration;
  }

  function onTimeUpdate() {
    const el = audioEl;
    if (el && Number.isFinite(el.currentTime)) currentTime = el.currentTime;
  }

  function onEnded() {
    playing = false;
    const el = audioEl;
    if (el) {
      try {
        el.currentTime = 0;
      } catch {
        // Ignore seek errors.
      }
    }
    currentTime = 0;
  }

  function sizeLabel(bytes: number): string {
    if (!bytes || bytes < 0) return "";
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  function safeDownloadName(raw: string): string {
    let name = String(raw ?? "").replace(/\\/g, "/");
    const slash = name.lastIndexOf("/");
    if (slash >= 0) name = name.slice(slash + 1);
    name = name.replace(/[\u0000-\u001f\u007f]/g, "").trim();
    if (!name || name === "." || name === "..") return "audio-memo";
    if (name.length > 180) {
      const dot = name.lastIndexOf(".");
      const ext = dot > 0 && name.length - dot <= 12 ? name.slice(dot) : "";
      name = name.slice(0, 180 - ext.length) + ext;
    }
    return name;
  }
</script>

<div
  class="flex min-w-0 max-w-full flex-col gap-1 sm:inline-flex"
>
  <div
    class="flex min-h-9 w-full max-w-full min-w-0 flex-wrap items-center gap-1 rounded-[8px] border border-line bg-surface2/50 px-1.5 py-1 text-[11px] text-ink2 sm:inline-flex sm:min-h-8 sm:w-auto {compact ? '' : 'sm:gap-1.5'}"
  >
    <button
      type="button"
      class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-accentsoft text-accent transition hover:bg-accentsoft/80 disabled:opacity-60 min-[900px]:h-7 min-[900px]:w-7"
      onclick={() => void togglePlay()}
      disabled={loading}
      title={playing ? "Pause audio memo" : "Play audio memo"}
      aria-label={playing ? `Pause ${fileName}` : `Play ${fileName}`}
      aria-pressed={playing}
    >
      {#if loading}
        <Loader2 size={12} class="animate-spin" />
      {:else if playing}
        <Pause size={12} />
      {:else}
        <Play size={12} />
      {/if}
    </button>
    <span class="min-w-0 flex-1 truncate font-medium text-ink sm:flex-none sm:max-w-[190px]" title={fileName || "Audio memo"}>{fileName || "Audio memo"}</span>
    {#if pending}
      <span class="shrink-0 rounded bg-tealsoft px-1 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-teal">sync</span>
    {/if}
    {#if timeLabel}
      <span class="shrink-0 tabular-nums text-muted">{timeLabel}</span>
    {:else if sizeLabel(sizeBytes)}
      <span class="shrink-0 text-[10px] text-muted">{sizeLabel(sizeBytes)}</span>
    {/if}
    <button
      type="button"
      class="grid h-8 w-8 shrink-0 place-items-center rounded text-muted transition hover:bg-surface2 hover:text-ink disabled:opacity-60 min-[900px]:h-7 min-[900px]:w-7"
      onclick={() => void download()}
      disabled={loading}
      title="Download audio memo"
      aria-label={`Download ${fileName}`}
    >
      <Download size={12} />
    </button>
    {#if onDelete}
      <button
        type="button"
        class="grid h-8 w-8 shrink-0 place-items-center rounded text-muted transition hover:bg-badsoft hover:text-bad disabled:opacity-60 min-[900px]:h-7 min-[900px]:w-7"
        onclick={() => onDelete?.()}
        disabled={deleting}
        title="Delete audio memo"
        aria-label={`Delete ${fileName}`}
      >
        <Trash2 size={12} />
      </button>
    {/if}
  </div>
  {#if error}
    <span class="max-w-full break-words text-[10.5px] leading-snug text-bad sm:max-w-[260px]" role="alert">{error}</span>
  {/if}
  <audio
    bind:this={audioEl}
    src={blobUrl ?? undefined}
    preload="metadata"
    class="hidden"
    onplay={() => (playing = true)}
    onpause={() => (playing = false)}
    onended={onEnded}
    ontimeupdate={onTimeUpdate}
    onloadedmetadata={onLoadedMetadata}
    onerror={() => {
      playing = false;
      if (blobUrl) error = "Could not play this audio memo.";
    }}
  ></audio>
</div>
