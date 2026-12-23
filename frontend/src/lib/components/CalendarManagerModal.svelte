<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { focusOnMount } from "../actions";
  import * as ScheduleService from "../../../bindings/persona/scheduleservice";
  import type {
    CalendarAccount,
    CalendarBook,
    CalendarSyncSummary,
    CalDAVCalendarChoice,
    GoogleCalendarChoice,
    GoogleOAuthStatus,
  } from "../../../bindings/persona/internal/modules/schedule/models";
  import { calendarColors } from "../schedule";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Plus,
    Pencil,
    Trash2,
    RefreshCw,
    Lock,
    Check,
    ChevronLeft,
    AlertTriangle,
    Rss,
    CalendarDays,
    Cloud,
    KeyRound,
    Globe,
    LogIn,
    Loader2,
    ShieldCheck,
    Eye,
    EyeOff,
    Unplug,
  } from "lucide-svelte";

  let {
    onclose,
    onchanged,
  }: {
    onclose: () => void;
    onchanged?: () => void;
  } = $props();

  type Mode = "list" | "add-local" | "add-ics" | "add-google" | "add-caldav" | "edit" | "edit-account";

  let books = $state<CalendarBook[]>([]);
  let accounts = $state<CalendarAccount[]>([]);
  let loading = $state(true);
  let mode = $state<Mode>("list");
  let editing = $state<CalendarBook | null>(null);
  let editingAccount = $state<CalendarAccount | null>(null);
  let error = $state("");
  let formError = $state("");
  let saving = $state(false);
  let busyId = $state<number | null>(null);
  let deleting = $state<CalendarBook | null>(null);
  let deleteBusy = $state(false);

  let name = $state("");
  let color = $state(calendarColors[0]);
  let url = $state("");
  let refreshMinutes = $state(60);
  let visible = $state(true);

  // Google OAuth / calendar selection
  let googleStatus = $state<GoogleOAuthStatus | null>(null);
  let googleClientId = $state("");
  let googleClientSecret = $state("");
  let googleConnected = $state(false);
  let googleEmail = $state("");
  let googleError = $state("");
  let googleBusy = $state(false);
  let googleConnecting = $state(false);
  let googleCalendars = $state<GoogleCalendarChoice[]>([]);
  let googleLoadingCalendars = $state(false);
  let selectedGoogleId = $state("");
  let googlePoll: ReturnType<typeof setInterval> | undefined;

  // CalDAV
  let caldavUrl = $state("");
  let caldavUsername = $state("");
  let caldavPassword = $state("");
  let caldavShowPassword = $state(false);
  let caldavChoices = $state<CalDAVCalendarChoice[]>([]);
  let caldavDiscovering = $state(false);
  let selectedCalDAVUrl = $state("");

  // Account edit
  let accountSyncEnabled = $state(true);
  let accountUsername = $state("");
  let accountPassword = $state("");

  const refreshChoices = $derived.by(() => {
    const base = [
      { value: 15, label: "Every 15 minutes" },
      { value: 30, label: "Every 30 minutes" },
      { value: 60, label: "Every hour" },
      { value: 180, label: "Every 3 hours" },
      { value: 360, label: "Every 6 hours" },
      { value: 720, label: "Every 12 hours" },
      { value: 1440, label: "Every day" },
    ];
    if (!base.some((o) => o.value === refreshMinutes)) {
      base.push({ value: refreshMinutes, label: `Every ${refreshMinutes} minutes` });
      base.sort((a, b) => a.value - b.value);
    }
    return base;
  });

  const localCount = $derived(books.filter((b) => b.kind === "local").length);
  const icsCount = $derived(books.filter((b) => b.kind === "ics").length);
  const syncCount = $derived(books.filter((b) => b.kind === "google" || b.kind === "caldav").length);

  onMount(() => {
    void load();
  });

  onDestroy(() => {
    stopGooglePoll();
  });

  function accountForBook(bookId: number): CalendarAccount | null {
    return accounts.find((a) => a.bookId === bookId) ?? null;
  }

  async function load(silent = false) {
    if (!silent) loading = true;
    try {
      const [list, accs] = await Promise.all([ScheduleService.ListCalendarBooks(), ScheduleService.ListCalendarAccounts()]);
      books = list ?? [];
      accounts = accs ?? [];
    } catch (e) {
      error = errorMessage(e);
      if (!silent) books = [];
    } finally {
      loading = false;
    }
  }

  function nextColor(): string {
    const used = new Set(books.map((b) => b.color.toLowerCase()));
    return calendarColors.find((c) => !used.has(c.toLowerCase())) ?? calendarColors[books.length % calendarColors.length];
  }

  function clearForm() {
    formError = "";
    googleError = "";
  }

  function stopGooglePoll() {
    if (googlePoll) {
      clearInterval(googlePoll);
      googlePoll = undefined;
    }
  }

  function cleanupPendingGoogle() {
    if (googleConnecting) {
      googleConnecting = false;
      void ScheduleService.CancelGoogleOAuth();
    }
    stopGooglePoll();
  }

  function handleClose() {
    if (saving || deleteBusy) return;
    cleanupPendingGoogle();
    onclose();
  }

  function openAddLocal() {
    error = "";
    clearForm();
    editing = null;
    editingAccount = null;
    name = "";
    color = nextColor();
    visible = true;
    mode = "add-local";
  }

  function openAddICS() {
    error = "";
    clearForm();
    editing = null;
    editingAccount = null;
    name = "";
    url = "";
    color = nextColor();
    refreshMinutes = 60;
    visible = true;
    mode = "add-ics";
  }

  function openAddGoogle() {
    cleanupPendingGoogle();
    error = "";
    clearForm();
    editing = null;
    editingAccount = null;
    name = "";
    color = "#2856b8";
    refreshMinutes = 15;
    visible = true;
    googleClientSecret = "";
    googleConnected = false;
    googleEmail = "";
    googleCalendars = [];
    selectedGoogleId = "";
    mode = "add-google";
    void refreshGoogleStatus(true);
  }

  function openAddCalDAV() {
    cleanupPendingGoogle();
    error = "";
    clearForm();
    editing = null;
    editingAccount = null;
    name = "";
    color = "#0f7a7a";
    refreshMinutes = 15;
    visible = true;
    caldavUrl = "";
    caldavUsername = "";
    caldavPassword = "";
    caldavShowPassword = false;
    caldavChoices = [];
    selectedCalDAVUrl = "";
    mode = "add-caldav";
  }

  function openEdit(b: CalendarBook) {
    error = "";
    clearForm();
    const acc = accountForBook(b.id);
    if ((b.kind === "google" || b.kind === "caldav") && acc) {
      openEditAccount(acc);
      return;
    }
    editing = b;
    editingAccount = null;
    name = b.name;
    color = b.color || calendarColors[0];
    url = b.subscription?.url ?? "";
    refreshMinutes = b.subscription?.refreshMinutes || 60;
    visible = b.visible;
    mode = "edit";
  }

  function openEditAccount(acc: CalendarAccount) {
    error = "";
    clearForm();
    const book = books.find((b) => b.id === acc.bookId);
    editing = null;
    editingAccount = acc;
    name = acc.name;
    color = acc.color || (acc.provider === "google" ? "#2856b8" : "#0f7a7a");
    refreshMinutes = acc.refreshMinutes || 15;
    visible = book?.visible ?? true;
    accountSyncEnabled = acc.syncEnabled;
    accountUsername = acc.username ?? "";
    accountPassword = "";
    mode = "edit-account";
  }

  function backToList() {
    cleanupPendingGoogle();
    clearForm();
    mode = "list";
    editing = null;
    editingAccount = null;
    void load(true);
  }

  async function refreshGoogleStatus(initial = false) {
    try {
      const st = await ScheduleService.GoogleOAuthStatus();
      googleStatus = st;
      if (initial) {
        googleClientId = st.clientId || "";
        if (st.error) googleError = st.error;
      }
      googleConnected = st.connected;
      googleEmail = st.email || "";
      if (st.error) {
        googleError = st.error;
        googleConnecting = false;
        stopGooglePoll();
      } else if (st.connected && googleConnecting) {
        googleConnecting = false;
        stopGooglePoll();
        toasts.success(st.email ? `Google connected as ${st.email}` : "Google Calendar connected");
        await loadGoogleCalendars();
      } else if (st.connected && googleCalendars.length === 0 && mode === "add-google") {
        await loadGoogleCalendars();
      } else if (!st.pending && googleConnecting) {
        googleConnecting = false;
        stopGooglePoll();
      }
    } catch (e) {
      if (!initial) return;
      googleError = errorMessage(e);
    }
  }

  function startGooglePoll() {
    stopGooglePoll();
    googlePoll = setInterval(() => {
      void refreshGoogleStatus(false);
    }, 900);
  }

  async function loadGoogleCalendars() {
    googleLoadingCalendars = true;
    try {
      const list = (await ScheduleService.GoogleCalendarList()) ?? [];
      googleCalendars = list;
      if (!selectedGoogleId) {
        const pick = list.find((c) => c.primary) ?? list[0];
        if (pick) selectGoogleChoice(pick);
      }
    } catch (e) {
      googleError = errorMessage(e);
    } finally {
      googleLoadingCalendars = false;
    }
  }

  function selectGoogleChoice(c: GoogleCalendarChoice) {
    selectedGoogleId = c.id;
    name = c.summary;
    color = /^#[0-9a-fA-F]{6}$/.test(c.color) ? c.color : "#2856b8";
  }

  async function connectGoogle() {
    if (googleBusy || googleConnecting) return;
    googleError = "";
    const clientId = googleClientId.trim();
    const clientSecret = googleClientSecret.trim();
    if (!clientId) {
      googleError = "Enter your Google OAuth client ID first.";
      return;
    }
    const st = googleStatus ?? (await ScheduleService.GoogleOAuthStatus());
    googleStatus = st;
    if (!clientSecret && (!st.clientConfigured || st.clientId !== clientId)) {
      googleError = "Enter your Google OAuth client secret first.";
      return;
    }
    googleBusy = true;
    try {
      if (!st.clientConfigured || st.clientId !== clientId || clientSecret !== "") {
        await ScheduleService.SaveGoogleOAuthClient(clientId, clientSecret);
      }
      await ScheduleService.BeginGoogleOAuth();
      googleClientSecret = "";
      googleConnecting = true;
      startGooglePoll();
      void refreshGoogleStatus(false);
    } catch (e) {
      googleError = errorMessage(e);
    } finally {
      googleBusy = false;
    }
  }

  async function disconnectGoogle() {
    if (googleBusy) return;
    googleBusy = true;
    googleError = "";
    try {
      await ScheduleService.DisconnectGoogle();
      googleStatus = await ScheduleService.GoogleOAuthStatus();
      googleConnected = false;
      googleEmail = "";
      googleCalendars = [];
      selectedGoogleId = "";
      onchanged?.();
      toasts.success("Google account disconnected");
    } catch (e) {
      googleError = errorMessage(e);
    } finally {
      googleBusy = false;
    }
  }

  async function discoverCalDAV() {
    if (caldavDiscovering) return;
    formError = "";
    if (!caldavUrl.trim()) {
      formError = "Enter the CalDAV server or calendar URL first.";
      return;
    }
    if (!caldavUsername.trim() || !caldavPassword) {
      formError = "Enter the CalDAV username and password or app password to find calendars.";
      return;
    }
    caldavDiscovering = true;
    try {
      const list = (await ScheduleService.DiscoverCalDAV(caldavUrl.trim(), caldavUsername.trim(), caldavPassword)) ?? [];
      caldavChoices = list;
      if (list.length > 0) selectCalDAVChoice(list[0]);
      else formError = "No calendars were found at that URL.";
    } catch (e) {
      caldavChoices = [];
      formError = errorMessage(e);
    } finally {
      caldavDiscovering = false;
    }
  }

  function selectCalDAVChoice(c: CalDAVCalendarChoice) {
    selectedCalDAVUrl = c.url;
    caldavUrl = c.url;
    name = c.name || name;
    color = /^#[0-9a-fA-F]{6}$/.test(c.color) ? c.color : "#0f7a7a";
  }

  async function saveLocal(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    formError = "";
    if (!name.trim()) {
      formError = "Calendar name is required.";
      return;
    }
    saving = true;
    try {
      const wasEdit = mode === "edit";
      if (wasEdit && editing) {
        await ScheduleService.UpdateCalendarBook({
          id: editing.id,
          name: name.trim(),
          color,
          visible,
        });
        toasts.success("Calendar saved");
      } else {
        await ScheduleService.CreateCalendarBook({
          id: 0,
          name: name.trim(),
          color,
          visible: true,
        });
        toasts.success("Calendar created");
      }
      onchanged?.();
      backToList();
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function saveICS(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    formError = "";
    if (!name.trim()) {
      formError = "Subscription name is required.";
      return;
    }
    if (!url.trim()) {
      formError = "ICS URL is required.";
      return;
    }
    if (!Number.isFinite(Number(refreshMinutes))) {
      formError = "Refresh interval must be a number of minutes.";
      return;
    }
    saving = true;
    try {
      const wasEdit = mode === "edit";
      let saved: CalendarBook;
      if (wasEdit && editing) {
        saved = await ScheduleService.UpdateICSSubscription({
          bookId: editing.id,
          name: name.trim(),
          color,
          visible,
          url: url.trim(),
          refreshMinutes: Math.round(Number(refreshMinutes)),
        });
      } else {
        saved = await ScheduleService.AddICSSubscription({
          name: name.trim(),
          color,
          url: url.trim(),
          refreshMinutes: Math.round(Number(refreshMinutes)),
        });
      }
      if (saved.subscription?.lastError) {
        toasts.error("Saved, but the first sync failed. Check the error and retry.");
      } else {
        toasts.success(wasEdit ? "Subscription saved" : "ICS calendar added and synced");
      }
      onchanged?.();
      backToList();
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function saveGoogle(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    googleError = "";
    if (!googleConnected || !googleStatus?.connected) {
      googleError = "Connect your Google account before adding a calendar.";
      return;
    }
    if (!selectedGoogleId) {
      googleError = "Choose a Google calendar to sync.";
      return;
    }
    const choice = googleCalendars.find((c) => c.id === selectedGoogleId);
    saving = true;
    try {
      const acc = await ScheduleService.CreateCalendarAccount({
        provider: "google",
        name: name.trim() || choice?.summary || "Google Calendar",
        calendarId: selectedGoogleId,
        serverUrl: "",
        username: "",
        password: "",
        color,
        syncEnabled: true,
        refreshMinutes: Math.round(Number(refreshMinutes)) || 15,
      });
      if (acc.lastError) {
        toasts.error("Added, but the first sync failed. Check the error in Calendars and retry.");
      } else {
        toasts.success("Google calendar added and synced");
      }
      onchanged?.();
      backToList();
    } catch (err) {
      googleError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function saveCalDAV(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    formError = "";
    if (!caldavUrl.trim()) {
      formError = "CalDAV calendar URL is required.";
      return;
    }
    if (!caldavUsername.trim()) {
      formError = "CalDAV username is required.";
      return;
    }
    if (!caldavPassword) {
      formError = "CalDAV password or app password is required.";
      return;
    }
    if (!Number.isFinite(Number(refreshMinutes))) {
      formError = "Refresh interval must be a number of minutes.";
      return;
    }
    saving = true;
    try {
      const chosenUrl = selectedCalDAVUrl && caldavChoices.length > 0 ? selectedCalDAVUrl : caldavUrl.trim();
      const acc = await ScheduleService.CreateCalendarAccount({
        provider: "caldav",
        name: name.trim() || (caldavChoices.find((c) => c.url === chosenUrl)?.name ?? ""),
        calendarId: "",
        serverUrl: chosenUrl,
        username: caldavUsername.trim(),
        password: caldavPassword,
        color,
        syncEnabled: true,
        refreshMinutes: Math.round(Number(refreshMinutes)) || 15,
      });
      if (acc.lastError) {
        toasts.error("Added, but the first sync failed. Check the error in Calendars and retry.");
      } else {
        toasts.success("CalDAV calendar added and synced");
      }
      onchanged?.();
      backToList();
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  async function saveAccount(e?: Event) {
    e?.preventDefault();
    if (saving || !editingAccount) return;
    formError = "";
    if (!name.trim()) {
      formError = "Calendar name is required.";
      return;
    }
    if (editingAccount.provider === "caldav" && !accountUsername.trim()) {
      formError = "CalDAV username is required.";
      return;
    }
    saving = true;
    try {
      const acc = editingAccount;
      await ScheduleService.UpdateCalendarAccount({
        id: acc.id,
        name: name.trim(),
        color,
        username: acc.provider === "caldav" ? accountUsername.trim() : "",
        password: acc.provider === "caldav" ? accountPassword : "",
        syncEnabled: accountSyncEnabled,
        refreshMinutes: Math.round(Number(refreshMinutes)) || 15,
      });
      const book = books.find((b) => b.id === acc.bookId);
      if (book) {
        await ScheduleService.UpdateCalendarBook({
          id: book.id,
          name: name.trim(),
          color,
          visible,
        });
      }
      toasts.success("Sync connection saved");
      onchanged?.();
      backToList();
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  function submitForm(e: Event) {
    switch (mode) {
      case "add-local":
      case "edit":
        void saveLocal(e);
        break;
      case "add-ics":
        void saveICS(e);
        break;
      case "add-google":
        void saveGoogle(e);
        break;
      case "add-caldav":
        void saveCalDAV(e);
        break;
      case "edit-account":
        void saveAccount(e);
        break;
    }
  }

  function canSubmit(): boolean {
    if (saving) return false;
    switch (mode) {
      case "add-local":
        return Boolean(name.trim());
      case "add-ics":
        return Boolean(name.trim() && url.trim());
      case "edit":
        return editing?.kind === "ics"
          ? Boolean(name.trim() && url.trim())
          : Boolean(name.trim());
      case "add-google":
        return Boolean(googleConnected && selectedGoogleId && !googleConnecting);
      case "add-caldav":
        return Boolean(caldavUrl.trim() && caldavUsername.trim() && caldavPassword);
      case "edit-account":
        return Boolean(name.trim() && (editingAccount?.provider !== "caldav" || accountUsername.trim()));
      default:
        return false;
    }
  }

  async function toggleVisible(b: CalendarBook) {
    if (busyId != null) return;
    error = "";
    busyId = b.id;
    try {
      if (b.kind === "ics" && b.subscription) {
        await ScheduleService.UpdateICSSubscription({
          bookId: b.id,
          name: b.name,
          color: b.color,
          visible: !b.visible,
          url: b.subscription.url,
          refreshMinutes: b.subscription.refreshMinutes,
        });
      } else {
        await ScheduleService.UpdateCalendarBook({
          id: b.id,
          name: b.name,
          color: b.color,
          visible: !b.visible,
        });
      }
      onchanged?.();
      await load(true);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busyId = null;
    }
  }

  function syncToast(sum: CalendarSyncSummary) {
    const parts: string[] = [];
    if (sum.pulled > 0) parts.push(`${sum.pulled} pulled`);
    if (sum.pushed > 0) parts.push(`${sum.pushed} pushed`);
    if (sum.deletedLocal > 0) parts.push(`${sum.deletedLocal} removed locally`);
    if (sum.deletedRemote > 0) parts.push(`${sum.deletedRemote} removed remotely`);
    if (sum.conflicts > 0) parts.push(`${sum.conflicts} conflict${sum.conflicts === 1 ? "" : "s"} resolved`);
    if (parts.length === 0) toasts.success("Calendar is up to date");
    else toasts.success(`Synced: ${parts.join(" · ")}`);
    if (sum.conflicts > 0 && sum.conflictTitles && sum.conflictTitles.length > 0) {
      toasts.info(`Newer edit won: ${sum.conflictTitles.join(", ")}`);
    }
  }

  async function syncBook(b: CalendarBook) {
    if (busyId != null) return;
    error = "";
    busyId = b.id;
    try {
      if (b.kind === "ics") {
        const updated = await ScheduleService.SyncICSSubscription(b.id);
        if (updated.subscription?.lastError) {
          toasts.error(errorMessage(updated.subscription.lastError));
        } else {
          toasts.success(`"${b.name}" synced`);
        }
      } else {
        const sum = await ScheduleService.SyncCalendarBook(b.id);
        if (sum.error) toasts.error(sum.error);
        else syncToast(sum);
      }
      onchanged?.();
      await load(true);
    } catch (e) {
      error = errorMessage(e);
      toasts.error(errorMessage(e));
      onchanged?.();
      await load(true);
    } finally {
      busyId = null;
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const label = deleting.name;
      const acc = accountForBook(deleting.id);
      const wasICS = deleting.kind === "ics";
      const wasSynced = Boolean(acc);
      if (acc) {
        await ScheduleService.DeleteCalendarAccount(acc.id, true);
      } else {
        await ScheduleService.DeleteCalendarBook(deleting.id);
      }
      deleting = null;
      toasts.success(wasSynced ? `"${label}" disconnected and removed locally` : wasICS ? `"${label}" unsubscribed` : `"${label}" deleted`);
      onchanged?.();
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function syncSummary(b: CalendarBook): string {
    if (b.kind === "ics") {
      const sub = b.subscription;
      if (!sub) return "";
      if (!sub.lastSyncedAt) return "Not synced yet";
      const d = new Date(sub.lastSyncedAt);
      if (isNaN(d.getTime())) return `Synced ${sub.lastSyncedAt}`;
      return `Synced ${d.toLocaleDateString(undefined, { month: "short", day: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })}`;
    }
    const acc = accountForBook(b.id);
    if (!acc) return "";
    if (!acc.lastSyncedAt) return "Not synced yet";
    const d = new Date(acc.lastSyncedAt);
    if (isNaN(d.getTime())) return `Synced ${acc.lastSyncedAt}`;
    return `Synced ${d.toLocaleDateString(undefined, { month: "short", day: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })}`;
  }

  function providerLabel(kind: string): string {
    return kind === "google" ? "Google" : kind === "caldav" ? "CalDAV" : kind === "ics" ? "ICS" : "Local";
  }

  const modalTitle = $derived(
    mode === "add-local"
      ? "Add calendar book"
      : mode === "add-ics"
        ? "Add ICS subscription"
        : mode === "add-google"
          ? "Connect Google Calendar"
          : mode === "add-caldav"
            ? "Connect CalDAV calendar"
            : mode === "edit-account"
              ? "Edit sync connection"
              : mode === "edit" && editing
                ? editing.kind === "ics"
                  ? "Edit ICS subscription"
                  : "Edit calendar book"
                : "Calendars",
  );

  const modalSubtitle = $derived(
    mode === "add-ics"
      ? "ICS feeds are read-only and refresh automatically in the background."
      : mode === "add-google"
        ? "Use your own Google OAuth desktop client. The client secret and tokens are stored only in the OS keychain or Android secure storage."
        : mode === "add-caldav"
          ? "Two-way sync with Nextcloud, Fastmail, iCloud, Radicale and other CalDAV servers."
          : mode === "edit-account"
            ? "Edit the sync connection. Provider and remote calendar stay fixed; reconnect Google from the Calendars list if the token was revoked."
            : mode === "edit" && editing?.kind === "ics"
              ? "Changing the URL clears the cached sync and fetches the new feed."
              : mode === "list"
                ? "Local books, read-only ICS feeds and two-way Google/CalDAV calendars."
                : "",
  );
</script>

<Modal title={modalTitle} subtitle={modalSubtitle} onclose={handleClose} wide>
  {#if mode === "list"}
    {#if error}
      <div class="mb-3 flex items-center justify-between gap-2 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">
        <span>{error}</span>
        <button class="btn-ghost !h-8 !px-2 !text-[11px] !text-bad" onclick={() => load()}>Retry</button>
      </div>
    {/if}

    <div class="mb-3 flex flex-wrap items-center gap-2">
      <button class="btn-secondary btn-sm" onclick={openAddLocal}>
        <Plus size={14} /> Calendar book
      </button>
      <button class="btn-secondary btn-sm" onclick={openAddICS}>
        <Rss size={14} /> ICS subscription
      </button>
      <button class="btn-secondary btn-sm" onclick={openAddGoogle}>
        <Cloud size={14} /> Google Calendar
      </button>
      <button class="btn-secondary btn-sm" onclick={openAddCalDAV}>
        <Globe size={14} /> CalDAV
      </button>
    </div>

    {#if loading && books.length === 0}
      <div class="space-y-2">
        {#each Array(3) as _, i (i)}
          <div class="h-14 animate-pulse rounded-lg bg-surface2/50"></div>
        {/each}
      </div>
    {:else if books.length === 0}
      <div class="rounded-lg border border-line bg-surface2/40 px-4 py-6 text-center">
        <CalendarDays size={22} class="mx-auto text-muted" />
        <p class="mt-2 text-[13px] font-medium text-ink">No calendars yet</p>
        <p class="mt-1 text-[12px] text-muted">Add a local calendar book, subscribe to a read-only ICS feed, or connect Google Calendar / CalDAV for two-way sync.</p>
      </div>
    {:else}
      <div class="divide-y divide-line rounded-lg border border-line">
        {#each books as b (b.id)}
          {@const isICS = b.kind === "ics"}
          {@const acc = accountForBook(b.id)}
          {@const isSynced = Boolean(acc)}
          <div class="flex items-start gap-3 px-3 py-2.5 {b.visible ? '' : 'opacity-65'}">
            <label class="mt-0.5 flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center">
              <input
                type="checkbox"
                class="h-4 w-4 cursor-pointer accent-[var(--teal)]"
                checked={b.visible}
                disabled={busyId === b.id}
                aria-label={`Show ${b.name} in the calendar`}
                onchange={() => toggleVisible(b)}
              />
            </label>
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="h-3 w-3 shrink-0 rounded-full" style="background:{b.color}"></span>
                <span class="truncate text-[13px] font-medium text-ink">{b.name}</span>
                {#if isICS}
                  <span class="chip-neutral"><Lock size={10} /> Read-only</span>
                {:else if isSynced}
                  <span class="chip-info"><Cloud size={10} /> Two-way · {providerLabel(b.kind)}</span>
                {:else}
                  <span class="chip-neutral">Local</span>
                {/if}
                {#if !b.visible}
                  <span class="chip-neutral">Hidden</span>
                {/if}
                {#if isSynced && acc && !acc.connected}
                  <span class="chip-warn"><KeyRound size={10} /> Not connected</span>
                {/if}
              </div>
              <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted">
                <span>{b.eventCount} event{b.eventCount === 1 ? "" : "s"}</span>
                {#if isICS && b.subscription}
                  <span>· {syncSummary(b)}</span>
                  <span>· every {b.subscription.refreshMinutes}m</span>
                {:else if isSynced && acc}
                  <span>· {syncSummary(b)}</span>
                  <span>· every {acc.refreshMinutes}m</span>
                  {#if acc.provider === "google" && acc.calendarId}
                    <span class="truncate">· {acc.calendarId}</span>
                  {/if}
                  {#if acc.provider === "caldav" && acc.username}
                    <span>· {acc.username}</span>
                  {/if}
                  {#if !acc.syncEnabled}<span class="font-medium text-warn">· auto-sync off</span>{/if}
                {/if}
              </div>
              {#if isICS && b.subscription?.lastError}
                <div class="mt-1.5 flex items-start gap-1.5 rounded-md bg-badsoft px-2 py-1.5 text-[11px] leading-snug text-bad">
                  <AlertTriangle size={12} class="mt-0.5 shrink-0" />
                  <span class="min-w-0 break-words">{b.subscription.lastError}</span>
                </div>
              {/if}
              {#if isSynced && acc?.lastError}
                <div class="mt-1.5 flex items-start gap-1.5 rounded-md bg-badsoft px-2 py-1.5 text-[11px] leading-snug text-bad">
                  <AlertTriangle size={12} class="mt-0.5 shrink-0" />
                  <span class="min-w-0 break-words">{acc.lastError}</span>
                </div>
              {/if}
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
              {#if isICS || isSynced}
                <button
                  class="btn-ghost !h-8 !w-8 !px-0"
                  title="Sync now"
                  aria-label={`Sync ${b.name} now`}
                  disabled={busyId === b.id}
                  onclick={() => syncBook(b)}
                >
                  <RefreshCw size={14} class={busyId === b.id ? "animate-spin" : ""} />
                </button>
              {/if}
              <button
                class="btn-ghost !h-8 !w-8 !px-0"
                title="Edit"
                aria-label={`Edit ${b.name}`}
                disabled={busyId === b.id}
                onclick={() => openEdit(b)}
              >
                <Pencil size={14} />
              </button>
              <button
                class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad"
                title="Delete"
                aria-label={`Delete ${b.name}`}
                disabled={busyId === b.id}
                onclick={() => (deleting = b)}
              >
                <Trash2 size={14} />
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  {:else}
    <form class="space-y-4" onsubmit={submitForm}>
      {#if mode === "add-ics" || (mode === "edit" && editing?.kind === "ics")}
        <div>
          <label class="label" for="calendar-url">ICS URL</label>
          <input
            id="calendar-url"
            type="url"
            class="input font-mono !text-[12.5px]"
            bind:value={url}
            placeholder="https://example.com/calendar.ics"
          />
          <p class="mt-1 text-[11px] text-muted">Must start with http:// or https://. Feeds up to 10 MB are supported.</p>
        </div>
      {/if}

      {#if mode === "add-google"}
        <div class="rounded-xl border border-line bg-surface2/40 p-3.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-infosoft text-info"><Cloud size={14} /></span>
              <h3 class="text-[13px] font-semibold text-ink">Google Cloud OAuth client</h3>
            </div>
            {#if googleConnected}
              <span class="chip-ok"><ShieldCheck size={11} /> Connected{googleEmail ? ` · ${googleEmail}` : ""}</span>
            {:else if googleStatus?.clientConfigured}
              <span class="chip-neutral">Credentials saved</span>
            {:else}
              <span class="chip-warn">Not configured</span>
            {/if}
          </div>
          <p class="mt-2 text-[11.5px] leading-relaxed text-muted">
            In Google Cloud Console enable the <strong class="font-medium text-ink2">Google Calendar API</strong>, create an OAuth client ID (Desktop app) and paste it here. Desktop clients do not need a registered redirect URI; Web clients must register
            <code class="ml-0.5 rounded bg-surface px-1 py-0.5 font-mono text-[10.5px] text-ink2">{googleStatus?.redirectUri || "http://127.0.0.1:53682/oauth/google/callback"}</code>.
          </p>
          <div class="mt-3 grid gap-3 sm:grid-cols-2">
            <div>
              <label class="label" for="google-client-id">Client ID</label>
              <input
                id="google-client-id"
                class="input !h-9 font-mono !text-[11.5px]"
                type="text"
                autocomplete="off"
                spellcheck="false"
                placeholder="1234567890-abc.apps.googleusercontent.com"
                bind:value={googleClientId}
                disabled={googleBusy || googleConnecting}
                use:focusOnMount
              />
            </div>
            <div>
              <label class="label" for="google-client-secret">Client secret</label>
              <input
                id="google-client-secret"
                class="input !h-9 font-mono !text-[11.5px]"
                type="password"
                autocomplete="new-password"
                placeholder={googleStatus?.clientConfigured ? "Saved — leave blank to keep" : "GOCSPX-…"}
                bind:value={googleClientSecret}
                disabled={googleBusy || googleConnecting}
              />
            </div>
          </div>
          <div class="mt-3 flex flex-wrap items-center gap-2">
            <button type="button" class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void connectGoogle()} disabled={googleBusy || googleConnecting}>
              {#if googleBusy || googleConnecting}
                <Loader2 size={13} class="animate-spin" />
              {:else if googleConnected}
                <RefreshCw size={13} />
              {:else}
                <LogIn size={13} />
              {/if}
              {googleConnecting ? "Waiting for sign-in…" : googleConnected ? "Reconnect Google" : googleStatus?.clientConfigured ? "Connect Google" : "Save & connect Google"}
            </button>
            {#if googleConnected}
              <button type="button" class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void disconnectGoogle()} disabled={googleBusy || googleConnecting}>
                <Unplug size={13} /> Disconnect
              </button>
            {/if}
            {#if googleConnecting}
              <span class="text-[11px] text-muted">Complete sign-in in your browser. This dialog updates automatically.</span>
            {/if}
          </div>
          <p class="mt-2 flex items-center gap-1.5 text-[10.5px] text-muted">
            <KeyRound size={11} /> Client secret and tokens stay in the OS keychain / Android secure storage — never in the database, backups or Cloud Sync.
          </p>
          {#if googleError}
            <div class="mt-3 flex items-start gap-1.5 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[11.5px] leading-snug text-bad" role="alert">
              <AlertTriangle size={13} class="mt-0.5 shrink-0" />
              <span class="min-w-0 break-words">{googleError}</span>
            </div>
          {/if}
        </div>

        {#if googleConnected}
          <div class="rounded-xl border border-line p-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <span class="label !mb-0">Google calendar to sync</span>
                <p class="mt-0.5 text-[11px] text-muted">Events are read and written in both directions. Categories and colors stay local.</p>
              </div>
              <button type="button" class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => void loadGoogleCalendars()} disabled={googleLoadingCalendars}>
                <RefreshCw size={12} class={googleLoadingCalendars ? "animate-spin" : ""} /> Refresh list
              </button>
            </div>
            {#if googleLoadingCalendars && googleCalendars.length === 0}
              <div class="mt-3 flex items-center gap-2 text-xs text-muted"><Loader2 size={13} class="animate-spin" /> Loading calendars…</div>
            {:else if googleCalendars.length === 0}
              <p class="mt-3 rounded-lg border border-dashed border-line px-3 py-4 text-center text-[11.5px] text-muted">No calendars were returned for this Google account.</p>
            {:else}
              <div class="mt-2.5 max-h-[230px] space-y-1 overflow-y-auto pr-1">
                {#each googleCalendars as c (c.id)}
                  <button
                    type="button"
                    class="flex min-h-11 w-full items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left transition {selectedGoogleId === c.id
                      ? 'border-accent/50 bg-accentsoft'
                      : 'border-line bg-surface hover:border-linestrong'}"
                    aria-pressed={selectedGoogleId === c.id}
                    onclick={() => selectGoogleChoice(c)}
                  >
                    <span class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border {selectedGoogleId === c.id ? 'border-accent bg-accent text-white' : 'border-linestrong'}">
                      {#if selectedGoogleId === c.id}<Check size={11} />{/if}
                    </span>
                    <span class="h-3 w-3 shrink-0 rounded-full" style="background:{/^#[0-9a-fA-F]{6}$/.test(c.color) ? c.color : '#2856b8'}"></span>
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-[12.5px] font-medium text-ink">{c.summary}</span>
                      <span class="block truncate font-mono text-[10px] text-muted">{c.id}</span>
                    </span>
                    {#if c.primary}<span class="chip-accent !px-1.5 !py-0 !text-[10px]">Primary</span>{/if}
                  </button>
                {/each}
              </div>
            {/if}
          </div>
        {/if}
      {/if}

      {#if mode === "add-caldav"}
        <div class="rounded-xl border border-line bg-surface2/40 p-3.5">
          <div class="flex items-center gap-2">
            <span class="flex h-7 w-7 items-center justify-center rounded-lg bg-tealsoft text-teal"><Globe size={14} /></span>
            <h3 class="text-[13px] font-semibold text-ink">CalDAV server</h3>
          </div>
          <p class="mt-1.5 text-[11.5px] leading-relaxed text-muted">
            Enter a server or calendar URL, then <strong class="font-medium text-ink2">Find calendars</strong> to pick a collection. You can also paste a calendar collection URL directly.
          </p>
          <div class="mt-3 space-y-3">
            <div>
              <label class="label" for="caldav-url">Server or calendar URL</label>
              <input
                id="caldav-url"
                type="url"
                class="input !h-9 font-mono !text-[12px]"
                placeholder="https://cloud.example.com/remote.php/dav/calendars/alice/"
                bind:value={caldavUrl}
                oninput={() => (selectedCalDAVUrl = "")}
                spellcheck="false"
                disabled={saving || caldavDiscovering}
                use:focusOnMount
              />
            </div>
            <div class="grid gap-3 sm:grid-cols-2">
              <div>
                <label class="label" for="caldav-user">Username</label>
                <input
                  id="caldav-user"
                  class="input !h-9 text-xs"
                  type="text"
                  autocomplete="username"
                  placeholder="alice"
                  bind:value={caldavUsername}
                  disabled={saving || caldavDiscovering}
                />
              </div>
              <div>
                <label class="label" for="caldav-pass">Password or app password</label>
                <div class="relative">
                  <input
                    id="caldav-pass"
                    class="input !h-9 !pr-10 text-xs"
                    type={caldavShowPassword ? "text" : "password"}
                    autocomplete="new-password"
                    placeholder="App password"
                    bind:value={caldavPassword}
                    disabled={saving || caldavDiscovering}
                  />
                  <button
                    type="button"
                    class="absolute right-1 top-1/2 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-md text-muted transition hover:bg-surface2 hover:text-ink"
                    aria-label={caldavShowPassword ? "Hide password" : "Show password"}
                    onclick={() => (caldavShowPassword = !caldavShowPassword)}
                  >
                    {#if caldavShowPassword}<EyeOff size={14} />{:else}<Eye size={14} />{/if}
                  </button>
                </div>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <button type="button" class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void discoverCalDAV()} disabled={saving || caldavDiscovering}>
                {#if caldavDiscovering}<Loader2 size={13} class="animate-spin" />{:else}<Globe size={13} />{/if}
                Find calendars
              </button>
              {#if caldavChoices.length > 0}
                <span class="chip-ok"><Check size={11} /> {caldavChoices.length} found</span>
              {/if}
              <span class="text-[10.5px] text-muted">Uses HTTP Basic auth over HTTPS; nothing is stored until you add the calendar.</span>
            </div>
            {#if caldavChoices.length > 0}
              <div class="space-y-1">
                {#each caldavChoices as c (c.url)}
                  <button
                    type="button"
                    class="flex min-h-11 w-full items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left transition {selectedCalDAVUrl === c.url ? 'border-accent/50 bg-accentsoft' : 'border-line bg-surface hover:border-linestrong'}"
                    aria-pressed={selectedCalDAVUrl === c.url}
                    onclick={() => selectCalDAVChoice(c)}
                  >
                    <span class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border {selectedCalDAVUrl === c.url ? 'border-accent bg-accent text-white' : 'border-linestrong'}">
                      {#if selectedCalDAVUrl === c.url}<Check size={11} />{/if}
                    </span>
                    <span class="h-3 w-3 shrink-0 rounded-full" style="background:{/^#[0-9a-fA-F]{6}$/.test(c.color) ? c.color : '#0f7a7a'}"></span>
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-[12.5px] font-medium text-ink">{c.name}</span>
                      <span class="block truncate font-mono text-[10px] text-muted">{c.url}</span>
                    </span>
                  </button>
                {/each}
              </div>
            {/if}
          </div>
          <p class="mt-2 flex items-center gap-1.5 text-[10.5px] text-muted">
            <KeyRound size={11} /> Passwords are stored in the OS keychain / Android secure storage — never in the database, backups or Cloud Sync.
          </p>
        </div>
      {/if}

      {#if mode === "edit-account" && editingAccount}
        <div class="rounded-xl border border-line bg-surface2/40 p-3.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 text-[12.5px] font-medium text-ink">
              {#if editingAccount.provider === "google"}
                <Cloud size={14} class="text-info" /> Google Calendar
              {:else}
                <Globe size={14} class="text-teal" /> CalDAV calendar
              {/if}
            </div>
            <span class={editingAccount.connected ? "chip-ok" : "chip-warn"}>
              {editingAccount.connected ? "Connected" : "Needs credentials"}
            </span>
          </div>
          {#if editingAccount.provider === "google"}
            <p class="mt-2 break-all text-[11px] leading-relaxed text-muted">Remote calendar ID: <span class="font-mono text-ink2">{editingAccount.calendarId || "primary"}</span></p>
          {:else}
            <p class="mt-2 break-all text-[11px] leading-relaxed text-muted">Collection URL: <span class="font-mono text-ink2">{editingAccount.serverUrl}</span></p>
            <div class="mt-3 grid gap-3 sm:grid-cols-2">
              <div>
                <label class="label" for="account-username">Username</label>
                <input id="account-username" class="input !h-9 text-xs" type="text" autocomplete="username" bind:value={accountUsername} disabled={saving} />
              </div>
              <div>
                <label class="label" for="account-password">Password or app password</label>
                <input
                  id="account-password"
                  class="input !h-9 text-xs"
                  type="password"
                  autocomplete="new-password"
                  placeholder="Leave blank to keep saved password"
                  bind:value={accountPassword}
                  disabled={saving}
                />
              </div>
            </div>
          {/if}
        </div>
      {/if}

      {#if mode === "add-local" || mode === "edit" || mode === "add-ics" || mode === "add-google" || mode === "add-caldav" || mode === "edit-account"}
        <div>
          <label class="label" for="calendar-sync-name">
            {mode === "add-ics" || (mode === "edit" && editing?.kind === "ics")
              ? "Subscription name"
              : mode === "add-google" || mode === "add-caldav"
                ? "Local calendar name"
                : "Calendar name"}
          </label>
          <input
            id="calendar-sync-name"
            class="input !h-9 text-xs"
            type="text"
            bind:value={name}
            placeholder={mode === "add-ics" ? "For example: Team holidays, Work calendar" : "For example: Work, Personal, Family"}
            disabled={saving}
          />
        </div>
      {/if}
      {#if mode === "add-ics" || mode === "add-google" || mode === "add-caldav" || mode === "edit-account" || (mode === "edit" && editing?.kind === "ics")}
        <div>
          <label class="label" for="calendar-refresh-select">{mode === "add-google" || mode === "add-caldav" || mode === "edit-account" ? "Auto-sync interval" : "Refresh interval"}</label>
          <select id="calendar-refresh-select" class="input !h-9 text-xs" bind:value={refreshMinutes} disabled={saving}>
            {#each refreshChoices as opt (opt.value)}
              <option value={opt.value}>{opt.label}</option>
            {/each}
          </select>
        </div>
      {/if}
        <div>
          <span class="label">Color</span>
          <div class="flex flex-wrap items-center gap-1.5">
            {#each calendarColors as c (c)}
              <button
                type="button"
                class="flex h-8 w-8 items-center justify-center rounded-full transition {color.toLowerCase() === c.toLowerCase() ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
                style="background:{c};--tw-ring-color:{c}"
                aria-label={`Color ${c}`}
                aria-pressed={color.toLowerCase() === c.toLowerCase()}
                onclick={() => (color = c)}
              >
                {#if color.toLowerCase() === c.toLowerCase()}<Check size={13} class="text-white" />{/if}
              </button>
            {/each}
            <label class="ml-1 inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 text-[11px] text-muted hover:border-linestrong hover:text-ink">
              <input
                type="color"
                class="h-8 w-8 cursor-pointer border-0 bg-transparent p-0"
                value={color}
                aria-label="Custom calendar color"
                oninput={(e) => (color = (e.currentTarget as HTMLInputElement).value)}
              />
              Custom
            </label>
          </div>
        </div>
      {#if mode === "edit" || mode === "edit-account"}
        <label class="flex min-h-8 cursor-pointer items-center gap-2 rounded-[8px] border border-line bg-surface px-3 py-2.5 text-[12.5px] text-ink2">
          <input type="checkbox" class="h-4 w-4 accent-[var(--teal)]" aria-label="Show this calendar in the schedule" bind:checked={visible} />
          Show this calendar in the schedule
        </label>
      {/if}
      {#if mode === "edit-account"}
        <label class="flex min-h-8 cursor-pointer items-center gap-2 rounded-[8px] border border-line bg-surface px-3 py-2.5 text-[12.5px] text-ink2">
          <input type="checkbox" class="h-4 w-4 accent-[var(--teal)]" aria-label="Auto-sync this calendar" bind:checked={accountSyncEnabled} />
          Sync automatically in the background
        </label>
      {/if}
      {#if mode === "add-ics"}
        <p class="rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11.5px] leading-relaxed text-muted">
          Persona saves the subscription and tries to sync it immediately. If the feed is unreachable, it stays saved with the error shown so you can retry later.
        </p>
      {/if}
      {#if mode === "add-google"}
        <p class="rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11.5px] leading-relaxed text-muted">
          Two-way sync: remote changes are pulled, local creates/edits/deletes are pushed. If both sides edit the same event, the newer update wins and the conflict is reported after sync.
        </p>
      {/if}
      {#if mode === "add-caldav"}
        <p class="rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11.5px] leading-relaxed text-muted">
          Persona creates a local calendar book and syncs both ways: remote creates/edits/deletes are applied locally and local changes are pushed. Conflicts use the newer edit and are reported after sync.
        </p>
      {/if}

      {#if formError}
        <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad" role="alert">{formError}</p>
      {/if}
    </form>
  {/if}

  {#snippet footer()}
    {#if mode === "list"}
      <div class="text-[11px] text-muted">
        {localCount} local · {icsCount} ICS · {syncCount} synced
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary" onclick={handleClose}>Close</button>
      </div>
    {:else}
      <div>
        <button class="btn-ghost" onclick={backToList} disabled={saving || caldavDiscovering}>
          <ChevronLeft size={14} /> Back to calendars
        </button>
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary" onclick={backToList} disabled={saving || caldavDiscovering}>Cancel</button>
        <button class="btn-accent" disabled={!canSubmit()} onclick={(e) => submitForm(e)}>
          {saving
            ? "Syncing…"
            : mode === "add-ics"
              ? "Add & sync"
              : mode === "edit" && editing?.kind === "ics"
                ? "Save subscription"
                : mode === "edit"
                  ? "Save calendar"
                  : mode === "add-google"
                    ? "Add Google calendar"
                    : mode === "add-caldav"
                      ? "Add CalDAV calendar"
                      : mode === "edit-account"
                        ? "Save connection"
                        : "Create calendar"}
        </button>
      </div>
    {/if}
  {/snippet}
</Modal>

{#if deleting}
  {@const delAcc = accountForBook(deleting.id)}
  <ConfirmDialog
    title={delAcc ? "Disconnect synced calendar?" : deleting.kind === "ics" ? "Remove ICS subscription?" : "Delete calendar book?"}
    message={delAcc
      ? `"${deleting.name}" and its ${deleting.eventCount} synced event${deleting.eventCount === 1 ? "" : "s"} will be removed from Persona. The online ${providerLabel(deleting.kind)} calendar is not changed.`
      : deleting.kind === "ics"
        ? `"${deleting.name}" and all of its synced events will be removed from Persona. The online feed is not changed.`
        : `"${deleting.name}" and its ${deleting.eventCount} event${deleting.eventCount === 1 ? "" : "s"} will be permanently deleted.`}
    confirmLabel={delAcc ? "Disconnect & remove" : deleting.kind === "ics" ? "Remove" : "Delete calendar"}
    busy={deleteBusy}
    onconfirm={confirmDelete}
    onclose={() => (deleteBusy ? undefined : (deleting = null))}
  />
{/if}
