<script lang="ts">
  import { tick } from "svelte";
  import { Search, CornerDownLeft, Moon, Sun, ArrowRight, Zap, Lock } from "lucide-svelte";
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

  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase();
    const list = [...screenItems, ...actions];
    if (!q) return list;
    return list.filter(
      (it) => it.label.toLowerCase().includes(q) || it.sub.toLowerCase().includes(q) || it.group.toLowerCase().includes(q),
    );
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
      tick().then(() => inputEl?.focus());
    }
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
        <Search size={16} class="shrink-0 text-muted" />
        <input
          bind:this={inputEl}
          bind:value={query}
          oninput={() => (selected = 0)}
          class="h-12 w-full bg-transparent text-sm text-ink outline-none placeholder:text-muted/70"
          placeholder="Search screens, actions…"
          aria-label="Search screens and actions"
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
