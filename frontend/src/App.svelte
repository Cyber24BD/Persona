<script lang="ts">
  import { onMount } from "svelte";
  import {
    Sun,
    Moon,
    Search,
    Zap,
    CircleDot,
    Wifi,
    WifiOff,
    Sparkles,
  } from "lucide-svelte";
  import Logo from "./lib/components/Logo.svelte";
  import ToastHost from "./lib/components/ToastHost.svelte";
  import CommandPalette from "./lib/components/CommandPalette.svelte";
  import ModulePlaceholder from "./lib/components/ModulePlaceholder.svelte";
  import Today from "./lib/screens/Today.svelte";
  import Projects from "./lib/screens/Projects.svelte";
  import Todos from "./lib/screens/Todos.svelte";
  import Schedule from "./lib/screens/Schedule.svelte";
  import Habits from "./lib/screens/Habits.svelte";
  import Skills from "./lib/screens/Skills.svelte";
  import Notes from "./lib/screens/Notes.svelte";
  import Whiteboards from "./lib/screens/Whiteboards.svelte";
  import Business from "./lib/screens/Business.svelte";
  import Ai from "./lib/screens/Ai.svelte";
  import Mcp from "./lib/screens/Mcp.svelte";
  import Analysis from "./lib/screens/Analysis.svelte";
  import Updates from "./lib/screens/Updates.svelte";
  import Backup from "./lib/screens/Backup.svelte";
  import Settings from "./lib/screens/Settings.svelte";
  import AiDrawer from "./lib/components/AiDrawer.svelte";
  import { app } from "./lib/stores/app.svelte";
  import { ai } from "./lib/stores/ai.svelte";
  import { mcp } from "./lib/stores/mcp.svelte";
  import { analysis } from "./lib/stores/analysis.svelte";
  import { cloudSync } from "./lib/backupsync/state.svelte";
  import { onReminder } from "./lib/api/events";
  import { toasts } from "./lib/toast.svelte";
  import { navGroups, screenById } from "./lib/nav";

  let netOnline = $state(true);
  let mainEl = $state<HTMLElement>();
  const current = $derived(screenById(app.screen));
  const whiteboardEditor = $derived(app.screen === "whiteboards" && app.whiteboardId != null);

  // Jump back to the top when the visible screen changes (route, project, habit or skill).
  $effect(() => {
    void app.screen;
    void app.projectId;
    void app.habitId;
    void app.skillId;
    void app.whiteboardId;
    if (mainEl) mainEl.scrollTop = 0;
  });
  const mcpLabel = $derived(
    (app.status?.mcpServerUrl ?? "http://127.0.0.1:11436/mcp").replace("http://", ""),
  );

  function onkeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      app.paletteOpen = !app.paletteOpen;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "j") {
      e.preventDefault();
      app.toggleAiDrawer();
    }
    if (e.key === "/" && !e.ctrlKey && !e.metaKey && !e.altKey && !app.paletteOpen) {
      const el = e.target as HTMLElement | null;
      const typing =
        !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
      if (!typing) {
        e.preventDefault();
        app.paletteOpen = true;
      }
    }
  }

  onMount(() => {
    let stored: string | null = null;
    try {
      stored = localStorage.getItem("persona-theme");
    } catch {
      stored = null;
    }
    app.applyTheme(stored === "dark");
    void app.loadStatus();

    const updateNet = () => (netOnline = navigator.onLine);
    updateNet();
    window.addEventListener("online", updateNet);
    window.addEventListener("offline", updateNet);
    const offReminder = onReminder((e) => {
      toasts.info(`Reminder: ${e.title}`);
    });
    const offAi = ai.attachEvents();
    void ai.init();
    const offMcp = mcp.attachEvents();
    void mcp.init();
    const offAnalysis = analysis.attachEvents();
    const offSync = cloudSync.attachEvents();
    void cloudSync.load();
    return () => {
      window.removeEventListener("online", updateNet);
      window.removeEventListener("offline", updateNet);
      offReminder();
      offAi();
      offMcp();
      offAnalysis();
      offSync();
    };
  });
</script>

<svelte:window {onkeydown} />

