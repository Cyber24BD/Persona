<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import * as AppService from "../../../bindings/persona/appservice";
  import * as DesktopService from "../../../bindings/persona/desktopservice";
  import * as JournalService from "../../../bindings/persona/journalservice";
  import * as AnalysisService from "../../../bindings/persona/analysisservice";
  import type { DesktopStatus } from "../../../bindings/persona/models";
  import type { UpdateInfo } from "../../../bindings/persona/internal/app/models";
  import { app } from "../stores/app.svelte";
  import { lock } from "../stores/lock.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    ArrowRight,
    BellRing,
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
    ShieldCheck,
    Lock as LockIcon,
    Monitor,
    Download,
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
  let pinBusy = $state(false);
  let pinError = $state("");
  let pinNew = $state("");
  let pinConfirm = $state("");
  let pinCurrent = $state("");
  let removePin = $state("");
  let desktop = $state<DesktopStatus | null>(null);
  let desktopBusy = $state(false);
  let desktopError = $state("");
  let updateInfo = $state<UpdateInfo | null>(null);
  let updateBusy = $state(false);
  let reminderState = $state({ loaded: false, journalEnabled: false, journalTime: "20:00", nudgeEnabled: false, nudgeDay: "saturday", nudgeTime: "17:00" });

  const shortcuts = [
    { keys: ["Ctrl", "Shift", "Space"], label: "Open Quick Capture from any screen (todo, event, habit or note in one sentence)" },
    { keys: ["Ctrl", "K"], label: "Open the command palette to jump to a screen or run an action" },
    { keys: ["/"], label: "Open search when you are not typing in a field" },
    { keys: ["Ctrl", "J"], label: "Open or close the quick AI drawer" },
    { keys: ["Ctrl", "Shift", "L"], label: "Lock the app now (when app lock is enabled)" },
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
      const [raw] = await Promise.all([AppService.GetSettings(), app.loadStatus(), lock.init()]);
      const settings: Record<string, string | undefined> = raw ?? {};
      profileName = settings["profile_name"] ?? "";
      timezone = settings["timezone"] ?? "";
      weekStart = settings["week_start"] === "sunday" ? "sunday" : "monday";
      currency = (settings["currency"] || "USD").toUpperCase();
      loaded = true;
      try {
        desktop = await DesktopService.Status();
      } catch {
        desktop = null;
      }
      await loadReminders();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function loadReminders() {
    let journalEnabled = false;
    let journalTime = "20:00";
    let nudgeEnabled = false;
    let nudgeDay = "saturday";
    let nudgeTime = "17:00";
    try {
      const js = await JournalService.GetSettings();
      journalEnabled = Boolean(js?.reminderEnabled);
      journalTime = js?.reminderTime || journalTime;
    } catch {
      // keep defaults
    }
    try {
      const sch = await AnalysisService.GetSchedule();
      nudgeEnabled = Boolean(sch?.weeklyNudgeEnabled);
      nudgeDay = sch?.weeklyNudgeDay || nudgeDay;
      nudgeTime = sch?.weeklyNudgeTime || nudgeTime;
    } catch {
      // keep defaults
    }
    reminderState = { loaded: true, journalEnabled, journalTime, nudgeEnabled, nudgeDay, nudgeTime };
  }

  function cap(s: string): string {
    return s ? s.charAt(0).toUpperCase() + s.slice(1) : s;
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

  function validPinPair(next: string, confirm: string): string {
    if (!/^\d{4,12}$/.test(next)) return "PIN must be 4 to 12 digits.";
    if (next !== confirm) return "PIN confirmation does not match.";
    return "";
  }

  async function enableLock() {
    pinError = "";
    const msg = validPinPair(pinNew, pinConfirm);
    if (msg) {
      pinError = msg;
      return;
    }
    pinBusy = true;
    try {
      await lock.setPin("", pinNew);
      pinNew = "";
      pinConfirm = "";
      toasts.success("App lock enabled");
    } catch (e) {
      pinError = errorMessage(e);
    } finally {
      pinBusy = false;
    }
  }

  async function changePin() {
    pinError = "";
    const msg = validPinPair(pinNew, pinConfirm);
    if (msg) {
      pinError = msg;
      return;
    }
    if (!pinCurrent) {
      pinError = "Enter your current PIN.";
      return;
    }
    pinBusy = true;
    try {
      await lock.setPin(pinCurrent, pinNew);
      pinCurrent = "";
      pinNew = "";
      pinConfirm = "";
      toasts.success("PIN updated");
    } catch (e) {
      pinError = errorMessage(e);
    } finally {
      pinBusy = false;
    }
  }

  async function removeLock() {
    pinError = "";
    if (!removePin) {
      pinError = "Enter your current PIN to remove app lock.";
      return;
    }
    pinBusy = true;
    try {
      await lock.clearPin(removePin);
      removePin = "";
      toasts.success("App lock removed");
    } catch (e) {
      pinError = errorMessage(e);
    } finally {
      pinBusy = false;
    }
  }

  async function changeTimeout(minutes: number) {
    pinError = "";
    try {
      await lock.setTimeout(minutes);
      toasts.success(minutes === 0 ? "Auto-lock set to manual only" : `Auto-lock set to ${minutes} minutes`);
    } catch (e) {
      pinError = errorMessage(e);
    }
  }

  async function lockNow() {
    try {
      await lock.lock();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function toggleAutostart() {
    if (!desktop || desktopBusy) return;
    desktopBusy = true;
    desktopError = "";
    try {
      desktop = await DesktopService.SetAutostart(!desktop.autostartEnabled);
      toasts.success(desktop.autostartEnabled ? "Persona will start on login" : "Start on login disabled");
    } catch (e) {
      desktopError = errorMessage(e);
      toasts.error(desktopError);
    } finally {
      desktopBusy = false;
    }
  }

  async function checkUpdates() {
    if (updateBusy) return;
    updateBusy = true;
    desktopError = "";
    try {
      updateInfo = await DesktopService.CheckForUpdates();
    } catch (e) {
      desktopError = errorMessage(e);
      updateInfo = null;
    } finally {
      updateBusy = false;
    }
  }

  function openRelease(url: string) {
    if (/^https:\/\//i.test(url)) {
      window.open(url, "_blank", "noopener,noreferrer");
    }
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

  <!-- Reminders -->
  <div class="card p-4 lg:col-span-2">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <BellRing size={15} class="text-warn" />
        <h3 class="text-[13px] font-semibold text-ink">Reminders &amp; nudges</h3>
      </div>
      <span class="chip-neutral">Native notifications + in-app alerts</span>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">
      Habit, journal and weekly review reminders are checked while Persona is running. On desktop they appear as system notifications; on Android they post when Persona is in the background. Each reminder fires at most once per day.
    </p>
    <div class="mt-3 grid gap-2 sm:grid-cols-3">
      <button type="button" class="rounded-lg border border-line bg-bg/40 px-3 py-2.5 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("habits")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">
          <span>Habit reminders</span><span class="chip-neutral !px-1.5 !py-0 !text-[10px]">Per habit</span>
        </div>
        <div class="mt-1 text-[11px] leading-snug text-muted">Set a time in each habit's edit form.</div>
      </button>
      <button type="button" class="rounded-lg border border-line bg-bg/40 px-3 py-2.5 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("journal")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">
          <span>Journal reminder</span>
          <span class={reminderState.journalEnabled ? "chip-ok !px-1.5 !py-0 !text-[10px]" : "chip-neutral !px-1.5 !py-0 !text-[10px]"}>
            {reminderState.loaded ? (reminderState.journalEnabled ? `On · ${reminderState.journalTime}` : "Off") : "…"}
          </span>
        </div>
        <div class="mt-1 text-[11px] leading-snug text-muted">Shown in Journal → Settings.</div>
      </button>
      <button type="button" class="rounded-lg border border-line bg-bg/40 px-3 py-2.5 text-left text-xs transition hover:border-linestrong" onclick={() => app.navigate("updates")}>
        <div class="flex items-center justify-between gap-2 font-medium text-ink">
          <span>Weekly review nudge</span>
          <span class={reminderState.nudgeEnabled ? "chip-ok !px-1.5 !py-0 !text-[10px]" : "chip-neutral !px-1.5 !py-0 !text-[10px]"}>
            {reminderState.loaded ? (reminderState.nudgeEnabled ? `${cap(reminderState.nudgeDay)} · ${reminderState.nudgeTime}` : "Off") : "…"}
          </span>
        </div>
        <div class="mt-1 text-[11px] leading-snug text-muted">Shown in Updates → Schedule.</div>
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

  <!-- App lock -->
  <div class="card p-4 lg:col-span-2">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <ShieldCheck size={15} class="text-ok" />
        <h3 class="text-[13px] font-semibold text-ink">App lock</h3>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="chip-{lock.status?.enabled ? 'ok' : 'neutral'}">{lock.status?.enabled ? "Enabled" : "Off"}</span>
        {#if lock.status?.enabled}<span class="chip-neutral">Auto-lock: {lock.status?.autoLockMinutes === 0 ? "Manual only" : `${lock.status?.autoLockMinutes} min`}</span>{/if}
      </div>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-muted">
      Optional PIN screen lock for this device. The PIN is hashed with a random salt and kept in the OS keychain or Android Keystore-backed storage — never in the database, backups, logs or Cloud Sync. This locks the app screen; it is not database encryption.
    </p>
    {#if pinError}
      <div class="mt-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{pinError}</div>
    {/if}
    {#if !lock.status?.enabled}
      <div class="mt-3 grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="lock-new-pin">New PIN</label>
          <input id="lock-new-pin" class="input !h-9 text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="4–12 digits" bind:value={pinNew} />
        </div>
        <div>
          <label class="label" for="lock-confirm-pin">Confirm PIN</label>
          <input id="lock-confirm-pin" class="input !h-9 text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="Repeat your PIN" bind:value={pinConfirm} />
        </div>
      </div>
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void enableLock()} disabled={pinBusy}>
          {#if pinBusy}<Loader2 size={13} class="animate-spin" />{:else}<LockIcon size={13} />{/if} Enable app lock
        </button>
        <span class="text-[11px] text-muted">Avoid 1234, repeated digits or sequences.</span>
      </div>
    {:else}
      <div class="mt-3 grid gap-4 lg:grid-cols-3">
        <div>
          <span class="label">Auto-lock after inactivity</span>
          <select
            class="input !h-9 text-xs"
            aria-label="Auto-lock timeout"
            value={lock.status?.autoLockMinutes ?? 5}
            onchange={(e) => void changeTimeout(Number((e.currentTarget as HTMLSelectElement).value))}
          >
            {#each [0, 1, 5, 15, 30, 60] as m (m)}
              <option value={m}>{m === 0 ? "Manual lock only" : `${m} minute${m === 1 ? "" : "s"}`}</option>
            {/each}
          </select>
          <p class="mt-1 text-[11px] text-muted">Activity resets the timer. Screen is hidden immediately when locked.</p>
          <button class="btn-secondary !mt-2 !h-8 !px-3 !text-xs" onclick={() => void lockNow()}>
            <LockIcon size={13} /> Lock now
          </button>
        </div>

        <div>
          <span class="label">Change PIN</span>
          <div class="space-y-2">
            <input class="input !h-9 text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="Current PIN" aria-label="Current PIN" bind:value={pinCurrent} />
            <div class="grid gap-2 sm:grid-cols-2">
              <input class="input !h-9 text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="New PIN" aria-label="New PIN" bind:value={pinNew} />
              <input class="input !h-9 text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="Confirm new PIN" aria-label="Confirm new PIN" bind:value={pinConfirm} />
            </div>
            <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void changePin()} disabled={pinBusy}>
              <LockIcon size={13} /> Update PIN
            </button>
          </div>
        </div>

        <div>
          <span class="label">Remove app lock</span>
          <div class="flex flex-wrap items-center gap-2">
            <input class="input !h-9 max-w-[170px] text-xs" type="password" inputmode="numeric" maxlength="12" autocomplete="off" placeholder="Current PIN" aria-label="Current PIN to remove app lock" bind:value={removePin} />
            <button class="btn-danger !h-9 border border-bad/25 bg-badsoft !px-3" onclick={() => void removeLock()} disabled={pinBusy}>
              Remove
            </button>
          </div>
          <p class="mt-1 text-[11px] text-muted">Requires the current PIN. Clearing stored secrets in Clear all data also removes app lock.</p>
        </div>
      </div>
    {/if}
  </div>

  <!-- Desktop & updates -->
  <div class="card p-4 lg:col-span-2">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <Monitor size={15} class="text-info" />
        <h3 class="text-[13px] font-semibold text-ink">Desktop & updates</h3>
      </div>
      {#if desktop?.desktop}
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="chip-{desktop.tray ? 'ok' : 'neutral'}">{desktop.tray ? "Tray active" : "Tray unavailable"}</span>
          <span class="chip-neutral">Global hotkey: {desktop.globalHotkey || "Ctrl+Shift+Space"}</span>
        </div>
      {/if}
    </div>
    {#if !desktop}
      <p class="mt-2 text-xs text-muted">Desktop shell status unavailable on this platform.</p>
    {:else if !desktop.desktop}
      <p class="mt-1 text-xs leading-relaxed text-muted">System tray, start-on-login, global Quick Capture hotkey and the update check are available on Windows and Linux desktop builds. On Android, Quick Capture is in the top bar.</p>
    {:else}
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Persona adds a system tray icon (Show, Quick Capture, Quit), a global <span class="kbd">Ctrl+Shift+Space</span> Quick Capture shortcut, and checks GitHub Releases shortly after start. Updates are informational — open the release page or download the new build from your browser.
      </p>
      {#if desktopError}
        <div class="mt-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{desktopError}</div>
      {/if}
      <div class="mt-3 flex flex-wrap items-center gap-2">
        {#if desktop.autostartSupported}
          <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void toggleAutostart()} disabled={desktopBusy}>
            {#if desktop.autostartEnabled}<Check size={13} class="text-ok" />{:else}<Monitor size={13} />{/if}
            {desktop.autostartEnabled ? "Disable start on login" : "Start Persona on login"}
          </button>
          <span class="chip-{desktop.autostartEnabled ? 'ok' : 'neutral'}">{desktop.autostartEnabled ? "Enabled" : "Off"}</span>
        {/if}
        <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void checkUpdates()} disabled={updateBusy}>
          {#if updateBusy}<Loader2 size={13} class="animate-spin" />{:else}<RefreshCw size={13} />{/if}
          Check for updates
        </button>
        <span class="text-[11px] text-muted">Current version {desktop.currentVersion}</span>
      </div>
      {#if updateInfo}
        {#if updateInfo.updateAvailable}
          <div class="mt-3 rounded-lg border border-accent/30 bg-accentsoft/50 p-3">
            <div class="flex flex-wrap items-center gap-2">
              <span class="chip-accent">Update available · v{updateInfo.latestVersion}</span>
              <span class="text-[11px] text-muted">Current v{updateInfo.currentVersion}</span>
            </div>
            {#if updateInfo.notes}
              <p class="mt-2 line-clamp-3 whitespace-pre-wrap text-[11.5px] leading-relaxed text-ink2">{updateInfo.notes}</p>
            {/if}
            <div class="mt-2.5 flex flex-wrap items-center gap-2">
              {#if updateInfo.downloadUrl}
                <button class="btn-accent btn-sm" onclick={() => openRelease(updateInfo!.downloadUrl)}>
                  <Download size={13} /> Download {updateInfo.assetName || "update"}
                </button>
              {/if}
              {#if updateInfo.releaseUrl}
                <button class="btn-secondary btn-sm" onclick={() => openRelease(updateInfo!.releaseUrl)}>Open release page</button>
              {/if}
            </div>
          </div>
        {:else if updateInfo.error}
          <div class="mt-3 rounded-lg border border-warn/30 bg-warnsoft px-3 py-2 text-xs text-warn">{updateInfo.error}</div>
        {:else}
          <div class="mt-3 rounded-lg border border-ok/25 bg-oksoft px-3 py-2 text-xs text-ok">
            You are up to date (v{updateInfo.currentVersion}).
          </div>
        {/if}
      {/if}
    {/if}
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
      Clear all data opens a separate page where you choose exactly which data to delete: projects, tasks, habits, journal entries, goals, notes, skills, schedule, business, whiteboards, AI chats, providers, MCP servers, reports, tags, logs, attachments, secrets (including the app lock PIN) or settings. Deleted data cannot be recovered.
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
