<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import Modal from "../components/Modal.svelte";
  import NotebookModal from "../components/NotebookModal.svelte";
  import MarkdownEditor from "../components/MarkdownEditor.svelte";
  import BrainstormBoard from "../components/BrainstormBoard.svelte";
  import NoteLinkModal from "../components/NoteLinkModal.svelte";
  import NoteGraphModal from "../components/NoteGraphModal.svelte";
  import NoteTemplatesModal from "../components/NoteTemplatesModal.svelte";
  import ObsidianVaultsModal from "../components/ObsidianVaultsModal.svelte";
  import VoiceRecorder from "../components/VoiceRecorder.svelte";
  import AudioMemoPlayer from "../components/AudioMemoPlayer.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type {
    Attachment,
    Backlink,
    BrainstormCard,
    Note,
    NoteDetail,
    NoteInput,
    NoteLink,
    Notebook,
  } from "../../../bindings/persona/internal/modules/notes/models";
  import { onChanged } from "../api/events";
  import { app } from "../stores/app.svelte";
  import { toasts } from "../toast.svelte";
  import { errorMessage, formatDate } from "../format";
  import { toneTiles } from "../nav";
  import { isMobileViewport } from "../viewport.svelte";
  import { registerBackHandler } from "../back.svelte";
  import { isAudioAttachment, type AudioPayload } from "../voice";
  import {
    displayTitle,
    emptyNoteFilter,
    emptyNoteInput,
    formatBytes,
    linkModuleLabel,
    parseTags,
    readFileText,
    savedTimeLabel,
  } from "../notes";
  import {
    NotebookPen,
    Notebook as NotebookIcon,
    Pin,
    Clock,
    Lightbulb,
    Search,
    X,
    Plus,
    ChevronDown,
    Download,
    FileUp,
    FolderOpen,
    FileDown,
    Pencil,
    Trash2,
    Link2,
    Paperclip,
    History,
    RefreshCw,
    LoaderCircle,
    StickyNote,
    ArrowLeft,
    Network,
  } from "lucide-svelte";

  type View = "all" | "pinned" | "recent" | "brainstorm";
  type SaveState = "saved" | "dirty" | "saving" | "error";
  type MobilePane = "library" | "list" | "editor";

  const mobile = $derived(isMobileViewport());
  let mobilePane = $state<MobilePane>("list");

  let notebooks = $state<Notebook[]>([]);
  let list = $state<Note[]>([]);
  let allNotes = $state<Note[]>([]);
  let loading = $state(true);
  let error = $state("");
  let selectedId = $state<number | null>(null);
  let graphOpen = $state(false);
  let templatesOpen = $state(false);
  let obsidianOpen = $state(false);
  let detail = $state<NoteDetail | null>(null);
  let detailLoading = $state(false);
  let detailError = $state("");
  let detailReq = 0;

  let view = $state<View>("all");
  let notebookFilter = $state<number | null>(null);
  let tagFilter = $state<string | null>(null);
  let searchInput = $state("");
  let search = $state("");

  let openMenu = $state<"new" | "data" | null>(null);
  let detailsOpen = $state(false);

  // Editor state for the open note.
  let title = $state("");
  let body = $state("");
  let tagsInput = $state("");
  let noteNotebookId = $state(0);
  let notePinned = $state(false);
  let noteColor = $state("");
  let saveState = $state<SaveState>("saved");
  let savedAt = $state("");
  let saveError = $state("");
  let lastSaved = { title: "", body: "", tags: "" };
  let saveTimer: ReturnType<typeof setTimeout> | null = null;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;
  let refreshTimer: ReturnType<typeof setTimeout> | null = null;
  let savePromise: Promise<void> | null = null;
  let saving = false;
  let initialised = false;
  let listReq = 0;

  let attaching = $state(false);
  let importing = $state(false);
  let exportingAll = $state(false);
  let titleEl = $state<HTMLInputElement>();
  let fileInputEl = $state<HTMLInputElement>();
  let folderInputEl = $state<HTMLInputElement>();

  let showNotebookModal = $state(false);
  let editingNotebook = $state<Notebook | null>(null);
  let deletingNotebook = $state<Notebook | null>(null);
  let deletingNote = $state<Note | null>(null);
  let deletingAttachment = $state<Attachment | null>(null);
  let deleteBusy = $state(false);

  let linkModalFor = $state<number | null>(null);
  let preview = $state<{ id: number; fileName: string; mime: string; dataUrl: string } | null>(null);
  let previewLoadingId = $state<number | null>(null);

  const attachments = $derived(detail?.attachments ?? []);
  const links = $derived(detail?.links ?? []);
  const backlinks = $derived(detail?.backlinks ?? []);
  const entityLinks = $derived(links.filter((l) => l.kind === "entity"));
  const wikiLinks = $derived(links.filter((l) => l.kind === "wiki"));

  const pinnedCount = $derived(allNotes.filter((n) => n.pinned).length);
  const brainstormCount = $derived(allNotes.filter((n) => n.type === "brainstorm").length);

  const tagCounts = $derived.by(() => {
    const map = new Map<string, { name: string; count: number }>();
    for (const n of allNotes) {
      for (const tag of n.tags ?? []) {
        const key = tag.toLowerCase();
        const cur = map.get(key);
        if (cur) cur.count++;
        else map.set(key, { name: tag, count: 1 });
      }
    }
    return Array.from(map.values()).sort((a, b) => a.name.localeCompare(b.name));
  });

  const boardMode = $derived(
    detail?.note.type === "brainstorm" ||
      (!detail && selectedId != null && list.find((n) => n.id === selectedId)?.type === "brainstorm"),
  );

  const activeFilter = $derived.by(() => {
    if (search.trim()) return `Search: ${search.trim()}`;
    if (notebookFilter != null) return notebooks.find((n) => n.id === notebookFilter)?.name ?? "Notebook";
    if (tagFilter) return `#${tagFilter}`;
    return "";
  });

  const liveWordCount = $derived(body.trim() ? body.trim().split(/\s+/).length : 0);

  const saveLabel = $derived(
    saveState === "saving"
      ? "Saving…"
      : saveState === "dirty"
        ? "Unsaved changes"
        : saveState === "error"
          ? "Save failed — edit to retry"
          : savedAt
            ? `Saved · ${savedTimeLabel(savedAt)}`
            : "Saved",
  );

  onMount(() => {
    void loadLists();
    const off = onChanged((e) => {
      if (e.module === "notes") scheduleExternalRefresh();
    });
    return off;
  });

  onDestroy(() => {
    clearSaveTimer();
    if (searchTimer) clearTimeout(searchTimer);
    if (refreshTimer) clearTimeout(refreshTimer);
    if (detail && hasUnsaved()) void saveEditor();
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

  // --- Lists & filters ---

  function buildFilter(): ReturnType<typeof emptyNoteFilter> {
    return emptyNoteFilter({
      view,
      notebookId: notebookFilter ?? 0,
      tag: tagFilter ?? "",
      search: search.trim(),
    });
  }

  async function loadLists(silent = false) {
    if (!silent) loading = true;
    error = "";
    const req = ++listReq;
    try {
      const [nbs, notesList, all] = await Promise.all([
        NotesService.ListNotebooks(),
        NotesService.ListNotes(buildFilter()),
        NotesService.ListNotes(emptyNoteFilter({ view: "all" })),
      ]);
      if (req !== listReq) return;
      notebooks = nbs ?? [];
      list = notesList ?? [];
      allNotes = all ?? [];
      if (!initialised) {
        initialised = true;
        if (selectedId == null && list.length > 0) {
          void selectNote(list[0].id);
        }
      }
    } catch (e) {
      if (req === listReq) error = errorMessage(e);
    } finally {
      if (req === listReq) loading = false;
    }
  }

  // A brainstorm board takes over the note-list column. Clicking the library
  // sidebar must still leave the board and reveal the matching note list.
  async function leaveBoardView() {
    if (!boardMode) return;
    const id = selectedId;
    await flushAutosave();
    if (selectedId !== id || !boardMode) return;
    clearSaveTimer();
    detailReq++;
    detailLoading = false;
    detailError = "";
    detail = null;
    selectedId = null;
  }

  function setSmartView(next: View) {
    view = next;
    notebookFilter = null;
    tagFilter = null;
    search = "";
    searchInput = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    openMenu = null;
    if (mobile) mobilePane = "list";
    void leaveBoardView();
    void loadLists(true);
  }

  function setNotebookFilter(id: number) {
    view = "all";
    notebookFilter = id;
    tagFilter = null;
    search = "";
    searchInput = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    if (mobile) mobilePane = "list";
    void leaveBoardView();
    void loadLists(true);
  }

  function setTagFilter(tag: string) {
    view = "all";
    notebookFilter = null;
    tagFilter = tag;
    search = "";
    searchInput = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    if (mobile) mobilePane = "list";
    void leaveBoardView();
    void loadLists(true);
  }

  function clearFilter() {
    view = "all";
    notebookFilter = null;
    tagFilter = null;
    search = "";
    searchInput = "";
    if (searchTimer) {
      clearTimeout(searchTimer);
      searchTimer = null;
    }
    void leaveBoardView();
    void loadLists(true);
  }

  function onSearchInput(e: Event) {
    searchInput = (e.currentTarget as HTMLInputElement).value;
    if (searchTimer) clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      searchTimer = null;
      search = searchInput.trim();
      void loadLists(true);
    }, 200);
  }

  function scheduleExternalRefresh() {
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      refreshTimer = null;
      void refreshFromExternal();
    }, 160);
  }

  // --- Note loading & editing ---

  function clearSaveTimer() {
    if (saveTimer) {
      clearTimeout(saveTimer);
      saveTimer = null;
    }
  }

  function hasUnsaved(): boolean {
    return title !== lastSaved.title || body !== lastSaved.body || tagsInput !== lastSaved.tags;
  }

  function hydrateEditor(d: NoteDetail) {
    clearSaveTimer();
    detail = d;
    selectedId = d.note.id;
    title = d.note.title;
    body = d.note.bodyMd;
    tagsInput = (d.note.tags ?? []).join(", ");
    noteNotebookId = d.note.notebookId;
    notePinned = d.note.pinned;
    noteColor = d.note.color;
    lastSaved = { title: d.note.title, body: d.note.bodyMd, tags: (d.note.tags ?? []).join(", ") };
    saveState = "saved";
    savedAt = d.note.updatedAt;
    saveError = "";
    detailError = "";
    detailsOpen = false;
  }

  async function loadDetail(id: number) {
    const req = ++detailReq;
    detailLoading = true;
    detailError = "";
    clearSaveTimer();
    try {
      const d = await NotesService.GetNote(id);
      if (req !== detailReq) return;
      hydrateEditor(d);
    } catch (e) {
      if (req !== detailReq) return;
      detailError = errorMessage(e);
    } finally {
      if (req === detailReq) detailLoading = false;
    }
  }

  async function selectNote(id: number) {
    if (selectedId === id && detail && detail.note.id === id) return;
    await flushAutosave();
    detail = null;
    selectedId = id;
    await loadDetail(id);
  }

  function chooseNote(id: number) {
    if (mobile) mobilePane = "editor";
    void selectNote(id);
  }

  async function backToMobileList() {
    await flushAutosave();
    if (boardMode) await leaveBoardView();
    mobilePane = "list";
  }

  async function refreshDetailMeta(id = selectedId) {
    if (!id) return;
    try {
      const fresh = await NotesService.GetNote(id);
      if (selectedId !== id) return;
      detail = fresh;
    } catch {
      // handled by external refresh / explicit operations
    }
  }

  async function refreshFromExternal() {
    await loadLists(true);
    if (selectedId == null) return;
    if (!detail || detail.note.id !== selectedId) return;
    const id = selectedId;
    if (saving || savePromise || saveTimer || hasUnsaved()) return;
    try {
      const fresh = await NotesService.GetNote(id);
      if (selectedId !== id) return;
      if (saving || savePromise || saveTimer || hasUnsaved()) return;
      const sameEditor =
        fresh.note.title === lastSaved.title &&
        fresh.note.bodyMd === lastSaved.body &&
        (fresh.note.tags ?? []).join(", ") === tagsInput &&
        fresh.note.notebookId === noteNotebookId &&
        fresh.note.pinned === notePinned &&
        fresh.note.color === noteColor;
      if (sameEditor) {
        detail = fresh;
      } else {
        hydrateEditor(fresh);
      }
    } catch {
      if (selectedId === id) {
        detail = null;
        selectedId = null;
        if (list.length > 0) void selectNote(list[0].id);
      }
    }
  }

  function patchListNote(saved: Note) {
    list = list.map((n) => (n.id === saved.id ? saved : n));
    allNotes = allNotes.map((n) => (n.id === saved.id ? saved : n));
  }

  function onTitleInput(e: Event) {
    title = (e.currentTarget as HTMLInputElement).value;
    scheduleSave(800);
  }

  function onBodyInput() {
    scheduleSave(800);
  }

  function onTagsInput(e: Event) {
    tagsInput = (e.currentTarget as HTMLInputElement).value;
    scheduleSave(900);
  }

  function scheduleSave(delay: number) {
    if (!detail) return;
    saveState = "dirty";
    clearSaveTimer();
    saveTimer = setTimeout(() => {
      saveTimer = null;
      void saveEditor();
    }, delay);
  }

  async function saveEditor(force = false): Promise<void> {
    if (savePromise) await savePromise;
    if (!detail) return;
    const id = detail.note.id;
    const sendTitle = title;
    const sendBody = body;
    const sendTags = tagsInput;
    if (!force && sendTitle === lastSaved.title && sendBody === lastSaved.body && sendTags === lastSaved.tags) {
      if (saveState === "dirty") saveState = "saved";
      return;
    }
    saving = true;
    saveState = "saving";
    saveError = "";
    const input: NoteInput = {
      id,
      title: sendTitle,
      bodyMd: sendBody,
      notebookId: noteNotebookId,
      pinned: notePinned,
      color: noteColor,
      type: detail.note.type,
      tags: parseTags(sendTags),
    };
    let succeeded = false;
    savePromise = (async () => {
      try {
        const saved = await NotesService.UpdateNote(input);
        lastSaved = { title: sendTitle, body: sendBody, tags: sendTags };
        succeeded = true;
        if (selectedId === id && detail && detail.note.id === id) {
          detail = { ...detail, note: saved };
          patchListNote(saved);
          saveState = "saved";
          savedAt = saved.updatedAt;
          saveError = "";
        }
        void refreshDetailMeta(id);
      } catch (e) {
        if (selectedId === id) {
          saveState = "error";
          saveError = errorMessage(e);
        }
        toasts.error(errorMessage(e));
      } finally {
        saving = false;
      }
    })();
    await savePromise;
    savePromise = null;
    if (succeeded && selectedId === id && detail?.note.id === id && hasUnsaved()) {
      scheduleSave(800);
    }
  }

  async function flushAutosave() {
    clearSaveTimer();
    if (savePromise) await savePromise;
    if (detail && hasUnsaved()) await saveEditor();
  }

  async function commitMeta() {
    clearSaveTimer();
    saveState = "dirty";
    await saveEditor(true);
    await loadLists(true);
  }

  function togglePin() {
    notePinned = !notePinned;
    void commitMeta();
  }

  function onNotebookChange(e: Event) {
    noteNotebookId = Number((e.currentTarget as HTMLSelectElement).value) || 0;
    void commitMeta();
  }

  function onColorChange(e: Event) {
    noteColor = (e.currentTarget as HTMLInputElement).value;
    void commitMeta();
  }

  async function commitTags() {
    if (hasUnsaved()) {
      await saveEditor();
      await loadLists(true);
    }
  }

  function onTagsKeydown(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      (e.currentTarget as HTMLInputElement).blur();
    }
  }

  async function openNoteByTitle(wikiTitle: string) {
    try {
      const found = await NotesService.GetNoteByTitle(wikiTitle);
      await openNoteById(found.id);
    } catch {
      toasts.info(`No note titled "${wikiTitle}" yet. Create a note with that title to link it.`);
    }
  }

  async function openNoteById(id: number) {
    if (!list.some((n) => n.id === id)) {
      view = "all";
      notebookFilter = null;
      tagFilter = null;
      search = "";
      searchInput = "";
      void loadLists(true);
    }
    if (mobile) mobilePane = "editor";
    await selectNote(id);
  }

  // --- Create / delete ---

  async function createNote(type: "note" | "brainstorm") {
    openMenu = null;
    try {
      await flushAutosave();
      const notebookId = notebookFilter ?? 0;
      view = type === "brainstorm" ? "brainstorm" : "all";
      tagFilter = null;
      search = "";
      searchInput = "";
      const created = await NotesService.CreateNote(
        emptyNoteInput({
          title: type === "brainstorm" ? "New brainstorm" : "",
          type,
          notebookId,
        }),
      );
      await loadLists(true);
      if (mobile) mobilePane = "editor";
      await selectNote(created.id);
      if (type === "note") {
        await tick();
        titleEl?.focus();
      }
      toasts.success(type === "brainstorm" ? "Brainstorm board created" : "Note created");
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  // --- Templates / Obsidian ---

  async function onTemplateCreated(note: Note) {
    templatesOpen = false;
    await flushAutosave();
    view = "all";
    tagFilter = null;
    search = "";
    searchInput = "";
    await loadLists(true);
    if (mobile) mobilePane = "editor";
    await selectNote(note.id);
  }

  async function onObsidianChanged() {
    await loadLists(true);
    if (selectedId != null) void refreshDetailMeta(selectedId);
  }

  async function confirmDeleteNote() {
    if (!deletingNote || deleteBusy) return;
    deleteBusy = true;
    const id = deletingNote.id;
    const name = displayTitle(deletingNote);
    clearSaveTimer();
    const deletingCurrent = selectedId === id;
    try {
      await NotesService.DeleteNote(id);
      deletingNote = null;
      if (deletingCurrent) {
        detail = null;
        selectedId = null;
        detailReq++;
        if (mobile) mobilePane = "list";
      }
      await loadLists(true);
      if (deletingCurrent && list.length > 0) void selectNote(list[0].id);
      toasts.success(`"${name}" deleted`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function confirmDeleteNotebook() {
    if (!deletingNotebook || deleteBusy) return;
    deleteBusy = true;
    const nb = deletingNotebook;
    try {
      await NotesService.DeleteNotebook(nb.id);
      deletingNotebook = null;
      if (notebookFilter === nb.id) notebookFilter = null;
      if (noteNotebookId === nb.id) noteNotebookId = 0;
      await loadLists(true);
      if (selectedId != null) void refreshDetailMeta(selectedId);
      toasts.success(`Notebook "${nb.name}" deleted`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  // --- Attachments / links / export ---

  async function addAttachment(fileName: string, mime: string, base64: string) {
    if (!detail) return;
    attaching = true;
    try {
      await NotesService.AddAttachment(detail.note.id, fileName, mime, base64);
      toasts.success(`Attached ${fileName}`);
      await refreshDetailMeta(detail.note.id);
      void loadLists(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      attaching = false;
    }
  }

  async function addAudioMemo(payload: AudioPayload) {
    await addAttachment(payload.fileName, payload.mime, payload.base64);
  }

  function loadNoteAttachment(id: number) {
    return NotesService.GetAttachmentData(id);
  }

  async function openAttachment(att: Attachment) {
    if (previewLoadingId != null) return;
    previewLoadingId = att.id;
    try {
      const data = await NotesService.GetAttachmentData(att.id);
      const mime = data.mime || att.mime || "application/octet-stream";
      preview = {
        id: att.id,
        fileName: data.fileName || att.fileName,
        mime,
        dataUrl: `data:${mime};base64,${data.base64}`,
      };
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      previewLoadingId = null;
    }
  }

  async function confirmDeleteAttachment() {
    if (!deletingAttachment || deleteBusy) return;
    deleteBusy = true;
    const att = deletingAttachment;
    try {
      await NotesService.DeleteAttachment(att.id);
      deletingAttachment = null;
      if (preview?.id === att.id) preview = null;
      if (selectedId != null) await refreshDetailMeta(selectedId);
      void loadLists(true);
      toasts.success(`Removed ${att.fileName}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function removeEntityLink(link: NoteLink) {
    try {
      await NotesService.DeleteNoteLink(link.id);
      if (selectedId != null) await refreshDetailMeta(selectedId);
      void loadLists(true);
      toasts.success("Link removed");
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function exportNote() {
    if (!detail) return;
    clearSaveTimer();
    try {
      if (hasUnsaved()) await saveEditor();
      const res = await NotesService.ExportNoteMarkdown(detail.note.id);
      toasts.success(`Saved ${res.fileName} to ${res.path}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function exportAll() {
    openMenu = null;
    if (exportingAll) return;
    exportingAll = true;
    try {
      await flushAutosave();
      const res = await NotesService.ExportAllMarkdown();
      toasts.success(`Exported ${res.count} ${res.count === 1 ? "note" : "notes"} to ${res.path}`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      exportingAll = false;
    }
  }

  function directoryInput(node: HTMLInputElement) {
    node.setAttribute("webkitdirectory", "");
    node.setAttribute("directory", "");
    node.multiple = true;
  }

  function triggerImport(kind: "files" | "folder") {
    openMenu = null;
    if (importing) return;
    if (kind === "files") fileInputEl?.click();
    else folderInputEl?.click();
  }

  async function handleImportChange(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const picked = Array.from(input.files ?? []);
    input.value = "";
    const mdFiles = picked.filter((f) => /\.(md|markdown)$/i.test(f.name));
    if (mdFiles.length === 0) {
      toasts.info("No Markdown (.md) files found.");
      return;
    }
    importing = true;
    try {
      await flushAutosave();
      const files = await Promise.all(
        mdFiles.map(async (f) => ({ fileName: f.name, content: await readFileText(f) })),
      );
      const res = await NotesService.ImportMarkdown(files, notebookFilter ?? 0);
      toasts.success(`Imported ${res.imported} ${res.imported === 1 ? "note" : "notes"}`);
      view = "all";
      tagFilter = null;
      search = "";
      searchInput = "";
      await loadLists(true);
      const first = res.notes?.[0];
      if (first) {
        if (mobile) mobilePane = "editor";
        await selectNote(first.id);
      }
    } catch (err) {
      toasts.error(errorMessage(err));
      await loadLists(true);
    } finally {
      importing = false;
    }
  }

  function toggleMenu(which: "new" | "data") {
    openMenu = openMenu === which ? null : which;
  }
</script>

<svelte:window onclick={() => (openMenu = null)} />

<PageHeader eyebrow="Work" title="Notes" subtitle="Notes, ideas and brainstorm boards." className="notes-page-header">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => (graphOpen = true)} title="Visualize notes and wiki links">
      <Network size={15} /> Graph
    </button>
    <button class="btn-secondary" onclick={() => (templatesOpen = true)} title="Create a note from a template">
      <NotebookPen size={15} /> Templates
    </button>
    <button class="btn-secondary" onclick={() => (obsidianOpen = true)} title="Import or sync an Obsidian vault">
      <FolderOpen size={15} /> Obsidian
    </button>
    <div class="relative">
      <button class="btn-secondary" aria-haspopup="menu" aria-expanded={openMenu === "data"} onclick={(e) => { e.stopPropagation(); toggleMenu("data"); }} disabled={exportingAll || importing}>
        {#if importing || exportingAll}<LoaderCircle size={15} class="animate-spin" />{:else}<Download size={15} />{/if}
        Import / Export <ChevronDown size={13} />
      </button>
      {#if openMenu === "data"}
        <div class="absolute right-0 top-full z-30 mt-1 w-60 rounded-[10px] border border-line bg-surface p-1 shadow-pop" role="menu" tabindex="-1">
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => triggerImport("files")}>
            <FileUp size={14} class="text-muted" /> Import .md files
          </button>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => triggerImport("folder")}>
            <FolderOpen size={14} class="text-muted" /> Import folder
          </button>
          <div class="my-1 h-px bg-line"></div>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => void exportAll()}>
            <FileDown size={14} class="text-muted" /> Export all as .md zip
          </button>
        </div>
      {/if}
    </div>
    <button class="btn-secondary" onclick={() => { openMenu = null; showNotebookModal = true; }}>
      <NotebookIcon size={15} /> New notebook
    </button>
    <div class="relative inline-flex">
      <button class="btn-accent !rounded-r-none" onclick={() => void createNote("note")}>
        <Plus size={15} /> New note
      </button>
      <button
        class="btn-accent !w-9 !rounded-l-none !border-l-accent/25 !px-0"
        aria-label="New note options"
        aria-haspopup="menu"
        aria-expanded={openMenu === "new"}
        onclick={(e) => { e.stopPropagation(); toggleMenu("new"); }}
      >
        <ChevronDown size={14} />
      </button>
      {#if openMenu === "new"}
        <div class="absolute right-0 top-full z-30 mt-1 w-52 rounded-[10px] border border-line bg-surface p-1 shadow-pop" role="menu" tabindex="-1">
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => void createNote("note")}>
            <NotebookPen size={14} class="text-rose" /> New note
          </button>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => void createNote("brainstorm")}>
            <Lightbulb size={14} class="text-rose" /> New brainstorm board
          </button>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => { openMenu = null; templatesOpen = true; }}>
            <NotebookPen size={14} class="text-rose" /> From template…
          </button>
          <div class="my-1 h-px bg-line"></div>
          <button class="flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12.5px] text-ink transition hover:bg-surface2" role="menuitem" onclick={() => { openMenu = null; showNotebookModal = true; }}>
            <NotebookIcon size={14} class="text-muted" /> New notebook
          </button>
        </div>
      {/if}
    </div>
  {/snippet}
</PageHeader>

<input bind:this={fileInputEl} type="file" accept=".md,.markdown,text/markdown" multiple class="hidden" onchange={handleImportChange} />
<input bind:this={folderInputEl} type="file" accept=".md,.markdown,text/markdown" class="hidden" use:directoryInput onchange={handleImportChange} />

<div
  class={mobile
    ? "flex min-h-0 flex-col gap-3"
    : `grid h-[calc(100vh-200px)] min-h-[560px] gap-4 ${boardMode ? "grid-cols-[200px_minmax(0,1fr)]" : "grid-cols-[200px_250px_minmax(0,1fr)]"}`}
>
  <!-- Left: library -->
  {#if !mobile || mobilePane === "library"}
  <aside class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'mobile-pane-h' : ''}">
    <div class="flex items-center justify-between border-b border-line px-3 py-2.5">
      <div class="flex items-center gap-1.5">
        {#if mobile}
          <button class="btn-ghost !h-8 !w-8 !px-0" title="Back to notes" aria-label="Back to notes" onclick={() => (mobilePane = "list")}>
            <ArrowLeft size={15} />
          </button>
        {/if}
        <span class="eyebrow !text-[10px]">Library</span>
      </div>
      <button class="btn-ghost !h-8 !w-8 !px-0" title="New notebook" aria-label="New notebook" onclick={() => (showNotebookModal = true)}>
        <Plus size={14} />
      </button>
    </div>
    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-2.5">
      <div class="space-y-0.5">
        <button
          class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium transition {view === 'all' && notebookFilter == null && tagFilter == null ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}"
          onclick={() => setSmartView("all")}
        >
          <NotebookPen size={14} /> <span class="flex-1">All notes</span>
          <span class="num text-[10px] text-muted">{allNotes.length}</span>
        </button>
        <button
          class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium transition {view === 'pinned' && notebookFilter == null && tagFilter == null ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}"
          onclick={() => setSmartView("pinned")}
        >
          <Pin size={14} /> <span class="flex-1">Pinned</span>
          <span class="num text-[10px] text-muted">{pinnedCount}</span>
        </button>
        <button
          class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium transition {view === 'recent' && notebookFilter == null && tagFilter == null ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}"
          onclick={() => setSmartView("recent")}
        >
          <Clock size={14} /> <span class="flex-1">Recent</span>
        </button>
        <button
          class="flex min-h-8 w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] font-medium transition {view === 'brainstorm' && notebookFilter == null && tagFilter == null ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}"
          onclick={() => setSmartView("brainstorm")}
        >
          <Lightbulb size={14} /> <span class="flex-1">Brainstorm</span>
          <span class="num text-[10px] text-muted">{brainstormCount}</span>
        </button>
      </div>

      <div>
        <div class="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Notebooks</div>
        {#if notebooks.length === 0}
          <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">No notebooks yet.</p>
        {:else}
          <div class="space-y-0.5">
            {#each notebooks as nb (nb.id)}
              <div class="group relative flex items-center rounded-lg {notebookFilter === nb.id ? 'bg-rosesoft text-rose' : 'text-ink2 hover:bg-surface2'}">
                <button
                  class="flex min-h-8 w-full items-center gap-2 px-2 py-1.5 pr-[76px] text-left text-[12.5px] font-medium min-[900px]:pr-12"
                  onclick={() => setNotebookFilter(nb.id)}
                >
                  <span class="h-2.5 w-2.5 shrink-0 rounded-full" style="background:{nb.color}"></span>
                  <span class="min-w-0 flex-1 truncate">{nb.name}</span>
                  <span class="num text-[10px] text-muted transition min-[900px]:group-hover:opacity-0">{nb.noteCount}</span>
                </button>
                <div class="absolute right-1 flex items-center gap-0.5 opacity-100 transition group-focus-within:opacity-100 min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100">
                  <button class="flex h-8 w-8 items-center justify-center rounded text-muted transition hover:bg-surface hover:text-ink" title="Edit notebook" aria-label={`Edit notebook ${nb.name}`} onclick={(e) => { e.stopPropagation(); editingNotebook = nb; }}>
                    <Pencil size={13} />
                  </button>
                  <button class="flex h-8 w-8 items-center justify-center rounded text-muted transition hover:bg-surface hover:text-bad" title="Delete notebook" aria-label={`Delete notebook ${nb.name}`} onclick={(e) => { e.stopPropagation(); deletingNotebook = nb; }}>
                    <Trash2 size={13} />
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div>
        <div class="px-2 pb-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Tags</div>
        {#if tagCounts.length === 0}
          <p class="px-2 py-1 text-[11px] leading-relaxed text-muted">Tags you add to notes appear here.</p>
        {:else}
          <div class="space-y-0.5">
            {#each tagCounts as t (t.name)}
              <button
                class="flex min-h-8 w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-left text-[12px] transition {tagFilter === t.name ? 'bg-rosesoft font-medium text-rose' : 'text-ink2 hover:bg-surface2'}"
                onclick={() => setTagFilter(t.name)}
              >
                <span class="text-muted">#</span>
                <span class="min-w-0 flex-1 truncate">{t.name}</span>
                <span class="num text-[10px] text-muted">{t.count}</span>
              </button>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </aside>
  {/if}

  {#if !boardMode && (!mobile || mobilePane === "list")}
    <!-- Middle: note list -->
    <div class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'mobile-pane-h' : ''}">
      <div class="border-b border-line p-2.5">
        <div class="flex items-center gap-2">
          {#if mobile}
            <button class="btn-secondary !h-8 shrink-0 !px-2.5 !text-[11.5px]" onclick={() => (mobilePane = "library")}>
              <NotebookIcon size={13} /> Library
            </button>
          {/if}
          <div class="relative min-w-0 flex-1">
            <Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
            <input
              class="input !h-9 !py-2 !pl-8 !pr-9 !text-[12.5px]"
              placeholder="Search notes…"
              aria-label="Search notes"
              value={searchInput}
              oninput={onSearchInput}
            />
            {#if searchInput}
              <button class="absolute right-0.5 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded text-muted hover:bg-surface2 hover:text-ink" aria-label="Clear search" onclick={clearFilter}>
                <X size={13} />
              </button>
            {/if}
          </div>
        </div>
        {#if activeFilter}
          <div class="mt-2 flex items-center justify-between gap-2 rounded-md bg-surface2 px-2 py-1 text-[11px] text-muted">
            <span class="truncate">{activeFilter}</span>
            <button class="shrink-0 font-medium text-rose hover:underline" onclick={clearFilter}>Clear</button>
          </div>
        {/if}
      </div>
      <div class="min-h-0 flex-1 overflow-y-auto p-1.5">
        {#if loading && list.length === 0}
          <div class="space-y-2 p-1">
            {#each Array(5) as _, i (i)}
              <div class="h-[64px] animate-pulse rounded-lg bg-surface2/50"></div>
            {/each}
          </div>
        {:else if error && list.length === 0}
          <div class="p-3 text-center">
            <p class="text-[12px] text-bad">{error}</p>
            <button class="btn-secondary btn-sm mt-2" onclick={() => loadLists()}>
              <RefreshCw size={13} /> Try again
            </button>
          </div>
        {:else if list.length === 0}
          <div class="px-3 py-8 text-center">
            <p class="text-[12.5px] font-medium text-ink">{search ? "No notes match" : "No notes here"}</p>
            <p class="mt-1 text-[11.5px] leading-relaxed text-muted">
              {search ? "Try another search or clear the filter." : "Create a note or import Markdown files to get started."}
            </p>
          </div>
        {:else}
          <div class="space-y-0.5">
            {#each list as n (n.id)}
              <button
                class="w-full rounded-lg border px-2.5 py-2 text-left transition {selectedId === n.id ? 'border-rose/30 bg-rosesoft' : 'border-transparent hover:bg-surface2'}"
                onclick={() => chooseNote(n.id)}
              >
                <div class="flex items-center gap-1.5">
                  {#if n.color}
                    <span class="h-2 w-2 shrink-0 rounded-full" style="background:{n.color}"></span>
                  {/if}
                  {#if n.type === "brainstorm"}
                    <Lightbulb size={13} class="shrink-0 text-rose" />
                  {/if}
                  <span class="min-w-0 flex-1 truncate text-[13px] font-semibold text-ink">{displayTitle(n)}</span>
                  {#if n.pinned}<Pin size={12} class="shrink-0 text-rose" />{/if}
                  {#if n.source === "obsidian"}<span class="chip-violet !px-1.5 !py-0 !text-[9px]">Obsidian</span>{/if}
                </div>
                {#if n.excerpt}
                  <p class="mt-0.5 line-clamp-2 text-[11.5px] leading-snug text-muted">{n.excerpt}</p>
                {/if}
                <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10px] text-muted">
                  <span>{formatDate(n.updatedAt)}</span>
                  {#if n.notebookName}
                    <span class="inline-flex items-center gap-1">
                      <span class="h-1.5 w-1.5 rounded-full" style="background:{n.notebookColor || '#b83a6b'}"></span>
                      <span class="truncate">{n.notebookName}</span>
                    </span>
                  {/if}
                  {#each (n.tags ?? []).slice(0, 2) as tag (tag)}
                    <span class="text-rose/80">#{tag}</span>
                  {/each}
                  {#if (n.tags ?? []).length > 2}
                    <span>+{(n.tags ?? []).length - 2}</span>
                  {/if}
                </div>
              </button>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}

  <!-- Right: editor or board -->
  {#if !mobile || mobilePane === "editor"}
  {#if detailLoading && !detail}
    <section class="card flex min-h-0 flex-col gap-3 p-5 {mobile ? 'mobile-pane-h' : ''}">
      <div class="h-8 w-2/3 animate-pulse rounded-lg bg-surface2/60"></div>
      <div class="h-4 w-1/3 animate-pulse rounded bg-surface2/50"></div>
      <div class="mt-2 min-h-0 flex-1 animate-pulse rounded-lg bg-surface2/40"></div>
    </section>
  {:else if detailError && !detail}
    <section class="card flex min-h-0 flex-col items-center justify-center gap-3 p-6 text-center {mobile ? 'mobile-pane-h' : ''}">
      <p class="text-[13px] text-bad">Could not load note: {detailError}</p>
      {#if selectedId != null}
        <button class="btn-secondary btn-sm" onclick={() => void selectNote(selectedId!)}>
          <RefreshCw size={13} /> Try again
        </button>
      {/if}
    </section>
  {:else if detail}
    <section class="card flex min-h-0 flex-col overflow-hidden {mobile ? 'mobile-pane-h' : ''}">
      <!-- Title header -->
      <div class="flex items-start gap-2 border-b border-line px-4 pb-3 pt-3 min-[900px]:gap-3 min-[900px]:px-5 min-[900px]:pt-4">
        {#if mobile}
          <button class="btn-ghost !h-8 !w-8 shrink-0 !px-0" title="Back to notes" aria-label="Back to notes" onclick={() => void backToMobileList()}>
            <ArrowLeft size={16} />
          </button>
        {/if}
        <div class="min-w-0 flex-1">
          <input
            bind:this={titleEl}
            class="min-h-8 w-full border-0 bg-transparent text-[22px] font-semibold leading-tight tracking-[-0.02em] text-ink outline-none placeholder:text-muted/50"
            value={title}
            oninput={onTitleInput}
            placeholder={detail.note.type === "brainstorm" ? "Brainstorm title" : "Note title"}
            aria-label="Note title"
          />
          <div class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted">
            <span class={saveState === "error" ? "text-bad" : ""} title={saveState === "error" ? saveError : ""}>{saveLabel}</span>
            {#if detail.note.type === "brainstorm"}
              <span>{detail.note.cardCount} {(detail.note.cardCount ?? 0) === 1 ? "idea" : "ideas"}</span>
            {:else}
              <span>{liveWordCount} {liveWordCount === 1 ? "word" : "words"}</span>
            {/if}
            {#if detail.note.backlinkCount > 0}
              <span>{detail.note.backlinkCount} {(detail.note.backlinkCount ?? 0) === 1 ? "backlink" : "backlinks"}</span>
            {/if}
            {#if detail.note.source === "obsidian"}
              <span class="chip-violet" title={detail.note.sourceRef || "Synced from Obsidian"}>Obsidian</span>
            {/if}
            {#if detail.note.notebookName}
              <span class="inline-flex items-center gap-1">
                <span class="h-1.5 w-1.5 rounded-full" style="background:{detail.note.notebookColor || '#b83a6b'}"></span>
                {detail.note.notebookName}
              </span>
            {/if}
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <button
            class="btn-ghost !h-9 !w-9 !px-0 {notePinned ? '!text-rose' : ''}"
            title={notePinned ? "Unpin note" : "Pin note"}
            aria-label={notePinned ? "Unpin note" : "Pin note"}
            aria-pressed={notePinned}
            onclick={togglePin}
          >
            <Pin size={16} class={notePinned ? "fill-current" : ""} />
          </button>
          <button class="btn-ghost !h-9 !w-9 !px-0" title="Export note as Markdown" aria-label="Export note as Markdown" onclick={() => void exportNote()}>
            <FileDown size={16} />
          </button>
          <button class="btn-ghost !h-9 !w-9 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete note" aria-label="Delete note" onclick={() => (deletingNote = detail?.note ?? null)}>
            <Trash2 size={16} />
          </button>
        </div>
      </div>

      {#if detail.note.type === "brainstorm"}
        <div class="flex min-h-0 flex-1 flex-col p-4">
          {#key detail.note.id}
            <BrainstormBoard
              noteId={detail.note.id}
              initialCards={detail.cards ?? []}
              onmutated={() => void loadLists(true)}
              onopennote={(id) => void openNoteById(id)}
              onopenskill={(id) => app.openSkill(id)}
            />
          {/key}
        </div>
      {:else}
        <MarkdownEditor
          bind:body
          onedit={onBodyInput}
          onattach={addAttachment}
          onlink={() => (linkModalFor = detail?.note.id ?? null)}
          onwikilink={(t) => void openNoteByTitle(t)}
          {attaching}
        />
      {/if}

      <!-- Footer meta -->
      <div class="notes-editor-footer shrink-0 border-t border-line bg-surface px-3 py-2 sm:px-4 sm:py-3">
        <div class="no-scrollbar flex flex-nowrap items-center gap-2 overflow-x-auto overscroll-x-contain sm:flex-wrap sm:overflow-x-visible">
          <select
            class="input !h-8 !w-[128px] shrink-0 !py-0 !pl-2.5 !pr-7 !text-[12px] sm:!w-[142px]"
            value={noteNotebookId}
            aria-label="Notebook"
            onchange={onNotebookChange}
          >
            <option value={0}>No notebook</option>
            {#each notebooks as nb (nb.id)}
              <option value={nb.id}>{nb.name}</option>
            {/each}
          </select>
          <input
            class="input !h-8 !w-[156px] min-w-[120px] flex-none !py-0 !text-[12px] sm:!w-auto sm:min-w-[150px] sm:flex-1"
            value={tagsInput}
            placeholder="tags, comma separated"
            aria-label="Tags"
            oninput={onTagsInput}
            onblur={() => void commitTags()}
            onkeydown={onTagsKeydown}
          />
          {#if detail.note.type === "note"}
            <label class="inline-flex min-h-8 shrink-0 cursor-pointer items-center gap-1 rounded-[6px] border border-line bg-surface px-1.5 text-[11px] text-muted" title="Note color">
              <input
                type="color"
                class="h-7 w-7 cursor-pointer border-0 bg-transparent p-0"
                value={noteColor || "#b83a6b"}
                aria-label="Note color"
                onchange={onColorChange}
              />
              <span class="hidden sm:inline">Color</span>
            </label>
          {/if}
          <button
            class="btn-ghost !h-8 shrink-0 whitespace-nowrap !px-2 {detailsOpen ? '!bg-surface2 !text-ink' : ''}"
            aria-expanded={detailsOpen}
            aria-label="Links and backlinks"
            title="Links and backlinks"
            onclick={() => (detailsOpen = !detailsOpen)}
          >
            <Link2 size={14} />
            Links
            {#if entityLinks.length + wikiLinks.length + backlinks.length > 0}
              <span class="num rounded bg-surface2 px-1 text-[10px]">{entityLinks.length + wikiLinks.length + backlinks.length}</span>
            {/if}
          </button>
          <button class="btn-ghost !h-8 shrink-0 whitespace-nowrap !px-2" title="Link to a project, task or note" onclick={() => (linkModalFor = detail?.note.id ?? null)}>
            <Plus size={13} /> Link
          </button>
        </div>

        {#if detail.note.type === "note"}
          <div class="mt-2 flex items-center gap-2 overflow-x-auto overscroll-x-contain no-scrollbar">
            <VoiceRecorder
              transcribe={false}
              compact
              prefix="note-memo"
              disabled={attaching}
              onAudio={addAudioMemo}
            />
            <span class="hidden shrink-0 text-[10.5px] text-muted sm:inline">Record or upload an audio memo</span>
          </div>
        {/if}

        {#if attachments.length > 0}
          <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
            {#each attachments as att (att.id)}
              {#if isAudioAttachment(att)}
                <AudioMemoPlayer
                  compact
                  id={att.id}
                  fileName={att.fileName}
                  mime={att.mime}
                  sizeBytes={att.sizeBytes}
                  pending={att.pending}
                  load={loadNoteAttachment}
                  onDelete={() => (deletingAttachment = att)}
                  deleting={deleteBusy}
                />
              {:else}
                <div class="inline-flex max-w-[240px] items-center overflow-hidden rounded-md border border-line bg-surface2/50">
                  <button
                    class="inline-flex min-h-8 min-w-0 items-center gap-1.5 px-2 py-1 text-[11px] text-ink2 transition hover:bg-surface2 hover:text-ink"
                    title={`${att.fileName} · ${formatBytes(att.sizeBytes)}${att.pending ? " · Ready to sync — click to download" : ""}`}
                    onclick={() => void openAttachment(att)}
                  >
                    {#if previewLoadingId === att.id}
                      <LoaderCircle size={12} class="shrink-0 animate-spin" />
                    {:else if att.pending}
                      <span class="shrink-0 rounded bg-tealsoft px-1 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-teal">sync</span>
                    {:else}
                      <Paperclip size={12} class="shrink-0 text-muted" />
                    {/if}
                    <span class="truncate">{att.fileName}</span>
                    <span class="shrink-0 text-[10px] text-muted">{formatBytes(att.sizeBytes)}</span>
                  </button>
                  <button
                    class="flex h-8 w-8 shrink-0 items-center justify-center border-l border-line text-muted transition hover:bg-badsoft hover:text-bad"
                    title="Remove attachment"
                    aria-label={`Remove attachment ${att.fileName}`}
                    onclick={() => (deletingAttachment = att)}
                  >
                    <X size={12} />
                  </button>
                </div>
              {/if}
            {/each}
          </div>
        {/if}

        {#if detailsOpen}
          <div class="mt-3 max-h-[200px] space-y-3 overflow-y-auto rounded-lg border border-line bg-surface2/40 p-3">
            <div>
              <div class="mb-1 flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">
                <Link2 size={12} /> Links
              </div>
              {#if entityLinks.length === 0 && wikiLinks.length === 0}
                <p class="text-[11.5px] leading-relaxed text-muted">
                  No links yet. Mention a note with <span class="font-mono text-[11px] text-rose">[[Title]]</span> or use Link to attach a project, task or note.
                </p>
              {:else}
                <div class="flex flex-wrap items-center gap-1.5">
                  {#each wikiLinks as l (l.id)}
                    {#if l.toNoteId > 0}
                      <button
                        class="inline-flex items-center gap-1 rounded-md bg-rosesoft px-2 py-1 text-[11px] font-medium text-rose"
                        title="Open linked note"
                        onclick={() => void openNoteById(l.toNoteId)}
                      >
                        [[{l.label}]]
                      </button>
                    {:else}
                      <span class="inline-flex items-center gap-1 rounded-md border border-dashed border-line px-2 py-1 text-[11px] text-muted" title="No note with this title yet">
                        [[{l.label}]] · missing
                      </span>
                    {/if}
                  {/each}
                  {#each entityLinks as l (l.id)}
                    <span class="inline-flex items-center overflow-hidden rounded-md border border-line bg-surface">
                      {#if l.toModule === "notes" && l.toId > 0}
                        <button class="min-h-8 px-2 py-1 text-[11px] font-medium text-ink2 transition hover:text-accent" title="Open linked note" onclick={() => void openNoteById(l.toId)}>
                          {l.label} <span class="text-muted">· Note</span>
                        </button>
                      {:else}
                        <span class="inline-flex min-h-8 items-center px-2 py-1 text-[11px] font-medium text-ink2">
                          {l.label} <span class="ml-1 text-muted">· {linkModuleLabel(l.toModule)}</span>
                        </span>
                      {/if}
                      <button
                        class="flex h-8 w-8 shrink-0 items-center justify-center border-l border-line text-muted transition hover:bg-badsoft hover:text-bad"
                        title="Remove link"
                        aria-label={`Remove link ${l.label}`}
                        onclick={() => void removeEntityLink(l)}
                      >
                        <X size={11} />
                      </button>
                    </span>
                  {/each}
                </div>
              {/if}
            </div>

            <div>
              <div class="mb-1 flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">
                <History size={12} /> Backlinks
              </div>
              {#if backlinks.length === 0}
                <p class="text-[11.5px] leading-relaxed text-muted">No other notes link here yet.</p>
              {:else}
                <div class="space-y-1">
                  {#each backlinks as b (b.noteId)}
                    <button
                      class="flex w-full items-start gap-2 rounded-md border border-line bg-surface px-2 py-1.5 text-left transition hover:border-linestrong"
                      onclick={() => void openNoteById(b.noteId)}
                    >
                      <StickyNote size={13} class="mt-0.5 shrink-0 text-rose" />
                      <span class="min-w-0 flex-1">
                        <span class="block truncate text-[12px] font-medium text-ink">{displayTitle(b)}</span>
                        {#if b.context || b.excerpt}<span class="mt-0.5 block line-clamp-2 text-[11px] leading-snug text-muted">{b.context || b.excerpt}</span>{/if}
                      </span>
                    </button>
                  {/each}
                </div>
              {/if}
            </div>
          </div>
        {/if}
      </div>
    </section>
  {:else}
    <section class="card flex min-h-0 items-center justify-center {mobile ? 'mobile-pane-h' : ''}">
      <EmptyState
        icon={NotebookPen}
        title="No note open"
        hint="Create a note, start a brainstorm board, or import Markdown files. Notes save automatically as you type."
        tone={toneTiles.rose}
      >
        {#snippet action()}
          <div class="flex flex-wrap items-center justify-center gap-2">
            <button class="btn-accent" onclick={() => void createNote("note")}>
              <Plus size={15} /> New note
            </button>
            <button class="btn-secondary" onclick={() => void createNote("brainstorm")}>
              <Lightbulb size={15} /> New brainstorm
            </button>
            <button class="btn-secondary" onclick={() => (templatesOpen = true)}>
              <NotebookPen size={15} /> From template
            </button>
          </div>
        {/snippet}
      </EmptyState>
    </section>
  {/if}
  {/if}
</div>

{#if showNotebookModal}
  <NotebookModal onclose={() => (showNotebookModal = false)} onsaved={() => void loadLists(true)} />
{/if}
{#if editingNotebook}
  <NotebookModal notebook={editingNotebook} onclose={() => (editingNotebook = null)} onsaved={() => void loadLists(true)} />
{/if}
{#if deletingNotebook}
  <ConfirmDialog
    title="Delete notebook"
    message={`Delete notebook "${deletingNotebook.name}"? Notes inside it are kept and become unfiled.`}
    confirmLabel="Delete notebook"
    busy={deleteBusy}
    onclose={() => (deletingNotebook = null)}
    onconfirm={confirmDeleteNotebook}
  />
{/if}
{#if deletingNote}
  <ConfirmDialog
    title="Delete note"
    message={`Delete "${displayTitle(deletingNote)}"${deletingNote.type === "brainstorm" ? " and its idea cards" : ""}? Attachments are removed too. This cannot be undone.`}
    confirmLabel="Delete note"
    busy={deleteBusy}
    onclose={() => (deletingNote = null)}
    onconfirm={confirmDeleteNote}
  />
{/if}
{#if deletingAttachment}
  <ConfirmDialog
    title="Remove attachment"
    message={`Remove "${deletingAttachment.fileName}" from this note? The stored file will be deleted.`}
    confirmLabel="Remove file"
    busy={deleteBusy}
    onclose={() => (deletingAttachment = null)}
    onconfirm={confirmDeleteAttachment}
  />
{/if}
{#if linkModalFor != null}
  <NoteLinkModal
    noteId={linkModalFor}
    onclose={() => (linkModalFor = null)}
    onsaved={() => {
      if (selectedId != null) void refreshDetailMeta(selectedId);
      void loadLists(true);
    }}
  />
{/if}
{#if graphOpen}
  <NoteGraphModal
    onclose={() => (graphOpen = false)}
    onopen={(id) => {
      graphOpen = false;
      void openNoteById(id);
    }}
  />
{/if}
{#if templatesOpen}
  <NoteTemplatesModal
    notebookId={notebookFilter ?? 0}
    onclose={() => (templatesOpen = false)}
    onuse={(note) => void onTemplateCreated(note)}
  />
{/if}
{#if obsidianOpen}
  <ObsidianVaultsModal
    onclose={() => (obsidianOpen = false)}
    onsynced={onObsidianChanged}
  />
{/if}
{#if preview}
  <Modal title={preview.fileName} subtitle={preview.mime} onclose={() => (preview = null)} wide>
    <div class="space-y-3">
      {#if preview.mime.startsWith("image/")}
        <div class="flex max-h-[60vh] items-center justify-center overflow-auto rounded-lg border border-line bg-surface2/50 p-2">
          <img src={preview.dataUrl} alt={preview.fileName} class="max-h-[56vh] max-w-full rounded object-contain" />
        </div>
      {:else if preview.mime === "application/pdf" || preview.fileName.toLowerCase().endsWith(".pdf")}
        <iframe
          title={preview.fileName}
          src={preview.dataUrl}
          sandbox=""
          referrerpolicy="no-referrer"
          class="h-[60vh] w-full rounded-lg border border-line bg-white"
        ></iframe>
      {:else if preview.mime.startsWith("audio/")}
        <audio controls src={preview.dataUrl} class="w-full"></audio>
      {:else}
        <p class="rounded-lg border border-line bg-surface2/50 px-3 py-4 text-[12.5px] leading-relaxed text-muted">
          This file type cannot be previewed inside Persona. Use the download link below to open or save it.
        </p>
      {/if}
      <div class="flex flex-wrap items-center justify-between gap-2">
        <a class="btn-secondary" href={preview.dataUrl} download={preview.fileName}>Download</a>
        <button class="btn-secondary" onclick={() => (preview = null)}>Close</button>
      </div>
    </div>
  </Modal>
{/if}
