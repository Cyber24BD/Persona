<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { AlertTriangle, Loader2, Mic, Settings2, Square, Upload, X } from "lucide-svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import { errorMessage } from "../format";
  import {
    MAX_AUDIO_BYTES,
    MAX_RECORD_SECONDS,
    audioFileName,
    audioMimeFromFileName,
    blobToBase64,
    fileToBase64,
    formatAudioTime,
    microphoneErrorMessage,
    pickRecorderMime,
    resolveAudioMime,
    type AudioPayload,
  } from "../voice";

  let {
    transcribe = false,
    disabled = false,
    maxSeconds = MAX_RECORD_SECONDS,
    compact = false,
    label = "",
    prefix = "",
    onTranscript,
    onAudio,
    onError,
    onActiveChange,
    onConfigure,
  }: {
    transcribe?: boolean;
    disabled?: boolean;
    maxSeconds?: number;
    compact?: boolean;
    label?: string;
    prefix?: string;
    onTranscript?: (text: string) => void | Promise<void>;
    onAudio?: (payload: AudioPayload) => void | Promise<void>;
    onError?: (message: string) => void;
    onActiveChange?: (active: boolean) => void;
    onConfigure?: () => void;
  } = $props();

  type Phase = "idle" | "requesting" | "recording" | "transcribing" | "saving";
  let phase = $state<Phase>("idle");
  let error = $state("");
  let configKnown = $state(false);
  let configured = $state(false);
  let configError = $state("");
  let elapsed = $state(0);
  let level = $state(0.25);
  let fileEl = $state<HTMLInputElement | undefined>();

  let mediaRecorder: MediaRecorder | null = null;
  let stream: MediaStream | null = null;
  let chunks: Blob[] = [];
  let cancelled = false;
  let sessionSeq = 0;
  let startedAt = 0;
  let tickHandle: ReturnType<typeof setInterval> | null = null;
  let rafHandle: number | null = null;
  let audioCtx: AudioContext | null = null;
  let recordMime = "";
  let destroyed = false;

  const capSeconds = $derived(Math.max(5, Math.min(600, Number(maxSeconds) || MAX_RECORD_SECONDS)));
  const busy = $derived(phase !== "idle");
  const statusLabel = $derived(
    phase === "requesting"
      ? "Requesting microphone…"
      : phase === "recording"
        ? "Recording"
        : phase === "transcribing"
          ? "Transcribing…"
          : phase === "saving"
            ? "Saving…"
            : "",
  );

  function setPhase(next: Phase) {
    phase = next;
    onActiveChange?.(next !== "idle");
  }

  function reportError(message: string) {
    error = message;
    onError?.(message);
  }

  async function refreshConfig(): Promise<boolean> {
    try {
      const cfg = await AIService.GetTranscriptionConfig();
      configured = !!cfg?.configured;
      configError = "";
    } catch (e) {
      configured = false;
      configError = errorMessage(e);
    } finally {
      configKnown = true;
    }
    return configured;
  }

  onMount(() => {
    if (transcribe) void refreshConfig();
  });

  function cleanupMedia() {
    if (tickHandle != null) {
      clearInterval(tickHandle);
      tickHandle = null;
    }
    if (rafHandle != null) {
      cancelAnimationFrame(rafHandle);
      rafHandle = null;
    }
    if (stream) {
      for (const track of stream.getTracks()) {
        try {
          track.stop();
        } catch {
          // Track already ended.
        }
      }
      stream = null;
    }
    if (audioCtx) {
      try {
        const closing = audioCtx.close();
        if (closing && typeof closing.catch === "function") closing.catch(() => {});
      } catch {
        // Audio context already closed.
      }
      audioCtx = null;
    }
    level = 0.25;
  }

  function stopRecorderQuietly() {
    const rec = mediaRecorder;
    mediaRecorder = null;
    chunks = [];
    if (rec) {
      // Detach handlers first so a late onstop/ondataavailable callback from the
      // cancelled recorder cannot touch state after resetToIdle/destroy.
      try {
        rec.ondataavailable = null;
        rec.onerror = null;
        rec.onstop = null;
      } catch {
        // Ignore handler teardown errors.
      }
      try {
        if (rec.state !== "inactive") rec.stop();
      } catch {
        // Recorder already stopped.
      }
    }
  }

  function resetToIdle() {
    cleanupMedia();
    elapsed = 0;
    setPhase("idle");
  }

  // Cancels an in-flight recording or ignores a pending transcription result.
  export function cancel() {
    sessionSeq++;
    cancelled = true;
    stopRecorderQuietly();
    resetToIdle();
    error = "";
  }

  onDestroy(() => {
    destroyed = true;
    sessionSeq++;
    cancelled = true;
    stopRecorderQuietly();
    cleanupMedia();
    if (phase !== "idle") onActiveChange?.(false);
  });

  function startMeter(activeStream: MediaStream) {
    try {
      const Ctor = (window as any).AudioContext || (window as any).webkitAudioContext;
      if (!Ctor) return;
      const ctx: AudioContext = new Ctor();
      audioCtx = ctx;
      const source = ctx.createMediaStreamSource(activeStream);
      const analyser = ctx.createAnalyser();
      analyser.fftSize = 256;
      source.connect(analyser);
      const data = new Uint8Array(analyser.fftSize);
      const tick = () => {
        if (destroyed || !audioCtx) return;
        try {
          analyser.getByteTimeDomainData(data);
          let sum = 0;
          for (let i = 0; i < data.length; i++) {
            const v = (data[i] - 128) / 128;
            sum += v * v;
          }
          const rms = Math.sqrt(sum / data.length);
          level = Math.max(0.08, Math.min(1, rms * 4.5));
        } catch {
          // Level meter is best-effort.
        }
        rafHandle = requestAnimationFrame(tick);
      };
      rafHandle = requestAnimationFrame(tick);
    } catch {
      // Level meter is optional; recording continues without it.
    }
  }

  function startTimer() {
    startedAt = Date.now();
    elapsed = 0;
    tickHandle = setInterval(() => {
      if (mediaRecorder == null && phase !== "recording") return;
      const sec = (Date.now() - startedAt) / 1000;
      elapsed = sec;
      if (sec >= capSeconds) {
        if (tickHandle != null) {
          clearInterval(tickHandle);
          tickHandle = null;
        }
        stopRecording();
      }
    }, 100);
  }

  async function start() {
    if (disabled || busy) return;
    error = "";
    setPhase("requesting");
    const startToken = ++sessionSeq;
    if (transcribe) {
      const ok = await refreshConfig();
      // The request phase can be cancelled (or a newer start can replace it)
      // while config is loading; never start the microphone in that case.
      if (destroyed || startToken !== sessionSeq || phase !== "requesting") return;
      if (!ok) {
        setPhase("idle");
        reportError("Voice transcription isn't set up yet. Add an AI provider and transcription model in AI → Providers.");
        return;
      }
    }
    if (typeof navigator === "undefined" || !navigator.mediaDevices || typeof navigator.mediaDevices.getUserMedia !== "function") {
      setPhase("idle");
      reportError("Microphone recording isn't available in this environment. Use Upload audio instead.");
      return;
    }
    if (typeof MediaRecorder === "undefined") {
      setPhase("idle");
      reportError("Audio recording isn't supported in this environment. Use Upload audio instead.");
      return;
    }
    cancelled = false;
    const seq = ++sessionSeq;
    let activeStream: MediaStream;
    try {
      activeStream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch (e) {
      if (seq !== sessionSeq) return;
      setPhase("idle");
      reportError(microphoneErrorMessage(e));
      return;
    }
    if (seq !== sessionSeq || destroyed) {
      for (const track of activeStream.getTracks()) track.stop();
      return;
    }
    stream = activeStream;
    chunks = [];
    const chosen = pickRecorderMime();
    recordMime = chosen;
    let rec: MediaRecorder;
    try {
      rec = chosen ? new MediaRecorder(activeStream, { mimeType: chosen }) : new MediaRecorder(activeStream);
    } catch {
      try {
        rec = new MediaRecorder(activeStream);
        recordMime = "";
      } catch (e2) {
        cleanupMedia();
        setPhase("idle");
        reportError(microphoneErrorMessage(e2));
        return;
      }
    }
    mediaRecorder = rec;
    rec.ondataavailable = (ev: BlobEvent) => {
      if (ev.data && ev.data.size > 0) chunks.push(ev.data);
    };
    rec.onerror = () => {
      if (seq !== sessionSeq) return;
      cancelled = true;
      stopRecorderQuietly();
      resetToIdle();
      reportError("Recording failed. Check the microphone and try again.");
    };
    rec.onstop = () => {
      if (seq !== sessionSeq) return;
      const parts = chunks;
      const rawMime = rec.mimeType || recordMime || parts[0]?.type || "audio/webm";
      const durationSec = Math.max(0.1, elapsed);
      cleanupMedia();
      mediaRecorder = null;
      chunks = [];
      if (cancelled) {
        resetToIdle();
        return;
      }
      const probeName = audioFileName(rawMime, "probe");
      const mime = resolveAudioMime(rawMime, probeName) || audioMimeFromFileName(probeName) || "audio/webm";
      const blob = new Blob(parts, { type: mime });
      if (blob.size === 0) {
        resetToIdle();
        reportError("Nothing was recorded. Try again.");
        return;
      }
      if (blob.size > MAX_AUDIO_BYTES) {
        resetToIdle();
        reportError("The recording is larger than the 25 MB limit.");
        return;
      }
      elapsed = durationSec;
      setPhase(transcribe ? "transcribing" : "saving");
      void handleBlob(blob, mime, audioFileName(mime, prefix || (transcribe ? "voice" : "audio-memo")), durationSec, seq);
    };
    try {
      rec.start();
    } catch (e) {
      cleanupMedia();
      mediaRecorder = null;
      setPhase("idle");
      reportError(microphoneErrorMessage(e));
      return;
    }
    startTimer();
    startMeter(activeStream);
    setPhase("recording");
  }

  function stopRecording() {
    if (phase !== "recording") return;
    const rec = mediaRecorder;
    if (!rec) {
      resetToIdle();
      return;
    }
    // onstop finishes the capture; an inactive recorder is already stopping.
    if (rec.state === "inactive") return;
    try {
      rec.stop();
    } catch {
      resetToIdle();
    }
  }

  async function handleBlob(blob: Blob, mime: string, fileName: string, durationSec: number, seq: number) {
    cancelled = false;
    const payload: AudioPayload = {
      base64: "",
      mime,
      fileName,
      sizeBytes: blob.size,
      durationSec,
    };
    try {
      const base64 = await blobToBase64(blob);
      if (seq !== sessionSeq || destroyed) return;
      payload.base64 = base64;
    } catch (e) {
      resetToIdle();
      reportError(errorMessage(e));
      return;
    }
    await processPayload(payload, seq);
  }

  async function processPayload(payload: AudioPayload, seq: number) {
    error = "";
    try {
      if (transcribe) {
        const ok = await refreshConfig();
        if (seq !== sessionSeq || destroyed) return;
        if (!ok) {
          resetToIdle();
          reportError("Voice transcription isn't set up yet. Add an AI provider and transcription model in AI → Providers.");
          return;
        }
        setPhase("transcribing");
        const result = await AIService.TranscribeAudio(payload.base64, payload.mime, payload.fileName);
        if (seq !== sessionSeq || destroyed) return;
        const text = String(result?.text ?? "").trim();
        if (!text) {
          resetToIdle();
          reportError("No speech was recognized. Try again or type it manually.");
          return;
        }
        await onTranscript?.(text);
        if (seq !== sessionSeq || destroyed) return;
        resetToIdle();
      } else {
        setPhase("saving");
        await onAudio?.(payload);
        if (seq !== sessionSeq || destroyed) return;
        resetToIdle();
      }
    } catch (e) {
      if (seq !== sessionSeq || destroyed) return;
      resetToIdle();
      reportError(errorMessage(e));
    }
  }

  async function onFilePicked(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file || disabled || busy) return;
    error = "";
    if (file.size === 0) {
      reportError("The audio file is empty.");
      return;
    }
    if (file.size > MAX_AUDIO_BYTES) {
      reportError("The audio file is larger than the 25 MB limit.");
      return;
    }
    let mime = resolveAudioMime(file.type, file.name);
    if (!mime) mime = audioMimeFromFileName(file.name);
    if (!mime) {
      reportError("Unsupported audio file. Use webm, ogg, wav, m4a, mp4 or mp3.");
      return;
    }
    const seq = ++sessionSeq;
    cancelled = false;
    setPhase("saving");
    try {
      const base64 = await fileToBase64(file);
      if (seq !== sessionSeq || destroyed) return;
      const payload: AudioPayload = {
        base64,
        mime,
        fileName: file.name || audioFileName(mime, prefix || (transcribe ? "voice" : "audio-memo")),
        sizeBytes: file.size,
      };
      await processPayload(payload, seq);
    } catch (err) {
      if (seq !== sessionSeq || destroyed) return;
      resetToIdle();
      reportError(errorMessage(err));
    }
  }

  function pickFile() {
    if (disabled || busy) return;
    error = "";
    fileEl?.click();
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (e.key !== "Escape" || phase === "idle") return;
    e.preventDefault();
    e.stopPropagation();
    cancel();
  }

  const btnCompact = "btn-secondary !h-8 !px-2 !text-[11px]";
  const btnBase = $derived(compact ? btnCompact : "btn-secondary btn-sm");
