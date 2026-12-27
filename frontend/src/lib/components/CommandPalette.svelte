<script lang="ts">
  import { tick } from "svelte";
  import {
    Search,
    CornerDownLeft,
    Moon,
    Sun,
    ArrowRight,
    Zap,
    Lock,
    ListChecks,
    FolderKanban,
    Bookmark,
    LibraryBig,
    NotebookPen,
    BookOpen,
    Flame,
    Briefcase,
    Wallet,
    Target,
    Loader2,
    Clock,
    X,
  } from "lucide-svelte";
  import * as AppService from "../../../bindings/persona/appservice";
  import type { SearchHit } from "../../../bindings/persona/internal/app/models";
  import { app } from "../stores/app.svelte";
  import { lock } from "../stores/lock.svelte";
  import { allScreens, toneTiles, type IconComponent } from "../nav";
  import {
    clearSearchHistory,
    highlightParts,
    loadSearchHistory,
    queryTerms,
    rememberSearch,
  } from "../search";

  type Hit = SearchHit & { snippet?: string; score?: number };
  type ModuleFilter = "" | "projects" | "todos" | "journal" | "goals" | "notes" | "bookmarks" | "media" | "habits" | "business" | "money";

  interface PaletteItem {
    id: string;
    label: string;
    sub: string;
    group: string;
    icon: IconComponent;
    tone: string;
    action: () => void;
    hint?: string;
    snippet?: string;
  }

  const moduleFilters: { id: ModuleFilter; label: string }[] = [
    { id: "", label: "All" },
    { id: "projects", label: "Projects" },
    { id: "todos", label: "Todos" },
    { id: "journal", label: "Journal" },
    { id: "goals", label: "Goals" },
    { id: "notes", label: "Notes" },
    { id: "bookmarks", label: "Bookmarks" },
    { id: "media", label: "Library" },
    { id: "habits", label: "Habits" },
    { id: "money", label: "Money" },
    { id: "business", label: "Business" },
  ];

  let query = $state("");
  let moduleFilter = $state<ModuleFilter>("");
  let selected = $state(0);
  let inputEl: HTMLInputElement | undefined = $state();
  let searchHits = $state<Hit[]>([]);
  let searchBusy = $state(false);
  let searchError = $state("");
  let searchSeq = 0;
  let history = $state<string[]>(loadSearchHistory());

  const moduleMeta: Record<string, { label: string; icon: IconComponent; tone: string }> = {
    projects: { label: "Projects", icon: FolderKanban, tone: toneTiles.accent },
    todos: { label: "Todos", icon: ListChecks, tone: toneTiles.info },
    journal: { label: "Journal", icon: BookOpen, tone: toneTiles.rose },
    notes: { label: "Notes", icon: NotebookPen, tone: toneTiles.rose },
    bookmarks: { label: "Bookmarks", icon: Bookmark, tone: toneTiles.teal },
    media: { label: "Library", icon: LibraryBig, tone: toneTiles.violet },
    habits: { label: "Habits", icon: Flame, tone: toneTiles.ok },
    goals: { label: "Goals", icon: Target, tone: toneTiles.violet },
    money: { label: "Money", icon: Wallet, tone: toneTiles.ok },
    business: { label: "Business", icon: Briefcase, tone: toneTiles.warn },
  };

  function openHit(h: Hit) {
    if (h.module === "projects") {
      app.openProject(h.id);
      return;
    }
    if (h.module === "habits") {
      app.openHabit(h.id);
      return;
    }
    if (h.module === "todos") app.navigate("todos");
    else if (h.module === "journal") app.navigate("journal");
    else if (h.module === "goals") app.navigate("goals");
    else if (h.module === "notes") app.navigate("notes");
    else if (h.module === "bookmarks") app.navigate("bookmarks");
    else if (h.module === "media") app.navigate("library");
    else if (h.module === "money") app.navigate("money");
    else if (h.module === "business") app.navigate("business");
    else app.navigate("today");
  }

  function activate(item: PaletteItem) {
    const q = query.trim();
    if (q.length >= 2 && !item.id.startsWith("history-")) {
      history = rememberSearch(history, q);
    }
    item.action();
  }

  function runHistory(term: string) {
    moduleFilter = "";
    query = term;
    selected = 0;
    tick().then(() => inputEl?.focus());
  }

  function clearHistory() {
    history = clearSearchHistory();
    selected = 0;
  }

  function selectFilter(id: ModuleFilter) {
    if (moduleFilter === id) return;
    moduleFilter = id;
    selected = 0;
    searchHits = [];
    searchError = "";
    tick().then(() => inputEl?.focus());
  }

  const actions: PaletteItem[] = [
    {
      id: "action-capture",
      label: "Quick capture",
      sub: "Turn one sentence into a todo, event, habit or note · Ctrl+Shift+Space",
      group: "Actions",
      icon: Zap,
      tone: toneTiles.accent,
      action: () => {
        app.openQuickCapture();
      },
    },
    {
      id: "action-lock",
      label: "Lock Persona",
      sub: lock.status?.enabled ? "Lock the app now · Ctrl+Shift+L" : "Enable app lock in Settings first",
      group: "Actions",
      icon: Lock,
      tone: toneTiles.warn,
      action: () => {
        app.paletteOpen = false;
        if (lock.status?.enabled && !lock.status?.locked) void lock.lock();
      },
    },
    {
      id: "action-theme",
      label: "Toggle light / dark theme",
      sub: "Switch the app theme",
      group: "Actions",
      icon: app.dark ? Sun : Moon,
      tone: toneTiles.muted,
      action: () => {
        app.toggleTheme();
        app.paletteOpen = false;
      },
    },
  ];

  const screenItems: PaletteItem[] = allScreens.map((s) => ({
    id: `screen-${s.id}`,
    label: s.title,
    sub: `${s.eyebrow} · ${s.ready ? "Ready" : `Planned ${s.milestone}`}`,
    group: "Go to",
    icon: s.icon,
    tone: toneTiles[s.tone],
    action: () => app.navigate(s.id),
    hint: s.ready ? "" : s.milestone,
  }));

  const activeTerms = $derived(queryTerms(query.trim()));

  const historyItems = $derived.by((): PaletteItem[] => {
    if (query.trim() || history.length === 0) return [];
    return history.map((term, index) => ({
      id: `history-${index}-${term}`,
      label: term,
      sub: "Recent search",
      group: "Recent searches",
      icon: Clock,
      tone: toneTiles.muted,
      action: () => runHistory(term),
    }));
  });

  const hitItems = $derived.by((): PaletteItem[] =>
    searchHits.map((h) => {
      const m = moduleMeta[h.module] ?? { label: "Workspace", icon: Search, tone: toneTiles.muted };
      return {
        id: `hit-${h.module}-${h.id}-${h.title}`,
        label: h.title,
        sub: h.subtitle || m.label,
        snippet: h.snippet || "",
        group: m.label,
        icon: m.icon,
        tone: m.tone,
        action: () => openHit(h),
      };
    }),
  );

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return [...historyItems, ...screenItems, ...actions];
    const match = (it: PaletteItem) =>
      it.label.toLowerCase().includes(q) || it.sub.toLowerCase().includes(q) || it.group.toLowerCase().includes(q);
    return [...hitItems, ...screenItems.filter(match), ...actions.filter(match)];
  });

  const groups = $derived.by(() => {
    const out: { name: string; items: PaletteItem[] }[] = [];
    for (const item of filtered) {
      let g = out.find((x) => x.name === item.group);
      if (!g) {
        g = { name: item.group, items: [] };
        out.push(g);
      }
      g.items.push(item);
    }
    return out;
  });

  $effect(() => {
    if (app.paletteOpen) {
      query = "";
      moduleFilter = "";
      selected = 0;
      searchHits = [];
      searchBusy = false;
      searchError = "";
      history = loadSearchHistory();
      tick().then(() => inputEl?.focus());
    }
  });

  $effect(() => {
    if (filtered.length > 0 && selected >= filtered.length) {
      selected = filtered.length - 1;
    }
  });

  const searchApi = AppService as typeof AppService & {
    SearchAllFiltered?: (query: string, module: string, limit: number) => Promise<SearchHit[] | null>;
  };

  // Workspace search: debounce typing/filter changes, ignore stale responses.
  $effect(() => {
    const open = app.paletteOpen;
    const q = query.trim();
    const filter = moduleFilter;
    const seq = ++searchSeq;
    if (!open || q.length < 2) {
      searchHits = [];
      searchBusy = false;
      searchError = "";
      return;
    }
    searchBusy = true;
    searchError = "";
    const handle = setTimeout(() => {
      let request: Promise<SearchHit[] | null>;
      if (typeof searchApi.SearchAllFiltered === "function") {
        request = searchApi.SearchAllFiltered(q, filter, 12);
      } else if (!filter) {
        request = AppService.SearchAll(q, 12);
      } else {
        // Bindings not regenerated yet: filter the untagged workspace results.
        request = AppService.SearchAll(q, 50).then((res) =>
          (res ?? []).filter((hit) => hit.module === filter).slice(0, 12),
        );
      }
      request
        .then((res) => {
          if (seq !== searchSeq) return;
          searchHits = (res ?? []) as Hit[];
          searchBusy = false;
          searchError = "";
        })
        .catch(() => {
          if (seq !== searchSeq) return;
          searchHits = [];
          searchBusy = false;
          searchError = "Workspace search is unavailable right now.";
        });
    }, 160);
    return () => clearTimeout(handle);
  });

  function onkeydown(e: KeyboardEvent) {
    if (!app.paletteOpen) return;
    if (e.key === "Escape") {
      e.preventDefault();
      app.paletteOpen = false;
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      selected = (selected + 1) % Math.max(filtered.length, 1);
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      selected = (selected - 1 + filtered.length) % Math.max(filtered.length, 1);
    } else if (e.key === "Enter") {
      e.preventDefault();
      const item = filtered[selected];
      if (item) activate(item);
      else if (query.trim().length >= 2) history = rememberSearch(history, query);
    }
  }

  function indexOf(item: PaletteItem): number {
    return filtered.indexOf(item);
  }
