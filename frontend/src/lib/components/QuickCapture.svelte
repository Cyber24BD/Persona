<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import {
    Zap,
    ListChecks,
    CalendarDays,
    Flame,
    NotebookPen,
    Sparkles,
    CornerDownLeft,
    Bell,
    Flag,
    Repeat,
    Hash,
    AlertTriangle,
    X,
    History,
    Target,
    Share2,
    Mic,
    Square,
    Loader2,
  } from "lucide-svelte";
  import * as CaptureService from "../../../bindings/persona/captureservice";
  import { Kind as CaptureKind, type Parsed } from "../../../bindings/persona/internal/capture/models";
  import { app } from "../stores/app.svelte";
  import { ai } from "../stores/ai.svelte";
  import { toasts } from "../toast.svelte";
  import { errorMessage } from "../format";
  import { registerBackHandler } from "../back.svelte";
  import type { IconComponent } from "../nav";
  import VoiceRecorder from "./VoiceRecorder.svelte";
  import { onAndroidVoiceResult } from "../api/events";
  import { cancelAndroidVoice, isAndroidNativeVoice, startAndroidVoice } from "../voice";

  const examples: { text: string; label: string }[] = [
    { text: "Pay rent tomorrow at 9am #finance !high", label: "Task with date, tag and priority" },
    { text: "Meeting with Alex tomorrow 3pm for 1h", label: "Calendar event with duration" },
    { text: "Habit: read 30 min every day at 9pm", label: "Daily habit with a reminder" },
    { text: "Goal: launch Persona 1.0 by Dec 31 #work", label: "Goal with target date and tag" },
    { text: "Note: ideas for launch", label: "Quick note" },
  ];

  interface RecentCapture {
    text: string;
    title: string;
    kind: string;
    at: number;
  }
  const HISTORY_KEY = "persona-quick-captures";

  let query = $state("");
  let captureSource = $state<"quick" | "share" | "widget">("quick");
  let preview = $state<Parsed | null>(null);
  let previewBusy = $state(false);
  let saving = $state(false);
  let error = $state("");
  let inputEl = $state<HTMLTextAreaElement | undefined>();
  let history = $state<RecentCapture[]>(loadHistory());
  let previewSeq = 0;

  // Voice input state: Android native SpeechRecognizer or web MediaRecorder +
  // configured transcription endpoint.
  let nativeVoice = $state(false);
  let androidListening = $state(false);
  let androidPartial = $state("");
  let webVoiceActive = $state(false);
  let recorderEl = $state<any>();
  const voiceBusy = $derived(androidListening || webVoiceActive);

  const kindMeta = $derived.by(() => {
    switch (preview?.kind) {
      case CaptureKind.KindEvent:
        return { label: "Event", icon: CalendarDays, badge: "bg-tealsoft text-teal", tile: "from-teal to-info" };
      case CaptureKind.KindHabit:
        return { label: "Habit", icon: Flame, badge: "bg-oksoft text-ok", tile: "from-ok to-teal" };
      case CaptureKind.KindNote:
        return { label: "Note", icon: NotebookPen, badge: "bg-rosesoft text-rose", tile: "from-rose to-violet" };
      case CaptureKind.KindGoal:
        return { label: "Goal", icon: Target, badge: "bg-violetsoft text-violet", tile: "from-violet to-accent" };
      default:
        return { label: "Task", icon: ListChecks, badge: "bg-infosoft text-info", tile: "from-accent to-violet" };
    }
  });

  interface DetailChip {
    icon: IconComponent;
    label: string;
    tone: string;
  }

  const chips = $derived.by((): DetailChip[] => {
    const p = preview;
    if (!p) return [];
    const out: DetailChip[] = [];
    const info = "bg-surface2 text-ink2";
    if (p.kind === CaptureKind.KindTodo) {
      if (p.dueDate) {
        out.push({
          icon: CalendarDays,
          label: `${friendlyDate(p.dueDate)}${p.dueTime ? " · " + p.dueTime : ""}`,
          tone: "bg-tealsoft text-teal",
        });
      }
      if (p.priority > 0) {
        out.push({ icon: Flag, label: priorityLabel(p.priority), tone: priorityTone(p.priority) });
      }
      if (p.repeat && p.repeat !== "none") {
        out.push({ icon: Repeat, label: `Repeats ${p.repeat}`, tone: "bg-infosoft text-info" });
      }
      if (p.reminderAt) {
        out.push({ icon: Bell, label: "Reminder set", tone: "bg-warnsoft text-warn" });
      }
      for (const tag of p.tags ?? []) {
        out.push({ icon: Hash, label: tag, tone: info });
      }
    } else if (p.kind === CaptureKind.KindEvent) {
      out.push({ icon: CalendarDays, label: eventWhen(p), tone: "bg-tealsoft text-teal" });
      const rr = rruleLabel(p.rrule);
      if (rr) out.push({ icon: Repeat, label: rr, tone: "bg-infosoft text-info" });
      if ((p.reminderMinutes ?? []).length > 0) {
        const m = (p.reminderMinutes ?? [])[0];
        out.push({
          icon: Bell,
          label: m === 0 ? "Reminder at start" : `Reminder ${m} min before`,
          tone: "bg-warnsoft text-warn",
        });
      }
      if (p.bookName) out.push({ icon: CalendarDays, label: p.bookName, tone: info });
      for (const tag of p.tags ?? []) {
        out.push({ icon: Hash, label: tag, tone: info });
      }
    } else if (p.kind === CaptureKind.KindHabit) {
      out.push({ icon: Flame, label: habitTarget(p), tone: "bg-oksoft text-ok" });
      if (p.reminderTime) {
        out.push({ icon: Bell, label: `Reminder ${p.reminderTime}`, tone: "bg-warnsoft text-warn" });
      }
      for (const tag of p.tags ?? []) {
        out.push({ icon: Hash, label: tag, tone: info });
      }
    } else if (p.kind === CaptureKind.KindNote) {
      const words = countWords(p.bodyMd) + countWords(p.title);
      out.push({ icon: NotebookPen, label: words > 0 ? `${words} words` : "Empty note", tone: info });
      for (const tag of p.tags ?? []) {
        out.push({ icon: Hash, label: tag, tone: info });
      }
    } else if (p.kind === CaptureKind.KindGoal) {
      if (p.dueDate) {
        out.push({ icon: CalendarDays, label: `Target ${friendlyDate(p.dueDate)}`, tone: "bg-violetsoft text-violet" });
      }
      for (const tag of p.tags ?? []) {
        out.push({ icon: Hash, label: tag, tone: info });
      }
    }
    return out;
  });

  function loadHistory(): RecentCapture[] {
    try {
      const raw = localStorage.getItem(HISTORY_KEY);
      if (!raw) return [];
      const parsed = JSON.parse(raw) as unknown;
      if (!Array.isArray(parsed)) return [];
      return parsed
        .filter((x): x is RecentCapture => !!x && typeof x === "object" && typeof (x as RecentCapture).text === "string")
        .slice(0, 6);
    } catch {
      return [];
    }
  }

  function saveHistory(item: RecentCapture) {
    history = [item, ...history.filter((x) => x.text !== item.text)].slice(0, 6);
    try {
      localStorage.setItem(HISTORY_KEY, JSON.stringify(history));
    } catch {
      // Storage may be unavailable (private mode); history is optional.
    }
  }

  function countWords(s: string): number {
    const t = (s ?? "").trim();
    return t ? t.split(/\s+/).length : 0;
  }

  function priorityLabel(p: number): string {
    switch (p) {
      case 4:
        return "Urgent";
      case 3:
        return "High priority";
      case 2:
        return "Medium priority";
      case 1:
        return "Low priority";
      default:
        return "";
    }
  }

  function priorityTone(p: number): string {
    if (p >= 4) return "bg-badsoft text-bad";
    if (p === 3) return "bg-warnsoft text-warn";
    if (p === 2) return "bg-infosoft text-info";
    return "bg-surface2 text-muted";
  }

  function friendlyDate(dateKey: string): string {
    const [y, m, d] = dateKey.split("-").map(Number);
    if (!y || !m || !d) return dateKey;
    const date = new Date(y, m - 1, d);
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    const diff = Math.round((date.getTime() - today.getTime()) / 86400000);
    if (diff === 0) return "Today";
    if (diff === 1) return "Tomorrow";
    if (diff === -1) return "Yesterday";
    return date.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" });
  }

  function fmtTime(d: Date): string {
    try {
      return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", hour12: false });
    } catch {
      return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
    }
  }

  function eventWhen(p: Parsed): string {
    if (!p.startAt) return "Scheduled";
    const start = new Date(p.startAt);
    if (isNaN(start.getTime())) return "Scheduled";
    const day = friendlyDate(
      `${start.getFullYear()}-${String(start.getMonth() + 1).padStart(2, "0")}-${String(start.getDate()).padStart(2, "0")}`,
    );
    if (p.allDay) return `${day} · All day`;
    const end = new Date(p.endAt);
    if (isNaN(end.getTime())) return `${day} · ${fmtTime(start)}`;
    const sameDay = start.toDateString() === end.toDateString();
    return sameDay ? `${day} · ${fmtTime(start)}–${fmtTime(end)}` : `${day} · ${fmtTime(start)}`;
  }

  function rruleLabel(rrule: string): string {
    if (!rrule) return "";
    let freq = "";
    let interval = 1;
    let byDay = "";
    for (const part of rrule.split(";")) {
      const [k, v] = part.split("=");
      if (!v) continue;
      const key = k.trim().toUpperCase();
      if (key === "FREQ") freq = v.trim().toLowerCase();
      else if (key === "INTERVAL") interval = Number(v) || 1;
      else if (key === "BYDAY") byDay = v.trim();
    }
    if (!freq) return "";
    if (freq === "weekly" && byDay) {
      if (byDay.toUpperCase() === "MO,TU,WE,TH,FR") return "Every weekday";
      const names: Record<string, string> = { MO: "Mon", TU: "Tue", WE: "Wed", TH: "Thu", FR: "Fri", SA: "Sat", SU: "Sun" };
      const days = byDay
        .split(",")
        .map((x) => names[x.trim().toUpperCase()])
        .filter(Boolean);
      if (days.length > 0) return interval > 1 ? `Every ${interval} weeks · ${days.join(", ")}` : `Every ${days.join(", ")}`;
    }
    if (interval === 1) return `Repeats ${freq}ly`;
    return `Every ${interval} ${freq.replace("ly", "")}s`;
  }

  function habitTarget(p: Parsed): string {
    switch (p.targetType) {
      case "weekly":
        return `${p.timesPerWeek || p.targetValue}× per week`;
      case "duration":
        return `${Math.round(p.targetValue)} min per day`;
      case "count":
        return `${p.targetValue} ${p.unit || ""} per day`.trim();
      default:
        return p.habitKind === "avoid" ? "Quit habit · daily check" : "Daily check";
    }
  }

  function resizeInput() {
    if (!inputEl) return;
    inputEl.style.height = "auto";
    inputEl.style.height = `${Math.min(inputEl.scrollHeight, 150)}px`;
  }

  function appendTranscript(raw: string) {
    const text = (raw ?? "").replace(/\u0000/g, "").trim();
    if (!text) return;
    const current = query;
    if (!current.trim()) {
      query = text;
    } else if (/\s$/.test(current)) {
      query = current + text;
    } else {
      query = current + " " + text;
    }
    error = "";
    tick().then(() => {
      resizeInput();
      inputEl?.focus();
      const len = inputEl?.value.length ?? 0;
      inputEl?.setSelectionRange(len, len);
    });
  }

  function handleVoiceTranscript(text: string) {
    appendTranscript(text);
  }

  function setWebVoiceActive(active: boolean) {
    webVoiceActive = active;
  }

  function toggleAndroidVoice() {
    if (saving || webVoiceActive) return;
    error = "";
    if (androidListening) {
      cancelAndroidVoice();
      androidListening = false;
      androidPartial = "";
      return;
    }
    if (!startAndroidVoice()) {
      error = "Voice input is not available on this device.";
      return;
    }
    androidListening = true;
    androidPartial = "";
  }

  function cancelVoice() {
    if (webVoiceActive) {
      recorderEl?.cancel();
      webVoiceActive = false;
    }
    if (androidListening) {
      cancelAndroidVoice();
      androidListening = false;
      androidPartial = "";
    }
  }

  function openAiProviders() {
    cancelVoice();
    ai.tab = "providers";
    app.navigate("ai");
  }

  function close() {
    if (saving) return;
    cancelVoice();
    app.quickCaptureOpen = false;
    app.quickCaptureDraft = "";
    app.quickCaptureSource = "quick";
    error = "";
    androidPartial = "";
    androidListening = false;
  }

  function fillExample(text: string) {
    query = text;
    error = "";
    tick().then(() => {
      resizeInput();
      inputEl?.focus();
      const len = inputEl?.value.length ?? 0;
      inputEl?.setSelectionRange(len, len);
    });
  }

  async function submit() {
    const text = query.trim();
    if (!text || saving || voiceBusy) return;
    saving = true;
    error = "";
    try {
      const res = await CaptureService.Create(text);
      const label = kindMeta.label;
      toasts.success(`Captured ${label.toLowerCase()}: ${res.title || text}`);
      saveHistory({ text, title: res.title, kind: res.kind, at: Date.now() });
      query = "";
      preview = null;
      app.quickCaptureDraft = "";
      app.quickCaptureSource = "quick";
      app.quickCaptureOpen = false;
    } catch (e) {
      error = errorMessage(e);
      toasts.error(error);
    } finally {
      saving = false;
    }
  }

  function onInput() {
    error = "";
    resizeInput();
  }

  function onInputKeydown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      if (androidListening) {
        cancelAndroidVoice();
        androidListening = false;
        androidPartial = "";
        return;
      }
      if (webVoiceActive) {
        recorderEl?.cancel();
        webVoiceActive = false;
        return;
      }
      close();
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (!voiceBusy) void submit();
    }
  }

  // Live preview: debounce briefly and ignore stale responses.
  $effect(() => {
    const text = query;
    if (!app.quickCaptureOpen) return;
    const seq = ++previewSeq;
    if (!text.trim()) {
      preview = null;
      previewBusy = false;
      return;
    }
    previewBusy = true;
    const handle = setTimeout(() => {
      CaptureService.Preview(text)
        .then((res) => {
          if (seq !== previewSeq) return;
          preview = res;
          previewBusy = false;
        })
        .catch(() => {
          if (seq !== previewSeq) return;
          preview = null;
          previewBusy = false;
        });
    }, 70);
    return () => clearTimeout(handle);
  });

  // Reset and focus every time the bar opens (or a new share/widget draft arrives).
  $effect(() => {
    const open = app.quickCaptureOpen;
    const nonce = app.quickCaptureNonce;
    if (open) {
      untrack(() => cancelVoice());
      const draft = untrack(() => app.quickCaptureDraft);
      const source = untrack(() => app.quickCaptureSource);
      query = draft || "";
      captureSource = draft.trim() && source !== "quick" ? source : "quick";
      app.quickCaptureDraft = "";
      app.quickCaptureSource = "quick";
      preview = null;
      previewBusy = false;
      error = "";
      androidPartial = "";
      history = loadHistory();
      previewSeq++;
      tick().then(() => {
        resizeInput();
        inputEl?.focus();
        const len = inputEl?.value.length ?? 0;
        inputEl?.setSelectionRange(len, len);
      });
    } else {
      untrack(() => cancelVoice());
    }
    void nonce;
  });

  onMount(() => {
    nativeVoice = isAndroidNativeVoice();
    const offVoice = onAndroidVoiceResult((e) => {
      if (!app.quickCaptureOpen) return;
      if (e.status === "partial") {
        if (androidListening) androidPartial = e.transcript;
        return;
      }
      if (e.status === "result") {
        androidListening = false;
        androidPartial = "";
        appendTranscript(e.transcript);
        return;
      }
      if (e.status === "error") {
        androidListening = false;
        androidPartial = "";
        const msg = e.error || "Speech recognition failed. Try again.";
        error = msg;
        toasts.error(msg);
        return;
      }
      if (e.status === "end") {
        androidListening = false;
        androidPartial = "";
      }
    });
    const off = registerBackHandler(() => {
      if (!app.quickCaptureOpen) return false;
      close();
      return true;
    }, 60);
    return () => {
      off();
      offVoice();
    };
  });