</script>

<svelte:window onkeydown={onWindowKeydown} />

<div class="flex min-w-0 max-w-full flex-wrap items-center gap-1.5" data-voice-recorder>
  {#if phase === "idle"}
    <button
      type="button"
      class="{btnBase} shrink-0 whitespace-nowrap {error && transcribe && configKnown && !configured ? '!border-warn/40' : ''}"
      onclick={() => void start()}
      disabled={disabled}
      title={transcribe ? "Record voice and transcribe to text" : "Record an audio memo"}
      aria-label={transcribe ? "Record voice input" : "Record audio memo"}
    >
      <Mic size={compact ? 12 : 13} />
      {#if label}{label}{:else}{transcribe ? "Voice" : "Record"}{/if}
    </button>
    <button
      type="button"
      class="btn-ghost shrink-0 whitespace-nowrap {compact ? '!h-8 !px-2 !text-[11px]' : 'btn-sm'}"
      onclick={pickFile}
      disabled={disabled}
      title="Upload an audio file instead"
      aria-label="Upload an audio file"
    >
      <Upload size={compact ? 12 : 13} />
      {#if !compact}Upload{/if}
    </button>
  {:else}
    <div
      class="inline-flex min-h-8 max-w-full min-w-0 flex-wrap items-center gap-1.5 rounded-[8px] border border-line bg-surface2/60 px-2 py-1 text-[11px] text-ink2"
      role="status"
      aria-live="polite"
    >
      {#if phase === "recording"}
        <span class="h-2 w-2 animate-pulse rounded-full bg-bad"></span>
        <span class="font-medium text-ink">Recording</span>
        <span class="inline-flex items-end gap-[2px]" aria-hidden="true">
          {#each [1, 2, 3, 4, 5] as i (i)}
            <span
              class="w-[3px] rounded-full transition-opacity {i / 5 <= level ? 'bg-bad opacity-100' : 'bg-line opacity-60'}"
              style="height: {4 + i * 2}px"
            ></span>
          {/each}
        </span>
        <span class="tabular-nums text-muted">{formatAudioTime(elapsed)} / {formatAudioTime(capSeconds)}</span>
      {:else}
        <Loader2 size={12} class="animate-spin text-accent" />
        <span class="min-w-0 font-medium text-ink">{statusLabel}</span>
      {/if}
      {#if phase === "recording"}
        <button type="button" class="btn-accent !h-8 shrink-0 !px-2.5 !text-[11px]" onclick={stopRecording} title="Stop recording" aria-label="Stop recording">
          <Square size={10} /> Stop
        </button>
      {/if}
      <button type="button" class="btn-ghost !h-8 shrink-0 !px-2.5 !text-[11px]" onclick={cancel} title="Cancel" aria-label="Cancel voice recording">
        <X size={11} /> Cancel
      </button>
    </div>
  {/if}

  <input
    bind:this={fileEl}
    type="file"
    accept="audio/*,.webm,.ogg,.oga,.opus,.wav,.m4a,.mp4,.mp3,.mpeg"
    class="hidden"
    onchange={onFilePicked}
  />

  {#if transcribe && configKnown && !configured && !error}
    <div class="flex w-full min-w-0 flex-wrap items-center gap-1.5 rounded-[8px] border border-warn/30 bg-warnsoft px-2.5 py-1.5 text-[11px] leading-snug text-warn">
      <AlertTriangle size={12} class="shrink-0" />
      <span class="min-w-[150px] flex-1">
        Voice transcription isn't configured yet. Add a provider and transcription model in AI → Providers. Android native speech works without it.
      </span>
      {#if onConfigure}
        <button type="button" class="btn-secondary !h-8 shrink-0 !px-2.5 !text-[11px]" onclick={() => onConfigure?.()}>
          <Settings2 size={11} /> Open AI Providers
        </button>
      {/if}
    </div>
  {/if}

  {#if error}
    <div class="flex w-full min-w-0 flex-wrap items-start gap-1.5 rounded-[8px] border border-bad/30 bg-badsoft px-2.5 py-1.5 text-[11px] leading-snug text-bad" role="alert">
      <AlertTriangle size={12} class="mt-0.5 shrink-0" />
      <span class="min-w-[150px] flex-1 break-words">{error}</span>
      {#if transcribe && configKnown && !configured && onConfigure}
        <button type="button" class="btn-secondary !h-8 shrink-0 !px-2.5 !text-[11px]" onclick={() => onConfigure?.()}>
          <Settings2 size={11} /> AI Providers
        </button>
      {/if}
    </div>
  {/if}
  {#if configError && !error}
    <span class="w-full break-words text-[11px] text-bad">{configError}</span>
  {/if}
</div>
