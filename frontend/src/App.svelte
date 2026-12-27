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
    Menu,
    X,
    LayoutGrid,
  } from "lucide-svelte";
  import SidebarContent from "./lib/components/SidebarContent.svelte";
  import ToastHost from "./lib/components/ToastHost.svelte";
  import CommandPalette from "./lib/components/CommandPalette.svelte";
  import PrettySelectMenu from "./lib/components/PrettySelectMenu.svelte";
  import QuickCapture from "./lib/components/QuickCapture.svelte";
  import LockScreen from "./lib/components/LockScreen.svelte";
  import WeeklyReviewWizard from "./lib/components/WeeklyReviewWizard.svelte";
  import ModulePlaceholder from "./lib/components/ModulePlaceholder.svelte";
  import Today from "./lib/screens/Today.svelte";
  import Planner from "./lib/screens/Planner.svelte";
  import Focus from "./lib/screens/Focus.svelte";
  import Projects from "./lib/screens/Projects.svelte";
  import Todos from "./lib/screens/Todos.svelte";
  import Schedule from "./lib/screens/Schedule.svelte";
  import Habits from "./lib/screens/Habits.svelte";
  import Skills from "./lib/screens/Skills.svelte";
  import Notes from "./lib/screens/Notes.svelte";
  import Library from "./lib/screens/Library.svelte";
  import Bookmarks from "./lib/screens/Bookmarks.svelte";
  import Journal from "./lib/screens/Journal.svelte";
  import Goals from "./lib/screens/Goals.svelte";
  import Whiteboards from "./lib/screens/Whiteboards.svelte";
  import Business from "./lib/screens/Business.svelte";
  import Money from "./lib/screens/Money.svelte";
  import Ai from "./lib/screens/Ai.svelte";
  import Automations from "./lib/screens/Automations.svelte";
  import Mcp from "./lib/screens/Mcp.svelte";
  import Analysis from "./lib/screens/Analysis.svelte";
  import Updates from "./lib/screens/Updates.svelte";
  import Backup from "./lib/screens/Backup.svelte";
  import Settings from "./lib/screens/Settings.svelte";
  import ClearData from "./lib/screens/ClearData.svelte";
  import AiDrawer from "./lib/components/AiDrawer.svelte";
  import { app } from "./lib/stores/app.svelte";
  import { lock } from "./lib/stores/lock.svelte";
  import { ai } from "./lib/stores/ai.svelte";
  import { mcp } from "./lib/stores/mcp.svelte";
  import { analysis } from "./lib/stores/analysis.svelte";
  import { cloudSync } from "./lib/backupsync/state.svelte";
  import { onReminder, onAppQuickCapture, onUpdateAvailable, onAndroidShareReceived, onAndroidWidgetAction, onAutomationResult } from "./lib/api/events";
  import * as AppService from "../bindings/persona/appservice";
  import { toasts } from "./lib/toast.svelte";
  import { navGroups, screenById, type ScreenId } from "./lib/nav";
  import { registerBackHandler } from "./lib/back.svelte";

  let netOnline = $state(true);
  let mobileNavOpen = $state(false);
  let queuedWidgetAction = $state<string | null>(null);
  let weeklyNudge = $state<{ title: string; message: string; dueDate: string } | null>(null);
  let lastUnlocked = false;
  let mainEl = $state<HTMLElement>();
  const current = $derived(screenById(app.screen));
  const whiteboardEditor = $derived(app.screen === "whiteboards" && app.whiteboardId != null);
  const mobileTabs = (["today", "planner", "todos", "schedule"] as ScreenId[]).map((id) => screenById(id));

  // Jump back to the top when the visible screen changes (route, project, habit or skill).
  $effect(() => {
    void app.screen;
    void app.projectId;
    void app.habitId;
    void app.skillId;
    void app.whiteboardId;
    if (mainEl) mainEl.scrollTop = 0;
  });

  // Close the mobile navigation drawer whenever the active screen changes.
  let lastScreen = app.screen;
  $effect(() => {
    if (app.screen !== lastScreen) {
      lastScreen = app.screen;
      mobileNavOpen = false;
    }
  });

  function openWeeklyNudge() {
    weeklyNudge = null;
    if (lock.status?.enabled && lock.status?.locked) return;
    void analysis.openReview("");
  }

  async function consumeSharedContent() {
    try {
      const shared = await AppService.ConsumeSharedContent();
      const texts = (shared?.texts ?? []).map((t) => (t ?? "").trim()).filter(Boolean);
      if (texts.length === 0) return;
      let text = texts.join("\n\n");
      const subject = (shared?.subject ?? "").trim();
      if (subject && !text.toLowerCase().includes(subject.toLowerCase())) {
        text = subject + "\n\n" + text;
      }
      app.openQuickCapture(text, "share");
    } catch {
      // Shared content is best-effort; leave the shell untouched on failure.
    }
  }

  function runWidgetAction(action: string) {
    if (action === "quick_capture") {
      app.openQuickCapture("", "widget");
    } else if (action === "open_habits") {
      app.navigate("habits");
    } else {
      app.navigate("today");
    }
  }

  function handleWidgetAction(action: string) {
    if (lock.status?.enabled && lock.status?.locked) {
      queuedWidgetAction = action;
      return;
    }
    runWidgetAction(action);
  }

  function onAndroidVisible() {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    if (lock.status?.enabled && lock.status?.locked) return;
    void consumeSharedContent();
  }

  function onkeydown(e: KeyboardEvent) {
    if (lock.status?.enabled && lock.status?.locked) return;
    if (e.key === "Escape" && mobileNavOpen) {
      mobileNavOpen = false;
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      app.paletteOpen = !app.paletteOpen;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "j") {
      e.preventDefault();
      app.toggleAiDrawer();
    }
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && (e.code === "Space" || e.key === " ")) {
      e.preventDefault();
      app.openQuickCapture();
    }
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === "l") {
      e.preventDefault();
      if (lock.status?.enabled && !lock.status?.locked) void lock.lock();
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
    void lock.init();
    void app.loadStatus();

    const updateNet = () => (netOnline = navigator.onLine);
    updateNet();
    window.addEventListener("online", updateNet);
    window.addEventListener("offline", updateNet);
    window.addEventListener("focus", onAndroidVisible);
    document.addEventListener("visibilitychange", onAndroidVisible);
    const offReminder = onReminder((e) => {
      const title = e.title || "Persona reminder";
      if (e.module === "weekly_review") {
        weeklyNudge = {
          title,
          message: e.message || "Reflect on this week and set your focus for next week.",
          dueDate: e.dueDate,
        };
        toasts.info(title);
        return;
      }
      toasts.info(e.message ? `${title}: ${e.message}` : title);
    });
    const offQuickCapture = onAppQuickCapture(() => {
      if (lock.status?.enabled && lock.status?.locked) return;
      app.openQuickCapture();
    });
    const offAndroidShare = onAndroidShareReceived(() => {
      if (lock.status?.enabled && lock.status?.locked) return;
      void consumeSharedContent();
    });
    const offAndroidWidget = onAndroidWidgetAction((e) => handleWidgetAction(e.action));
    const offUpdate = onUpdateAvailable((info) => {
      toasts.info(`Update ${info.latestVersion} available — open Settings → Desktop & updates`);
    });
    const offAutomation = onAutomationResult((e) => {
      if (e.run.trigger !== "manual" || e.deliverNotification) return;
      const name = e.automationName || e.run.automationName || "Automation";
      if (e.run.status === "ok") toasts.success(`${name} finished`);
      else if (e.run.status === "error") toasts.error(`${name}: ${e.run.error || "run failed"}`);
    });
    const offAi = ai.attachEvents();
    void ai.init();
    const offMcp = mcp.attachEvents();
    void mcp.init();
    const offAnalysis = analysis.attachEvents();
    const offSync = cloudSync.attachEvents();
    void cloudSync.load();
    const offBack = registerBackHandler(() => {
      if (mobileNavOpen) {
        mobileNavOpen = false;
        return true;
      }
      if (app.quickCaptureOpen) {
        app.quickCaptureOpen = false;
        return true;
      }
      if (app.paletteOpen) {
        app.paletteOpen = false;
        return true;
      }
      if (app.aiDrawerOpen) {
        app.aiDrawerOpen = false;
        return true;
      }
      if (app.whiteboardId != null) {
        app.closeWhiteboard();
        return true;
      }
      if (app.projectId != null) {
        app.closeProject();
        return true;
      }
      if (app.habitId != null) {
        app.closeHabit();
        return true;
      }
      if (app.skillId != null) {
        app.closeSkill();
        return true;
      }
      if (app.screen === "cleardata") {
        app.navigate("settings");
        return true;
      }
      return false;
    }, 0);
    return () => {
      window.removeEventListener("online", updateNet);
      window.removeEventListener("offline", updateNet);
      window.removeEventListener("focus", onAndroidVisible);
      document.removeEventListener("visibilitychange", onAndroidVisible);
      offReminder();
      offQuickCapture();
      offAndroidShare();
      offAndroidWidget();
      offUpdate();
      offAutomation();
      offAi();
      offMcp();
      offAnalysis();
      offSync();
      offBack();
    };
  });

  // When the app unlocks, process a widget tap queued behind the lock screen
  // and any Android share content received while locked.
  $effect(() => {
    const st = lock.status;
    if (!st) return;
    const unlocked = !(st.enabled && st.locked);
    if (unlocked && !lastUnlocked) {
      if (queuedWidgetAction) {
        const action = queuedWidgetAction;
        queuedWidgetAction = null;
        runWidgetAction(action);
      }
      void consumeSharedContent();
    }
    lastUnlocked = unlocked;
  });

  // Idle auto-lock: reset on user activity, then lock after the configured
  // number of minutes. Manual-only (0) never arms a timer.
  $effect(() => {
    const st = lock.status;
    if (!st?.enabled || st.locked || !st.autoLockMinutes || st.autoLockMinutes <= 0) return;
    const ms = st.autoLockMinutes * 60_000;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const arm = () => {
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => {
        void lock.lock();
      }, ms);
    };
    const events: (keyof WindowEventMap)[] = ["pointerdown", "keydown", "wheel", "touchstart"];
    for (const ev of events) window.addEventListener(ev, arm, { passive: true });
    const onVis = () => {
      if (!document.hidden) arm();
    };
    document.addEventListener("visibilitychange", onVis);
    arm();
    return () => {
      if (timer) clearTimeout(timer);
      for (const ev of events) window.removeEventListener(ev, arm);
      document.removeEventListener("visibilitychange", onVis);
    };
  });
