<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import Modal from "../components/Modal.svelte";
  import LibraryEntryModal from "../components/LibraryEntryModal.svelte";
  import LibrarySearchModal from "../components/LibrarySearchModal.svelte";
  import LibraryDetailPanel from "../components/LibraryDetailPanel.svelte";
  import * as MediaService from "../../../bindings/persona/mediaservice";
  import type {
    MediaEntry,
    MediaEntryDetail,
    MediaFilter,
    MediaSummary,
  } from "../../../bindings/persona/internal/modules/media/models";
  import { onChanged } from "../api/events";
  import { errorMessage, formatNumber } from "../format";
  import { toasts } from "../toast.svelte";
  import { isMobileViewport } from "../viewport.svelte";
  import { toneTiles } from "../nav";
  import {
    librarySections,
    libraryStatusMeta,
    libraryStatusOptions,
    mediaTypeMeta,
    progressSummaryText,
    sectionTypes,
    type LibrarySection,
  } from "../library";
  import {
    BookOpen,
    Check,
    LibraryBig,
    Plus,
    RefreshCw,
    Search,
    Star,
    X,
  } from "lucide-svelte";

  const SECTION_KEY = "persona-library-section";

  function loadSection(): LibrarySection {
    try {
      const raw = localStorage.getItem(SECTION_KEY);
      if (raw === "read" || raw === "watch" || raw === "learn") return raw;
    } catch {
      // storage is optional
    }
    return "read";
  }

  function saveSection(next: LibrarySection) {
    try {
      localStorage.setItem(SECTION_KEY, next);
    } catch {
      // ignore
    }
  }

  const mobile = $derived(isMobileViewport());

  let entries = $state<MediaEntry[]>([]);
  let summary = $state<MediaSummary | null>(null);
  let loading = $state(true);
  let error = $state("");
  let initialised = false;
  let listReq = 0;

  let section = $state<LibrarySection>(loadSection());
  let typeFilter = $state("");
  let statusFilter = $state("");
  let favoriteOnly = $state(false);
  let searchInput = $state("");
  let search = $state("");
  let sort = $state("recent");
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let refreshTimer: ReturnType<typeof setTimeout> | null = null;

  let selectedId = $state<number | null>(null);
  let detailVersion = $state(0);
  let mobileDetailOpen = $state(false);

  let searchOpen = $state(false);
  let searchType = $state("book");
  let entryModalOpen = $state(false);
  let editingEntry = $state<MediaEntry | null>(null);
  let entryDefaultType = $state("book");
  let entryInitialTitle = $state("");
  let deletingEntry = $state<MediaEntry | null>(null);
  let deleteBusy = $state(false);

  const typeCounts = $derived.by(() => {
    const map = new Map<string, number>();
    for (const row of summary?.byType ?? []) map.set(row.type, row.count);
    return map;
  });

  const activeTypes = $derived(sectionTypes(section));
  const showTypeChips = $derived(activeTypes.length > 1);

  const activeFilter = $derived.by(() => {
    const parts: string[] = [];
    if (typeFilter) parts.push(mediaTypeMeta(typeFilter).label);
    if (statusFilter) parts.push(libraryStatusMeta(statusFilter).label);
    if (favoriteOnly) parts.push("Favorites");
    if (search.trim()) parts.push(`Search: ${search.trim()}`);
    return parts.join(" · ");
  });

  onMount(() => {
    void loadLists();
    const off = onChanged((e) => {
      if (e.module === "media") scheduleRefresh();
    });
    return off;
  });

  onDestroy(() => {
    if (searchTimer) clearTimeout(searchTimer);
    if (refreshTimer) clearTimeout(refreshTimer);
  });

  function sectionCount(id: LibrarySection): number {
    const types = sectionTypes(id);
    return types.reduce((sum, t) => sum + (typeCounts.get(t) ?? 0), 0);
  }

  function typeFilterLabel(value: string): string {
    switch (value) {
      case "movie":
        return "Movies";
      case "series":
        return "Series";
      case "anime":
        return "Anime";
      case "documentary":
        return "Documentaries";
      case "learning":
        return "Learning";
      case "book":
        return "Books";
      default:
        return mediaTypeMeta(value).label;
    }
  }

  function defaultTypeForSection(): string {
    if (section === "read") return "book";
    if (section === "watch") return typeFilter || "movie";
    return typeFilter || "documentary";
  }

  function buildFilter(): MediaFilter {
    return {
      section,
      mediaType: typeFilter,
      status: statusFilter,
      favoriteOnly,
      tag: "",
      search: search.trim(),
      sort,
      limit: 500,
    };
  }

  async function loadLists(silent = false) {
    if (!silent) loading = true;
    error = "";
    const req = ++listReq;
    try {
      const [list, sum] = await Promise.all([
        MediaService.ListEntries(buildFilter()),
        MediaService.Summary(),
      ]);
      if (req !== listReq) return;
      entries = list ?? [];
      summary = sum ?? null;
      if (!initialised) {
        initialised = true;
        if (!mobile && selectedId == null && entries.length > 0) selectedId = entries[0].id;
      }
    } catch (e) {
      if (req === listReq) error = errorMessage(e);
    } finally {
      if (req === listReq) loading = false;
    }
  }

  function scheduleRefresh() {
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      refreshTimer = null;
      void loadLists(true);
    }, 180);
  }

  function setSection(next: LibrarySection) {
    if (section === next) return;
    section = next;
    typeFilter = "";
    selectedId = null;
    mobileDetailOpen = false;
    saveSection(next);
    void loadLists(true);
  }

  function setTypeFilter(value: string) {
    if (typeFilter === value) return;
    typeFilter = value;
    void loadLists(true);
  }

  function setStatusFilter(value: string) {
    statusFilter = statusFilter === value ? "" : value;
    void loadLists(true);
  }

  function toggleFavoriteOnly() {
    favoriteOnly = !favoriteOnly;
    void loadLists(true);
  }

  function clearFilters() {
    typeFilter = "";
    statusFilter = "";
    favoriteOnly = false;
    searchInput = "";
    search = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    void loadLists(true);
  }

  function onSearchInput(e: Event) {
    searchInput = (e.currentTarget as HTMLInputElement).value;
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      searchTimer = null;
      search = searchInput.trim();
      void loadLists(true);
    }, 220);
  }

  function selectEntry(id: number) {
    selectedId = id;
    if (mobile) mobileDetailOpen = true;
  }

  function openSearchModal() {
    searchType = defaultTypeForSection();
    searchOpen = true;
  }

  function openManualModal(type = defaultTypeForSection(), prefillTitle = "") {
    editingEntry = null;
    entryDefaultType = type;
    entryInitialTitle = prefillTitle;
    entryModalOpen = true;
  }

  function openEditEntry(entry: MediaEntry) {
    editingEntry = entry;
    entryDefaultType = entry.mediaType;
    entryInitialTitle = entry.title;
    entryModalOpen = true;
  }

  function onModalSaved(saved: MediaEntry) {
    entryModalOpen = false;
    editingEntry = null;
    entryInitialTitle = "";
    detailVersion++;
    selectedId = saved.id;
    if (mobile) mobileDetailOpen = true;
    void loadLists(true);
  }

  function onSearchAdded(saved: MediaEntry) {
    selectedId = saved.id;
    detailVersion++;
    void loadLists(true);
  }

  function onDetailUpdated(saved: MediaEntry) {
    entries = entries.map((e) => (e.id === saved.id ? saved : e));
    void loadLists(true);
  }

  async function confirmDelete() {
    if (!deletingEntry || deleteBusy) return;
    deleteBusy = true;
    const id = deletingEntry.id;
    const name = deletingEntry.title;
    try {
      await MediaService.DeleteEntry(id);
      deletingEntry = null;
      if (selectedId === id) {
        selectedId = null;
        mobileDetailOpen = false;
      }
      await loadLists(true);
      if (!mobile && selectedId == null && entries.length > 0) selectedId = entries[0].id;
      toasts.success(`"${name}" removed from library`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }
</script>

<PageHeader eyebrow="Grow" title="Library" subtitle="Books, movies, series, anime, documentaries and learning — what you want, started, finished or dropped.">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => openManualModal()}>
      <Plus size={15} /> Add manually
    </button>
    <button class="btn-accent" onclick={openSearchModal}>
      <Search size={15} /> Search online
    </button>
  {/snippet}
</PageHeader>

{#if summary}
  <div class="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.ok}"><Check size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Finished</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.completed)}</div>
        <div class="truncate text-[10px] text-muted">{summary.completedThisYear} this year</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.accent}"><BookOpen size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">In progress</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.started)}</div>
        <div class="truncate text-[10px] text-muted">{summary.dropped} dropped</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.warn}"><Star size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Wishlist</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.wishlist)}</div>
        <div class="truncate text-[10px] text-muted">{summary.favorites} favorites</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.violet}"><LibraryBig size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Pages read</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.pagesRead)}</div>
        <div class="truncate text-[10px] text-muted">{formatNumber(summary.total)} in library</div>
      </div>
    </div>
  </div>
{/if}

