<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import * as AppService from "../../../bindings/persona/appservice";
  import { app } from "../stores/app.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    ArrowRight,
    Check,
    ClipboardCopy,
    Database,
    HardDrive,
    Info,
    Keyboard,
    Loader2,
    Moon,
    Palette,
    RefreshCw,
    Save,
    Server,
    Settings as SettingsIcon,
    Sun,
    Trash2,
    TriangleAlert,
    UserRound,
  } from "lucide-svelte";

  let profileName = $state("");
  let timezone = $state("");
  let weekStart = $state("monday");
  let currency = $state("USD");
  let loaded = $state(false);
  let saving = $state(false);
  let error = $state("");
  let copied = $state("");

  const shortcuts = [
    { keys: ["Ctrl", "Shift", "Space"], label: "Open Quick Capture from any screen (todo, event, habit or note in one sentence)" },
    { keys: ["Ctrl", "K"], label: "Open the command palette to jump to a screen or run an action" },
    { keys: ["/"], label: "Open search when you are not typing in a field" },
    { keys: ["Ctrl", "J"], label: "Open or close the quick AI drawer" },
    { keys: ["Esc"], label: "Close a modal, dialog, drawer or the command palette" },
    { keys: ["↑", "↓"], label: "Move through command palette results" },
    { keys: ["Enter"], label: "Run the selected command" },
  ];

  const serverRunning = $derived(app.status?.serverRunning ?? false);
  const version = $derived(app.status?.version ?? "0.1.0");
  const modules = $derived(app.status?.modules ?? []);

  onMount(() => {
    void load();
  });

  async function load() {
    error = "";
    try {
      const [raw] = await Promise.all([AppService.GetSettings(), app.loadStatus()]);
      const settings: Record<string, string | undefined> = raw ?? {};
      profileName = settings["profile_name"] ?? "";
      timezone = settings["timezone"] ?? "";
      weekStart = settings["week_start"] === "sunday" ? "sunday" : "monday";
      currency = (settings["currency"] || "USD").toUpperCase();
      loaded = true;
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function saveGeneral() {
    if (saving) return;
    const cur = currency.trim().toUpperCase();
    if (!/^[A-Z]{3}$/.test(cur)) {
      toasts.error("Currency must be a 3-letter code, for example USD or EUR");
      return;
    }
    saving = true;
    try {
      await AppService.SetSetting("profile_name", profileName.trim());
      await AppService.SetSetting("timezone", timezone.trim());
      await AppService.SetSetting("week_start", weekStart === "sunday" ? "sunday" : "monday");
      await AppService.SetSetting("currency", cur);
      currency = cur;
      await app.loadStatus();
      toasts.success("Settings saved");
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      saving = false;
    }
  }

  function copy(text: string, label: string) {
    if (!text) return;
    void navigator.clipboard
      .writeText(text)
      .then(() => {
        copied = label;
        toasts.success("Copied");
        setTimeout(() => {
          if (copied === label) copied = "";
        }, 1800);
      })
      .catch(() => toasts.error("Could not copy to the clipboard"));
  }
</script>

<PageHeader
  eyebrow="System"
  title="Settings"
  subtitle="Your profile, theme, local server, data folder, keyboard shortcuts and app information."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void load()}>
      <RefreshCw size={15} /> Refresh
    </button>
  {/snippet}
</PageHeader>

{#if error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</div>
{/if}

<div class="grid gap-4 lg:grid-cols-2">
  <!-- General -->
  <div class="card p-4">
    <div class="flex items-center gap-1.5">
      <UserRound size={15} class="text-accent" />
      <h3 class="text-[13px] font-semibold text-ink">General</h3>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">
      These values are used by the AI assistant context, reports and the Today greeting. They stay in your local database.
    </p>
    {#if !loaded}
      <p class="mt-4 flex items-center gap-2 text-xs text-muted"><Loader2 size={13} class="animate-spin" /> Loading settings…</p>
    {:else}
      <div class="mt-3 space-y-3">
        <div>
          <label class="label" for="settings-name">Your name</label>
          <input id="settings-name" class="input !h-9 text-xs" type="text" aria-label="Your name" placeholder="For example, Alex" bind:value={profileName} autocomplete="off" />
          <p class="mt-1 text-[11px] text-muted">Used in the greeting and the AI system prompt.</p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <div>
            <label class="label" for="settings-tz">Timezone</label>
            <input id="settings-tz" class="input !h-9 text-xs" type="text" aria-label="Timezone" placeholder="Local system timezone" bind:value={timezone} spellcheck="false" />
            <p class="mt-1 text-[11px] text-muted">IANA name, like Europe/Berlin. Empty uses the system timezone.</p>
          </div>
          <div>
            <label class="label" for="settings-currency">Currency</label>
            <input id="settings-currency" class="input !h-9 text-xs uppercase" type="text" aria-label="Currency" maxlength="3" bind:value={currency} spellcheck="false" />
            <p class="mt-1 text-[11px] text-muted">3-letter code, like USD or EUR.</p>
          </div>
        </div>
        <div>
          <span class="label" id="week-start-label">Week starts on</span>
          <div class="inline-flex items-center gap-1 rounded-[9px] border border-line bg-surface2/70 p-1" role="group" aria-labelledby="week-start-label">
            <button
              class="min-h-9 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {weekStart === 'monday' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
              onclick={() => (weekStart = "monday")}
            >Monday</button>
            <button
              class="min-h-9 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {weekStart === 'sunday' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
              onclick={() => (weekStart = "sunday")}
            >Sunday</button>
          </div>
        </div>
        <button class="btn-primary !h-8 !px-3 !text-xs" onclick={() => void saveGeneral()} disabled={saving}>
          {#if saving}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
          Save general settings
        </button>
      </div>
    {/if}
  </div>

  <!-- Appearance -->
  <div class="card p-4">
    <div class="flex items-center gap-1.5">
      <Palette size={15} class="text-violet" />
      <h3 class="text-[13px] font-semibold text-ink">Appearance</h3>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">Persona starts in light mode. Your choice is saved on this device.</p>
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => app.applyTheme(false)}>
        <Sun size={13} /> Light
      </button>
      <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => app.applyTheme(true)}>
        <Moon size={13} /> Dark
      </button>
      <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => app.toggleTheme()}>
        {#if app.dark}<Sun size={13} />{:else}<Moon size={13} />{/if}
        Toggle theme
      </button>
      <span class="chip-neutral">{app.dark ? "Dark mode on" : "Light mode on"}</span>
    </div>
    <div class="mt-4 grid gap-2 sm:grid-cols-3">
      <button class="rounded-lg border border-line bg-bg/40 px-3 py-2 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("ai")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">AI providers <ArrowRight size={12} class="text-muted" /></div>
        <div class="mt-0.5 text-[11px] text-muted">Providers, models and chats</div>
      </button>
      <button class="rounded-lg border border-line bg-bg/40 px-3 py-2 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("mcp")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">MCP & Tools <ArrowRight size={12} class="text-muted" /></div>
        <div class="mt-0.5 text-[11px] text-muted">Server token, read-only mode and clients</div>
      </button>
      <button class="rounded-lg border border-line bg-bg/40 px-3 py-2 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("backup")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">Backup & Data <ArrowRight size={12} class="text-muted" /></div>
        <div class="mt-0.5 text-[11px] text-muted">Folder, schedule, restore and export</div>
      </button>
    </div>
  </div>

  <!-- Local server -->
  <div class="card p-4">
    <div class="flex items-center gap-1.5">
      <Server size={15} class="text-teal" />
      <h3 class="text-[13px] font-semibold text-ink">Local server</h3>
    </div>
    {#if app.status && app.status.serverSupported === false}
      <p class="mt-1 text-xs leading-relaxed text-muted">
        The local loopback server is disabled on this platform so other apps on the device cannot reach Persona's MCP endpoint.
      </p>
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <span class="chip-neutral">Not available</span>
        <span class="text-[11.5px] text-muted">Local server and MCP endpoint are disabled on Android.</span>
      </div>
    {:else}
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Persona listens only on 127.0.0.1 for the MCP endpoint and health check. Start the app again after a port change.
      </p>
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <span class="chip-{serverRunning ? 'ok' : 'warn'}">{serverRunning ? "Listening" : "Not running"}</span>
        <span class="font-mono text-[11.5px] text-ink2">{app.status?.serverUrl || "—"}</span>
        <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => copy(app.status?.serverUrl ?? "", "server")}>
          {#if copied === "server"}<Check size={12} class="text-ok" />{:else}<ClipboardCopy size={12} />{/if} Copy
        </button>
      </div>
      <div class="mt-2 text-[11.5px] text-muted">MCP endpoint: <span class="font-mono text-ink2">{app.status?.mcpServerUrl || "—"}</span></div>
    {/if}
  </div>

  <!-- Data -->
  <div class="card p-4">
    <div class="flex items-center gap-1.5">
      <Database size={15} class="text-info" />
      <h3 class="text-[13px] font-semibold text-ink">Data</h3>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">All of your data stays on this machine in one data folder. Back it up from Backup & Data.</p>
    <div class="mt-3 space-y-2 text-[11.5px]">
      <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="flex items-center justify-between gap-2">
          <span class="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted"><HardDrive size={11} /> Data folder</span>
          <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => copy(app.status?.dataDir ?? "", "data")}>
            {#if copied === "data"}<Check size={11} class="text-ok" />{:else}<ClipboardCopy size={11} />{/if} Copy
          </button>
        </div>
        <div class="mt-1 break-all font-mono text-[10.5px] text-ink2">{app.status?.dataDir ?? "—"}</div>
      </div>
      <div class="grid gap-2 sm:grid-cols-2">
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Database</div>
          <div class="mt-0.5 break-all font-mono text-[10.5px] text-ink2">{app.status?.database ?? "—"}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Schema</div>
          <div class="mt-0.5 text-ink2">Version {app.status?.schemaVersion ?? "—"} · {modules.length} modules</div>
        </div>
      </div>
      <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
        <div class="flex items-center justify-between gap-2">
          <span class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Attachments folder</span>
          <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => copy(app.status?.attachmentsDir ?? "", "attach")}>
            {#if copied === "attach"}<Check size={11} class="text-ok" />{:else}<ClipboardCopy size={11} />{/if} Copy
          </button>
        </div>
        <div class="mt-1 break-all font-mono text-[10.5px] text-ink2">{app.status?.attachmentsDir ?? "—"}</div>
      </div>
    </div>
  </div>

  <!-- Keyboard shortcuts -->
  <div class="card p-4 lg:col-span-2">
    <div class="flex items-center gap-1.5">
      <Keyboard size={15} class="text-warn" />
      <h3 class="text-[13px] font-semibold text-ink">Keyboard shortcuts</h3>
    </div>
    <div class="mt-3 overflow-hidden rounded-xl border border-line">
      {#each shortcuts as s (s.label)}
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-3 py-2 last:border-b-0">
          <span class="text-xs text-ink2">{s.label}</span>
          <span class="flex shrink-0 items-center gap-1">
            {#each s.keys as k (k)}
              <span class="kbd">{k}</span>
            {/each}
          </span>
        </div>
      {/each}
    </div>
  </div>

  <!-- Danger zone -->
  <div class="card border-bad/30 p-4 lg:col-span-2">
    <div class="flex items-center gap-1.5">
      <TriangleAlert size={15} class="text-bad" />
      <h3 class="text-[13px] font-semibold text-bad">Danger zone</h3>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">
      Clear all data opens a separate page where you choose exactly which data to delete: projects, tasks, habits, notes, skills, schedule, business, whiteboards, AI chats, providers, MCP servers, reports, tags, logs, attachments, secrets or settings. Deleted data cannot be recovered.
    </p>
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <button class="btn !h-9 border border-bad/25 bg-badsoft !px-3 !text-xs !text-bad hover:border-bad/50" onclick={() => app.navigate("cleardata")}>
        <Trash2 size={13} /> Clear all data <ArrowRight size={12} />
      </button>
      <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => app.navigate("backup")}>
        Back up first
      </button>
    </div>
  </div>

  <!-- About -->
  <div class="card p-4 lg:col-span-2">
    <div class="flex items-center gap-1.5">
      <Info size={15} class="text-muted" />
      <h3 class="text-[13px] font-semibold text-ink">About</h3>
    </div>
    <div class="mt-3 flex flex-wrap items-center gap-x-6 gap-y-2 text-xs text-muted">
      <span class="flex items-center gap-1.5 font-medium text-ink"><SettingsIcon size={13} class="text-accent" /> Persona {version}</span>
      <span>AI Personal Management Software</span>
      <span>Local-first · no accounts · no telemetry</span>
    </div>
    <p class="mt-2 text-xs leading-relaxed text-muted">
      Built with Go, Wails v3, SQLite, Svelte 5 and Tailwind CSS. Modules: {modules.join(", ") || "—"}.
    </p>
  </div>
</div>