<div class="flex h-full min-h-screen bg-bg text-ink">
  <aside class="flex w-[248px] shrink-0 flex-col border-r border-line bg-surface">
    <div class="flex items-center gap-3 px-5 pb-4 pt-5">
      <Logo size={36} />
      <div class="min-w-0">
        <div class="text-[15px] font-semibold leading-tight tracking-[-0.01em]">Persona</div>
        <div class="text-[11px] font-medium tracking-[0.02em] text-muted">AI Personal Manager</div>
      </div>
    </div>

    <nav class="flex-1 space-y-5 overflow-y-auto px-3 py-4" aria-label="Main navigation">
      {#each navGroups as group (group.section)}
        <div>
          <div class="px-3 pb-2 text-[10px] font-semibold uppercase tracking-[0.16em] text-muted/80">{group.section}</div>
          <div class="space-y-0.5">
            {#each group.items as item (item.id)}
              {@const Icon = item.icon}
              <button
                class="group relative flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-left text-[13px] font-medium transition
                  {app.screen === item.id
                    ? 'bg-accentsoft text-accent'
                    : 'text-ink2 hover:bg-surface2 hover:text-ink'}"
                onclick={() => app.navigate(item.id)}
                aria-current={app.screen === item.id ? "page" : undefined}
              >
                {#if app.screen === item.id}
                  <span class="absolute left-0 top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-accent"></span>
                {/if}
                <Icon size={17} strokeWidth={2} class={app.screen === item.id ? "text-accent" : "text-muted group-hover:text-ink"} />
                <span class="flex-1">{item.label}</span>
                {#if !item.ready}
                  <span class="text-[10px] font-medium tabular-nums text-muted/70">{item.milestone}</span>
                {/if}
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </nav>

    <div class="space-y-3 border-t border-line p-3">
      <div class="rounded-xl border border-line bg-surface2/60 px-3 py-2.5">
        <div class="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">
          <Zap size={11} class={app.status?.serverRunning ? "text-ok" : "text-muted"} />
          Local server
        </div>
        <div class="mt-1 truncate font-mono text-[11px] text-ink2" title={app.status?.mcpServerUrl ?? ""}>{mcpLabel}</div>
        <div class="mt-1.5 flex items-center gap-1.5 text-[11px] text-muted">
          <span class="inline-block h-1.5 w-1.5 rounded-full {app.status?.serverRunning ? 'bg-ok' : 'bg-muted'}"></span>
          {app.status?.serverRunning ? "Listening on 127.0.0.1" : "Connecting…"}
        </div>
      </div>
      <button class="btn-secondary w-full !justify-start" onclick={() => app.toggleTheme()}>
        {#if app.dark}
          <Sun size={16} class="text-muted" /> Light mode
        {:else}
          <Moon size={16} class="text-muted" /> Dark mode
        {/if}
      </button>
    </div>
  </aside>

  <main class="relative min-w-0 flex-1 {whiteboardEditor ? 'overflow-hidden' : 'overflow-y-auto'}" bind:this={mainEl}>
    <!-- Top bar -->
    {#if !whiteboardEditor}
      <div class="sticky top-0 z-20 flex items-center justify-between gap-4 border-b border-line bg-bg/85 px-7 py-2.5 backdrop-blur">
        <button
          class="group flex h-8 w-full max-w-[320px] items-center gap-2 rounded-[8px] border border-line bg-surface px-3 text-left text-[13px] text-muted transition hover:border-linestrong hover:text-ink"
          onclick={() => (app.paletteOpen = true)}
        >
          <Search size={14} class="shrink-0" />
          <span class="flex-1 truncate">Search or jump to…</span>
          <span class="kbd">Ctrl K</span>
        </button>
        <div class="flex shrink-0 items-center gap-2 text-xs text-muted">
          <button
            class="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-accent/30 bg-accentsoft px-2.5 text-xs font-medium text-ink transition hover:border-accent/60"
            onclick={() => app.toggleAiDrawer()}
            title="Open quick AI actions (Ctrl+J)"
          >
            <Sparkles size={13} class="text-accent" />
            <span>Ask AI</span>
            <span class="kbd">Ctrl J</span>
          </button>
          <span class="mx-1 h-4 w-px bg-line"></span>
          {#if netOnline}
            <Wifi size={14} class="text-ok" />
            <span class="hidden sm:inline">Internet reachable</span>
          {:else}
            <WifiOff size={14} class="text-warn" />
            <span class="hidden sm:inline">Offline — local features still work</span>
          {/if}
          <span class="mx-1 h-4 w-px bg-line"></span>
          <span class="inline-flex items-center gap-1.5 font-mono text-[11px]">
            <CircleDot size={12} class={app.status?.serverRunning ? "text-ok" : "text-muted"} />
            v{app.status?.version ?? "0.1.0"}
          </span>
        </div>
      </div>
    {/if}

    {#if whiteboardEditor}
      <Whiteboards />
    {:else}
      <div class="mx-auto max-w-[1180px] px-7 py-7">
        {#if app.screen === "today"}
          <Today />
        {:else if app.screen === "projects"}
          <Projects />
        {:else if app.screen === "todos"}
          <Todos />
        {:else if app.screen === "schedule"}
          <Schedule />
        {:else if app.screen === "whiteboards"}
          <Whiteboards />
        {:else if app.screen === "habits"}
          <Habits />
        {:else if app.screen === "skills"}
          <Skills />
        {:else if app.screen === "notes"}
          <Notes />
        {:else if app.screen === "business"}
          <Business />
        {:else if app.screen === "ai"}
          <Ai />
        {:else if app.screen === "mcp"}
          <Mcp />
        {:else if app.screen === "analysis"}
          <Analysis />
        {:else if app.screen === "updates"}
          <Updates />
        {:else if app.screen === "backup"}
          <Backup />
        {:else if app.screen === "settings"}
          <Settings />
        {:else}
          <ModulePlaceholder item={current} />
        {/if}
      </div>
    {/if}
  </main>
</div>

<CommandPalette />
<AiDrawer />
<ToastHost />