<div class="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
  <div class="min-w-0 space-y-4">
    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center gap-1 border-b border-line px-2">
        {#each librarySections as sec (sec.id)}
          {@const SecIcon = sec.icon}
          <button
            type="button"
            class="relative flex items-center gap-2 px-3 py-2.5 text-[13px] font-medium transition {section === sec.id ? 'text-ink' : 'text-muted hover:text-ink'}"
            aria-pressed={section === sec.id}
            onclick={() => setSection(sec.id)}
          >
            <SecIcon size={15} class={section === sec.id ? "text-accent" : ""} />
            <span>{sec.label}</span>
            <span class="num rounded bg-surface2 px-1.5 text-[10px] font-normal text-muted">{sectionCount(sec.id)}</span>
            {#if section === sec.id}<span class="absolute inset-x-2 -bottom-px h-0.5 rounded-full bg-accent"></span>{/if}
          </button>
        {/each}
      </div>

      <div class="space-y-2.5 p-3">
        <div class="flex flex-wrap items-center gap-2">
          {#if showTypeChips}
            <div class="flex flex-wrap items-center gap-1" role="group" aria-label="Filter by type">
              <button
                type="button"
                class="rounded-full border px-2.5 py-1 text-[11px] font-medium transition {typeFilter === '' ? 'border-accent/35 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:text-ink'}"
                aria-pressed={typeFilter === ""}
                onclick={() => setTypeFilter("")}
              >
                All
              </button>
              {#each activeTypes as t (t)}
                <button
                  type="button"
                  class="rounded-full border px-2.5 py-1 text-[11px] font-medium transition {typeFilter === t ? 'border-accent/35 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:text-ink'}"
                  aria-pressed={typeFilter === t}
                  onclick={() => setTypeFilter(t)}
                >
                  {typeFilterLabel(t)}
                  <span class="num ml-1 text-[10px] font-normal opacity-70">{typeCounts.get(t) ?? 0}</span>
                </button>
              {/each}
            </div>
          {/if}
          <div class="relative ml-auto min-w-[190px] flex-1 sm:max-w-[260px]">
            <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
            <input
              class="input !h-9 !py-2 !pl-8 !pr-9 !text-[12.5px]"
              placeholder="Search your library…"
              aria-label="Search library"
              value={searchInput}
              oninput={onSearchInput}
            />
            {#if searchInput}
              <button
                class="absolute right-0.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded text-muted hover:bg-surface2 hover:text-ink"
                aria-label="Clear search"
                onclick={() => {
                  searchInput = "";
                  search = "";
                  if (searchTimer) clearTimeout(searchTimer);
                  void loadLists(true);
                }}
              >
                <X size={13} />
              </button>
            {/if}
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="rounded-full border px-2.5 py-1 text-[11px] font-medium transition {statusFilter === '' ? 'border-accent/35 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:text-ink'}"
            aria-pressed={statusFilter === ""}
            onclick={() => setStatusFilter("")}
          >
            All
          </button>
          {#each libraryStatusOptions as s (s.value)}
            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium transition {statusFilter === s.value ? 'border-accent/35 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:text-ink'}"
              aria-pressed={statusFilter === s.value}
              onclick={() => setStatusFilter(s.value)}
            >
              <span class="h-1.5 w-1.5 rounded-full {s.dot}"></span>{s.label}
            </button>
          {/each}
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] font-medium transition {favoriteOnly ? 'border-rose/40 bg-rosesoft text-rose' : 'border-line bg-surface text-muted hover:text-ink'}"
            aria-pressed={favoriteOnly}
            onclick={toggleFavoriteOnly}
          >
            <Star size={11} class={favoriteOnly ? "fill-current" : ""} /> Favorites
          </button>
          <select
            class="input !ml-auto !h-8 !w-auto !py-0 !pr-7 !text-[11.5px]"
            aria-label="Sort library"
            value={sort}
            onchange={(e) => {
              sort = (e.currentTarget as HTMLSelectElement).value;
              void loadLists(true);
            }}
          >
            <option value="recent">Recently added</option>
            <option value="updated">Recently updated</option>
            <option value="completed">Recently finished</option>
            <option value="title">Title A–Z</option>
            <option value="year">Newest year</option>
            <option value="rating">Highest rated</option>
          </select>
        </div>

        {#if activeFilter}
          <div class="flex items-center gap-2 rounded-md bg-surface2 px-2.5 py-1 text-[11px] text-muted">
            <span class="min-w-0 flex-1 truncate">{activeFilter}</span>
            <button class="shrink-0 font-medium text-accent hover:underline" onclick={clearFilters}>Clear</button>
          </div>
        {/if}
      </div>
    </div>

    {#if loading && entries.length === 0}
      <div class="grid gap-x-4 gap-y-5 [grid-template-columns:repeat(auto-fill,minmax(148px,1fr))]">
        {#each Array(10) as _, i (i)}
          <div class="space-y-2">
            <div class="aspect-[2/3] w-full animate-pulse rounded-[10px] bg-surface2/55"></div>
            <div class="h-3.5 w-4/5 animate-pulse rounded bg-surface2/60"></div>
            <div class="h-3 w-1/2 animate-pulse rounded bg-surface2/45"></div>
          </div>
        {/each}
      </div>
    {:else if error && entries.length === 0}
      <div class="card p-6 text-center">
        <p class="text-[12.5px] text-bad">{error}</p>
        <button class="btn-secondary btn-sm mt-3" onclick={() => loadLists()}><RefreshCw size={13} /> Try again</button>
      </div>
    {:else if entries.length === 0}
      <div class="card">
        <EmptyState
          icon={LibraryBig}
          title={activeFilter ? "Nothing matches this view" : section === "read" ? "Your reading list is empty" : section === "watch" ? "Your watchlist is empty" : "No documentaries or learning items yet"}
          hint={activeFilter
            ? "Try clearing a filter or searching for something else."
            : "Search online for covers and details, or add something manually to start your history."}
          tone={toneTiles.violet}
        >
          {#snippet action()}
            <div class="flex flex-wrap items-center justify-center gap-2">
              <button class="btn-accent" onclick={openSearchModal}><Search size={15} /> Search online</button>
              <button class="btn-secondary" onclick={() => openManualModal()}><Plus size={15} /> Add manually</button>
            </div>
          {/snippet}
        </EmptyState>
      </div>
    {:else}
      <div class="grid gap-x-4 gap-y-5 [grid-template-columns:repeat(auto-fill,minmax(148px,1fr))]">
        {#each entries as e (e.id)}
          {@const meta = mediaTypeMeta(e.mediaType)}
          {@const MetaIcon = meta.icon}
          {@const st = libraryStatusMeta(e.status)}
          {@const selected = selectedId === e.id}
          <button type="button" class="group flex min-w-0 flex-col text-left" onclick={() => selectEntry(e.id)}>
            <div class="relative aspect-[2/3] w-full overflow-hidden rounded-[10px] border border-line bg-surface2/60 shadow-card transition duration-200 group-hover:-translate-y-0.5 group-hover:border-linestrong group-hover:shadow-pop {selected ? 'ring-2 ring-accent/55 ring-offset-2 ring-offset-bg' : ''}">
              {#if e.coverUrl}
                <img
                  src={e.coverUrl}
                  alt=""
                  class="h-full w-full object-cover transition duration-300 group-hover:scale-[1.025]"
                  loading="lazy"
                  referrerpolicy="no-referrer"
                  onerror={(e2) => {
                    (e2.currentTarget as HTMLImageElement).style.display = "none";
                  }}
                />
              {:else}
                <span class="flex h-full w-full flex-col items-center justify-center gap-2 {toneTiles[meta.tone]}">
                  <MetaIcon size={30} />
                  <span class="text-[9.5px] font-semibold uppercase tracking-[0.14em]">{meta.label}</span>
                </span>
              {/if}
              <span class="chip {st.chip} absolute left-2 top-2 !px-1.5 !py-0.5 !text-[9px] shadow-sm">{st.label}</span>
              {#if e.favorite}
                <span class="absolute right-2 top-2 flex h-6 w-6 items-center justify-center rounded-full bg-surface/90 text-rose shadow-sm">
                  <Star size={12} class="fill-current" />
                </span>
              {/if}
              {#if e.rating > 0}
                <span class="absolute bottom-2 right-2 inline-flex items-center gap-0.5 rounded-full bg-ink/70 px-1.5 py-0.5 text-[9px] font-semibold text-white backdrop-blur-sm">
                  <Star size={9} class="fill-current" /> {e.rating}
                </span>
              {/if}
            </div>
            <div class="mt-2 min-w-0 px-0.5">
              <div class="line-clamp-2 text-[12.5px] font-semibold leading-snug text-ink">{e.title}</div>
              <div class="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[10.5px] text-muted">
                <span class="max-w-[130px] truncate">{e.creator || meta.label}</span>
                {#if e.year}<span>· {e.year}</span>{/if}
              </div>
              {#if e.status === "started" || e.status === "dropped"}
                <div class="mt-1.5">
                  <div class="flex items-center justify-between gap-2 text-[10px] text-muted">
                    <span class="truncate">{progressSummaryText(e)}</span>
                    {#if e.progressPercent > 0}<span class="num shrink-0">{e.progressPercent}%</span>{/if}
                  </div>
                  {#if e.progressPercent > 0}
                    <div class="mt-1 h-1 overflow-hidden rounded-full bg-surface2">
                      <div class="h-full rounded-full {e.status === 'dropped' ? 'bg-bad' : 'bg-accent'}" style="width:{e.progressPercent}%"></div>
                    </div>
                  {/if}
                </div>
              {/if}
            </div>
          </button>
        {/each}
      </div>
    {/if}
  </div>

  <!-- Desktop detail panel -->
  <div class="hidden min-h-0 xl:flex xl:flex-col">
    {#if selectedId != null}
      <section class="card flex min-h-[520px] flex-col overflow-hidden xl:sticky xl:top-[68px] xl:h-[calc(100vh-92px)]">
        {#key `${selectedId}-${detailVersion}`}
          <LibraryDetailPanel
            entryId={selectedId}
            onupdated={onDetailUpdated}
            onedit={openEditEntry}
            ondelete={(e) => (deletingEntry = e)}
          />
        {/key}
      </section>
    {:else}
      <section class="card flex min-h-[280px] flex-col items-center justify-center p-6 text-center xl:sticky xl:top-[68px]">
        <span class="flex h-10 w-10 items-center justify-center rounded-xl {toneTiles.violet}"><LibraryBig size={18} /></span>
        <p class="mt-3 text-[13px] font-semibold text-ink">Pick a title</p>
        <p class="mt-1 max-w-[240px] text-[11.5px] leading-relaxed text-muted">Select a cover to see progress, notes, rating and watch/read history.</p>
      </section>
    {/if}
  </div>
</div>

{#if mobile && mobileDetailOpen && selectedId != null}
  <Modal title="Library details" onclose={() => (mobileDetailOpen = false)} wide>
    <div class="max-h-[70vh] overflow-y-auto">
      {#key `${selectedId}-${detailVersion}`}
        <LibraryDetailPanel
          entryId={selectedId}
          onupdated={onDetailUpdated}
          onedit={openEditEntry}
          ondelete={(e) => (deletingEntry = e)}
        />
      {/key}
    </div>
  </Modal>
{/if}

{#if searchOpen}
  <LibrarySearchModal
    initialType={searchType}
    onclose={() => (searchOpen = false)}
    onadded={onSearchAdded}
    onmanual={(type, query) => {
      entryDefaultType = type;
      entryInitialTitle = query;
      editingEntry = null;
      entryModalOpen = true;
    }}
  />
{/if}
{#if entryModalOpen}
  <LibraryEntryModal
    entry={editingEntry}
    defaultType={entryDefaultType}
    initialTitle={entryInitialTitle}
    onclose={() => {
      entryModalOpen = false;
      editingEntry = null;
      entryInitialTitle = "";
    }}
    onsaved={onModalSaved}
  />
{/if}
{#if deletingEntry}
  <ConfirmDialog
    title="Remove from library"
    message={`Remove "${deletingEntry.title}" and its progress history? This cannot be undone.`}
    confirmLabel="Remove entry"
    busy={deleteBusy}
    onclose={() => (deletingEntry = null)}
    onconfirm={confirmDelete}
  />
{/if}
