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
    NotebookPen,
    BookOpen,
    Flame,
    Briefcase,
    Target,
    Loader2,
  } from "lucide-svelte";
  import * as AppService from "../../../bindings/persona/appservice";
  import type { SearchHit } from "../../../bindings/persona/internal/app/models";
  import { app } from "../stores/app.svelte";
  import { lock } from "../stores/lock.svelte";
  import { allScreens, toneTiles, type IconComponent } from "../nav";

  interface PaletteItem {
    id: string;
    label: string;
    sub: string;
    group: string;
    icon: IconComponent;
    tone: string;
    action: () => void;
    hint?: string;
  }

  let query = $state("");
  let selected = $state(0);
  let inputEl: HTMLInputElement | undefined = $state();
  let searchHits = $state<SearchHit[]>([]);
  let searchBusy = $state(false);
  let searchSeq = 0;

  const moduleMeta: Record<string, { label: string; icon: IconComponent; tone: string }> = {
    projects: { label: "Projects", icon: FolderKanban, tone: toneTiles.accent },
    todos: { label: "Todos", icon: ListChecks, tone: toneTiles.info },
    journal: { label: "Journal", icon: BookOpen, tone: toneTiles.rose },
    notes: { label: "Notes", icon: NotebookPen, tone: toneTiles.rose },
    habits: { label: "Habits", icon: Flame, tone: toneTiles.ok },
    goals: { label: "Goals", icon: Target, tone: toneTiles.violet },
    business: { label: "Clients", icon: Briefcase, tone: toneTiles.warn },
  };

  function openHit(h: SearchHit) {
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
    else if (h.module === "business") app.navigate("business");
    else app.navigate("today");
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

  const hitItems = $derived.by((): PaletteItem[] =>
    searchHits.map((h) => {
      const m = moduleMeta[h.module] ?? { label: "Workspace", icon: Search, tone: toneTiles.muted };
      return {
        id: `hit-${h.module}-${h.id}`,
        label: h.title,
        sub: h.subtitle || m.label,
        group: m.label,
        icon: m.icon,
        tone: m.tone,
        action: () => openHit(h),
      };
    }),
  );

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return [...screenItems, ...actions];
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
      selected = 0;
      searchHits = [];
      searchBusy = false;
      tick().then(() => inputEl?.focus());
    }
  });

  // Workspace search: debounce typing, ignore stale responses.
  $effect(() => {
    const open = app.paletteOpen;
    const q = query.trim();
    const seq = ++searchSeq;
    if (!open || q.length < 2) {
      searchHits = [];
      searchBusy = false;
      return;
    }
    searchBusy = true;
    const handle = setTimeout(() => {
      AppService.SearchAll(q, 12)
        .then((res) => {
          if (seq !== searchSeq) return;
          searchHits = res ?? [];
          searchBusy = false;
        })
        .catch(() => {
          if (seq !== searchSeq) return;
          searchHits = [];
          searchBusy = false;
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
      filtered[selected]?.action();
    }
  }

  function indexOf(item: PaletteItem): number {
    return filtered.indexOf(item);
  }
</script>

<svelte:window {onkeydown} />

{#if app.paletteOpen}
  <div class="modal-backdrop !items-start !pt-[12vh]" role="presentation">
    <button class="absolute inset-0 h-full w-full cursor-default" tabindex="-1" aria-label="Close command palette" onclick={() => (app.paletteOpen = false)}></button>
    <div class="relative w-full max-w-[580px] overflow-hidden rounded-[12px] border border-line bg-surface shadow-pop" role="dialog" aria-modal="true" aria-label="Search and commands">
      <div class="flex items-center gap-2.5 border-b border-line px-4">
        {#if searchBusy}
          <Loader2 size={16} class="shrink-0 animate-spin text-accent" />
        {:else}
          <Search size={16} class="shrink-0 text-muted" />
        {/if}
        <input
          bind:this={inputEl}
          bind:value={query}
          oninput={() => (selected = 0)}
          class="h-12 w-full bg-transparent text-sm text-ink outline-none placeholder:text-muted/70"
          placeholder="Search workspace, screens and actions…"
          aria-label="Search workspace, screens and actions"
        />
        <span class="kbd">Esc</span>
      </div>
      <div class="max-h-[52vh] overflow-y-auto p-2">
        {#if filtered.length === 0}
          <div class="px-3 py-8 text-center text-[13px] text-muted">No results for "{query}"</div>
        {:else}
          {#each groups as group (group.name)}
            <div class="px-2 pb-1 pt-2.5 text-[10px] font-semibold uppercase tracking-[0.14em] text-muted">{group.name}</div>
            {#each group.items as item (item.id)}
              {@const Icon = item.icon}
              <button
                class="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-[13px] transition
                  {selected === indexOf(item) ? 'bg-surface2 text-ink' : 'text-ink2 hover:bg-surface2'}"
                onmouseenter={() => (selected = indexOf(item))}
                onclick={item.action}
              >
                <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {item.tone}">
                  <Icon size={15} />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block truncate font-medium">{item.label}</span>
                  <span class="block truncate text-[11px] text-muted">{item.sub}</span>
                </span>
                {#if item.hint}<span class="chip-neutral shrink-0">{item.hint}</span>{/if}
                {#if selected === indexOf(item)}
                  <CornerDownLeft size={14} class="shrink-0 text-muted" />
                {:else}
                  <ArrowRight size={14} class="shrink-0 text-transparent" />
                {/if}
              </button>
            {/each}
          {/each}
        {/if}
      </div>
      <div class="flex items-center gap-3 border-t border-line px-4 py-2 text-[11px] text-muted">
        <span class="inline-flex items-center gap-1"><span class="kbd">↑</span><span class="kbd">↓</span> navigate</span>
        <span class="inline-flex items-center gap-1"><span class="kbd">Enter</span> open</span>
        <span class="inline-flex items-center gap-1"><span class="kbd">Ctrl K</span> toggle</span>
      </div>
    </div>
  </div>
{/if}
