<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as MediaService from "../../../bindings/persona/mediaservice";
  import type { MediaEntry } from "../../../bindings/persona/internal/modules/media/models";
  import {
    libraryStatusOptions,
    mediaTypeMeta,
    mediaTypeOptions,
  } from "../library";
  import { parseTags } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Star } from "lucide-svelte";

  let {
    entry = null,
    defaultType = "book",
    initialTitle = "",
    onclose,
    onsaved,
  }: {
    entry?: MediaEntry | null;
    defaultType?: string;
    initialTitle?: string;
    onclose: () => void;
    onsaved?: (entry: MediaEntry) => void;
  } = $props();

  const initial = untrack(() => entry);
  const isEdit = initial != null;

  let mediaType = $state(initial?.mediaType || untrack(() => defaultType));
  let title = $state(initial?.title || untrack(() => initialTitle));
  let creator = $state(initial?.creator ?? "");
  let year = $state(initial?.year || 0);
  let status = $state(initial?.status || "wishlist");
  let description = $state(initial?.description ?? "");
  let coverUrl = $state(initial?.coverUrl ?? "");
  let genresInput = $state((initial?.genres ?? []).join(", "));
  let tagsInput = $state((initial?.tags ?? []).join(", "));
  let rating = $state(initial?.rating || 0);
  let favorite = $state(initial?.favorite ?? false);
  let notesMd = $state(initial?.notesMd ?? "");
  let pagesTotal = $state(initial?.pagesTotal || 0);
  let pagesCurrent = $state(initial?.pagesCurrent || 0);
  let seasonsTotal = $state(initial?.seasonsTotal || 0);
  let episodesTotal = $state(initial?.episodesTotal || 0);
  let currentSeason = $state(initial?.currentSeason || 0);
  let currentEpisode = $state(initial?.currentEpisode || 0);
  let durationMinutes = $state(initial?.durationMinutes || 0);
  let dropReason = $state(initial?.dropReason ?? "");
  let busy = $state(false);
  let error = $state("");

  const typeMeta = $derived(mediaTypeMeta(mediaType));
  const showPages = $derived(mediaType === "book" || mediaType === "learning");
  const showEpisodes = $derived(mediaType === "series" || mediaType === "anime");
  const showDuration = $derived(mediaType === "movie" || mediaType === "documentary");

  function splitList(raw: string): string[] {
    return raw
      .split(",")
      .map((x) => x.trim())
      .filter(Boolean);
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Title is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const input = {
        id: isEdit ? initial!.id : 0,
        title: title.trim(),
        mediaType,
        status,
        creator: creator.trim(),
        year: Number(year) || 0,
        description: description.trim(),
        coverUrl: coverUrl.trim(),
        genres: splitList(genresInput),
        rating: Number(rating) || 0,
        favorite,
        tags: parseTags(tagsInput),
        notesMd: notesMd.trim(),
        pagesTotal: showPages ? Number(pagesTotal) || 0 : initial?.pagesTotal || 0,
        pagesCurrent: showPages ? Number(pagesCurrent) || 0 : initial?.pagesCurrent || 0,
        seasonsTotal: showEpisodes ? Number(seasonsTotal) || 0 : initial?.seasonsTotal || 0,
        episodesTotal: showEpisodes ? Number(episodesTotal) || 0 : initial?.episodesTotal || 0,
        currentSeason: showEpisodes ? Number(currentSeason) || 0 : initial?.currentSeason || 0,
        currentEpisode: showEpisodes ? Number(currentEpisode) || 0 : initial?.currentEpisode || 0,
        durationMinutes: showDuration ? Number(durationMinutes) || 0 : initial?.durationMinutes || 0,
        dropReason: status === "dropped" ? dropReason.trim() : "",
        source: initial?.source || "",
        sourceId: initial?.sourceId || "",
        sourceUrl: initial?.sourceUrl || "",
      };
      const saved = isEdit
        ? await MediaService.UpdateEntry(input)
        : await MediaService.CreateEntry(input);
      toasts.success(isEdit ? "Details saved" : "Added to library");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit library details" : "Add to library manually"}
  subtitle={isEdit ? "Update the metadata, progress targets or review notes." : "Add a book, movie, series, anime, documentary or learning item without online search."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-4" onsubmit={save}>
    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="media-title">Title</label>
        <input id="media-title" class="input" bind:value={title} placeholder="Title" use:focusOnMount />
      </div>
      <div>
        <label class="label" for="media-type">Type</label>
        <select id="media-type" class="input" bind:value={mediaType}>
          {#each mediaTypeOptions as t (t.value)}
            <option value={t.value}>{t.label} · {t.section === "read" ? "Read" : t.section === "watch" ? "Watch" : "Documentary & Learning"}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-4 sm:grid-cols-3">
      <div>
        <label class="label" for="media-creator">{typeMeta.creatorLabel}</label>
        <input id="media-creator" class="input" bind:value={creator} placeholder={typeMeta.creatorLabel} />
      </div>
      <div>
        <label class="label" for="media-year">Year</label>
        <input id="media-year" type="number" min="1000" max="2100" class="input" bind:value={year} placeholder="2024" />
      </div>
      <div>
        <label class="label" for="media-status">Status</label>
        <select id="media-status" class="input" bind:value={status}>
          {#each libraryStatusOptions as s (s.value)}
            <option value={s.value}>{s.label}</option>
          {/each}
        </select>
      </div>
    </div>

    <div>
      <label class="label" for="media-description">Description</label>
      <textarea id="media-description" class="input min-h-[72px] resize-y" bind:value={description} placeholder="Short summary or why it is on your list…"></textarea>
    </div>

    <div>
      <label class="label" for="media-cover">Cover image URL</label>
      <input id="media-cover" class="input" bind:value={coverUrl} placeholder="https://…" />
    </div>

    {#if showPages}
      <div class="grid gap-4 sm:grid-cols-2">
        <div>
          <label class="label" for="media-pages-current">{mediaType === "learning" ? "Lessons done" : "Current page"}</label>
          <input id="media-pages-current" type="number" min="0" class="input" bind:value={pagesCurrent} />
        </div>
        <div>
          <label class="label" for="media-pages-total">{mediaType === "learning" ? "Total lessons" : "Total pages"}</label>
          <input id="media-pages-total" type="number" min="0" class="input" bind:value={pagesTotal} />
        </div>
      </div>
    {/if}

    {#if showEpisodes}
      <div class="grid gap-4 sm:grid-cols-4">
        <div>
          <label class="label" for="media-current-season">Season</label>
          <input id="media-current-season" type="number" min="0" class="input" bind:value={currentSeason} />
        </div>
        <div>
          <label class="label" for="media-current-episode">Episode</label>
          <input id="media-current-episode" type="number" min="0" class="input" bind:value={currentEpisode} />
        </div>
        <div>
          <label class="label" for="media-seasons-total">Total seasons</label>
          <input id="media-seasons-total" type="number" min="0" class="input" bind:value={seasonsTotal} />
        </div>
        <div>
          <label class="label" for="media-episodes-total">Total episodes</label>
          <input id="media-episodes-total" type="number" min="0" class="input" bind:value={episodesTotal} />
        </div>
      </div>
    {/if}

    {#if showDuration}
      <div class="max-w-[220px]">
        <label class="label" for="media-duration">Duration (minutes)</label>
        <input id="media-duration" type="number" min="0" class="input" bind:value={durationMinutes} placeholder="120" />
      </div>
    {/if}

    {#if status === "dropped"}
      <div>
        <label class="label" for="media-drop-reason">Why did you drop it?</label>
        <input id="media-drop-reason" class="input" bind:value={dropReason} placeholder="Optional note — for example: slow pacing, lost interest…" />
      </div>
    {/if}

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="media-genres">Genres</label>
        <input id="media-genres" class="input" bind:value={genresInput} placeholder="Drama, Sci-Fi, Fantasy" />
      </div>
      <div>
        <label class="label" for="media-tags">Tags</label>
        <input id="media-tags" class="input" bind:value={tagsInput} placeholder="favorites, 2026, classics" />
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <span class="label">Rating</span>
        <div class="flex items-center gap-1" role="group" aria-label="Rating">
          {#each [1, 2, 3, 4, 5] as n (n)}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-md text-muted transition hover:bg-surface2 hover:text-rose"
              title={`${n} out of 5`}
              aria-label={`${n} out of 5 stars`}
              aria-pressed={rating >= n}
              onclick={() => (rating = rating === n ? 0 : n)}
            >
              <Star size={17} class={rating >= n ? "fill-current text-rose" : ""} />
            </button>
          {/each}
          <span class="ml-1 text-[11px] text-muted">{rating ? `${rating} / 5` : "Not rated"}</span>
        </div>
      </div>
      <button
        type="button"
        class="btn-secondary {favorite ? '!border-rose/40 !bg-rosesoft !text-rose' : ''}"
        aria-pressed={favorite}
        onclick={() => (favorite = !favorite)}
      >
        <Star size={14} class={favorite ? "fill-current" : ""} /> {favorite ? "Favorite" : "Mark favorite"}
      </button>
    </div>

    <div>
      <label class="label" for="media-notes">Notes & review</label>
      <textarea id="media-notes" class="input min-h-[88px] resize-y" bind:value={notesMd} placeholder="Thoughts, quotes, review…"></textarea>
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="text-[11px] text-muted">{isEdit ? "Progress and history stay intact when details change." : "You can edit every field later."}</div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save details" : "Add to library"}
      </button>
    </div>
  {/snippet}
</Modal>