</script>

<svelte:window {onkeydown} />

{#if lock.loading}
  <div class="app-shell flex items-center justify-center bg-bg text-[12px] text-muted">Unlocking Persona…</div>
{:else if lock.status?.locked}
  <LockScreen />
{:else}

<div class="app-shell flex min-h-0 bg-bg text-ink">
  <!-- Desktop sidebar (>= 900px) -->
  <aside class="hidden w-[248px] shrink-0 flex-col border-r border-line bg-surface min-[900px]:flex">
    <SidebarContent />
  </aside>

  <!-- Mobile navigation drawer (< 900px) -->
  {#if mobileNavOpen}
    <div class="fixed inset-0 z-50 flex min-[900px]:hidden">
      <button
        class="absolute inset-0 cursor-default bg-ink/40 backdrop-blur-sm"
        tabindex="-1"
        aria-label="Close navigation"
        onclick={() => (mobileNavOpen = false)}
      ></button>
      <div
        class="relative flex h-full w-[286px] max-w-[86vw] flex-col border-r border-line bg-surface shadow-pop"
        role="dialog"
        aria-modal="true"
        aria-label="Navigation"
      >
        <button
          class="icon-btn absolute right-3 top-4 z-10 !h-8 !w-8"
          aria-label="Close navigation"
          onclick={() => (mobileNavOpen = false)}
        >
          <X size={17} />
        </button>
        <SidebarContent onnavigate={() => (mobileNavOpen = false)} />
      </div>
    </div>
  {/if}

  <main class="relative min-h-0 min-w-0 flex-1 {whiteboardEditor ? 'overflow-hidden' : 'overflow-y-auto'}" bind:this={mainEl}>
    <!-- Desktop top bar -->
    {#if !whiteboardEditor}
      <div class="sticky top-0 z-20 hidden items-center justify-between gap-4 border-b border-line bg-bg/85 px-7 py-2.5 backdrop-blur min-[900px]:flex">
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
            class="inline-flex h-8 items-center gap-1.5 rounded-[7px] border border-line bg-surface px-2.5 text-xs font-medium text-ink2 transition hover:border-linestrong hover:text-ink"
            onclick={() => app.openQuickCapture()}
            title="Quick capture: turn one sentence into a task, event, habit or note (Ctrl+Shift+Space)"
          >
            <Zap size={13} class="text-accent" />
            <span>Capture</span>
          </button>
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
            v{app.status?.version ?? "0.2.0"}
          </span>
        </div>
      </div>

      <!-- Mobile top bar -->
      <div class="sticky top-0 z-20 flex items-center gap-2 border-b border-line bg-bg/90 px-3 py-2 backdrop-blur min-[900px]:hidden">
        <button class="icon-btn !h-9 !w-9 shrink-0" aria-label="Open navigation" onclick={() => (mobileNavOpen = true)}>
          <Menu size={18} />
        </button>
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <span class="truncate text-[13px] font-semibold tracking-[-0.01em] text-ink">{current?.label ?? "Persona"}</span>
          {#if !netOnline}
            <WifiOff size={13} class="shrink-0 text-warn" aria-label="Offline" />
          {/if}
        </div>
        <button class="icon-btn !h-9 !w-9 shrink-0" aria-label="Quick capture" onclick={() => app.openQuickCapture()}>
          <Zap size={17} class="text-accent" />
        </button>
        <button class="icon-btn !h-9 !w-9 shrink-0" aria-label="Search" onclick={() => (app.paletteOpen = true)}>
          <Search size={17} />
        </button>
        <button
          class="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-[7px] border border-accent/30 bg-accentsoft px-2.5 text-xs font-medium text-ink transition active:scale-95"
          onclick={() => app.toggleAiDrawer()}
          aria-label="Ask AI"
        >
          <Sparkles size={14} class="text-accent" />
          <span>Ask AI</span>
        </button>
      </div>
    {/if}

    {#if weeklyNudge}
      <div class="border-b border-accent/25 bg-accentsoft/80" role="status">
        <div class="mx-auto flex max-w-[1180px] flex-col gap-3 px-4 py-3 min-[480px]:px-5 min-[900px]:flex-row min-[900px]:items-center min-[900px]:px-7">
          <div class="flex min-w-0 flex-1 items-start gap-3 sm:items-center">
            <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-surface text-accent shadow-sm">
              <Sparkles size={15} />
            </span>
            <div class="min-w-0 flex-1">
              <div class="break-words text-[12.5px] font-semibold leading-snug text-ink">{weeklyNudge.title}</div>
              <div class="mt-0.5 break-words text-[11px] leading-snug text-muted">{weeklyNudge.message}{#if weeklyNudge.dueDate} · week ending {weeklyNudge.dueDate}{/if}</div>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2 min-[900px]:ml-auto">
            <button class="btn-accent !h-8 min-w-0 flex-1 !px-3 !text-xs min-[900px]:flex-none" onclick={() => openWeeklyNudge()}>
              Open weekly review
            </button>
            <button class="btn-ghost !h-8 !w-8 shrink-0 !px-0" aria-label="Dismiss weekly review reminder" onclick={() => (weeklyNudge = null)}>
              <X size={15} />
            </button>
          </div>
        </div>
      </div>
    {/if}

    {#if whiteboardEditor}
      <Whiteboards />
    {:else}
      <div class="screen-{app.screen} min-w-0 {app.screen === "notes" || app.screen === "bookmarks" || app.screen === "library"
        ? "w-full px-4 py-5 pb-24 min-[480px]:px-5 min-[900px]:px-7 min-[900px]:py-7 min-[900px]:pb-7"
        : "mx-auto max-w-[1180px] px-4 py-5 pb-24 min-[480px]:px-5 min-[900px]:px-7 min-[900px]:py-7 min-[900px]:pb-7"}">
        {#if app.screen === "today"}
          <Today />
        {:else if app.screen === "planner"}
          <Planner />
        {:else if app.screen === "focus"}
          <Focus />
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
        {:else if app.screen === "journal"}
          <Journal />
        {:else if app.screen === "goals"}
          <Goals />
        {:else if app.screen === "skills"}
          <Skills />
        {:else if app.screen === "notes"}
          <Notes />
        {:else if app.screen === "bookmarks"}
          <Bookmarks />
        {:else if app.screen === "library"}
          <Library />
        {:else if app.screen === "money"}
          <Money />
        {:else if app.screen === "business"}
          <Business />
        {:else if app.screen === "ai"}
          <Ai />
        {:else if app.screen === "automations"}
          <Automations />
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
        {:else if app.screen === "cleardata"}
          <ClearData />
        {:else}
          <ModulePlaceholder item={current} />
        {/if}
      </div>
    {/if}
  </main>

  <!-- Mobile bottom navigation (< 900px) -->
  {#if !whiteboardEditor}
    <nav
      class="fixed inset-x-0 bottom-0 z-30 flex items-stretch border-t border-line bg-surface/95 pb-[env(safe-area-inset-bottom)] shadow-[0_-4px_16px_rgba(23,24,26,0.06)] backdrop-blur min-[900px]:hidden"
      aria-label="Primary navigation"
    >
      {#each mobileTabs as tab (tab.id)}
        {@const Icon = tab.icon}
        <button
          class="flex h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[10px] font-medium transition
            {app.screen === tab.id ? 'text-accent' : 'text-muted active:text-ink'}"
          onclick={() => app.navigate(tab.id)}
          aria-current={app.screen === tab.id ? "page" : undefined}
        >
          <Icon size={19} strokeWidth={app.screen === tab.id ? 2.4 : 2} />
          <span>{tab.label === "Backup & Data" ? "Backup" : tab.label}</span>
        </button>
      {/each}
      <button
        class="flex h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[10px] font-medium {mobileNavOpen ? 'text-accent' : 'text-muted active:text-ink'}"
        onclick={() => (mobileNavOpen = true)}
        aria-label="More screens"
      >
        <LayoutGrid size={19} strokeWidth={2} />
        <span>More</span>
      </button>
    </nav>
  {/if}
</div>

<CommandPalette />
<QuickCapture />
<PrettySelectMenu />
{#if analysis.reviewOpen}<WeeklyReviewWizard />{/if}
<AiDrawer />
<ToastHost />

{/if}
