<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as MediaService from "../../../bindings/persona/mediaservice";
  import type { MediaEntry, SearchResult } from "../../../bindings/persona/internal/modules/media/models";
  import { mediaTypeMeta, mediaTypeOptions } from "../library";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check, LoaderCircle, Plus, Search } from "lucide-svelte";

  let {
    initialType = "book",
    onclose,
    onadded,
    onmanual,
  }: {
    initialType?: string;
    onclose: () => void;
    onadded?: (entry: MediaEntry) => void;
    onmanual?: (mediaType: string, query: string) => void;
  } = $props();

  let mediaType = $state(untrack(() => initialType));
  let query = $state("");
  let results = $state<SearchResult[]>([]);
  let searching = $state(false);
  let error = $state("");
  let searched = $state(false);
  let addedKeys = $state<Record<string, boolean>>({});
  let addingKey = $state<string | null>(null);
  let seq = 0;
  let timer: ReturnType<typeof setTimeout> | null = null;

  const typeMeta = $derived(mediaTypeMeta(mediaType));

  async function runSearch() {
    const q = query.trim();
    if (q.length < 2) {
      if (!q) {
        results = [];
        searched = false;
        error = "";
      }
      return;
    }
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    const current = ++seq;
    searching = true;
    error = "";
    try {
      const res = await MediaService.SearchOnline(q, mediaType);
      if (current !== seq) return;
      results = res ?? [];
      searched = true;
    } catch (err) {
      if (current !== seq) return;
      results = [];
      searched = true;
      error = errorMessage(err);
    } finally {
      if (current === seq) searching = false;
    }
  }

  function onQueryInput(e: Event) {
    query = (e.currentTarget as HTMLInputElement).value;
    if (timer) clearTimeout(timer);
    if (query.trim().length < 2) {
      results = [];
      searched = false;
      error = "";
      searching = false;
      seq++;
      return;
    }
    timer = setTimeout(() => {
      timer = null;
      void runSearch();
    }, 480);
  }

  async function addResult(r: SearchResult) {
    if (addingKey) return;
    addingKey = r.key;
    try {
      const saved = await MediaService.CreateEntry({
        id: 0,
        title: r.title,
        mediaType: r.mediaType,
        status: "wishlist",
        creator: r.creator,
        year: r.year,
        description: r.description,
        coverUrl: r.coverUrl,
        genres: r.genres ?? [],
        rating: 0,
        favorite: false,
        tags: [],
        notesMd: "",
        pagesTotal: r.pagesTotal,
        pagesCurrent: 0,
        seasonsTotal: r.seasonsTotal,
        episodesTotal: r.episodesTotal,
        currentSeason: 0,
        currentEpisode: 0,
        durationMinutes: r.durationMinutes,
        dropReason: "",
        source: r.provider,
        sourceId: r.sourceId,
        sourceUrl: r.sourceUrl,
      });
      addedKeys = { ...addedKeys, [r.key]: true };
      toasts.success(`Added "${saved.title}" to your library`);
      onadded?.(saved);
    } catch (err) {
      const msg = errorMessage(err);
      if (msg.toLowerCase().includes("already in your library")) {
        addedKeys = { ...addedKeys, [r.key]: true };
        toasts.info(`"${r.title}" is already in your library`);
      } else {
        toasts.error(msg);
      }
    } finally {
      addingKey = null;
    }
  }

  function openManual() {
    onmanual?.(mediaType, query.trim());
    onclose();
  }
</script>

<Modal
  title="Search online"
  subtitle="Find books, movies, series, anime, documentaries and learning items with covers and details."
  onclose={onclose}
  wide
