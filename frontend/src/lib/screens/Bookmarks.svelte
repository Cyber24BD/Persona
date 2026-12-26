<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import MarkdownEditor from "../components/MarkdownEditor.svelte";
  import BookmarkModal from "../components/BookmarkModal.svelte";
  import BookmarkCollectionModal from "../components/BookmarkCollectionModal.svelte";
  import * as BookmarksService from "../../../bindings/persona/bookmarksservice";
  import type {
    Bookmark,
    BookmarkDetail,
    BookmarkFilter,
    BookmarkInput,
    Summary as BookmarkSummary,
    Collection,
    Highlight,
  } from "../../../bindings/persona/internal/modules/bookmarks/models";
  import { onChanged } from "../api/events";
  import { errorMessage, formatDate, formatNumber } from "../format";
  import { toasts } from "../toast.svelte";
  import { isMobileViewport } from "../viewport.svelte";
  import { registerBackHandler } from "../back.svelte";
  import { parseTags, readFileText } from "../notes";
  import { toneTiles } from "../nav";
  import {
    bookmarkTitle,
    bookmarkStatusMeta,
    bookmarkStatusDot,
    linkStatusMeta,
    metadataStatusMeta,
    readingTimeLabel,
    formatWordCount,
    contentTypeMeta,
    contentTypeOptions,
    collectionIcon,
    collectionPathLabel,
    descendantCollectionIds,
    flattenCollectionTree,
    buildCollectionTree,
    type CollectionNode,
    highlightColors,
    faviconFallback,
    domainInitial,
    formatOpened,
  } from "../bookmarks";
  import {
    Archive,
    ArrowLeft,
    Bookmark as BookmarkIcon,
    BookmarkPlus,
    BookOpen,
    Check,
    ChevronDown,
    Clock,
    Copy,
    Download,
    ExternalLink,
    Eye,
    EyeOff,
    FileDown,
    FileUp,
    FolderPlus,
    Globe,
    Heart,
    Highlighter,
    Inbox,
    LoaderCircle,
    Pencil,
    Plus,
    RefreshCw,
    Search,
    Sparkles,
    Square,
    SquareCheck,
    Star,
    Trash2,
    TriangleAlert as AlertTriangle,
    X,
  } from "lucide-svelte";

  type View = "all" | "unread" | "reading" | "read" | "favorites" | "highlights" | "broken" | "pending" | "archived";
  type MobilePane = "library" | "list" | "detail";

  const mobile = $derived(isMobileViewport());
  let mobilePane = $state<MobilePane>("list");

  let bookmarks = $state<Bookmark[]>([]);
  let collections = $state<Collection[]>([]);
  let summary = $state<BookmarkSummary | null>(null);
  let loading = $state(true);
  let error = $state("");
  let initialised = false;
  let listReq = 0;

  let selectedId = $state<number | null>(null);
  let detail = $state<BookmarkDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state("");
  let detailReq = 0;

  let view = $state<View>("all");
  let collectionFilter = $state<number | null>(null);
  let tagFilter = $state<string | null>(null);
  let domainFilter = $state<string | null>(null);
  let typeFilter = $state<string | null>(null);
  let searchInput = $state("");
  let search = $state("");
  let sort = $state("recent");
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let refreshTimer: ReturnType<typeof setTimeout> | null = null;

  let selectedIds = $state<number[]>([]);
  let bulkBusy = $state(false);
  let bulkDeleteOpen = $state(false);
  let selectionMode = $state(false);
  let filtersOpen = $state(false);
  let notesOpen = $state(false);

  let includeSubcollections = $state(false);
  let expandedIds = $state<number[]>(loadExpandedIds());
  let draggingCollectionId = $state<number | null>(null);
  let dragOverCollectionId = $state<number | "root" | null>(null);

  let openMenu = $state<"data" | null>(null);
  let showBookmarkModal = $state(false);
  let editingBookmark = $state<Bookmark | null>(null);
  let showCollectionModal = $state(false);
  let editingCollection = $state<Collection | null>(null);
  let collectionParentDefault = $state(0);
  let deletingCollection = $state<Collection | null>(null);
  let deletingBookmark = $state<Bookmark | null>(null);
  let deleteBusy = $state(false);
  let fileInputEl = $state<HTMLInputElement>();

  let metadataBusyId = $state<number | null>(null);
  let linkBusyId = $state<number | null>(null);
  let checkingLinks = $state(false);
  let importing = $state(false);
  let exporting = $state<string | null>(null);

  let tagsInput = $state("");
  let notesDraft = $state("");
  let lastSavedNotes = $state("");
  let notesTimer: ReturnType<typeof setTimeout> | null = null;
  let savingNotes = $state(false);
  let notesSaveError = $state("");
  let previewTextOpen = $state(false);

  let highlightFormOpen = $state(false);
  let hQuote = $state("");
  let hNote = $state("");
  let hColor = $state(highlightColors[0].value);
  let highlightBusy = $state(false);
  let editingHighlightId = $state<number | null>(null);
  let editQuote = $state("");
  let editNote = $state("");
  let editColor = $state(highlightColors[0].value);

  const smartViews = $derived([
    { id: "all" as View, label: "All bookmarks", icon: BookmarkIcon, count: Math.max(0, (summary?.total ?? 0) - (summary?.archived ?? 0)) },
    { id: "unread" as View, label: "Unread", icon: Inbox, count: summary?.unread ?? 0 },
    { id: "reading" as View, label: "Reading now", icon: BookOpen, count: summary?.reading ?? 0 },
    { id: "read" as View, label: "Read", icon: Check, count: summary?.read ?? 0 },
    { id: "favorites" as View, label: "Favorites", icon: Star, count: summary?.favorites ?? 0 },
    { id: "highlights" as View, label: "With highlights", icon: Highlighter, count: summary?.highlights ?? 0 },
    { id: "broken" as View, label: "Broken links", icon: AlertTriangle, count: (summary?.broken ?? 0) + (summary?.blocked ?? 0) },
    { id: "pending" as View, label: "Needs details", icon: Sparkles, count: summary?.metadataPending ?? 0 },
    { id: "archived" as View, label: "Archived", icon: Archive, count: summary?.archived ?? 0 },
  ]);

  const allSelected = $derived(bookmarks.length > 0 && bookmarks.every((b) => selectedIds.includes(b.id)));
  const notesDirty = $derived(notesDraft !== lastSavedNotes);
  const facetFilterCount = $derived([tagFilter, domainFilter, typeFilter].filter(Boolean).length);

  const activeFilter = $derived.by(() => {
    const parts: string[] = [];
    if (view !== "all") parts.push(smartViews.find((v) => v.id === view)?.label ?? view);
    if (collectionFilter != null) parts.push(collectionPathLabel(collections, collectionFilter));
    if (collectionFilter != null && includeSubcollections) parts.push("including subcollections");
    if (tagFilter) parts.push(`#${tagFilter}`);
    if (domainFilter) parts.push(domainFilter);
    if (typeFilter) parts.push(contentTypeMeta(typeFilter).label);
    if (search.trim()) parts.push(`Search: ${search.trim()}`);
    return parts.join(" · ");
  });

  const collectionOptions = $derived(flattenCollectionTree(collections));
  const collectionTree = $derived(buildCollectionTree(collections));

  const collectionChildrenMap = $derived.by(() => {
    const map = new Map<number, Collection[]>();
    for (const c of collections) {
      const parent = c.parentId > 0 && c.parentId !== c.id && collections.some((x) => x.id === c.parentId) ? c.parentId : 0;
      const arr = map.get(parent) ?? [];
      arr.push(c);
      map.set(parent, arr);
    }
    for (const arr of map.values()) arr.sort((a, b) => a.position - b.position || a.name.localeCompare(b.name));
    return map;
  });

  const directChildCount = $derived.by(() => {
    const map = new Map<number, number>();
    for (const c of collections) {
      const parent = c.parentId > 0 && c.parentId !== c.id ? c.parentId : 0;
      map.set(parent, (map.get(parent) ?? 0) + 1);
    }
    return map;
  });

  const visibleCollectionRows = $derived.by(() => {
    const rows: { node: CollectionNode; expanded: boolean }[] = [];
    const walk = (nodes: CollectionNode[]) => {
      for (const node of nodes) {
        const expanded = expandedIds.includes(node.collection.id);
        rows.push({ node, expanded });
        if (node.children.length > 0 && expanded) walk(node.children);
      }
    };
    walk(collectionTree);
    return rows;
  });

  const selectedChildCollections = $derived(
    collectionFilter != null ? (collectionChildrenMap.get(collectionFilter) ?? []) : [],
  );
  const selectedCollectionHasChildren = $derived(selectedChildCollections.length > 0);

  const detailStatus = $derived(detail ? bookmarkStatusMeta(detail.status) : null);
  const detailLink = $derived(detail ? linkStatusMeta(detail.linkStatus, detail.linkStatusCode) : null);
  const detailMeta = $derived(detail ? metadataStatusMeta(detail.metadataStatus) : null);
  const detailType = $derived(detail ? contentTypeMeta(detail.contentType) : null);

  onMount(() => {
    void loadLists();
    const off = onChanged((e) => {
      if (e.module === "bookmarks") scheduleExternalRefresh();
    });
    return off;
  });

  onDestroy(() => {
    if (notesTimer) clearTimeout(notesTimer);
    if (searchTimer) clearTimeout(searchTimer);
    if (refreshTimer) clearTimeout(refreshTimer);
    if (detail && notesDraft !== lastSavedNotes) void saveNotes();
  });

  $effect(() => {
    if (!mobile || mobilePane === "list") return;
    return registerBackHandler(() => {
      if (mobilePane === "library") {
        mobilePane = "list";
        return true;
      }
      void backToMobileList();
      return true;
    });
  });

  // --- Lists, filters & loading ---

  function buildFilter(): BookmarkFilter {
    return {
      view,
      collectionId: collectionFilter ?? 0,
      includeSubcollections: collectionFilter != null && includeSubcollections,
      unfiled: false,
      tag: tagFilter ?? "",
      domain: domainFilter ?? "",
      contentType: typeFilter ?? "",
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
      const [cols, list, sum] = await Promise.all([
        BookmarksService.ListCollections(),
        BookmarksService.ListBookmarks(buildFilter()),
        BookmarksService.Summary(),
      ]);
      if (req !== listReq) return;
      collections = cols ?? [];
      bookmarks = list ?? [];
      summary = sum ?? null;
      const visible = new Set(bookmarks.map((b) => b.id));
      selectedIds = selectedIds.filter((id) => visible.has(id));
      if (!initialised) {
        initialised = true;
        if (selectedId == null && bookmarks.length > 0) void selectBookmark(bookmarks[0].id);
      }
    } catch (e) {
      if (req === listReq) error = errorMessage(e);
    } finally {
      if (req === listReq) loading = false;
    }
  }

  function patchListBookmark(saved: Bookmark) {
    bookmarks = bookmarks.map((b) => (b.id === saved.id ? saved : b));
  }

  function resetFiltersForFacet() {
    view = "all";
    collectionFilter = null;
    includeSubcollections = false;
    tagFilter = null;
    domainFilter = null;
    typeFilter = null;
    search = "";
    searchInput = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    selectedIds = [];
    selectionMode = false;
    filtersOpen = false;
    if (mobile) mobilePane = "list";
  }

  function updateFacet(key: "tag" | "domain" | "contentType", value: string) {
    if (key === "tag") tagFilter = value || null;
    else if (key === "domain") domainFilter = value || null;
    else typeFilter = value || null;
    selectedIds = [];
    void loadLists(true);
  }

  function clearFacetFilters() {
    tagFilter = null;
    domainFilter = null;
    typeFilter = null;
    includeSubcollections = false;
    selectedIds = [];
    void loadLists(true);
  }

  function toggleSelectionMode() {
    selectionMode = !selectionMode;
    if (!selectionMode) selectedIds = [];
  }

  function setView(next: View) {
    resetFiltersForFacet();
    view = next;
    void loadLists(true);
  }

  function setCollection(id: number) {
    resetFiltersForFacet();
    collectionFilter = id;
    if ((collectionChildrenMap.get(id) ?? []).length > 0) expandCollection(id);
    void loadLists(true);
  }

  function setTag(tag: string) {
    resetFiltersForFacet();
    tagFilter = tag;
    void loadLists(true);
  }

  function setDomain(domain: string) {
    resetFiltersForFacet();
    domainFilter = domain;
    void loadLists(true);
  }

  function setType(type: string) {
    resetFiltersForFacet();
    typeFilter = type;
    void loadLists(true);
  }

  function clearFilter() {
    resetFiltersForFacet();
    void loadLists(true);
  }

  // --- Collection tree, subfolders & drag/drop ---

  const EXPANDED_KEY = "persona-bookmark-collections-open";

  function loadExpandedIds(): number[] {
    try {
      const raw = localStorage.getItem(EXPANDED_KEY);
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed.filter((x): x is number => typeof x === "number") : [];
    } catch {
      return [];
    }
  }

  function persistExpanded() {
    try {
      localStorage.setItem(EXPANDED_KEY, JSON.stringify(expandedIds));
    } catch {
      // storage is optional
    }
  }

  function expandCollection(id: number) {
    if (id <= 0 || expandedIds.includes(id)) return;
    expandedIds = [...expandedIds, id];
    persistExpanded();
  }

  function toggleExpanded(id: number, e: MouseEvent) {
    e.stopPropagation();
    expandedIds = expandedIds.includes(id) ? expandedIds.filter((x) => x !== id) : [...expandedIds, id];
    persistExpanded();
  }

  function openNewCollection(parentId = 0) {
    editingCollection = null;
    collectionParentDefault = parentId;
    showCollectionModal = true;
  }

  function openEditCollection(c: Collection) {
    editingCollection = c;
    collectionParentDefault = c.parentId || 0;
    showCollectionModal = true;
  }

  async function onCollectionSaved(saved: Collection) {
    if (saved.parentId > 0) expandCollection(saved.parentId);
    await loadLists(true);
    await refreshDetailMeta();
  }

  function collectionSubtreeSize(id: number): number {
    return 1 + descendantCollectionIds(collections, id).size;
  }

  function canDropCollection(sourceId: number, target: number | "root"): boolean {
    if (sourceId <= 0) return false;
    const source = collections.find((c) => c.id === sourceId);
    if (!source) return false;
    if (target === "root") return source.parentId !== 0;
    if (target === sourceId) return false;
    if (source.parentId === target) return false;
    return !descendantCollectionIds(collections, sourceId).has(target);
  }

  function dragStartCollection(c: Collection, e: DragEvent) {
    draggingCollectionId = c.id;
    dragOverCollectionId = null;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", String(c.id));
    }
  }

  function dragEndCollection() {
    draggingCollectionId = null;
    dragOverCollectionId = null;
  }

  function dragOverCollection(target: number | "root", e: DragEvent) {
    const source = draggingCollectionId ?? Number(e.dataTransfer?.getData("text/plain") || 0);
    if (!canDropCollection(source, target)) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dragOverCollectionId = target;
  }

  function dragLeaveCollection(target: number | "root") {
    if (dragOverCollectionId === target) dragOverCollectionId = null;
  }

  async function dropOnCollection(target: number | "root", e: DragEvent) {
    e.preventDefault();
    const source = draggingCollectionId ?? Number(e.dataTransfer?.getData("text/plain") || 0);
    draggingCollectionId = null;
    dragOverCollectionId = null;
    if (!source) return;
    await moveCollectionToParent(source, target);
  }

  async function moveCollectionToParent(sourceId: number, target: number | "root") {
    const source = collections.find((c) => c.id === sourceId);
    if (!source) return;
    if (!canDropCollection(sourceId, target)) {
      toasts.info(target === "root" ? "This collection is already at the top level." : "A collection cannot be moved into itself or one of its own subfolders.");
      return;
    }
    const parentId = target === "root" ? 0 : target;
    const targetLabel = parentId > 0 ? collectionPathLabel(collections, parentId) : "top level";
    try {
      const saved = await BookmarksService.UpdateCollection({
        id: source.id,
        name: source.name,
        description: source.description,
        color: source.color,
        icon: source.icon,
        position: 0,
        parentId,
      });
      if (saved.parentId > 0) expandCollection(saved.parentId);
      await loadLists(true);
      await refreshDetailMeta();
      toasts.success(`Moved "${source.name}" to ${targetLabel}`);
    } catch (err) {
      toasts.error(errorMessage(err));
    }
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

  function scheduleExternalRefresh() {
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      refreshTimer = null;
      void refreshFromExternal();
    }, 180);
  }

  async function refreshFromExternal() {
    await loadLists(true);
    const id = selectedId;
    if (id == null || !detail || detail.id !== id) return;
    try {
      const fresh = await BookmarksService.GetBookmark(id);
      if (selectedId !== id || !detail) return;
      if (notesDraft !== lastSavedNotes) {
        detail = { ...fresh, notesMd: notesDraft };
      } else {
        detail = fresh;
        notesDraft = fresh.notesMd;
        lastSavedNotes = fresh.notesMd;
      }
      tagsInput = (fresh.tags ?? []).join(", ");
    } catch {
      if (selectedId === id) {
        detail = null;
        selectedId = null;
      }
    }
  }

  // --- Detail loading & editing ---

  function clearNotesTimer() {
    if (notesTimer) {
      clearTimeout(notesTimer);
      notesTimer = null;
    }
  }

  async function flushNotesSave() {
    clearNotesTimer();
    if (detail && notesDraft !== lastSavedNotes) await saveNotes();
  }

  function bookmarkInputFromDetail(extra: Partial<BookmarkInput> = {}): BookmarkInput {
    const d = detail!;
    return {
      id: d.id,
      url: d.url,
      title: d.title,
      description: d.description,
      notesMd: notesDraft,
      siteName: d.siteName,
      author: d.author,
      faviconUrl: d.faviconUrl,
      imageUrl: d.imageUrl,
      contentType: d.contentType,
      collectionId: d.collectionId,
      favorite: d.favorite,
      status: d.status,
      source: d.source,
      tags: parseTags(tagsInput),
      ...extra,
    };
  }

  async function selectBookmark(id: number) {
    if (selectedId === id && detail && detail.id === id) return;
    await flushNotesSave();
    detail = null;
    selectedId = id;
    await loadDetail(id);
  }

  function chooseBookmark(id: number) {
    if (mobile) mobilePane = "detail";
    void selectBookmark(id);
  }

  async function backToMobileList() {
    await flushNotesSave();
    mobilePane = "list";
  }

  async function loadDetail(id: number) {
    const req = ++detailReq;
    detailLoading = true;
    detailError = "";
    clearNotesTimer();
    try {
      const d = await BookmarksService.GetBookmark(id);
      if (req !== detailReq) return;
      detail = d;
      selectedId = d.id;
      tagsInput = (d.tags ?? []).join(", ");
      notesDraft = d.notesMd;
      lastSavedNotes = d.notesMd;
      notesSaveError = "";
      previewTextOpen = false;
      notesOpen = d.notesMd.trim().length > 0;
      editingHighlightId = null;
      highlightFormOpen = false;
      hQuote = "";
      hNote = "";
      hColor = highlightColors[0].value;
    } catch (e) {
      if (req !== detailReq) return;
      detailError = errorMessage(e);
    } finally {
      if (req === detailReq) detailLoading = false;
    }
  }

  async function refreshDetailMeta() {
    const id = selectedId;
    if (id == null) return;
    try {
      const fresh = await BookmarksService.GetBookmark(id);
      if (selectedId !== id || !detail) return;
      if (notesDraft !== lastSavedNotes) {
        detail = { ...fresh, notesMd: notesDraft };
      } else {
        detail = fresh;
        notesDraft = fresh.notesMd;
        lastSavedNotes = fresh.notesMd;
      }
      tagsInput = (fresh.tags ?? []).join(", ");
    } catch {
      // handled by explicit edit/refresh actions
    }
  }

  function scheduleNotesSave(delay = 800) {
    clearNotesTimer();
    notesTimer = setTimeout(() => {
      notesTimer = null;
      void saveNotes();
    }, delay);
  }

  function onNotesEdit() {
    scheduleNotesSave();
  }

  async function saveNotes() {
    if (!detail || notesDraft === lastSavedNotes) return;
    if (savingNotes) return;
    const id = detail.id;
    const text = notesDraft;
    savingNotes = true;
    notesSaveError = "";
    try {
      const saved = await BookmarksService.UpdateBookmark(bookmarkInputFromDetail({ notesMd: text }));
      patchListBookmark(saved);
      if (selectedId === id && detail && detail.id === id) {
        detail = { ...detail, ...saved, contentText: detail.contentText, highlights: detail.highlights };
        lastSavedNotes = saved.notesMd;
        if (notesDraft === text) notesDraft = saved.notesMd;
      }
    } catch (e) {
      notesSaveError = errorMessage(e);
      toasts.error(errorMessage(e));
    } finally {
      savingNotes = false;
      if (detail && notesDraft !== lastSavedNotes) scheduleNotesSave(800);
    }
  }

  async function commitDetail(extra: Partial<BookmarkInput> = {}, successMessage = "") {
    if (!detail) return;
    await flushNotesSave();
    if (!detail) return;
    const id = detail.id;
    try {
      const saved = await BookmarksService.UpdateBookmark(bookmarkInputFromDetail(extra));
      if (selectedId === id && detail && detail.id === id) {
        detail = { ...detail, ...saved, contentText: detail.contentText, highlights: detail.highlights };
        tagsInput = (saved.tags ?? []).join(", ");
        notesDraft = saved.notesMd;
        lastSavedNotes = saved.notesMd;
      }
      patchListBookmark(saved);
      await loadLists(true);
      if (successMessage) toasts.success(successMessage);
    } catch (e) {
      toasts.error(errorMessage(e));
      if (detail) tagsInput = (detail.tags ?? []).join(", ");
    }
  }

  function changeStatus(status: string) {
    if (!detail || detail.status === status) return;
    void commitDetail({ status });
  }

  function changeCollection(collectionId: number) {
    if (!detail || detail.collectionId === collectionId) return;
    void commitDetail({ collectionId });
  }

  function saveTags() {
    if (!detail) return;
    const next = parseTags(tagsInput);
    const current = detail.tags ?? [];
    if (next.length === current.length && next.every((t, i) => t === current[i])) return;
    void commitDetail({ tags: next });
  }

  async function toggleFavorite(bookmark: Pick<Bookmark, "id" | "favorite">) {
    try {
      const saved = await BookmarksService.SetBookmarkFavorite(bookmark.id, !bookmark.favorite);
      patchListBookmark(saved);
      if (detail && detail.id === saved.id) detail = { ...detail, ...saved, contentText: detail.contentText, highlights: detail.highlights };
      await loadLists(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function openBookmark(b: Pick<Bookmark, "id" | "url">) {
    window.open(b.url, "_blank", "noopener,noreferrer");
    void recordOpen(b.id);
  }

  async function recordOpen(id: number) {
    try {
      const saved = await BookmarksService.RecordBookmarkOpen(id);
      patchListBookmark(saved);
      if (detail && detail.id === id) detail = { ...detail, ...saved, contentText: detail.contentText, highlights: detail.highlights };
      await loadLists(true);
    } catch {
      // opening the link is the important part; tracking is best-effort
    }
  }

  async function copyContentText() {
    if (!detail?.contentText) return;
    try {
      await navigator.clipboard.writeText(detail.contentText);
      toasts.success("Page text copied");
    } catch {
      toasts.error("Could not copy text");
    }
  }

  // --- Metadata & link health ---

  async function refreshMetadata(id: number) {
    if (metadataBusyId != null) return;
    metadataBusyId = id;
    try {
      const b = await BookmarksService.RefreshBookmarkMetadata(id);
      patchListBookmark(b);
      if (selectedId === id) await refreshDetailMeta();
      await loadLists(true);
      if (b.metadataStatus === "error") {
        toasts.error(b.metadataError || "Could not fetch page details");
      } else {
        toasts.success(`Fetched details for ${bookmarkTitle(b)}`);
      }
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      metadataBusyId = null;
    }
  }

  async function checkLink(id: number) {
    if (linkBusyId != null) return;
    linkBusyId = id;
    try {
      const b = await BookmarksService.CheckBookmarkLink(id);
      patchListBookmark(b);
      if (detail && detail.id === id) detail = { ...detail, ...b, contentText: detail.contentText, highlights: detail.highlights };
      await loadLists(true);
      const meta = linkStatusMeta(b.linkStatus, b.linkStatusCode);
      if (b.linkStatus === "broken" || b.linkStatus === "blocked") toasts.error(`Link check: ${meta.label}`);
      else toasts.success(`Link check: ${meta.label}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      linkBusyId = null;
    }
  }

  async function checkAllLinks() {
    if (checkingLinks) return;
    checkingLinks = true;
    try {
      const res = await BookmarksService.CheckBookmarks([], 15);
      await loadLists(true);
      await refreshDetailMeta();
      if (res.checked === 0) {
        toasts.info("No links to check yet.");
      } else {
        toasts.success(`Checked ${res.checked} links · ${res.ok} ok · ${res.redirect} moved · ${res.broken} broken · ${res.blocked} blocked`);
      }
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      checkingLinks = false;
    }
  }

  // --- Highlights ---

  async function addHighlight(e?: Event) {
    e?.preventDefault();
    if (!detail || !hQuote.trim() || highlightBusy) return;
    highlightBusy = true;
    await flushNotesSave();
    try {
      await BookmarksService.AddHighlight({
        id: 0,
        bookmarkId: detail.id,
        quote: hQuote.trim(),
        note: hNote.trim(),
        color: hColor,
        position: 0,
      });
      hQuote = "";
      hNote = "";
      hColor = highlightColors[0].value;
      highlightFormOpen = false;
      await loadDetail(detail.id);
      await loadLists(true);
      toasts.success("Highlight saved");
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      highlightBusy = false;
    }
  }

  function startEditHighlight(h: Highlight) {
    editingHighlightId = h.id;
    editQuote = h.quote;
    editNote = h.note;
    editColor = h.color || highlightColors[0].value;
  }

  async function saveHighlightEdit(e?: Event) {
    e?.preventDefault();
    if (!detail || editingHighlightId == null || !editQuote.trim()) return;
    highlightBusy = true;
    await flushNotesSave();
    try {
      const current = detail.highlights?.find((h) => h.id === editingHighlightId);
      await BookmarksService.UpdateHighlight({
        id: editingHighlightId,
        bookmarkId: detail.id,
        quote: editQuote.trim(),
        note: editNote.trim(),
        color: editColor,
        position: current?.position ?? 0,
      });
      editingHighlightId = null;
      await loadDetail(detail.id);
      toasts.success("Highlight updated");
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      highlightBusy = false;
    }
  }

  async function deleteHighlight(h: Highlight) {
    if (!detail) return;
    await flushNotesSave();
    try {
      await BookmarksService.DeleteHighlight(h.id);
      await loadDetail(detail.id);
      await loadLists(true);
      toasts.success("Highlight removed");
    } catch (err) {
      toasts.error(errorMessage(err));
    }
  }

  // --- Create / edit / delete bookmarks & collections ---

  function openAddBookmark() {
    editingBookmark = null;
    showBookmarkModal = true;
  }

  function openEditBookmark() {
    if (!detail) return;
    editingBookmark = { ...detail };
    showBookmarkModal = true;
  }

  async function onBookmarkSaved(saved: Bookmark, fetchMetadata: boolean) {
    if (mobile) mobilePane = "detail";
    selectedId = saved.id;
    await loadLists(true);
    await loadDetail(saved.id);
    if (fetchMetadata) void refreshMetadata(saved.id);
  }

  async function confirmDeleteBookmark() {
    if (!deletingBookmark || deleteBusy) return;
    deleteBusy = true;
    const id = deletingBookmark.id;
    const name = bookmarkTitle(deletingBookmark);
    try {
      await BookmarksService.DeleteBookmark(id);
      deletingBookmark = null;
      selectedIds = selectedIds.filter((x) => x !== id);
      if (selectedId === id) {
        detail = null;
        selectedId = null;
        if (mobile) mobilePane = "list";
      }
      await loadLists(true);
      if (selectedId == null && bookmarks.length > 0) void selectBookmark(bookmarks[0].id);
      toasts.success(`"${name}" deleted`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function confirmDeleteCollection() {
    if (!deletingCollection || deleteBusy) return;
    deleteBusy = true;
    const col = deletingCollection;
    const removedIds = descendantCollectionIds(collections, col.id);
    const subtreeCount = 1 + removedIds.size;
    try {
      await BookmarksService.DeleteCollection(col.id);
      deletingCollection = null;
      if (collectionFilter != null && (collectionFilter === col.id || removedIds.has(collectionFilter))) {
        collectionFilter = null;
        includeSubcollections = false;
      }
      const remainingExpanded = expandedIds.filter((id) => id !== col.id && !removedIds.has(id));
      if (remainingExpanded.length !== expandedIds.length) {
        expandedIds = remainingExpanded;
        persistExpanded();
      }
      await loadLists(true);
      await refreshDetailMeta();
      toasts.success(
        subtreeCount > 1 ? `Collection "${col.name}" and ${subtreeCount - 1} nested ${subtreeCount - 1 === 1 ? "subcollection" : "subcollections"} deleted` : `Collection "${col.name}" deleted`,
      );
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  // --- Bulk actions ---

  function toggleSelect(id: number, e?: MouseEvent) {
    e?.stopPropagation();
    selectedIds = selectedIds.includes(id) ? selectedIds.filter((x) => x !== id) : [...selectedIds, id];
  }

  function toggleSelectAll() {
    if (allSelected) selectedIds = [];
    else selectedIds = bookmarks.map((b) => b.id);
  }

  async function runBulk(action: string, extra: Partial<{ collectionId: number; tag: string }> = {}) {
    if (selectedIds.length === 0 || bulkBusy) return;
    bulkBusy = true;
    const ids = [...selectedIds];
    try {
      const res = await BookmarksService.BulkUpdateBookmarks({
        ids,
        action,
        collectionId: extra.collectionId ?? 0,
        tag: extra.tag ?? "",
      });
      selectedIds = [];
      await loadLists(true);
      if (selectedId != null && detail) {
        if (action === "delete" && ids.includes(selectedId)) {
          detail = null;
          selectedId = null;
          if (bookmarks.length > 0) void selectBookmark(bookmarks[0].id);
        } else {
          await refreshDetailMeta();
        }
      }
      if (action === "delete") toasts.success(`Deleted ${res.deleted} ${res.deleted === 1 ? "bookmark" : "bookmarks"}`);
      else toasts.success(`Updated ${res.updated} ${res.updated === 1 ? "bookmark" : "bookmarks"}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      bulkBusy = false;
    }
  }

  async function confirmBulkDelete() {
    bulkDeleteOpen = false;
    await runBulk("delete");
  }

  // --- Import / export ---

  function triggerImport() {
    openMenu = null;
    if (importing) return;
    fileInputEl?.click();
  }

  async function handleImportFile(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    if (file.size > 10 * 1024 * 1024) {
      toasts.error("Import file is larger than 10 MB.");
      return;
    }
    const lower = file.name.toLowerCase();
    let format = "";
    if (lower.endsWith(".html") || lower.endsWith(".htm")) format = "html";
    else if (lower.endsWith(".json")) format = "json";
    else if (lower.endsWith(".txt")) format = "urls";
    importing = true;
    try {
      await flushNotesSave();
      const content = await readFileText(file);
      const res = await BookmarksService.ImportBookmarks(format, content, collectionFilter ?? 0);
      await loadLists(true);
      const parts = [`Imported ${res.imported}`];
      if (res.duplicates > 0) parts.push(`${res.duplicates} duplicate`);
      if (res.skipped > 0) parts.push(`${res.skipped} skipped`);
      if (res.collectionsCreated > 0) parts.push(`${res.collectionsCreated} collections`);
      if (res.highlightsImported > 0) parts.push(`${res.highlightsImported} highlights`);
      toasts.success(parts.join(" · "));
      if (res.errors && res.errors.length > 0) toasts.info(res.errors[0]);
      if (res.imported > 0 && mobile) mobilePane = "list";
    } catch (err) {
      toasts.error(errorMessage(err));
      await loadLists(true);
    } finally {
      importing = false;
    }
  }

  async function exportBookmarks(format: "html" | "json") {
    openMenu = null;
    if (exporting) return;
    exporting = format;
    try {
      const res = await BookmarksService.ExportBookmarks(format);
      toasts.success(`Exported ${res.count} bookmarks to ${res.path}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      exporting = null;
    }
  }
</script>

<svelte:window onclick={() => { openMenu = null; filtersOpen = false; }} />

<PageHeader eyebrow="Work" title="Bookmarks" subtitle="Saved links, reading queue, highlights, offline text and link health.">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void checkAllLinks()} disabled={checkingLinks || !summary?.total} title="Check up to 15 least-recently checked links">
      {#if checkingLinks}<LoaderCircle size={15} class="animate-spin" />{:else}<RefreshCw size={15} />{/if}
      Check links
    </button>
    <div class="relative">
      <button
        class="btn-secondary"
        aria-haspopup="menu"
        aria-expanded={openMenu === "data"}
        onclick={(e) => {
          e.stopPropagation();
          filtersOpen = false;
          openMenu = openMenu === "data" ? null : "data";
        }}
        disabled={importing || exporting != null}
      >
        {#if importing || exporting}<LoaderCircle size={15} class="animate-spin" />{:else}<Download size={15} />{/if}
        Import / Export <ChevronDown size={13} />
      </button>
      {#if openMenu === "data"}
        <div class="absolute right-0 top-full z-30 mt-1 w-64 rounded-[10px] border border-line bg-surface p-1 shadow-pop" role="menu" tabindex="-1">
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={triggerImport}>
            <FileUp size={14} class="text-muted" /> Import bookmarks (HTML, JSON, TXT)
          </button>
          <div class="my-1 h-px bg-line"></div>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => void exportBookmarks("html")}>
            <FileDown size={14} class="text-muted" /> Export as browser bookmarks HTML
          </button>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => void exportBookmarks("json")}>
            <FileDown size={14} class="text-muted" /> Export full JSON archive
          </button>
        </div>
      {/if}
    </div>
    <button class="btn-secondary" onclick={() => openNewCollection(0)}>
      <FolderPlus size={15} /> New collection
    </button>
    <button class="btn-accent" onclick={openAddBookmark}>
      <BookmarkPlus size={15} /> Add bookmark
    </button>
  {/snippet}
</PageHeader>

<input
  bind:this={fileInputEl}
  type="file"
  accept=".html,.htm,.json,.txt,text/html,application/json,text/plain"
  class="hidden"
  onchange={handleImportFile}
/>

{#if summary}
  <div class="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.rose}"><BookmarkIcon size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Bookmarks</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.total)}</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.warn}"><Inbox size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Unread</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.unread)}</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.accent}"><BookOpen size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Reading</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.reading)}</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.rose}"><Heart size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Favorites</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.favorites)}</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {toneTiles.violet}"><Highlighter size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Highlights</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.highlights)}</div>
      </div>
    </div>
    <div class="card flex items-center gap-2.5 px-3 py-2.5">
      <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {(summary.broken + summary.blocked) > 0 ? toneTiles.warn : toneTiles.ok}"><AlertTriangle size={15} /></span>
      <div class="min-w-0">
        <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Link health</div>
        <div class="num text-[18px] font-semibold leading-tight">{formatNumber(summary.broken + summary.blocked)}</div>
        <div class="truncate text-[10px] text-muted">{readingTimeLabel(summary.totalReadingMin) || "No reading time yet"}</div>
      </div>
    </div>
  </div>
{/if}

<div
  class={mobile
    ? "flex min-h-0 flex-col gap-3"
    : "grid h-[calc(100vh-320px)] min-h-[540px] gap-4 grid-cols-[236px_minmax(300px,370px)_minmax(0,1fr)]"}
>
  <!-- Left: library -->
  {#if !mobile || mobilePane === "library"}
    <aside class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
      <div class="flex items-center justify-between border-b border-line px-3 py-2.5">
        <div class="flex items-center gap-1.5">
          {#if mobile}
            <button class="btn-ghost !h-8 !w-8 !px-0" title="Back to bookmarks" aria-label="Back to bookmarks" onclick={() => (mobilePane = "list")}>
              <ArrowLeft size={15} />
            </button>
          {/if}
          <span class="eyebrow !text-[10px]">Library</span>
        </div>
        <button class="btn-ghost !h-8 !w-8 !px-0" title="New collection" aria-label="New collection" onclick={() => openNewCollection(0)}>
          <Plus size={14} />
        </button>
      </div>
      <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-2.5">
        <div class="space-y-0.5">
          {#each smartViews as item (item.id)}
            {@const Icon = item.icon}
            {@const active = view === item.id && collectionFilter == null && tagFilter == null && domainFilter == null && typeFilter == null}
            <button
              class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium transition {active ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}"
              onclick={() => setView(item.id)}
            >
              <Icon size={14} /> <span class="flex-1 truncate">{item.label}</span>
              <span class="num text-[10px] text-muted">{item.count}</span>
            </button>
          {/each}
        </div>

        <div>
          <div
            class="mb-1 flex items-center justify-between gap-1 rounded-md px-2 py-1 text-[10px] font-semibold uppercase tracking-[0.12em] transition {dragOverCollectionId === 'root' ? 'bg-accentsoft text-accent' : 'text-muted'}"
            role="presentation"
            ondragover={(e) => dragOverCollection("root", e)}
            ondragleave={() => dragLeaveCollection("root")}
            ondrop={(e) => void dropOnCollection("root", e)}
          >
            <span>{dragOverCollectionId === "root" ? "Drop for top level" : "Collections"}</span>
          </div>
          {#if collections.length === 0}
            <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">No collections yet.</p>
          {:else}
            <div class="space-y-0.5" role="tree" aria-label="Bookmark collections">
              {#each visibleCollectionRows as row (row.node.collection.id)}
                {@const c = row.node.collection}
                {@const CIcon = collectionIcon(c.icon)}
                {@const hasChildren = row.node.children.length > 0}
                {@const childCount = directChildCount.get(c.id) ?? 0}
                <!-- svelte-ignore a11y_no_static_element_interactions -->
                <div
                  class="group relative flex min-h-8 items-center rounded-lg pr-0.5 transition {collectionFilter === c.id ? 'bg-rosesoft text-rose' : dragOverCollectionId === c.id ? 'bg-accentsoft/70 text-accent ring-1 ring-accent/30' : 'text-ink2 hover:bg-surface2'} {draggingCollectionId === c.id ? 'opacity-45' : ''}"
                  style="padding-left:{Math.min(row.node.depth * 12, 40)}px"
                  role="treeitem"
                  tabindex="-1"
                  aria-expanded={hasChildren ? row.expanded : undefined}
                  aria-selected={collectionFilter === c.id}
                  draggable="true"
                  ondragstart={(e) => dragStartCollection(c, e)}
                  ondragend={dragEndCollection}
                  ondragover={(e) => dragOverCollection(c.id, e)}
                  ondragleave={() => dragLeaveCollection(c.id)}
                  ondrop={(e) => void dropOnCollection(c.id, e)}
                >
                  {#if hasChildren}
                    <button
                      type="button"
                      class="flex h-7 w-5 shrink-0 items-center justify-center rounded text-muted transition hover:text-ink"
                      title={row.expanded ? `Collapse ${c.name}` : `Expand ${c.name}`}
                      aria-label={row.expanded ? `Collapse ${c.name}` : `Expand ${c.name}`}
                      aria-expanded={row.expanded}
                      onclick={(e) => toggleExpanded(c.id, e)}
                    >
                      <ChevronDown size={12} class="transition {row.expanded ? '' : '-rotate-90'}" />
                    </button>
                  {:else}
                    <span class="h-7 w-5 shrink-0"></span>
                  {/if}
                  <button
                    type="button"
                    class="flex min-w-0 flex-1 items-center gap-2 py-1.5 pr-[68px] text-left text-[12.5px] font-medium"
                    onclick={() => setCollection(c.id)}
                    title={c.totalBookmarkCount === c.bookmarkCount ? `${c.name} · ${c.bookmarkCount} bookmarks` : `${c.name} · ${c.bookmarkCount} here · ${c.totalBookmarkCount} including subfolders`}
                  >
                    <CIcon size={14} style="color:{c.color}" class="shrink-0" />
                    <span class="min-w-0 flex-1 truncate">{c.name}</span>
                    {#if childCount > 0}
                      <span class="hidden text-[9.5px] font-normal text-muted min-[420px]:inline">{childCount}</span>
                    {/if}
                    <span class="num text-[10px] font-normal text-muted transition group-hover:opacity-0">{c.totalBookmarkCount}</span>
                  </button>
                  <div class="absolute right-0.5 flex items-center gap-0.5 opacity-100 transition group-focus-within:opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100">
                    <button
                      type="button"
                      class="flex h-6 w-6 items-center justify-center rounded text-muted transition hover:bg-surface hover:text-ink"
                      title={`New subcollection in ${c.name}`}
                      aria-label={`New subcollection in ${c.name}`}
                      onclick={(e) => {
                        e.stopPropagation();
                        openNewCollection(c.id);
                      }}
                    >
                      <FolderPlus size={12} />
                    </button>
                    <button
                      type="button"
                      class="flex h-6 w-6 items-center justify-center rounded text-muted transition hover:bg-surface hover:text-ink"
                      title="Edit or move collection"
                      aria-label={`Edit collection ${c.name}`}
                      onclick={(e) => {
                        e.stopPropagation();
                        openEditCollection(c);
                      }}
                    >
                      <Pencil size={12} />
                    </button>
                    <button
                      type="button"
                      class="flex h-6 w-6 items-center justify-center rounded text-muted transition hover:bg-surface hover:text-bad"
                      title="Delete collection"
                      aria-label={`Delete collection ${c.name}`}
                      onclick={(e) => {
                        e.stopPropagation();
                        deletingCollection = c;
                      }}
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <div>
          <div class="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Content types</div>
          {#if (summary?.contentTypes ?? []).length === 0}
            <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">Content types appear here.</p>
          {:else}
            <div class="space-y-0.5">
              {#each summary?.contentTypes ?? [] as t (t.type)}
                {@const TMeta = contentTypeMeta(t.type)}
                {@const TIcon = TMeta.icon}
                <button
                  class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12px] transition {typeFilter === t.type ? 'bg-rosesoft font-medium text-rose' : 'text-ink2 hover:bg-surface2'}"
                  onclick={() => setType(t.type)}
                >
                  <TIcon size={13} class="text-muted" />
                  <span class="min-w-0 flex-1 truncate">{TMeta.label}</span>
                  <span class="num text-[10px] text-muted">{t.count}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <div>
          <div class="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Tags</div>
          {#if (summary?.tags ?? []).length === 0}
            <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">Tags you add appear here.</p>
          {:else}
            <div class="space-y-0.5">
              {#each summary?.tags ?? [] as t (t.name)}
                <button
                  class="flex min-h-8 w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-left text-[12px] transition {tagFilter === t.name ? 'bg-rosesoft font-medium text-rose' : 'text-ink2 hover:bg-surface2'}"
                  onclick={() => setTag(t.name)}
                >
                  <span class="text-muted">#</span>
                  <span class="min-w-0 flex-1 truncate">{t.name}</span>
                  <span class="num text-[10px] text-muted">{t.count}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <div>
          <div class="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Top domains</div>
          {#if (summary?.domains ?? []).length === 0}
            <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">Saved domains appear here.</p>
          {:else}
            <div class="space-y-0.5">
              {#each (summary?.domains ?? []).slice(0, 8) as d (d.domain)}
                <button
                  class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12px] transition {domainFilter === d.domain ? 'bg-rosesoft font-medium text-rose' : 'text-ink2 hover:bg-surface2'}"
                  onclick={() => setDomain(d.domain)}
                >
                  <Globe size={13} class="shrink-0 text-muted" />
                  <span class="min-w-0 flex-1 truncate">{d.domain}</span>
                  <span class="num text-[10px] text-muted">{d.count}</span>
                </button>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </aside>
  {/if}

  <!-- Middle: bookmark list -->
  {#if !mobile || mobilePane === "list"}
    <div class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
      <div class="border-b border-line p-2.5">
        <div class="flex items-center gap-2">
          {#if mobile}
            <button class="btn-secondary !h-8 shrink-0 !px-2.5 !text-[11.5px]" onclick={() => (mobilePane = "library")}>
              <BookmarkIcon size={13} /> Library
            </button>
          {/if}
          <div class="relative min-w-0 flex-1">
            <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
            <input
              class="input !h-9 !py-2 !pl-8 !pr-9 !text-[12.5px]"
              placeholder="Search bookmarks…"
              aria-label="Search bookmarks"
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
                  void loadLists(true);
                }}
              >
                <X size={13} />
              </button>
            {/if}
          </div>
        </div>

        <div class="mt-2 flex items-center gap-1.5">
          <select
            class="input !h-8 min-w-0 flex-1 !py-0 !pr-7 !text-[11.5px]"
            aria-label="Sort bookmarks"
            value={sort}
            onchange={(e) => {
              sort = (e.currentTarget as HTMLSelectElement).value;
              void loadLists(true);
            }}
          >
            <option value="recent">Newest first</option>
            <option value="oldest">Oldest first</option>
            <option value="title">Title A–Z</option>
            <option value="domain">Domain A–Z</option>
            <option value="reading_time">Longest read</option>
            <option value="last_opened">Recently opened</option>
            <option value="most_opened">Most opened</option>
          </select>
          <button class="btn-ghost !h-8 !shrink-0 !px-2 !text-[11px] {selectionMode ? '!bg-accentsoft !text-accent' : ''}" aria-pressed={selectionMode} onclick={toggleSelectionMode}>
            {#if selectionMode}<Check size={12} /> Done{:else}<Square size={12} /> Select{/if}
          </button>
        </div>

        {#if activeFilter}
          <div class="mt-2 flex items-center gap-1.5 rounded-md bg-surface2 px-2 py-1 text-[11px] text-muted">
            <span class="min-w-0 flex-1 truncate" title={activeFilter}>{activeFilter}</span>
            {#if collectionFilter != null && selectedCollectionHasChildren}
              <button
                type="button"
                class="inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium transition {includeSubcollections ? 'border-accent/40 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:text-ink'}"
                aria-pressed={includeSubcollections}
                title="Include bookmarks from subcollections"
                onclick={() => {
                  includeSubcollections = !includeSubcollections;
                  selectedIds = [];
                  void loadLists(true);
                }}
              >
                {#if includeSubcollections}<Check size={10} />{/if} Subfolders
              </button>
            {/if}
            <button class="shrink-0 font-medium text-rose hover:underline" onclick={clearFilter}>Clear</button>
          </div>
        {/if}

        {#if selectedIds.length > 0}
          <div class="mt-2 flex flex-wrap items-center gap-0.5 rounded-lg border border-accent/25 bg-accentsoft/50 px-2 py-1">
            <span class="px-1 text-[11px] font-semibold text-accent">{selectedIds.length} selected</span>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" onclick={toggleSelectAll}>{allSelected ? "None" : "All"}</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" disabled={bulkBusy} onclick={() => void runBulk("mark_unread")}>Unread</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" disabled={bulkBusy} onclick={() => void runBulk("mark_reading")}>Reading</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" disabled={bulkBusy} onclick={() => void runBulk("mark_read")}>Read</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" disabled={bulkBusy} onclick={() => void runBulk("favorite")}>Favorite</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px]" disabled={bulkBusy} onclick={() => void runBulk("archive")}>Archive</button>
            <button class="btn-ghost !h-7 !px-1.5 !text-[11px] hover:!bg-badsoft hover:!text-bad" disabled={bulkBusy} onclick={() => (bulkDeleteOpen = true)}>Delete</button>
            <button class="btn-ghost !ml-auto !h-7 !w-7 !px-0" title="Clear selection" aria-label="Clear selection" onclick={() => (selectedIds = [])}>
              <X size={12} />
            </button>
          </div>
        {/if}
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto p-1.5">
        {#if collectionFilter != null && selectedChildCollections.length > 0}
          <div class="mb-1.5 space-y-0.5">
            <div class="px-2 pb-0.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Subcollections</div>
            {#each selectedChildCollections as child (child.id)}
              {@const ChildIcon = collectionIcon(child.icon)}
              {@const subCount = directChildCount.get(child.id) ?? 0}
              <button
                type="button"
                class="flex w-full items-center gap-2.5 rounded-lg border border-line bg-surface2/30 px-2.5 py-2 text-left transition hover:border-linestrong hover:bg-surface2"
                onclick={() => setCollection(child.id)}
              >
                <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg" style="background:{child.color}1a;color:{child.color}">
                  <ChildIcon size={15} />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-[12.5px] font-semibold text-ink">{child.name}</span>
                  <span class="block truncate text-[10.5px] text-muted">
                    {child.totalBookmarkCount} {child.totalBookmarkCount === 1 ? "bookmark" : "bookmarks"}{subCount > 0 ? ` · ${subCount} ${subCount === 1 ? "subfolder" : "subfolders"}` : ""}
                  </span>
                </span>
                <ChevronDown size={13} class="-rotate-90 shrink-0 text-muted" />
              </button>
            {/each}
          </div>
        {/if}

        {#if loading && bookmarks.length === 0}
          <div class="space-y-2 p-1">
            {#each Array(5) as _, i (i)}
              <div class="h-[78px] animate-pulse rounded-lg bg-surface2/50"></div>
            {/each}
          </div>
        {:else if error && bookmarks.length === 0}
          <div class="p-3 text-center">
            <p class="text-[12px] text-bad">{error}</p>
            <button class="btn-secondary btn-sm mt-2" onclick={() => loadLists()}>
              <RefreshCw size={13} /> Try again
            </button>
          </div>
        {:else if bookmarks.length === 0}
          <div class="px-4 py-10 text-center">
            <p class="text-[12.5px] font-medium text-ink">
              {selectedCollectionHasChildren && collectionFilter != null ? "No bookmarks directly in this folder" : activeFilter ? "No links match" : "No bookmarks yet"}
            </p>
            <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
              {selectedCollectionHasChildren && collectionFilter != null
                ? "Open a subcollection above, toggle Subfolders in the filter bar, or add a bookmark here."
                : activeFilter
                  ? "Try clearing the filter or searching something else."
                  : "Save a link or import your browser bookmarks to get started."}
            </p>
            {#if !activeFilter}
              <button class="btn-accent btn-sm mt-3" onclick={openAddBookmark}><BookmarkPlus size={13} /> Add bookmark</button>
            {/if}
          </div>
        {:else}
          <div class="space-y-0.5">
            {#each bookmarks as b (b.id)}
              {@const title = bookmarkTitle(b)}
              {@const status = bookmarkStatusMeta(b.status)}
              {@const link = linkStatusMeta(b.linkStatus, b.linkStatusCode)}
              {@const fav = faviconFallback(b)}
              {@const selected = selectedIds.includes(b.id)}
              <div class="group relative rounded-lg border transition {selectedId === b.id ? 'border-rose/25 bg-rosesoft/50' : 'border-transparent hover:bg-surface2/60'} {selected ? '!border-accent/35 !bg-accentsoft/40' : ''}">
                {#if selectionMode}
                  <button
                    type="button"
                    class="absolute left-2 top-2.5 z-10 flex h-5 w-5 items-center justify-center rounded text-muted hover:text-ink"
                    title={selected ? "Deselect bookmark" : "Select bookmark"}
                    aria-label={selected ? "Deselect bookmark" : "Select bookmark"}
                    aria-pressed={selected}
                    onclick={(e) => toggleSelect(b.id, e)}
                  >
                    {#if selected}<SquareCheck size={15} class="text-accent" />{:else}<Square size={15} />{/if}
                  </button>
                {/if}
                <button
                  type="button"
                  class="flex w-full items-start gap-2.5 py-2.5 pr-2.5 text-left {selectionMode ? 'pl-8' : 'pl-2.5'}"
                  onclick={() => (selectionMode ? toggleSelect(b.id) : chooseBookmark(b.id))}
                >
                  <span class="relative mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-line bg-surface text-[11px] font-semibold text-muted">
                    {domainInitial(b)}
                    {#if fav}
                      <img
                        src={fav}
                        alt=""
                        class="absolute inset-0 h-full w-full bg-surface object-contain p-1.5"
                        loading="lazy"
                        referrerpolicy="no-referrer"
                        onerror={(e) => {
                          (e.currentTarget as HTMLImageElement).style.display = "none";
                        }}
                      />
                    {/if}
                  </span>
                  <span class="min-w-0 flex-1">
                    <span class="flex items-start gap-1.5">
                      <span class="min-w-0 flex-1 line-clamp-2 text-[12.5px] font-semibold leading-snug text-ink">{title}</span>
                      {#if b.favorite}<Star size={12} class="mt-0.5 shrink-0 fill-current text-rose" />{/if}
                    </span>
                    <span class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10.5px] text-muted">
                      <span class="max-w-[170px] truncate">{b.domain}</span>
                      {#if b.readingTimeMin}<span>· {b.readingTimeMin} min</span>{/if}
                    </span>
                    {#if b.description}
                      <span class="mt-1 line-clamp-2 text-[11.5px] leading-snug text-muted">{b.description}</span>
                    {/if}
                    <span class="mt-1.5 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[10px] text-muted">
                      <span class="inline-flex items-center gap-1"><span class="h-1.5 w-1.5 rounded-full {bookmarkStatusDot(b.status)}"></span>{status.label}</span>
                      {#if b.linkStatus === "broken" || b.linkStatus === "blocked"}
                        <span class="text-bad">{link.label}</span>
                      {/if}
                      {#if b.highlightCount > 0}
                        <span class="inline-flex items-center gap-0.5"><Highlighter size={9} /> {b.highlightCount}</span>
                      {/if}
                      {#each (b.tags ?? []).slice(0, 2) as t (t)}
                        <span class="text-rose/80">#{t}</span>
                      {/each}
                      {#if (b.tags ?? []).length > 2}<span>+{(b.tags ?? []).length - 2}</span>{/if}
                      {#if b.collectionName}
                        <span class="inline-flex min-w-0 items-center gap-1">
                          <span class="h-1.5 w-1.5 shrink-0 rounded-full" style="background:{b.collectionColor || '#4f46e5'}"></span>
                          <span class="max-w-[100px] truncate">{b.collectionName}</span>
                        </span>
                      {/if}
                    </span>
                  </span>
                  {#if b.imageUrl}
                    <img
                      src={b.imageUrl}
                      alt=""
                      class="hidden h-14 w-20 shrink-0 rounded-md border border-line object-cover sm:block"
                      loading="lazy"
                      referrerpolicy="no-referrer"
                      onerror={(e) => {
                        (e.currentTarget as HTMLImageElement).style.display = "none";
                      }}
                    />
                  {/if}
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}

  <!-- Right: bookmark detail -->
  {#if !mobile || mobilePane === "detail"}
    {#if detailLoading && !detail}
      <section class="card flex min-h-0 flex-col gap-3 p-5 {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
        <div class="h-8 w-2/3 animate-pulse rounded-lg bg-surface2/60"></div>
        <div class="h-4 w-1/3 animate-pulse rounded bg-surface2/50"></div>
        <div class="mt-2 min-h-0 flex-1 animate-pulse rounded-lg bg-surface2/40"></div>
      </section>
    {:else if detailError && !detail}
      <section class="card flex min-h-0 flex-col items-center justify-center gap-3 p-6 text-center {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
        <p class="text-[13px] text-bad">Could not load bookmark: {detailError}</p>
        {#if selectedId != null}
          <button class="btn-secondary btn-sm" onclick={() => void loadDetail(selectedId!)}>
            <RefreshCw size={13} /> Try again
          </button>
        {/if}
      </section>
    {:else if detail}
      <section class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
        <div class="min-h-0 flex-1 overflow-y-auto">
          {#if detail.imageUrl}
            <div class="h-36 w-full overflow-hidden border-b border-line bg-surface2">
              <img
                src={detail.imageUrl}
                alt=""
                class="h-full w-full object-cover"
                referrerpolicy="no-referrer"
                onerror={(e) => {
                  (e.currentTarget as HTMLImageElement).parentElement!.style.display = "none";
                }}
              />
            </div>
          {/if}

          <div class="border-b border-line px-4 pb-4 pt-4 min-[900px]:px-5">
            <div class="flex items-start gap-2.5">
              {#if mobile}
                <button class="btn-ghost !h-8 !w-8 shrink-0 !px-0" title="Back to bookmarks" aria-label="Back to bookmarks" onclick={() => void backToMobileList()}>
                  <ArrowLeft size={16} />
                </button>
              {/if}
              <span class="relative flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-line bg-surface text-[13px] font-semibold text-muted">
                {domainInitial(detail)}
                {#if faviconFallback(detail)}
                  <img
                    src={faviconFallback(detail)}
                    alt=""
                    class="absolute inset-0 h-full w-full bg-surface object-contain p-2"
                    referrerpolicy="no-referrer"
                    onerror={(e) => {
                      (e.currentTarget as HTMLImageElement).style.display = "none";
                    }}
                  />
                {/if}
              </span>
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
                  {#if detail.siteName}<span class="font-medium text-ink2">{detail.siteName}</span>{/if}
                  <span>{detail.domain}</span>
                  {#if detailStatus}
                    <span class="inline-flex items-center gap-1"><span class="h-1.5 w-1.5 rounded-full {bookmarkStatusDot(detail.status)}"></span>{detailStatus.label}</span>
                  {/if}
                  {#if detail.metadataStatus === "error"}
                    <span class="text-bad">Details failed</span>
                  {/if}
                  {#if detailLink && detail.linkStatus !== "unknown"}
                    <span class={(detail.linkStatus === "broken" || detail.linkStatus === "blocked") ? "text-bad" : ""}>{detailLink.label}</span>
                  {/if}
                </div>
                <h2 class="mt-1 break-words text-[21px] font-semibold leading-tight tracking-[-0.015em] text-ink">{bookmarkTitle(detail)}</h2>
                <button type="button" class="mt-1 block max-w-full truncate text-left text-[11.5px] text-accent hover:underline" title={detail.url} onclick={() => openBookmark(detail!)}>
                  {detail.url}
                </button>
              </div>
              <div class="flex shrink-0 items-center gap-0.5">
                <button
                  class="btn-ghost !h-9 !w-9 !px-0 {detail.favorite ? '!text-rose' : ''}"
                  title={detail.favorite ? "Remove favorite" : "Add to favorites"}
                  aria-label={detail.favorite ? "Remove favorite" : "Add to favorites"}
                  aria-pressed={detail.favorite}
                  onclick={() => void toggleFavorite(detail!)}
                >
                  <Star size={16} class={detail.favorite ? "fill-current" : ""} />
                </button>
                <button class="btn-ghost !h-9 !w-9 !px-0" title="Edit bookmark" aria-label="Edit bookmark" onclick={openEditBookmark}>
                  <Pencil size={16} />
                </button>
                <button class="btn-ghost !h-9 !w-9 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete bookmark" aria-label="Delete bookmark" onclick={() => (deletingBookmark = detail ? { ...detail } : null)}>
                  <Trash2 size={16} />
                </button>
              </div>
            </div>

            <div class="mt-3 flex flex-wrap items-center gap-2">
              <button class="btn-accent btn-sm" onclick={() => openBookmark(detail!)}>
                <ExternalLink size={13} /> Open link
              </button>
              <button class="btn-secondary btn-sm" disabled={metadataBusyId === detail.id} onclick={() => void refreshMetadata(detail!.id)}>
                {#if metadataBusyId === detail.id}<LoaderCircle size={13} class="animate-spin" />{:else}<Sparkles size={13} />{/if}
                {metadataBusyId === detail.id ? "Fetching…" : "Refresh details"}
              </button>
              <button class="btn-secondary btn-sm" disabled={linkBusyId === detail.id} onclick={() => void checkLink(detail!.id)}>
                {#if linkBusyId === detail.id}<LoaderCircle size={13} class="animate-spin" />{:else}<RefreshCw size={13} />{/if}
                {linkBusyId === detail.id ? "Checking…" : "Check link"}
              </button>
            </div>
          </div>

          <div class="space-y-5 p-4 min-[900px]:p-5">
            {#if detail.description}
              <p class="text-[13.5px] leading-relaxed text-ink2">{detail.description}</p>
            {/if}
            {#if detail.metadataStatus === "error" && detail.metadataError}
              <div class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[11.5px] leading-relaxed text-bad">
                Page details could not be fetched: {detail.metadataError}
              </div>
            {/if}

            <div class="grid gap-3 sm:grid-cols-2">
              <div>
                <label class="label" for="bookmark-detail-status">Reading status</label>
                <select id="bookmark-detail-status" class="input !h-9 !py-1.5 !text-[12.5px]" value={detail.status} onchange={(e) => changeStatus((e.currentTarget as HTMLSelectElement).value)}>
                  <option value="unread">Unread</option>
                  <option value="reading">Reading</option>
                  <option value="read">Read</option>
                  <option value="archived">Archived</option>
                </select>
              </div>
              <div>
                <label class="label" for="bookmark-detail-collection">Collection</label>
                <select id="bookmark-detail-collection" class="input !h-9 !py-1.5 !text-[12.5px]" value={detail.collectionId} onchange={(e) => changeCollection(Number((e.currentTarget as HTMLSelectElement).value) || 0)}>
                  <option value={0}>No collection (unfiled)</option>
                  {#each collectionOptions as opt (opt.collection.id)}
                    <option value={opt.collection.id}>{opt.path}</option>
                  {/each}
                </select>
              </div>
            </div>

            <div>
              <label class="label" for="bookmark-detail-tags">Tags</label>
              <input
                id="bookmark-detail-tags"
                class="input !h-9 !py-1.5 !text-[12.5px]"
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

            <div class="grid gap-x-5 gap-y-2 rounded-lg border border-line bg-surface2/35 p-3 text-[11.5px] sm:grid-cols-2">
              {#if detail.author}
                <div><span class="text-muted">Author</span><div class="font-medium text-ink2">{detail.author}</div></div>
              {/if}
              {#if detailType}
                {@const DTypeIcon = detailType.icon}
                <div>
                  <span class="text-muted">Content type</span>
                  <div class="inline-flex items-center gap-1 font-medium text-ink2"><DTypeIcon size={12} /> {detailType.label}</div>
                </div>
              {/if}
              {#if detail.readingTimeMin || detail.wordCount}
                <div>
                  <span class="text-muted">Reading</span>
                  <div class="font-medium text-ink2">{[readingTimeLabel(detail.readingTimeMin), formatWordCount(detail.wordCount)].filter(Boolean).join(" · ")}</div>
                </div>
              {/if}
              <div><span class="text-muted">Added</span><div class="font-medium text-ink2">{formatDate(detail.createdAt)}</div></div>
              {#if detail.lastOpenedAt || detail.openedCount > 0}
                <div>
                  <span class="text-muted">Opened</span>
                  <div class="font-medium text-ink2">{detail.openedCount} {detail.openedCount === 1 ? "time" : "times"}{detail.lastOpenedAt ? ` · ${formatOpened(detail.lastOpenedAt)}` : ""}</div>
                </div>
              {/if}
              {#if detail.fetchedAt}
                <div><span class="text-muted">Details fetched</span><div class="font-medium text-ink2">{formatDate(detail.fetchedAt)}</div></div>
              {/if}
              {#if detail.linkCheckedAt}
                <div><span class="text-muted">Link checked</span><div class="font-medium text-ink2">{formatDate(detail.linkCheckedAt)}</div></div>
              {/if}
              {#if detail.linkFinalUrl && detail.linkFinalUrl !== detail.url}
                <div class="sm:col-span-2">
                  <span class="text-muted">Redirects to</span>
                  <button type="button" class="block max-w-full truncate text-left font-medium text-accent hover:underline" onclick={() => window.open(detail!.linkFinalUrl, "_blank", "noopener,noreferrer")}>
                    {detail.linkFinalUrl}
                  </button>
                </div>
              {/if}
            </div>

            <div>
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="label !mb-0">Saved page text</span>
                {#if detail.contentText}
                  <div class="flex items-center gap-1">
                    <button class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={() => void copyContentText()}><Copy size={12} /> Copy</button>
                    <button class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={() => (previewTextOpen = !previewTextOpen)}>
                      {#if previewTextOpen}<EyeOff size={12} /> Hide{:else}<Eye size={12} /> Read{/if}
                    </button>
                  </div>
                {/if}
              </div>
              {#if detail.contentText}
                {#if previewTextOpen}
                  <div class="mt-1.5 max-h-64 overflow-y-auto whitespace-pre-wrap rounded-lg border border-line bg-surface p-3 text-[12px] leading-relaxed text-ink2">{detail.contentText}</div>
                {/if}
              {:else}
                <p class="mt-1 text-[11.5px] leading-relaxed text-muted">No saved page text yet. Refresh details to extract readable text for offline reading and local search.</p>
              {/if}
            </div>

            <div>
              <div class="mb-1.5 flex items-center justify-between gap-2">
                <span class="label !mb-0">Personal notes</span>
                <span class="text-[10.5px] {notesSaveError ? 'text-bad' : 'text-muted'}">
                  {notesSaveError ? notesSaveError : savingNotes ? "Saving…" : notesDirty ? "Unsaved changes" : "Saved"}
                </span>
              </div>
              <div class="bookmark-notes-editor overflow-hidden rounded-lg border border-line bg-surface">
                <MarkdownEditor bind:body={notesDraft} onedit={onNotesEdit} />
              </div>
            </div>

            <div>
              <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                <span class="label !mb-0 inline-flex items-center gap-1.5">
                  <Highlighter size={12} /> Highlights
                  {#if (detail.highlights?.length ?? 0) > 0}
                    <span class="num rounded bg-surface2 px-1.5 text-[10px]">{detail.highlights?.length ?? 0}</span>
                  {/if}
                </span>
                <button
                  class="btn-secondary btn-sm"
                  onclick={() => {
                    if (!highlightFormOpen) {
                      hQuote = "";
                      hNote = "";
                      hColor = highlightColors[0].value;
                    }
                    highlightFormOpen = !highlightFormOpen;
                    editingHighlightId = null;
                  }}
                >
                  <Plus size={13} /> Add highlight
                </button>
              </div>

              {#if highlightFormOpen}
                <form class="space-y-2 rounded-lg border border-line bg-surface2/35 p-3" onsubmit={addHighlight}>
                  <textarea class="input min-h-[72px] resize-y !text-[12.5px]" bind:value={hQuote} placeholder="Quote or passage you want to remember…" aria-label="Highlight quote"></textarea>
                  <input class="input !h-9 !py-1.5 !text-[12px]" bind:value={hNote} placeholder="Your note or takeaway (optional)" aria-label="Highlight note" />
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex items-center gap-1.5" role="group" aria-label="Highlight color">
                      {#each highlightColors as c (c.value)}
                        <button
                          type="button"
                          class="h-6 w-6 rounded-full border transition {hColor === c.value ? 'border-ink ring-2 ring-ink/15' : 'border-line hover:scale-110'}"
                          style="background:{c.value}"
                          title={c.label}
                          aria-label={c.label}
                          aria-pressed={hColor === c.value}
                          onclick={() => (hColor = c.value)}
                        ></button>
                      {/each}
                    </div>
                    <div class="flex items-center gap-2">
                      <button type="button" class="btn-ghost !h-8 !px-2" onclick={() => (highlightFormOpen = false)}>Cancel</button>
                      <button type="submit" class="btn-accent btn-sm" disabled={highlightBusy || !hQuote.trim()}>{highlightBusy ? "Saving…" : "Save highlight"}</button>
                    </div>
                  </div>
                </form>
              {/if}

              {#if (detail.highlights?.length ?? 0) === 0 && !highlightFormOpen}
                <p class="text-[11.5px] leading-relaxed text-muted">Save quotes and passages with color-coded annotations.</p>
              {/if}

              {#if (detail.highlights?.length ?? 0) > 0}
                <div class="mt-2 space-y-2">
                  {#each detail.highlights ?? [] as h (h.id)}
                    {#if editingHighlightId === h.id}
                      <form class="space-y-2 rounded-lg border border-accent/40 bg-accentsoft/30 p-3" onsubmit={saveHighlightEdit}>
                        <textarea class="input min-h-[64px] resize-y !text-[12.5px]" bind:value={editQuote} aria-label="Edit highlight quote"></textarea>
                        <input class="input !h-9 !py-1.5 !text-[12px]" bind:value={editNote} placeholder="Annotation" aria-label="Edit highlight note" />
                        <div class="flex flex-wrap items-center justify-between gap-2">
                          <div class="flex items-center gap-1.5" role="group" aria-label="Highlight color">
                            {#each highlightColors as c (c.value)}
                              <button
                                type="button"
                                class="h-6 w-6 rounded-full border transition {editColor === c.value ? 'border-ink ring-2 ring-ink/15' : 'border-line hover:scale-110'}"
                                style="background:{c.value}"
                                title={c.label}
                                aria-label={c.label}
                                aria-pressed={editColor === c.value}
                                onclick={() => (editColor = c.value)}
                              ></button>
                            {/each}
                          </div>
                          <div class="flex items-center gap-2">
                            <button type="button" class="btn-ghost !h-8 !px-2" onclick={() => (editingHighlightId = null)}>Cancel</button>
                            <button type="submit" class="btn-accent btn-sm" disabled={highlightBusy || !editQuote.trim()}>{highlightBusy ? "Saving…" : "Save"}</button>
                          </div>
                        </div>
                      </form>
                    {:else}
                      <div class="group relative rounded-lg border border-line bg-surface p-3 pl-4" style="border-left-color:{h.color};border-left-width:4px">
                        <p class="whitespace-pre-wrap text-[12.5px] leading-relaxed text-ink">“{h.quote}”</p>
                        {#if h.note}<p class="mt-1.5 whitespace-pre-wrap text-[11.5px] leading-relaxed text-muted">{h.note}</p>{/if}
                        <div class="mt-1.5 flex items-center justify-between gap-2 text-[10px] text-muted">
                          <span>{formatDate(h.updatedAt || h.createdAt)}</span>
                          <div class="flex items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100">
                            <button class="btn-ghost !h-7 !w-7 !px-0" title="Edit highlight" aria-label="Edit highlight" onclick={() => startEditHighlight(h)}>
                              <Pencil size={12} />
                            </button>
                            <button class="btn-ghost !h-7 !w-7 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete highlight" aria-label="Delete highlight" onclick={() => void deleteHighlight(h)}>
                              <Trash2 size={12} />
                            </button>
                          </div>
                        </div>
                      </div>
                    {/if}
                  {/each}
                </div>
              {/if}
            </div>
          </div>
        </div>
      </section>
    {:else}
      <section class="card flex min-h-0 items-center justify-center {mobile ? 'h-[calc(100dvh-260px)] min-h-[320px]' : ''}">
        <EmptyState
          icon={BookmarkIcon}
          title="No bookmark open"
          hint="Save a link, import browser bookmarks, or pick one from the list to see details, highlights and saved page text."
          tone={toneTiles.rose}
        >
          {#snippet action()}
            <div class="flex flex-wrap items-center justify-center gap-2">
              <button class="btn-accent" onclick={openAddBookmark}><BookmarkPlus size={15} /> Add bookmark</button>
              <button class="btn-secondary" onclick={() => openNewCollection(0)}>
                <FolderPlus size={15} /> New collection
              </button>
            </div>
          {/snippet}
        </EmptyState>
      </section>
    {/if}
  {/if}
</div>

{#if showBookmarkModal}
  <BookmarkModal
    bookmark={editingBookmark}
    {collections}
    defaultCollectionId={collectionFilter ?? 0}
    onclose={() => {
      showBookmarkModal = false;
      editingBookmark = null;
    }}
    onsaved={(b, fetchMeta) => void onBookmarkSaved(b, fetchMeta)}
  />
{/if}
{#if showCollectionModal}
  <BookmarkCollectionModal
    collection={editingCollection}
    {collections}
    defaultParentId={collectionParentDefault}
    onclose={() => {
      showCollectionModal = false;
      editingCollection = null;
      collectionParentDefault = 0;
    }}
    onsaved={(c) => void onCollectionSaved(c)}
  />
{/if}
{#if deletingCollection}
  {@const deleteSubtreeSize = collectionSubtreeSize(deletingCollection.id)}
  <ConfirmDialog
    title="Delete collection"
    message={deleteSubtreeSize > 1
      ? `Delete collection "${deletingCollection.name}" and its ${deleteSubtreeSize - 1} nested ${deleteSubtreeSize - 1 === 1 ? "subcollection" : "subcollections"}? Bookmarks inside stay saved and become unfiled.`
      : `Delete collection "${deletingCollection.name}"? Bookmarks inside stay saved and become unfiled.`}
    confirmLabel={deleteSubtreeSize > 1 ? `Delete collection + ${deleteSubtreeSize - 1} subcollections` : "Delete collection"}
    busy={deleteBusy}
    onclose={() => (deletingCollection = null)}
    onconfirm={confirmDeleteCollection}
  />
{/if}
{#if deletingBookmark}
  <ConfirmDialog
    title="Delete bookmark"
    message={`Delete "${bookmarkTitle(deletingBookmark)}" and its highlights? Saved page text is removed too. This cannot be undone.`}
    confirmLabel="Delete bookmark"
    busy={deleteBusy}
    onclose={() => (deletingBookmark = null)}
    onconfirm={confirmDeleteBookmark}
  />
{/if}
{#if bulkDeleteOpen}
  <ConfirmDialog
    title="Delete bookmarks"
    message={`Delete ${selectedIds.length} selected ${selectedIds.length === 1 ? "bookmark" : "bookmarks"} and their highlights? This cannot be undone.`}
    confirmLabel="Delete selected"
    busy={bulkBusy}
    onclose={() => (bulkDeleteOpen = false)}
    onconfirm={confirmBulkDelete}
  />
{/if}