</script>

{#if app.quickCaptureOpen}
  <div
    class="quick-capture-overlay app-viewport-fixed fixed inset-0 z-[60] flex items-start justify-center bg-ink/40 px-3 pb-4 pt-[6vh] backdrop-blur-sm sm:px-4 sm:pt-[11vh]"
    role="presentation"
  >
    <button
      class="absolute inset-0 h-full w-full cursor-default"
      tabindex="-1"
      aria-label="Close quick capture"
      onclick={close}
    ></button>
    <div
      class="quick-capture-panel relative w-full max-w-[680px] rounded-[16px] border border-line bg-surface shadow-pop"
      role="dialog"
      aria-modal="true"
      aria-label="Quick capture"
    >
      <div class="h-1 w-full bg-gradient-to-r from-accent via-violet to-teal"></div>

      <div class="flex items-start gap-2 px-3 pb-2 pt-3.5 sm:gap-3 sm:px-5">
        <span
          class="mt-0.5 hidden h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-gradient-to-br from-accent to-violet text-white shadow-sm min-[360px]:flex"
        >
          <Zap size={17} />
        </span>
        <div class="min-w-0 flex-1">
          {#if captureSource === "share"}
            <div class="mb-1 flex flex-wrap items-center gap-x-2 gap-y-1">
              <span class="inline-flex items-center gap-1 rounded-full bg-violetsoft px-2 py-0.5 text-[9.5px] font-semibold uppercase tracking-[0.08em] text-violet">
                <Share2 size={10} /> Shared to Persona
              </span>
              <span class="text-[10px] text-muted">Tip: start with “Note:” to save a link as a note</span>
            </div>
          {/if}
          <textarea
            bind:this={inputEl}
            bind:value={query}
            oninput={onInput}
            onkeydown={onInputKeydown}
            rows="1"
            class="block max-h-[150px] w-full resize-none bg-transparent pt-1 text-[15px] leading-relaxed text-ink outline-none placeholder:text-muted/70"
            placeholder="Type anything… try 'Meeting with Alex tomorrow 3pm for 1h'"
            aria-label="Quick capture text"
            spellcheck="false"
            autocomplete="off"
          ></textarea>
          <div class="mt-1.5 flex flex-wrap items-center gap-2">
            {#if nativeVoice}
              <button
                type="button"
                class="btn-secondary btn-sm {androidListening ? '!border-bad/40 !bg-badsoft !text-bad' : ''}"
                onclick={toggleAndroidVoice}
                disabled={saving}
                aria-pressed={androidListening}
                title={androidListening ? "Cancel voice input" : "Voice input (Android speech recognition)"}
                aria-label={androidListening ? "Cancel voice input" : "Start voice input"}
              >
                {#if androidListening}
                  <Loader2 size={13} class="animate-spin" />
                  Listening…
                {:else}
                  <Mic size={13} />
                  Voice
                {/if}
              </button>
              {#if androidListening}
                <span class="inline-flex min-w-0 max-w-full items-center gap-1.5 text-[11px] text-muted sm:max-w-[260px]" role="status" aria-live="polite">
                  <span class="h-2 w-2 shrink-0 animate-pulse rounded-full bg-bad"></span>
                  <span class="min-w-0 truncate">{androidPartial || "Speak now…"}</span>
                </span>
                <button type="button" class="btn-ghost !h-8 shrink-0 !px-2 !text-[11px]" onclick={toggleAndroidVoice} title="Cancel voice input">
                  <Square size={11} /> Cancel
                </button>
              {:else}
                <span class="text-[10.5px] text-muted">On-device speech · inserts into the text above</span>
              {/if}
            {:else}
              <VoiceRecorder
                transcribe={true}
                compact
                bind:this={recorderEl}
                disabled={saving}
                onTranscript={handleVoiceTranscript}
                onActiveChange={setWebVoiceActive}
                onConfigure={openAiProviders}
              />
            {/if}
          </div>
        </div>
        <button class="icon-btn -mr-1 -mt-1 !h-8 !w-8 shrink-0" aria-label="Close quick capture" onclick={close}>
          <X size={16} />
        </button>
      </div>

      {#if query.trim()}
        <div class="mx-3 mb-3 overflow-hidden rounded-[12px] border border-line bg-surface2/50 sm:mx-5">
          {#if preview}
            {@const KindIcon = kindMeta.icon}
            <div class="flex flex-wrap items-start gap-2 px-3 py-2.5">
              <span class="chip {kindMeta.badge} mt-0.5 shrink-0">
                <KindIcon size={12} />
                {kindMeta.label}
              </span>
              <div class="min-w-0 flex-1">
                <div class="text-[13px] font-semibold leading-snug text-ink">
                  {#if preview.title}
                    {preview.title}
                  {:else}
                    <span class="font-normal text-muted">Untitled {kindMeta.label.toLowerCase()}</span>
                  {/if}
                </div>
                {#if preview.kind === CaptureKind.KindNote && preview.bodyMd}
                  <div class="mt-0.5 line-clamp-2 whitespace-pre-wrap text-[12px] leading-relaxed text-muted">
                    {preview.bodyMd}
                  </div>
                {/if}
              </div>
            </div>
            {#if chips.length > 0}
              <div class="flex flex-wrap gap-1.5 border-t border-line/70 px-3 py-2">
                {#each chips as chip, i (i)}
                  {@const ChipIcon = chip.icon}
                  <span class="chip {chip.tone}">
                    <ChipIcon size={11} />
                    {chip.label}
                  </span>
                {/each}
              </div>
            {/if}
          {:else}
            <div class="px-3 py-2.5 text-[12px] text-muted">
              {previewBusy ? "Reading your sentence…" : "Type a sentence to see what will be created."}
            </div>
          {/if}
          {#if preview && (preview.warnings ?? []).length > 0}
            <div class="space-y-1 border-t border-line/70 px-3 py-2">
              {#each preview.warnings ?? [] as warn (warn)}
                <div class="flex items-start gap-1.5 text-[11.5px] leading-snug text-warn">
                  <AlertTriangle size={12} class="mt-0.5 shrink-0" />
                  <span>{warn}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      {:else}
        <div class="mx-3 mb-3 sm:mx-5">
          <div class="mb-1.5 flex items-center gap-1.5 px-0.5 text-[10px] font-semibold uppercase tracking-[0.14em] text-muted">
            <Sparkles size={11} class="text-accent" /> Try one of these
          </div>
          <div class="grid gap-1.5 sm:grid-cols-2">
            {#each examples as ex (ex.text)}
              <button
                type="button"
                class="group flex items-start gap-2 rounded-[9px] border border-line bg-surface2/40 px-2.5 py-2 text-left transition hover:border-accent/40 hover:bg-accentsoft"
                onclick={() => fillExample(ex.text)}
              >
                <Sparkles size={12} class="mt-0.5 shrink-0 text-accent" />
                <span class="min-w-0">
                  <span class="block truncate text-[12px] font-medium text-ink">{ex.text}</span>
                  <span class="block truncate text-[10.5px] text-muted">{ex.label}</span>
                </span>
              </button>
            {/each}
          </div>
          {#if history.length > 0}
            <div class="mt-3 mb-1 flex items-center gap-1.5 px-0.5 text-[10px] font-semibold uppercase tracking-[0.14em] text-muted">
              <History size={11} /> Recent captures
            </div>
            <div class="space-y-1">
              {#each history as item (item.text + item.at)}
                <button
                  type="button"
                  class="flex w-full items-center gap-2 rounded-[8px] px-2 py-1.5 text-left transition hover:bg-surface2"
                  onclick={() => fillExample(item.text)}
                >
                  <span class="chip-neutral shrink-0 capitalize">{item.kind}</span>
                  <span class="min-w-0 flex-1 truncate text-[12px] text-ink2">{item.text}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>
      {/if}

      {#if error}
        <div class="mx-3 mb-3 flex items-start gap-2 rounded-[9px] border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad sm:mx-5">
          <AlertTriangle size={13} class="mt-0.5 shrink-0" />
          <span class="min-w-0 flex-1">{error}</span>
        </div>
      {/if}

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-surface2/30 px-3 py-2.5 sm:px-5">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted">
          <span class="inline-flex items-center gap-1"><span class="kbd">Enter</span> capture</span>
          <span class="hidden items-center gap-1 sm:inline-flex"><span class="kbd">Shift Enter</span> new line</span>
          <span class="inline-flex items-center gap-1.5 text-ok">
            <span class="h-1.5 w-1.5 rounded-full bg-ok"></span> On-device · works offline
          </span>
        </div>
        <div class="flex items-center gap-2">
          <button type="button" class="btn-ghost h-8" onclick={close} disabled={saving}>Cancel</button>
          <button
            type="button"
            class="btn-accent btn-sm"
            onclick={submit}
            disabled={!query.trim() || saving || voiceBusy || !preview || !(preview.title || preview.bodyMd)}
          >
            <CornerDownLeft size={13} />
            {saving ? "Capturing…" : "Capture"}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