>
  <form
    class="grid gap-2 sm:grid-cols-[168px_minmax(0,1fr)_auto]"
    onsubmit={(e) => {
      e.preventDefault();
      void runSearch();
    }}
  >
    <select
      class="input !h-10 !py-2 !text-[12.5px]"
      aria-label="Search type"
      value={mediaType}
      onchange={(e) => {
        mediaType = (e.currentTarget as HTMLSelectElement).value;
        void runSearch();
      }}
    >
      {#each mediaTypeOptions as t (t.value)}
        <option value={t.value}>{t.label}</option>
      {/each}
    </select>
    <div class="relative">
      <Search size={14} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input
        class="input !h-10 !py-2 !pl-9 !text-[13px]"
        bind:value={query}
        oninput={onQueryInput}
        placeholder={`Search ${typeMeta.label.toLowerCase()}s…`}
        aria-label="Search query"
        use:focusOnMount
      />
    </div>
    <button type="submit" class="btn-accent !h-10" disabled={searching || query.trim().length < 2}>
      {#if searching}<LoaderCircle size={14} class="animate-spin" />{:else}<Search size={14} />{/if}
      Search
    </button>
  </form>

  <div class="mt-4 max-h-[52vh] min-h-[180px] overflow-y-auto">
    {#if searching && results.length === 0}
      <div class="space-y-2">
        {#each Array(4) as _, i (i)}
          <div class="flex gap-3 rounded-lg bg-surface2/35 p-2.5">
            <div class="h-[84px] w-14 shrink-0 animate-pulse rounded-md bg-surface2"></div>
            <div class="flex-1 space-y-2 py-1">
              <div class="h-4 w-1/2 animate-pulse rounded bg-surface2"></div>
              <div class="h-3 w-1/3 animate-pulse rounded bg-surface2/70"></div>
              <div class="h-3 w-4/5 animate-pulse rounded bg-surface2/60"></div>
            </div>
          </div>
        {/each}
      </div>
    {:else if error}
      <div class="rounded-lg border border-bad/30 bg-badsoft px-3 py-3 text-center text-[12px] text-bad">{error}</div>
    {:else if !searched}
      <div class="flex flex-col items-center justify-center py-8 text-center text-muted">
        <Search size={22} class="mb-2 opacity-50" />
        <p class="text-[12.5px] font-medium text-ink">Search {typeMeta.label.toLowerCase()}s online</p>
        <p class="mt-1 max-w-sm text-[11.5px] leading-relaxed">Results include cover, year, creator and description when available. You can always add manually instead.</p>
      </div>
    {:else if results.length === 0}
      <div class="flex flex-col items-center justify-center py-8 text-center text-muted">
        <p class="text-[12.5px] font-medium text-ink">No results for “{query.trim()}”</p>
        <p class="mt-1 text-[11.5px]">Try a shorter title or add it manually with your own details.</p>
        <button type="button" class="btn-secondary btn-sm mt-3" onclick={openManual}><Plus size={13} /> Add manually</button>
      </div>
    {:else}
      <div class="space-y-1">
        {#each results as r (r.key)}
          {@const RMeta = mediaTypeMeta(r.mediaType)}
          {@const RIcon = RMeta.icon}
          {@const added = !!addedKeys[r.key]}
          <div class="flex items-start gap-3 rounded-lg p-2.5 transition hover:bg-surface2/50">
            <div class="relative h-[84px] w-14 shrink-0 overflow-hidden rounded-md border border-line bg-surface2/60">
              {#if r.coverUrl}
                <img
                  src={r.coverUrl}
                  alt=""
                  class="h-full w-full object-cover"
                  loading="lazy"
                  referrerpolicy="no-referrer"
                  onerror={(e) => {
                    (e.currentTarget as HTMLImageElement).style.display = "none";
                  }}
                />
              {:else}
                <span class="flex h-full w-full items-center justify-center text-muted"><RIcon size={19} /></span>
              {/if}
            </div>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="truncate text-[13px] font-semibold text-ink">{r.title}</div>
                  <div class="mt-0.5 truncate text-[11px] text-muted">
                    {r.creator || RMeta.label}{r.year ? ` · ${r.year}` : ""}{r.pagesTotal ? ` · ${r.pagesTotal} pages` : ""}{r.episodesTotal ? ` · ${r.episodesTotal} episodes` : ""}{r.durationMinutes ? ` · ${r.durationMinutes} min` : ""}
                  </div>
                </div>
                <button
                  type="button"
                  class="btn-sm shrink-0 {added ? 'btn-secondary !text-ok' : 'btn-accent'}"
                  disabled={addingKey === r.key || added}
                  onclick={() => void addResult(r)}
                >
                  {#if addingKey === r.key}<LoaderCircle size={13} class="animate-spin" />{:else if added}<Check size={13} />{:else}<Plus size={13} />{/if}
                  {added ? "Added" : addingKey === r.key ? "Adding…" : "Add"}
                </button>
              </div>
              {#if r.description}
                <p class="mt-1 line-clamp-2 text-[11.5px] leading-relaxed text-muted">{r.description}</p>
              {/if}
              <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[10px] text-muted">
                <span class="chip chip-neutral !px-1.5 !py-0 !text-[9px]">{r.providerLabel}</span>
                {#each (r.genres ?? []).slice(0, 3) as g (g)}
                  <span>{g}</span>
                {/each}
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <button type="button" class="btn-ghost !px-2" onclick={openManual}>
      <Plus size={14} /> Add manually instead
    </button>
    <button type="button" class="btn-secondary" onclick={onclose}>Done</button>
  {/snippet}
</Modal>