</script>

<svelte:window {onkeydown} />

{#if app.paletteOpen}
  <div class="command-palette modal-backdrop !items-start !pt-[12vh]" role="presentation">
    <button class="absolute inset-0 h-full w-full cursor-default" tabindex="-1" aria-label="Close command palette" onclick={() => (app.paletteOpen = false)}></button>
    <div class="command-palette-panel relative w-full max-w-[580px] rounded-[12px] border border-line bg-surface shadow-pop" role="dialog" aria-modal="true" aria-label="Search and commands">
      <div class="flex items-center gap-2.5 border-b border-line px-4">
        {#if searchBusy}
          <Loader2 size={16} class="shrink-0 animate-spin text-accent" aria-hidden="true" />
        {:else}
          <Search size={16} class="shrink-0 text-muted" aria-hidden="true" />
        {/if}
        <input
          bind:this={inputEl}
          bind:value={query}
          oninput={() => (selected = 0)}
          class="h-12 w-full bg-transparent text-sm text-ink outline-none placeholder:text-muted/70"
          placeholder="Search workspace, screens and actions…"
          aria-label="Search workspace, screens and actions"
          aria-busy={searchBusy}
        />
        <span class="kbd">Esc</span>
      </div>
      <div class="flex items-center gap-1.5 overflow-x-auto overscroll-x-contain border-b border-line px-3 py-2" role="group" aria-label="Filter workspace results by module">
        {#each moduleFilters as f (f.id)}
          <button
            type="button"
            class="shrink-0 whitespace-nowrap rounded-full border px-3 py-1.5 text-[11px] font-medium transition
              {moduleFilter === f.id
                ? 'border-accent/35 bg-accentsoft text-accent'
                : 'border-line bg-surface2 text-muted hover:text-ink'}"
            aria-pressed={moduleFilter === f.id}
            onclick={() => selectFilter(f.id)}
          >{f.label}</button>
        {/each}
      </div>
      <div class="command-palette-results p-2">
        {#if filtered.length === 0}
          <div class="px-3 py-8 text-center text-[13px] text-muted" role="status">
            {#if searchError && query.trim().length >= 2}
              <span class="text-bad">{searchError}</span>
            {:else if searchBusy && query.trim().length >= 2}
              Searching…
            {:else}
              No results for "{query}"
            {/if}
          </div>
        {:else}
          {#each groups as group (group.name)}
            <div class="flex items-center justify-between px-2 pb-1 pt-2.5">
              <div class="text-[10px] font-semibold uppercase tracking-[0.14em] text-muted">{group.name}</div>
              {#if group.name === "Recent searches"}
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium text-muted transition hover:bg-surface2 hover:text-ink"
                  aria-label="Clear recent searches"
                  onclick={clearHistory}
                >
                  <X size={11} aria-hidden="true" /> Clear
                </button>
              {/if}
            </div>
            {#each group.items as item (item.id)}
              {@const Icon = item.icon}
              <button
                type="button"
                class="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-[13px] transition
                  {selected === indexOf(item) ? 'bg-surface2 text-ink' : 'text-ink2 hover:bg-surface2'}"
                onmouseenter={() => (selected = indexOf(item))}
                onclick={() => activate(item)}
              >
                <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {item.tone}">
                  <Icon size={15} aria-hidden="true" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate font-medium">
                    {#if activeTerms.length > 0}
                      {#each highlightParts(item.label, activeTerms) as part}
                        {#if part.match}<span class="rounded bg-accentsoft px-0.5 text-ink">{part.text}</span>{:else}{part.text}{/if}
                      {/each}
                    {:else}
                      {item.label}
                    {/if}
                  </span>
                  {#if item.snippet}
                    <span class="block truncate text-[11px]">
                      {#each highlightParts(item.snippet, activeTerms) as part}
                        {#if part.match}
                          <span class="rounded bg-accentsoft px-0.5 font-medium text-accent">{part.text}</span>
                        {:else}
                          <span class="text-muted">{part.text}</span>
                        {/if}
                      {/each}
                    </span>
                    {#if item.sub && item.sub !== item.group}
                      <span class="block truncate text-[10px] text-muted">{item.sub}</span>
                    {/if}
                  {:else}
                    <span class="block truncate text-[11px] text-muted">{item.sub}</span>
                  {/if}
                </span>
                {#if item.hint}<span class="chip-neutral shrink-0">{item.hint}</span>{/if}
                {#if selected === indexOf(item)}
                  <CornerDownLeft size={14} class="shrink-0 text-muted" aria-hidden="true" />
                {:else}
                  <ArrowRight size={14} class="shrink-0 text-transparent" aria-hidden="true" />
                {/if}
              </button>
            {/each}
          {/each}
        {/if}
      </div>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line px-4 py-2 text-[11px] text-muted">
        <span class="inline-flex items-center gap-1"><span class="kbd">↑</span><span class="kbd">↓</span> navigate</span>
        <span class="inline-flex items-center gap-1"><span class="kbd">Enter</span> open</span>
        <span class="inline-flex items-center gap-1"><span class="kbd">Ctrl K</span> toggle</span>
        <span class="ml-auto" aria-live="polite">
          {#if query.trim().length >= 2}
            {#if searchBusy}
              Searching…
            {:else if searchError}
              <span class="text-bad">{searchError}</span>
            {:else}
              {searchHits.length} {searchHits.length === 1 ? "result" : "results"}
            {/if}
          {/if}
        </span>
      </div>
    </div>
  </div>
{/if}
