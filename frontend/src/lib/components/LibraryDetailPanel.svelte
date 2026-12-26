<script lang="ts">
  import * as MediaService from "../../../bindings/persona/mediaservice";
  import type { MediaEntry, MediaEntryDetail, MediaEntryInput } from "../../../bindings/persona/internal/modules/media/models";
  import {
    durationLabel,
    entryToInput,
    libraryStatusOptions,
    mediaTypeMeta,
    sectionLabel,
  } from "../library";
  import { parseTags } from "../notes";
  import { errorMessage, formatDate } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    ExternalLink,
    LoaderCircle,
    Pencil,
    RefreshCw,
    Star,
    Trash2,
  } from "lucide-svelte";

  let {
    entryId,
    onupdated,
    onedit,
    ondelete,
  }: {
    entryId: number;
    onupdated?: (entry: MediaEntry) => void;
    onedit?: (entry: MediaEntry) => void;
    ondelete?: (entry: MediaEntry) => void;
  } = $props();

  let detail = $state<MediaEntryDetail | null>(null);
  let loading = $state(true);
  let error = $state("");
  let req = 0;

  let tagsInput = $state("");
  let notesDraft = $state("");
  let lastSavedNotes = $state("");
  let notesTimer: ReturnType<typeof setTimeout> | null = null;
  let savingNotes = $state(false);
  let notesError = $state("");
  let savingField = $state(false);
  let metadataBusy = $state(false);

  const typeMeta = $derived(detail ? mediaTypeMeta(detail.mediaType) : mediaTypeMeta("book"));
  const TypeIcon = $derived(typeMeta.icon);
  const notesDirty = $derived(notesDraft !== lastSavedNotes);
  const showPages = $derived(detail ? detail.mediaType === "book" || detail.mediaType === "learning" : false);
  const showEpisodes = $derived(detail ? detail.mediaType === "series" || detail.mediaType === "anime" : false);
  const showDuration = $derived(detail ? detail.mediaType === "movie" || detail.mediaType === "documentary" : false);

  $effect(() => {
    const id = entryId;
    void loadDetail(id);
  });

  async function loadDetail(id = entryId, silent = false) {
    if (id <= 0) return;
    const current = ++req;
    if (!silent) loading = true;
    error = "";
    if (notesTimer) {
      clearTimeout(notesTimer);
      notesTimer = null;
    }
    try {
      const d = await MediaService.GetEntry(id);
      if (current !== req) return;
      detail = d;
      tagsInput = (d.tags ?? []).join(", ");
      if (!savingNotes && notesDraft === lastSavedNotes) {
        notesDraft = d.notesMd;
        lastSavedNotes = d.notesMd;
      }
      notesError = "";
    } catch (err) {
      if (current !== req) return;
      error = errorMessage(err);
    } finally {
      if (current === req) loading = false;
    }
  }

  function eventTime(iso: string): string {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  function buildInput(extra: Partial<MediaEntryInput> = {}): MediaEntryInput {
    const d = detail!;
    return { ...entryToInput(d), notesMd: notesDraft, ...extra };
  }

  function scheduleNotesSave() {
    if (notesTimer) clearTimeout(notesTimer);
    notesTimer = setTimeout(() => {
      notesTimer = null;
      void saveNotes();
    }, 750);
  }

  async function saveNotes() {
    if (!detail || notesDraft === lastSavedNotes || savingNotes) return;
    const id = detail.id;
    const text = notesDraft;
    savingNotes = true;
    notesError = "";
    try {
      const saved = await MediaService.UpdateEntry(buildInput({ notesMd: text }));
      lastSavedNotes = saved.notesMd;
      if (detail && detail.id === id) {
        detail = { ...detail, ...saved, history: detail.history };
        if (notesDraft === text) notesDraft = saved.notesMd;
      }
      onupdated?.(saved);
    } catch (err) {
      notesError = errorMessage(err);
      toasts.error(errorMessage(err));
    } finally {
      savingNotes = false;
      if (detail && notesDraft !== lastSavedNotes) scheduleNotesSave();
    }
  }

  async function flushNotes() {
    if (notesTimer) {
      clearTimeout(notesTimer);
      notesTimer = null;
    }
    if (detail && notesDraft !== lastSavedNotes) await saveNotes();
  }

  async function updateField(extra: Partial<MediaEntryInput>, successMessage = "") {
    if (!detail || savingField) return;
    if (notesTimer) {
      clearTimeout(notesTimer);
      notesTimer = null;
    }
    savingField = true;
    const draftText = notesDraft;
    try {
      const input = buildInput(extra);
      const saved = await MediaService.UpdateEntry(input);
      lastSavedNotes = saved.notesMd;
      if (notesDraft === draftText) notesDraft = saved.notesMd;
      await loadDetail(saved.id, true);
      onupdated?.(saved);
      if (successMessage) toasts.success(successMessage);
    } catch (err) {
      toasts.error(errorMessage(err));
      await loadDetail(detail.id, true);
    } finally {
      savingField = false;
    }
  }

  function setStatus(status: string) {
    if (!detail || detail.status === status || savingField) return;
    if (status === "completed") {
      void updateField({ status, dropReason: "" });
    } else if (status === "dropped") {
      void updateField({ status, dropReason: detail.dropReason || "" });
    } else {
      void updateField({ status, dropReason: "" });
    }
  }

  function saveProgressField(field: keyof MediaEntryInput, raw: string) {
    if (!detail) return;
    const value = Math.max(0, Number(raw) || 0);
    const current = detail[field as keyof MediaEntryDetail] as number;
    if (current === value) return;
    void updateField({ [field]: value } as Partial<MediaEntryInput>);
  }

  function nudgeProgress(field: "pagesCurrent" | "currentEpisode", step: number) {
    if (!detail) return;
    const current = Number(detail[field]) || 0;
    const total = field === "pagesCurrent" ? detail.pagesTotal : detail.episodesTotal;
    const next = Math.max(0, total > 0 ? Math.min(total, current + step) : current + step);
    if (next === current) return;
    void updateField({ [field]: next } as Partial<MediaEntryInput>);
  }

  function saveTags() {
    if (!detail) return;
    const next = parseTags(tagsInput);
    const current = detail.tags ?? [];
    if (next.length === current.length && next.every((t, i) => t === current[i])) return;
    void updateField({ tags: next });
  }

  async function toggleFavorite() {
    if (!detail) return;
    try {
      await flushNotes();
      const saved = await MediaService.SetEntryFavorite(detail.id, !detail.favorite);
      await loadDetail(saved.id, true);
      onupdated?.(saved);
    } catch (err) {
      toasts.error(errorMessage(err));
    }
  }

  async function setRating(n: number) {
    if (!detail) return;
    const next = detail.rating === n ? 0 : n;
    try {
      await flushNotes();
      const saved = await MediaService.SetEntryRating(detail.id, next);
      await loadDetail(saved.id, true);
      onupdated?.(saved);
    } catch (err) {
      toasts.error(errorMessage(err));
    }
  }

  async function refreshMetadata() {
    if (!detail || metadataBusy) return;
    metadataBusy = true;
    try {
      await flushNotes();
      const saved = await MediaService.RefreshEntryMetadata(detail.id);
      await loadDetail(saved.id, true);
      onupdated?.(saved);
      toasts.success("Details refreshed from online source");
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      metadataBusy = false;
    }
  }
</script>

{#if loading && !detail}
  <div class="space-y-4 p-5">
    <div class="flex gap-3">
      <div class="h-[132px] w-22 animate-pulse rounded-lg bg-surface2/60"></div>
      <div class="flex-1 space-y-2 py-1">
        <div class="h-3 w-1/2 animate-pulse rounded bg-surface2/60"></div>
        <div class="h-6 w-4/5 animate-pulse rounded bg-surface2/70"></div>
        <div class="h-3 w-1/3 animate-pulse rounded bg-surface2/50"></div>
      </div>
    </div>
    <div class="h-24 animate-pulse rounded-lg bg-surface2/40"></div>
  </div>
{:else if error && !detail}
  <div class="space-y-3 p-6 text-center">
    <p class="text-[12.5px] text-bad">{error}</p>
    <button class="btn-secondary btn-sm" onclick={() => void loadDetail(entryId)}><RefreshCw size={13} /> Try again</button>
  </div>
{:else if detail}
  <div class="min-h-0 flex-1 overflow-y-auto">
    <div class="border-b border-line px-4 pb-4 pt-4">
      <div class="flex items-start gap-3">
        <div class="relative h-[126px] w-[86px] shrink-0 overflow-hidden rounded-lg border border-line bg-surface2/60">
          {#if detail.coverUrl}
            <img
              src={detail.coverUrl}
              alt=""
              class="h-full w-full object-cover"
              referrerpolicy="no-referrer"
              onerror={(e) => {
                (e.currentTarget as HTMLImageElement).style.display = "none";
              }}
            />
          {:else}
            <span class="flex h-full w-full items-center justify-center text-muted"><TypeIcon size={28} /></span>
          {/if}
        </div>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
            <span class="chip chip-neutral !px-1.5 !py-0 !text-[9px]">{typeMeta.label}</span>
            <span>{sectionLabel(typeMeta.section)}</span>
            {#if detail.year}<span>· {detail.year}</span>{/if}
          </div>
          <h2 class="mt-1 break-words text-[20px] font-semibold leading-tight tracking-[-0.015em] text-ink">{detail.title}</h2>
          {#if detail.creator}<div class="mt-1 truncate text-[12px] text-muted">{detail.creator}</div>{/if}
          <div class="mt-2 flex items-center gap-1">
            {#each [1, 2, 3, 4, 5] as n (n)}
              <button
                type="button"
                class="flex h-6 w-6 items-center justify-center rounded text-muted transition hover:bg-surface2 hover:text-rose"
                title={`${n} out of 5`}
                aria-label={`${n} out of 5 stars`}
                aria-pressed={detail.rating >= n}
                onclick={() => void setRating(n)}
              >
                <Star size={14} class={detail.rating >= n ? "fill-current text-rose" : ""} />
              </button>
            {/each}
            <span class="ml-1 text-[10.5px] text-muted">{detail.rating ? `${detail.rating}/5` : ""}</span>
          </div>
        </div>
      </div>

      <div class="mt-3 flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          class="btn-ghost !h-8 !px-2 {detail.favorite ? '!text-rose' : ''}"
          aria-pressed={detail.favorite}
          title={detail.favorite ? "Remove favorite" : "Mark favorite"}
          onclick={() => void toggleFavorite()}
        >
          <Star size={14} class={detail.favorite ? "fill-current" : ""} /> {detail.favorite ? "Favorite" : "Favorite"}
        </button>
        <button type="button" class="btn-ghost !h-8 !px-2" onclick={() => detail && onedit?.(detail)}>
          <Pencil size={14} /> Edit
        </button>
        {#if detail.sourceUrl}
          <button
            type="button"
            class="btn-ghost !h-8 !px-2"
            onclick={() => window.open(detail!.sourceUrl, "_blank", "noopener,noreferrer")}
          >
            <ExternalLink size={14} /> Source
          </button>
        {/if}
        {#if detail.source && detail.sourceId}
          <button type="button" class="btn-ghost !h-8 !px-2" disabled={metadataBusy} onclick={() => void refreshMetadata()}>
            {#if metadataBusy}<LoaderCircle size={13} class="animate-spin" />{:else}<RefreshCw size={13} />{/if}
            Refresh
          </button>
        {/if}
        <button
          type="button"
          class="btn-ghost !ml-auto !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad"
          title="Delete entry"
          aria-label="Delete entry"
          onclick={() => detail && ondelete?.(detail)}
        >
          <Trash2 size={15} />
        </button>
      </div>
    </div>

    <div class="space-y-5 p-4">
      <div>
        <span class="label">Status</span>
        <div class="grid grid-cols-2 gap-1.5" role="group" aria-label="Reading/watching status">
          {#each libraryStatusOptions as s (s.value)}
            <button
              type="button"
              class="flex items-center gap-2 rounded-lg border px-2.5 py-2 text-left text-[12px] font-medium transition {detail.status === s.value ? 'border-accent/40 bg-accentsoft text-accent' : 'border-line bg-surface text-ink2 hover:bg-surface2'}"
              aria-pressed={detail.status === s.value}
              disabled={savingField}
              onclick={() => setStatus(s.value)}
            >
              <span class="h-1.5 w-1.5 rounded-full {s.dot}"></span>
              {s.label}
            </button>
          {/each}
        </div>
        {#if detail.status === "dropped"}
          <div class="mt-2">
            <label class="label" for="media-drop-reason-detail">Dropped because…</label>
            <input
              id="media-drop-reason-detail"
              class="input !h-9 !py-1.5 !text-[12px]"
              value={detail.dropReason}
              placeholder="Optional reason"
              onchange={(e) => {
                const value = (e.currentTarget as HTMLInputElement).value.trim();
                if (value !== detail?.dropReason) void updateField({ dropReason: value });
              }}
            />
          </div>
        {/if}
      </div>

      {#if showPages}
        <div class="rounded-lg border border-line bg-surface2/30 p-3">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">{detail.mediaType === "learning" ? "Lessons progress" : "Reading progress"}</span>
            <span class="num text-[11px] text-muted">{detail.progressPercent}%</span>
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-surface2">
            <div class="h-full rounded-full bg-accent transition-all" style="width:{detail.progressPercent}%"></div>
          </div>
          <div class="mt-2.5 flex flex-wrap items-end gap-2">
            <label class="min-w-[90px] flex-1">
              <span class="mb-1 block text-[10px] text-muted">{detail.mediaType === "learning" ? "Done" : "Page"}</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.pagesCurrent}
                onchange={(e) => saveProgressField("pagesCurrent", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
            <label class="min-w-[90px] flex-1">
              <span class="mb-1 block text-[10px] text-muted">Total</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.pagesTotal}
                onchange={(e) => saveProgressField("pagesTotal", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
            <button type="button" class="btn-secondary btn-sm !h-8" disabled={savingField} onclick={() => nudgeProgress("pagesCurrent", detail!.mediaType === "learning" ? 1 : 10)}>
              +{detail.mediaType === "learning" ? "1" : "10"}
            </button>
          </div>
        </div>
      {/if}

      {#if showEpisodes}
        <div class="rounded-lg border border-line bg-surface2/30 p-3">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">Episode progress</span>
            <span class="num text-[11px] text-muted">{detail.progressPercent}%</span>
          </div>
          <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-surface2">
            <div class="h-full rounded-full bg-accent transition-all" style="width:{detail.progressPercent}%"></div>
          </div>
          <div class="mt-2.5 grid grid-cols-2 gap-2">
            <label>
              <span class="mb-1 block text-[10px] text-muted">Season</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.currentSeason}
                onchange={(e) => saveProgressField("currentSeason", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
            <label>
              <span class="mb-1 block text-[10px] text-muted">Episode</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.currentEpisode}
                onchange={(e) => saveProgressField("currentEpisode", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
            <label>
              <span class="mb-1 block text-[10px] text-muted">Total seasons</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.seasonsTotal}
                onchange={(e) => saveProgressField("seasonsTotal", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
            <label>
              <span class="mb-1 block text-[10px] text-muted">Total episodes</span>
              <input
                type="number"
                min="0"
                class="input !h-8 !py-0 !text-[12px]"
                value={detail.episodesTotal}
                onchange={(e) => saveProgressField("episodesTotal", (e.currentTarget as HTMLInputElement).value)}
              />
            </label>
          </div>
          <div class="mt-2 flex justify-end">
            <button type="button" class="btn-secondary btn-sm !h-8" disabled={savingField} onclick={() => nudgeProgress("currentEpisode", 1)}>
              +1 episode
            </button>
          </div>
        </div>
      {/if}

      {#if showDuration && detail.durationMinutes > 0}
        <div class="flex items-center justify-between text-[12px]">
          <span class="text-muted">Duration</span>
          <span class="font-medium text-ink2">{durationLabel(detail.durationMinutes)}</span>
        </div>
      {/if}

      {#if detail.description}
        <div>
          <span class="label">Overview</span>
          <p class="text-[12.5px] leading-relaxed text-ink2">{detail.description}</p>
        </div>
      {/if}

      {#if (detail.genres ?? []).length > 0}
        <div class="flex flex-wrap gap-1.5">
          {#each detail.genres ?? [] as g (g)}
            <span class="rounded-md bg-surface2 px-2 py-0.5 text-[10.5px] font-medium text-muted">{g}</span>
          {/each}
        </div>
      {/if}

      <div>
        <label class="label" for="media-detail-tags">Tags</label>
        <input
          id="media-detail-tags"
          class="input !h-9 !py-1.5 !text-[12px]"
          bind:value={tagsInput}
          placeholder="comma separated tags"
          onblur={saveTags}
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              (e.currentTarget as HTMLInputElement).blur();
            }
          }}
        />
      </div>

      <div>
        <div class="mb-1 flex items-center justify-between gap-2">
          <label class="label !mb-0" for="media-detail-notes">Notes & review</label>
          <span class="text-[10px] {notesError ? 'text-bad' : 'text-muted'}">{notesError ? notesError : savingNotes ? "Saving…" : notesDirty ? "Unsaved" : "Saved"}</span>
        </div>
        <textarea
          id="media-detail-notes"
          class="input min-h-[110px] resize-y !text-[12.5px] leading-relaxed"
          bind:value={notesDraft}
          oninput={scheduleNotesSave}
          placeholder="What did you think? Quotes, takeaways, favorite episodes…"
        ></textarea>
      </div>

      <div class="grid grid-cols-2 gap-x-4 gap-y-2 text-[11px] text-muted">
        <div><span>Added</span><div class="font-medium text-ink2">{formatDate(detail.createdAt)}</div></div>
        {#if detail.startedAt}<div><span>Started</span><div class="font-medium text-ink2">{formatDate(detail.startedAt)}</div></div>{/if}
        {#if detail.completedAt}<div><span>Completed</span><div class="font-medium text-ink2">{formatDate(detail.completedAt)}</div></div>{/if}
        {#if detail.droppedAt}<div><span>Dropped</span><div class="font-medium text-ink2">{formatDate(detail.droppedAt)}</div></div>{/if}
      </div>

      {#if (detail.history ?? []).length > 0}
        <div>
          <span class="label">History</span>
          <div class="space-y-0">
            {#each detail.history ?? [] as ev (ev.id)}
              <div class="relative flex gap-3 pb-3 pl-1 last:pb-0">
                <span class="relative z-10 mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full {ev.kind === 'status' ? 'bg-accent' : ev.kind === 'progress' ? 'bg-ok' : 'bg-muted'}"></span>
                {#if ev !== detail.history?.[detail.history.length - 1]}
                  <span class="absolute left-[5.5px] top-3 h-full w-px bg-line"></span>
                {/if}
                <div class="min-w-0 flex-1">
                  <div class="text-[11.5px] leading-snug text-ink2">{ev.message}</div>
                  <div class="mt-0.5 text-[10px] text-muted">{eventTime(ev.createdAt)}</div>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}
