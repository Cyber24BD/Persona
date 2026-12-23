<script lang="ts">
  import { onMount, untrack } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import EmptyState from "../components/EmptyState.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import Modal from "../components/Modal.svelte";
  import EventFormModal from "../components/EventFormModal.svelte";
  import EventDetailModal from "../components/EventDetailModal.svelte";
  import CalendarManagerModal from "../components/CalendarManagerModal.svelte";
  import * as ScheduleService from "../../../bindings/persona/scheduleservice";
  import type {
    CalendarBook,
    Event,
    EventInput,
    EventOccurrence,
  } from "../../../bindings/persona/internal/modules/schedule/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { readFileText } from "../notes";
  import { toneTiles } from "../nav";
  import { addDays, todayISO, formatDay, formatISODate, parseISODate } from "../tasks";
  import {
    defaultEventDates,
    formatDayLong,
    formatEventTimeCompact,
    formatHourLabel,
    formatMonthYear,
    formatTimeShort,
    formatWeekTitle,
    groupOccurrencesByDay,
    isSameMonth,
    layoutDayTimed,
    linkModuleLabel,
    localDayStartISO,
    monthDayNumber,
    monthGridDays,
    occurrenceColor,
    occurrencesOnDay,
    rangeForView,
    reminderLabel,
    repeatSummary,
    rfcDateKey,
    scheduleViews,
    shiftAnchor,
    syncTimeLabel,
    tint,
    weekdayShort,
    birthdayOccurrences,
  } from "../schedule";
  import type { ScheduleView } from "../schedule";
  import {
    categoryKey,
    categoryMeta,
    compareCategoryNames,
    normalizeCategoryName,
  } from "../scheduleCategories";
  import {
    Plus,
    ChevronLeft,
    ChevronRight,
    CalendarDays,
    Cloud,
    RefreshCw,
    Lock,
    Repeat,
    Bell,
    Link2,
    MapPin,
    Pencil,
    AlertTriangle,
    Clock,
    Cake,
    Layers,
    X,
    Download,
    Upload,
  } from "lucide-svelte";

  const HOUR_H = 48;
  const hours = Array.from({ length: 24 }, (_, i) => i);

  const initial = untrack(() => {
    const t = todayISO();
    const wanted = app.scheduleAnchor;
    const wantsNew = app.scheduleNew;
    app.scheduleAnchor = null;
    app.scheduleNew = false;
    return { today: t, anchor: wanted || t, wantsNew };
  });

  let books = $state<CalendarBook[]>([]);
  let occurrences = $state<EventOccurrence[]>([]);
  let upcomingBirthdays = $state<EventOccurrence[]>([]);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let today = $state(initial.today);
  let anchor = $state(initial.anchor);
  let view = $state<ScheduleView>("month");
  let categoryFilter = $state("");
  let now = $state(new Date());
  let busyBookId = $state<number | null>(null);
  let exportingICS = $state(false);
  let importingICS = $state(false);
  let importICSInput = $state<HTMLInputElement | undefined>();

  let managerOpen = $state(false);
  let showForm = $state(false);
  let formEvent = $state<Event | null>(null);
  let formDefaults = $state<Partial<EventInput>>({});
  let detailOcc = $state<EventOccurrence | null>(null);
  let deleting = $state<EventOccurrence | null>(null);
  let deleteBusy = $state(false);
  let dayDetail = $state<string | null>(null);
  let weekScrollEl = $state<HTMLElement | null>(null);

  let firstLoad = true;
  let eventReq = 0;
  let birthdayReq = 0;

  const range = $derived(rangeForView(view, anchor));
  const monthDays = $derived(monthGridDays(anchor));
  const weekDays = $derived(Array.from({ length: 7 }, (_, i) => addDays(range.start, i)));
  const agendaDays = $derived(Array.from({ length: 14 }, (_, i) => addDays(range.start, i)));
  const filteredOccurrences = $derived.by(() => {
    if (view === "birthdays") return birthdayOccurrences(occurrences);
    if (!categoryFilter) return occurrences;
    const key = categoryKey(categoryFilter);
    return occurrences.filter((o) => categoryKey(o.category) === key);
  });
  const byDay = $derived(groupOccurrencesByDay(filteredOccurrences));
  const weekLayouts = $derived(
    weekDays.map((day) => ({ day, timed: layoutDayTimed(filteredOccurrences, day) })),
  );
  const weekAllDay = $derived(
    weekDays.map((day) => ({
      day,
      events: occurrencesOnDay(filteredOccurrences, day).filter((o) => o.allDay),
    })),
  );
  const dayList = $derived(occurrencesOnDay(filteredOccurrences, anchor));
  const agendaGroups = $derived(
    agendaDays
      .map((day) => ({ day, events: occurrencesOnDay(filteredOccurrences, day) }))
      .filter((g) => g.events.length > 0),
  );
  const birthdayList = $derived(birthdayOccurrences(filteredOccurrences));
  const upcomingBirthdayList = $derived(birthdayOccurrences(upcomingBirthdays));
  const planGroups = $derived.by(() => {
    const groups = new Map<string, { meta: ReturnType<typeof categoryMeta>; events: EventOccurrence[] }>();
    for (const occ of filteredOccurrences) {
      const meta = categoryMeta(occ.category);
      const group = groups.get(meta.key);
      if (group) group.events.push(occ);
      else groups.set(meta.key, { meta, events: [occ] });
    }
    return [...groups.values()].sort((a, b) => compareCategoryNames(a.meta.name, b.meta.name));
  });
  const categoryRows = $derived.by(() => {
    const map = new Map<string, { meta: ReturnType<typeof categoryMeta>; count: number }>();
    for (const occ of occurrences) {
      const meta = categoryMeta(occ.category);
      const row = map.get(meta.key);
      if (row) row.count++;
      else map.set(meta.key, { meta, count: 1 });
    }
    // Keep categories visible while a filter is active, even if the current
    // date window has no events for them yet.
    const active = categoryFilter || view === "birthdays" ? "Birthday" : "";
    if (active) {
      const meta = categoryMeta(active);
      if (!map.has(meta.key)) map.set(meta.key, { meta, count: 0 });
    }
    return [...map.values()].sort((a, b) => compareCategoryNames(a.meta.name, b.meta.name));
  });
  const activeCategoryMeta = $derived(categoryFilter ? categoryMeta(categoryFilter) : null);

  const rangeLabel = $derived.by(() => {
    const last = addDays(range.end, -1);
    const withYear =
      (view === "day" ? anchor : range.start).slice(0, 4) !== today.slice(0, 4) ||
      last.slice(0, 4) !== range.start.slice(0, 4);
    if (view === "month") return formatMonthYear(anchor);
    if (view === "week") return formatWeekTitle(range.start);
    if (view === "day") return formatDayLong(anchor);
    if (view === "plan") {
      return `Category plan · ${formatDay(range.start, withYear)} – ${formatDay(last, withYear)}`;
    }
    if (view === "birthdays") {
      return `Upcoming birthdays · ${formatDay(range.start, withYear)} – ${formatDay(last, withYear)}`;
    }
    return `${formatDay(range.start, withYear)} – ${formatDay(last, withYear)}`;
  });

  const visibleBooks = $derived(books.filter((b) => b.visible).length);
  const hasWritableBook = $derived(books.some((b) => b.kind !== "ics"));

  onMount(() => {
    void (async () => {
      await loadBooks();
      if (initial.wantsNew) openNew(initial.anchor);
    })();
    void loadBirthdays();
    const off = onChanged((e) => {
      if (e.module === "schedule") {
        void loadBooks(true);
        void reloadEvents(true);
        void loadBirthdays();
      }
    });
    const timer = setInterval(() => {
      now = new Date();
      const t = todayISO();
      if (t !== today) {
        today = t;
        void loadBirthdays();
      }
    }, 30000);
    return () => {
      off();
      clearInterval(timer);
    };
  });

  $effect(() => {
    const r = rangeForView(view, anchor);
    void loadEvents(localDayStartISO(r.start), localDayStartISO(r.end), !firstLoad);
  });

  $effect(() => {
    if (view !== "week") return;
    const el = weekScrollEl;
    if (!el) return;
    if (el.scrollTop === 0) el.scrollTop = 7 * HOUR_H;
  });

  async function loadBooks(silent = false) {
    try {
      const list = await ScheduleService.ListCalendarBooks();
      books = list ?? [];
    } catch (e) {
      if (!silent) error = errorMessage(e);
    }
  }

  async function loadEvents(startISO: string, endISO: string, silent: boolean) {
    const req = ++eventReq;
    if (silent) refreshing = true;
    else loading = true;
    try {
      const res = await ScheduleService.ListEvents({
        start: startISO,
        end: endISO,
        bookIds: null,
        includeHidden: false,
        search: "",
        category: "",
      });
      if (req !== eventReq) return;
      occurrences = res ?? [];
      error = "";
    } catch (e) {
      if (req !== eventReq) return;
      error = errorMessage(e);
      if (!silent) occurrences = [];
    } finally {
      if (req === eventReq) {
        loading = false;
        refreshing = false;
        firstLoad = false;
      }
    }
  }

  async function loadBirthdays() {
    const req = ++birthdayReq;
    try {
      const res = await ScheduleService.ListEvents({
        start: localDayStartISO(todayISO()),
        end: localDayStartISO(addDays(todayISO(), 366)),
        bookIds: null,
        includeHidden: false,
        search: "",
        category: "Birthday",
      });
      if (req !== birthdayReq) return;
      upcomingBirthdays = res ?? [];
    } catch {
      if (req === birthdayReq) upcomingBirthdays = [];
    }
  }

  function reloadEvents(silent = true) {
    const r = rangeForView(view, anchor);
    return loadEvents(localDayStartISO(r.start), localDayStartISO(r.end), silent);
  }

  function retryAll() {
    void loadBooks();
    void reloadEvents(false);
    void loadBirthdays();
  }

  function goToday() {
    today = todayISO();
    anchor = today;
  }

  function shift(dir: number) {
    anchor = shiftAnchor(anchor, view, dir);
  }

  function selectView(next: ScheduleView) {
    view = next;
    if (next === "birthdays") categoryFilter = "";
  }

  function toggleCategoryFilter(name: string) {
    const next = normalizeCategoryName(name);
    if (view === "birthdays") {
      view = "plan";
      categoryFilter = next;
      return;
    }
    categoryFilter = categoryFilter && categoryKey(categoryFilter) === categoryKey(next) ? "" : next;
  }

  function clearCategoryFilter() {
    categoryFilter = "";
  }

  function openNew(dateKey: string, hour = 9, overrides: Partial<EventInput> = {}) {
    const writable = books.filter((b) => b.kind !== "ics");
    const book = writable.find((b) => b.visible) ?? writable[0];
    const baseCategory = normalizeCategoryName(overrides.category || categoryFilter || "General");
    const isBirthday = categoryKey(baseCategory) === "birthday";
    const allDay = overrides.allDay ?? isBirthday;
    const times = defaultEventDates(dateKey, hour, allDay);
    formEvent = null;
    formDefaults = {
      bookId: book?.id ?? 0,
      startAt: times.startAt,
      endAt: times.endAt,
      allDay,
      ...(isBirthday && !overrides.rrule ? { rrule: "FREQ=YEARLY;INTERVAL=1" } : {}),
      ...overrides,
      category: baseCategory,
    };
    showForm = true;
  }

  function openNewBirthday() {
    openNew(today, 9, {
      category: "Birthday",
      allDay: true,
      rrule: "FREQ=YEARLY;INTERVAL=1",
      reminderMinutes: [1440],
    });
  }

  function openNewPlan(category?: string) {
    openNew(anchor, 9, { category: category || categoryFilter || "General" });
  }

  async function openEdit(occ: EventOccurrence) {
    try {
      const ev = await ScheduleService.GetEvent(occ.eventId);
      detailOcc = null;
      formEvent = ev;
      formDefaults = {};
      showForm = true;
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function requestEdit(occ: EventOccurrence) {
    void openEdit(occ);
  }

  function requestDelete(occ: EventOccurrence) {
    deleting = occ;
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const title = deleting.title;
      await ScheduleService.DeleteEvent(deleting.eventId);
      deleting = null;
      detailOcc = null;
      toasts.success(`"${title}" deleted`);
      await reloadEvents(true);
      await loadBirthdays();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function toggleBook(b: CalendarBook) {
    if (busyBookId != null) return;
    busyBookId = b.id;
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
      await loadBooks(true);
      await reloadEvents(true);
      await loadBirthdays();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyBookId = null;
    }
  }

  async function syncBook(b: CalendarBook) {
    if (busyBookId != null) return;
    busyBookId = b.id;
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
        if (sum.error) {
          toasts.error(sum.error);
        } else {
          const bits: string[] = [];
          if (sum.pulled) bits.push(`${sum.pulled} pulled`);
          if (sum.pushed) bits.push(`${sum.pushed} pushed`);
          if (sum.deletedLocal) bits.push(`${sum.deletedLocal} removed locally`);
          if (sum.deletedRemote) bits.push(`${sum.deletedRemote} removed remotely`);
          if (sum.conflicts) bits.push(`${sum.conflicts} conflict${sum.conflicts === 1 ? "" : "s"} resolved`);
          toasts.success(bits.length ? `Synced: ${bits.join(" · ")}` : "Calendar is up to date");
        }
      }
      await loadBooks(true);
      await reloadEvents(true);
      await loadBirthdays();
    } catch (e) {
      toasts.error(errorMessage(e));
      await loadBooks(true);
    } finally {
      busyBookId = null;
    }
  }

  function occStyle(occ: EventOccurrence): string {
    const c = occurrenceColor(occ);
    return `background:${tint(c)};border-left-color:${c}`;
  }

  function isCurrentDay(day: string): boolean {
    return day === formatISODate(now);
  }

  function nowLineTop(): number {
    return ((now.getHours() * 60 + now.getMinutes()) / 60) * HOUR_H;
  }

  function agendaDayLabel(day: string): string {
    const prefix = day === today ? "Today · " : day === addDays(today, 1) ? "Tomorrow · " : "";
    return `${prefix}${formatDayLong(day)}`;
  }

  function weekDayNum(day: string): number {
    return parseISODate(day).getDate();
  }

  function monthChipTitle(occ: EventOccurrence): string {
    const when = occ.allDay ? "All day" : formatEventTimeCompact(occ);
    const category = categoryMeta(occ.category);
    return `${when ? when + " · " : ""}${occ.title}${category.key !== "general" ? ` · ${category.name}` : ""}${occ.location ? ` · ${occ.location}` : ""}`;
  }

  function occDay(occ: EventOccurrence): string {
    return rfcDateKey(occ.startAt);
  }

  function occMonthShort(occ: EventOccurrence): string {
    const d = parseISODate(occDay(occ));
    return isNaN(d.getTime()) ? "" : d.toLocaleDateString(undefined, { month: "short" });
  }

  function occDayNumber(occ: EventOccurrence): number {
    return parseISODate(occDay(occ)).getDate();
  }

  function planTimeLabel(occ: EventOccurrence): string {
    return occ.allDay ? "All day" : formatEventTimeCompact(occ);
  }

  function daysUntil(day: string, from = today): number {
    const a = parseISODate(from).getTime();
    const b = parseISODate(day).getTime();
    if (isNaN(a) || isNaN(b)) return 0;
    return Math.round((b - a) / 86400000);
  }

  function countdownLabel(day: string): string {
    const diff = daysUntil(day);
    if (diff === 0) return "Today";
    if (diff === 1) return "Tomorrow";
    if (diff > 1) return `In ${diff} days`;
    if (diff === -1) return "Yesterday";
    return `${Math.abs(diff)} days ago`;
  }

  async function exportICS() {
    if (exportingICS) return;
    exportingICS = true;
    try {
      const res = await ScheduleService.ExportICS(0);
      toasts.success(`Exported ${res.count} event${res.count === 1 ? "" : "s"} to ${res.fileName} in the exports folder`);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      exportingICS = false;
    }
  }

  function triggerImportICS() {
    if (!importingICS) importICSInput?.click();
  }

  async function handleImportICS() {
    const input = importICSInput;
    const file = input?.files?.[0];
    if (input) input.value = "";
    if (!file || importingICS) return;
    if (file.size > 10 * 1024 * 1024) {
      toasts.error("ICS file is larger than the 10 MB limit");
      return;
    }
    importingICS = true;
    try {
      const content = await readFileText(file);
      const name = file.name.replace(/\.ics$/i, "").trim() || "Imported calendar";
      const res = await ScheduleService.ImportICS(content, 0, name, "#4f46e5");
      toasts.success(`Imported ${res.created} new and ${res.updated} updated events into "${res.bookName}"${res.skipped ? ` (${res.skipped} skipped)` : ""}`);
      await loadBooks(true);
      await reloadEvents(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      importingICS = false;
    }
  }
</script>

<PageHeader
  eyebrow="Plan"
  title="Schedule"
  subtitle="Calendars, categories, birthdays and plans in one place."
>
  {#snippet actions()}
    <div class="flex flex-wrap items-center gap-1.5">
      <button class="btn-secondary btn-sm" onclick={goToday}>Today</button>
      <div class="flex items-center gap-1">
        <button class="icon-btn !h-9 !w-9" aria-label="Previous period" title="Previous" onclick={() => shift(-1)}>
          <ChevronLeft size={16} />
        </button>
        <button class="icon-btn !h-9 !w-9" aria-label="Next period" title="Next" onclick={() => shift(1)}>
          <ChevronRight size={16} />
        </button>
      </div>
      <div class="flex max-w-full items-center overflow-x-auto rounded-[7px] border border-line bg-surface p-0.5" role="tablist" aria-label="Calendar view">
        {#each scheduleViews as v (v.id)}
          <button
            class="h-8 shrink-0 rounded-[5px] px-2.5 text-xs font-medium transition {view === v.id ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
            role="tab"
            aria-selected={view === v.id}
            onclick={() => selectView(v.id)}
          >
            {v.label}
          </button>
        {/each}
      </div>
      <button
        class="btn-accent btn-sm"
        onclick={() => (view === "birthdays" ? openNewBirthday() : view === "plan" ? openNewPlan() : openNew(anchor))}
        disabled={!hasWritableBook}
      >
        {#if view === "birthdays"}
          <Cake size={14} /> Add birthday
        {:else}
          <Plus size={14} /> {view === "plan" ? "New plan" : "New event"}
        {/if}
      </button>
      <button class="btn-secondary btn-sm" onclick={() => (managerOpen = true)}>
        <CalendarDays size={14} /> Calendars
      </button>
      <button class="btn-secondary btn-sm" onclick={() => void exportICS()} disabled={exportingICS} title="Export all local events as an .ics file in the exports folder">
        <Download size={14} /> {exportingICS ? "Exporting…" : ".ics"}
      </button>
      <button class="btn-secondary btn-sm" onclick={triggerImportICS} disabled={importingICS} title="Import an .ics file into a new local calendar">
        <Upload size={14} /> {importingICS ? "Importing…" : "Import"}
      </button>
      <input bind:this={importICSInput} type="file" accept=".ics,text/calendar" class="hidden" onchange={() => void handleImportICS()} />
    </div>
  {/snippet}
</PageHeader>

<div class="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_264px]">
  <div class="min-w-0 space-y-3">
    {#if activeCategoryMeta}
      {@const ActiveCatIcon = activeCategoryMeta.icon}
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line bg-surface px-3 py-2 text-[12px]">
        <div class="flex min-w-0 items-center gap-2 text-ink2">
          <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md" style="background:{tint(activeCategoryMeta.color)};color:{activeCategoryMeta.color}">
            <ActiveCatIcon size={13} />
          </span>
          <span class="truncate">
            Showing <strong class="font-semibold text-ink">{activeCategoryMeta.name}</strong>
            {#if view !== "birthdays"} · {filteredOccurrences.length} event{filteredOccurrences.length === 1 ? "" : "s"}{/if}
          </span>
        </div>
        <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={clearCategoryFilter}>
          <X size={12} /> Clear filter
        </button>
      </div>
    {/if}
    {#if error && occurrences.length > 0}
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">
        <span>Calendar refresh failed: {error}</span>
        <button class="btn-ghost !h-8 !px-2 !text-[11px] !text-bad" onclick={retryAll}>Retry</button>
      </div>
    {/if}

    {#if loading && occurrences.length === 0}
      <section class="card p-4">
        <div class="mb-4 h-6 w-44 animate-pulse rounded bg-surface2"></div>
        <div class="grid grid-cols-7 gap-2">
          {#each Array(35) as _, i (i)}
            <div class="h-[86px] animate-pulse rounded-lg bg-surface2/50"></div>
          {/each}
        </div>
      </section>
    {:else if error && occurrences.length === 0}
      <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
        <div class="flex items-center gap-2.5 text-[13px] text-ink">
          <AlertTriangle size={16} class="shrink-0 text-bad" />
          <span>Could not load the schedule: {error}</span>
        </div>
        <button class="btn-secondary btn-sm" onclick={retryAll}>Try again</button>
      </section>
    {:else}
      <section class="card overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
          <h2 class="text-sm font-semibold tracking-[-0.01em] text-ink">{rangeLabel}</h2>
          <div class="flex items-center gap-2 text-[11px] text-muted">
            {#if refreshing}
              <RefreshCw size={12} class="animate-spin" />
              <span>Updating…</span>
            {/if}
            <span>
              {filteredOccurrences.length} event{filteredOccurrences.length === 1 ? "" : "s"}{#if categoryFilter && view !== "birthdays"} of {occurrences.length}{/if} in view
            </span>
            <button class="btn-ghost !h-8 !w-8 !px-0" aria-label="Refresh events" title="Refresh" onclick={() => void reloadEvents(true)}>
              <RefreshCw size={12} />
            </button>
          </div>
        </div>

        {#if view === "month"}
          <div class="grid grid-cols-7 border-b border-line bg-surface2/40">
            {#each weekdayShort as w (w)}
              <div class="px-2 py-2 text-center text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted">{w}</div>
            {/each}
          </div>
          <div class="grid grid-cols-7">
            {#each monthDays as day (day)}
              {@const list = byDay[day] ?? []}
              {@const visible = list.length > 3 ? list.slice(0, 2) : list}
              {@const more = list.length - visible.length}
              {@const inMonth = isSameMonth(day, anchor)}
              {@const isTodayCell = day === today}
              <div
                class="relative min-h-[116px] border-b border-r border-line px-0.5 py-1 min-[360px]:p-1.5 transition [&:nth-child(7n)]:border-r-0 {isTodayCell ? 'bg-accentsoft/20 ring-1 ring-inset ring-accent/60' : inMonth ? 'bg-surface' : 'bg-surface2/30'}"
              >
                <button
                  type="button"
                  class="absolute inset-0 z-0 cursor-pointer"
                  aria-label={`Add event on ${formatDayLong(day)}`}
                  onclick={() => openNew(day)}
                ></button>
                <div class="pointer-events-none relative z-10">
                  <div class="mb-1 flex items-center justify-between">
                    <button
                      type="button"
                      class="pointer-events-auto flex h-8 w-8 items-center justify-center rounded-full text-[11.5px] font-semibold tabular-nums transition hover:bg-surface2 {isTodayCell ? 'bg-accent text-accentink' : inMonth ? 'text-ink' : 'text-muted'}"
                      aria-label={`Add event on ${formatDayLong(day)}`}
                      onclick={() => openNew(day)}
                    >
                      {monthDayNumber(day)}
                    </button>
                  </div>
                  <div class="space-y-0.5">
                    {#each visible as occ (occ.key)}
                      <button
                        type="button"
                        class="pointer-events-auto flex min-h-8 w-full items-center gap-1 truncate rounded border-l-2 px-1 py-1 text-left text-[10.5px] font-medium leading-tight text-ink transition hover:brightness-95"
                        style={occStyle(occ)}
                        title={monthChipTitle(occ)}
                        onclick={() => (detailOcc = occ)}
                      >
                        {#if occ.allDay}
                          <span class="h-1.5 w-1.5 shrink-0 rounded-full" style="background:{occurrenceColor(occ)}"></span>
                        {:else}
                          <span class="shrink-0 tabular-nums text-[10px] text-ink2">{formatTimeShort(occ.startAt)}</span>
                        {/if}
                        <span class="truncate">{occ.title}</span>
                      </button>
                    {/each}
                    {#if more > 0}
                      <button
                        type="button"
                        class="pointer-events-auto min-h-8 w-full rounded px-1 py-1 text-left text-[10.5px] font-medium text-teal transition hover:bg-tealsoft"
                        onclick={() => (dayDetail = day)}
                      >
                        +{more} more
                      </button>
                    {/if}
                  </div>
                </div>
              </div>
            {/each}
          </div>
        {:else if view === "week"}
          <div class="grid border-b border-line" style="grid-template-columns:56px repeat(7,minmax(0,1fr))">
            <div class="px-2 py-2 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Time</div>
            {#each weekDays as day, i (day)}
              {@const isTodayCol = day === today}
              <button
                type="button"
                class="border-l border-line px-1 py-1.5 text-center transition hover:bg-surface2/60"
                onclick={() => {
                  anchor = day;
                  view = "day";
                }}
                aria-label={`Open day view for ${formatDayLong(day)}`}
              >
                <div class="text-[10px] font-semibold uppercase tracking-[0.08em] {isTodayCol ? 'text-accent' : 'text-muted'}">{weekdayShort[i]}</div>
                <div class="mt-0.5 flex justify-center">
                  <span class="flex h-6 w-6 items-center justify-center rounded-full text-[12px] font-semibold tabular-nums {isTodayCol ? 'bg-accent text-accentink' : 'text-ink2'}">
                    {weekDayNum(day)}
                  </span>
                </div>
              </button>
            {/each}
          </div>
          <div class="grid border-b border-line" style="grid-template-columns:56px repeat(7,minmax(0,1fr))">
            <div class="px-2 py-1.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">All-day</div>
            {#each weekAllDay as col (col.day)}
              <div class="min-h-[38px] space-y-0.5 border-l border-line p-1">
                {#each col.events.slice(0, 2) as occ (occ.key)}
                  <button
                    type="button"
                    class="block w-full truncate rounded border-l-2 px-1 py-0.5 text-left text-[10.5px] font-medium text-ink transition hover:brightness-95"
                    style={occStyle(occ)}
                    title={occ.title}
                    onclick={() => (detailOcc = occ)}
                  >
                    {occ.title}
                  </button>
                {/each}
                {#if col.events.length > 2}
                  <button
                    type="button"
                    class="w-full rounded px-1 text-left text-[10.5px] font-medium text-teal hover:bg-tealsoft"
                    onclick={() => (dayDetail = col.day)}
                  >
                    +{col.events.length - 2} more
                  </button>
                {/if}
              </div>
            {/each}
          </div>
          <div class="max-h-[620px] overflow-y-auto" bind:this={weekScrollEl}>
            <div class="grid" style="grid-template-columns:56px repeat(7,minmax(0,1fr))">
              <div class="relative" style="height:{24 * HOUR_H}px">
                {#each hours as h (h)}
                  <div class="relative border-b border-line/70 text-right text-[10px] tabular-nums text-muted" style="height:{HOUR_H}px">
                    {#if h > 0}
                      <span class="absolute right-1.5 top-0 -translate-y-1/2 bg-surface px-0.5">{formatHourLabel(h)}</span>
                    {/if}
                  </div>
                {/each}
              </div>
              {#each weekLayouts as col (col.day)}
                <div class="relative border-l border-line" style="height:{24 * HOUR_H}px">
                  {#each hours as h (h)}
                    <button
                      type="button"
                      class="block w-full border-b border-line/70 transition hover:bg-surface2/60"
                      style="height:{HOUR_H}px"
                      aria-label={`Add event on ${formatDay(col.day)} at ${formatHourLabel(h)}`}
                      onclick={() => openNew(col.day, h)}
                    ></button>
                  {/each}
                  {#each col.timed as p (p.occ.key)}
                    {@const top = (p.startMin / 60) * HOUR_H}
                    {@const height = Math.max(32, ((p.endMin - p.startMin) / 60) * HOUR_H - 2)}
                    <button
                      type="button"
                      class="absolute z-10 overflow-hidden rounded-md border-l-2 px-1 py-0.5 text-left text-[11px] leading-tight text-ink shadow-sm transition hover:z-20 hover:brightness-95"
                      style="top:{top}px;height:{height}px;left:calc({(p.col / p.cols) * 100}% + 2px);width:calc({100 / p.cols}% - 4px);{occStyle(p.occ)}"
                      title={`${formatEventTimeCompact(p.occ)} ${p.occ.title}`}
                      onclick={() => (detailOcc = p.occ)}
                    >
                      <span class="block truncate font-semibold">{p.occ.title}</span>
                      {#if height >= 34}
                        <span class="block truncate text-[10px] text-ink2">{formatTimeShort(p.occ.startAt)}</span>
                      {/if}
                    </button>
                  {/each}
                  {#if isCurrentDay(col.day)}
                    <div class="pointer-events-none absolute left-0 right-0 z-20" style="top:{nowLineTop()}px">
                      <div class="relative h-px bg-bad">
                        <span class="absolute -left-1 -top-[3px] h-[7px] w-[7px] rounded-full bg-bad"></span>
                      </div>
                    </div>
                  {/if}
                </div>
              {/each}
            </div>
          </div>
        {:else if view === "day"}
          {#if dayList.length === 0}
            <EmptyState
              icon={CalendarDays}
              title="Nothing scheduled"
              hint="No events on this day. Add one to start filling your schedule."
              tone={toneTiles.teal}
            >
              {#snippet action()}
                <button class="btn-accent btn-sm" onclick={() => openNew(anchor)} disabled={!hasWritableBook}>
                  <Plus size={14} /> New event
                </button>
              {/snippet}
            </EmptyState>
          {:else}
            <div class="divide-y divide-line">
              {#each dayList as occ (occ.key)}
                {@const cat = categoryMeta(occ.category)}
                <div class="flex items-start gap-3 px-4 py-3.5 transition hover:bg-surface2/40">
                  <div class="w-[92px] shrink-0 pt-0.5 text-right">
                    {#if occ.allDay}
                      <span class="chip-teal">All day</span>
                    {:else}
                      <div class="text-[12.5px] font-semibold tabular-nums text-ink">{formatTimeShort(occ.startAt)}</div>
                      <div class="text-[11px] tabular-nums text-muted">{formatTimeShort(occ.endAt)}</div>
                    {/if}
                  </div>
                  <span class="mt-0.5 h-10 w-1.5 shrink-0 rounded-full" style="background:{occurrenceColor(occ)}"></span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        class="inline-flex min-h-8 items-center text-left text-[13.5px] font-semibold text-ink transition hover:text-teal"
                        onclick={() => (detailOcc = occ)}
                      >
                        {occ.title}
                      </button>
                      {#if occ.source === "ics"}
                        <span class="chip-teal"><Lock size={10} /> ICS</span>
                      {/if}
                      {#if cat.key !== "general"}
                        <span
                          class="inline-flex items-center rounded-md px-1.5 py-0.5 text-[10.5px] font-medium"
                          style="background:{tint(cat.color)};color:{cat.color}"
                        >
                          {cat.name}
                        </span>
                      {/if}
                      <span class="chip-neutral">{occ.bookName}</span>
                      {#if occ.rrule}
                        <span class="chip-neutral" title={repeatSummary(occ.rrule, occ.rruleUntil, occ.allDay)}>
                          <Repeat size={10} /> Repeats
                        </span>
                      {/if}
                    </div>
                    {#if occ.location}
                      <div class="mt-1 flex items-center gap-1.5 text-[12px] text-muted">
                        <MapPin size={12} class="shrink-0" />
                        <span class="truncate">{occ.location}</span>
                      </div>
                    {/if}
                    {#if occ.description}
                      <p class="mt-1 line-clamp-2 text-[12.5px] leading-relaxed text-ink2">{occ.description}</p>
                    {/if}
                    {#if (occ.reminderMinutes ?? []).length > 0 || (occ.links ?? []).length > 0}
                      <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                        {#each occ.reminderMinutes ?? [] as m (m)}
                          <span class="inline-flex items-center gap-1 rounded-md bg-surface2 px-1.5 py-0.5 text-[10.5px] font-medium text-muted">
                            <Bell size={10} /> {reminderLabel(m)}
                          </span>
                        {/each}
                        {#each occ.links ?? [] as l (l.id)}
                          <span
                            class="inline-flex items-center gap-1 rounded-md border border-line px-1.5 py-0.5 text-[10.5px] font-medium text-ink2"
                            title={l.found ? l.label : "Linked item no longer exists"}
                          >
                            <Link2 size={10} class="text-muted" />
                            <span class="text-muted">{linkModuleLabel(l.module)}:</span> {l.label}
                          </span>
                        {/each}
                      </div>
                    {/if}
                  </div>
                  {#if occ.source !== "ics"}
                    <button
                      type="button"
                      class="btn-ghost !h-8 !w-8 shrink-0 !px-0"
                      aria-label={`Edit ${occ.title}`}
                      title="Edit event"
                      onclick={() => requestEdit(occ)}
                    >
                      <Pencil size={14} />
                    </button>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        {:else if view === "plan"}
          {#if planGroups.length === 0}
            <EmptyState
              icon={Layers}
              title={categoryFilter ? `No ${normalizeCategoryName(categoryFilter)} plans yet` : "No plans in this window"}
              hint="Plans are grouped by category so you can see what needs attention next."
              tone={toneTiles.info}
            >
              {#snippet action()}
                <button class="btn-accent btn-sm" onclick={() => openNewPlan()} disabled={!hasWritableBook}>
                  <Plus size={14} /> New plan
                </button>
              {/snippet}
            </EmptyState>
          {:else}
            <div class="grid gap-3 p-4 md:grid-cols-2">
              {#each planGroups as group (group.meta.key)}
                {@const GroupIcon = group.meta.icon}
                <section class="rounded-xl border border-line bg-surface p-3">
                  <div class="flex items-start justify-between gap-2">
                    <div class="flex min-w-0 items-center gap-2.5">
                      <span
                        class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
                        style="background:{tint(group.meta.color)};color:{group.meta.color}"
                      >
                        <GroupIcon size={16} />
                      </span>
                      <div class="min-w-0">
                        <h3 class="truncate text-[13px] font-semibold text-ink">{group.meta.name}</h3>
                        <p class="text-[11px] text-muted">
                          {group.events.length} plan{group.events.length === 1 ? "" : "s"} in this window
                        </p>
                      </div>
                    </div>
                    <button
                      type="button"
                      class="btn-ghost !h-8 !w-8 shrink-0 !px-0"
                      title={`Add ${group.meta.name} plan`}
                      aria-label={`Add ${group.meta.name} plan`}
                      onclick={() => openNewPlan(group.meta.name)}
                      disabled={!hasWritableBook}
                    >
                      <Plus size={14} />
                    </button>
                  </div>
                  <div class="mt-2.5 space-y-0.5">
                    {#each group.events as occ (occ.key)}
                      <button
                        type="button"
                        class="flex w-full items-center gap-2.5 rounded-lg px-1.5 py-1.5 text-left transition hover:bg-surface2/60"
                        onclick={() => (detailOcc = occ)}
                      >
                        <span class="flex w-10 shrink-0 flex-col items-center justify-center rounded-md bg-surface2 px-1 py-1 leading-none">
                          <span class="text-[9px] font-semibold uppercase tracking-[0.08em] text-muted">{occMonthShort(occ)}</span>
                          <span class="mt-0.5 text-[13px] font-semibold tabular-nums text-ink">{occDayNumber(occ)}</span>
                        </span>
                        <span class="min-w-0 flex-1">
                          <span class="block truncate text-[12.5px] font-medium text-ink">{occ.title}</span>
                          <span class="block truncate text-[11px] text-muted">
                            {planTimeLabel(occ)}{occ.location ? ` · ${occ.location}` : ""}
                          </span>
                        </span>
                        {#if occ.source === "ics"}<Lock size={11} class="shrink-0 text-muted" />{/if}
                      </button>
                    {/each}
                  </div>
                </section>
              {/each}
            </div>
          {/if}
        {:else if view === "birthdays"}
          {#if birthdayList.length === 0}
            <EmptyState
              icon={Cake}
              title="No birthdays yet"
              hint="Add a birthday once and it repeats yearly in your calendar, plan view and birthday list."
              tone={toneTiles.rose}
            >
              {#snippet action()}
                <button class="btn-accent btn-sm" onclick={openNewBirthday} disabled={!hasWritableBook}>
                  <Cake size={14} /> Add birthday
                </button>
              {/snippet}
            </EmptyState>
          {:else}
            <div class="divide-y divide-line">
              {#each birthdayList as occ (occ.key)}
                {@const bdayColor = categoryMeta("Birthday").color}
                <div class="flex items-center gap-3 px-4 py-3.5 transition hover:bg-surface2/30">
                  <span
                    class="flex h-11 w-11 shrink-0 flex-col items-center justify-center rounded-xl leading-none"
                    style="background:{tint(bdayColor)};color:{bdayColor}"
                  >
                    <span class="text-[9px] font-semibold uppercase tracking-[0.08em]">{occMonthShort(occ)}</span>
                    <span class="mt-0.5 text-[15px] font-semibold tabular-nums">{occDayNumber(occ)}</span>
                  </span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        class="text-left text-[13.5px] font-semibold text-ink transition hover:text-rose"
                        onclick={() => (detailOcc = occ)}
                      >
                        {occ.title}
                      </button>
                      {#if occ.rrule}
                        <span class="chip-neutral"><Repeat size={10} /> Yearly</span>
                      {/if}
                      {#if occ.source === "ics"}
                        <span class="chip-teal"><Lock size={10} /> ICS</span>
                      {/if}
                    </div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-2 text-[12px] text-muted">
                      <span>{formatDayLong(occDay(occ))}</span>
                      <span class="inline-flex items-center rounded-full bg-rosesoft px-2 py-0.5 text-[10.5px] font-semibold text-rose">
                        {countdownLabel(occDay(occ))}
                      </span>
                    </div>
                  </div>
                  {#if occ.source !== "ics"}
                    <button
                      type="button"
                      class="btn-ghost !h-8 !w-8 shrink-0 !px-0"
                      aria-label={`Edit ${occ.title}`}
                      title="Edit birthday"
                      onclick={() => requestEdit(occ)}
                    >
                      <Pencil size={14} />
                    </button>
                  {/if}
                </div>
              {/each}
            </div>
          {/if}
        {:else}
          {#if agendaGroups.length === 0}
            <EmptyState
              icon={CalendarDays}
              title="No upcoming events"
              hint="Nothing scheduled in the next 14 days. Add an event or jump forward with the arrows."
              tone={toneTiles.teal}
            >
              {#snippet action()}
                <button class="btn-accent btn-sm" onclick={() => openNew(anchor)} disabled={!hasWritableBook}>
                  <Plus size={14} /> New event
                </button>
              {/snippet}
            </EmptyState>
          {:else}
            <div class="divide-y divide-line">
              {#each agendaGroups as group (group.day)}
                <div class="px-4 py-3">
                  <div class="mb-2 flex items-center gap-2">
                    <span class="text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">{agendaDayLabel(group.day)}</span>
                    {#if group.day === today}<span class="chip-accent">Today</span>{/if}
                  </div>
                  <div class="space-y-1.5">
                    {#each group.events as occ (occ.key)}
                      {@const cat = categoryMeta(occ.category)}
                      <button
                        type="button"
                        class="flex w-full items-center gap-3 rounded-lg border border-line bg-surface px-3 py-2.5 text-left transition hover:border-linestrong hover:bg-surface2/40"
                        onclick={() => (detailOcc = occ)}
                      >
                        <span class="w-[92px] shrink-0 text-[11.5px] font-medium tabular-nums text-muted">
                          {occ.allDay ? "All day" : formatEventTimeCompact(occ)}
                        </span>
                        <span class="h-8 w-1 shrink-0 rounded-full" style="background:{occurrenceColor(occ)}"></span>
                        <span class="min-w-0 flex-1">
                          <span class="flex flex-wrap items-center gap-1.5">
                            <span class="truncate text-[13px] font-semibold text-ink">{occ.title}</span>
                            {#if cat.key !== "general"}
                              <span
                                class="inline-flex items-center rounded-md px-1.5 py-0.5 text-[10.5px] font-medium"
                                style="background:{tint(cat.color)};color:{cat.color}"
                              >
                                {cat.name}
                              </span>
                            {/if}
                            {#if occ.source === "ics"}
                              <span class="chip-teal"><Lock size={10} /> ICS</span>
                            {/if}
                            <span class="chip-neutral">{occ.bookName}</span>
                          </span>
                          {#if occ.location}
                            <span class="mt-0.5 block truncate text-[11.5px] text-muted">{occ.location}</span>
                          {/if}
                        </span>
                        <ChevronRight size={15} class="shrink-0 text-muted" />
                      </button>
                    {/each}
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {/if}
      </section>
    {/if}
  </div>

  <aside class="card p-3 xl:sticky xl:top-[62px]">
    <div class="mb-2 flex items-center justify-between px-1">
      <div class="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-muted">
        <Layers size={12} /> Categories
      </div>
      {#if categoryFilter}
        <button class="text-[10.5px] font-medium text-accent hover:underline" onclick={clearCategoryFilter}>All</button>
      {:else}
        <span class="text-[10.5px] text-muted">All</span>
      {/if}
    </div>
    {#if categoryRows.length === 0}
      <p class="px-1 pb-1 text-[11px] leading-relaxed text-muted">Categories appear here as you add events.</p>
    {:else}
      <div class="space-y-0.5">
        {#each categoryRows as row (row.meta.key)}
          {@const Icon = row.meta.icon}
          {@const active = categoryKey(categoryFilter) === row.meta.key}
          <button
            type="button"
            class="flex w-full items-center gap-2 rounded-lg px-1.5 py-1.5 text-left transition
              {active ? 'bg-surface2 ring-1 ring-inset ring-linestrong' : 'hover:bg-surface2/60'}"
            aria-pressed={active}
            onclick={() => toggleCategoryFilter(row.meta.name)}
          >
            <span
              class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md"
              style="background:{tint(row.meta.color)};color:{row.meta.color}"
            >
              <Icon size={13} />
            </span>
            <span class="min-w-0 flex-1 truncate text-[12px] font-medium text-ink2">{row.meta.name}</span>
            <span class="shrink-0 text-[10.5px] tabular-nums text-muted">{row.count}</span>
          </button>
        {/each}
      </div>
    {/if}

    <div class="mt-3 border-t border-line px-1 pt-2.5">
      <div class="mb-1.5 flex items-center justify-between">
        <button
          type="button"
          class="flex min-h-8 items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-muted transition hover:text-ink"
          onclick={() => selectView("birthdays")}
        >
          <Cake size={12} /> Birthdays
        </button>
        {#if hasWritableBook}
          <button
            type="button"
            class="btn-ghost !h-8 !w-8 !px-0"
            title="Add birthday"
            aria-label="Add birthday"
            onclick={openNewBirthday}
          >
            <Plus size={12} />
          </button>
        {/if}
      </div>
      {#if upcomingBirthdayList.length === 0}
        <p class="px-0.5 pb-1 text-[11px] leading-relaxed text-muted">No upcoming birthdays. Add one to see it here every year.</p>
      {:else}
        <div class="space-y-0.5">
          {#each upcomingBirthdayList.slice(0, 4) as occ (occ.key)}
            <button
              type="button"
              class="flex w-full items-center gap-2 rounded-lg px-1 py-1.5 text-left transition hover:bg-surface2/60"
              onclick={() => {
                if (view === "birthdays") detailOcc = occ;
                else {
                  view = "plan";
                  categoryFilter = "Birthday";
                  anchor = occDay(occ);
                }
              }}
            >
              <span class="flex h-7 w-7 shrink-0 flex-col items-center justify-center rounded-md bg-rosesoft leading-none text-rose">
                <span class="text-[8px] font-semibold uppercase tracking-[0.06em]">{occMonthShort(occ)}</span>
                <span class="mt-0.5 text-[11px] font-semibold tabular-nums">{occDayNumber(occ)}</span>
              </span>
              <span class="min-w-0 flex-1">
                <span class="block truncate text-[12px] font-medium text-ink2">{occ.title}</span>
                <span class="block text-[10.5px] text-muted">{countdownLabel(occDay(occ))}</span>
              </span>
            </button>
          {/each}
          {#if upcomingBirthdayList.length > 4}
            <button
              type="button"
              class="w-full rounded-lg px-1 py-1 text-left text-[11px] font-medium text-accent transition hover:bg-surface2/60"
              onclick={() => selectView("birthdays")}
            >
              View all {upcomingBirthdayList.length} birthdays
            </button>
          {/if}
        </div>
      {/if}
    </div>

    <div class="mt-3 border-t border-line pt-2.5">
      <div class="mb-2 flex items-center justify-between px-1">
        <div class="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-muted">
          <Clock size={12} /> Calendars
        </div>
        <span class="text-[10.5px] text-muted">{visibleBooks}/{books.length} shown</span>
      </div>

      {#if books.length === 0}
        <p class="px-1 py-2 text-[12px] text-muted">No calendars loaded yet.</p>
      {:else}
        <div class="space-y-0.5">
          {#each books as b (b.id)}
            {@const sub = b.subscription}
            {@const isSynced = b.kind === "google" || b.kind === "caldav"}
            <div class="flex items-start gap-2 rounded-lg px-1.5 py-1.5 transition hover:bg-surface2/60 {b.visible ? '' : 'opacity-60'}">
              <label class="flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center">
                <input
                  type="checkbox"
                  class="h-[18px] w-[18px] shrink-0 cursor-pointer accent-[var(--teal)]"
                  checked={b.visible}
                  disabled={busyBookId === b.id}
                  aria-label={`Show ${b.name} in the calendar`}
                  onchange={() => toggleBook(b)}
                />
              </label>
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-1.5">
                  <span class="h-2.5 w-2.5 shrink-0 rounded-full" style="background:{b.color}"></span>
                  <span class="truncate text-[12.5px] font-medium text-ink2" title={b.name}>{b.name}</span>
                  {#if b.kind === "ics"}<Lock size={11} class="shrink-0 text-muted" />{/if}
                </div>
                <div class="mt-0.5 text-[10.5px] text-muted">
                  {b.eventCount} event{b.eventCount === 1 ? "" : "s"}
                  {#if b.kind === "ics" && sub}
                    <span> · {syncTimeLabel(sub.lastSyncedAt)}</span>
                  {/if}
                </div>
                {#if b.kind === "ics" && sub?.lastError}
                  <div class="mt-1 flex items-start gap-1 rounded-md bg-badsoft px-1.5 py-1 text-[10.5px] leading-snug text-bad" title={sub.lastError}>
                    <AlertTriangle size={11} class="mt-0.5 shrink-0" />
                    <span class="line-clamp-2">{sub.lastError}</span>
                  </div>
                {/if}
              </div>
              {#if b.kind === "ics" || isSynced}
                <button
                  type="button"
                  class="btn-ghost !h-8 !w-8 shrink-0 !px-0"
                  title="Sync now"
                  aria-label={`Sync ${b.name} now`}
                  disabled={busyBookId === b.id}
                  onclick={() => syncBook(b)}
                >
                  <RefreshCw size={12} class={busyBookId === b.id ? "animate-spin" : ""} />
                </button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}

      <div class="mt-2 border-t border-line pt-2">
        <button class="btn-secondary btn-sm w-full" onclick={() => (managerOpen = true)}>
          <CalendarDays size={13} /> Manage calendars
        </button>
        {#if books.some((b) => b.kind === "ics") || books.some((b) => b.kind === "google" || b.kind === "caldav")}
          <p class="mt-2 px-1 text-[10.5px] leading-relaxed text-muted">ICS calendars are read-only. Google and CalDAV calendars sync both ways in the background.</p>
        {/if}
      </div>
    </div>
  </aside>
</div>

{#if showForm}
  <EventFormModal
    event={formEvent}
    defaults={formDefaults}
    books={books}
    onclose={() => (showForm = false)}
    onsaved={() => {
      void loadBooks(true);
      void reloadEvents(true);
      void loadBirthdays();
    }}
  />
{/if}

{#if detailOcc}
  <EventDetailModal
    occ={detailOcc}
    onclose={() => (detailOcc = null)}
    onedit={() => {
      if (detailOcc) requestEdit(detailOcc);
    }}
    ondelete={() => {
      if (detailOcc) requestDelete(detailOcc);
    }}
  />
{/if}

{#if deleting}
  <ConfirmDialog
    title="Delete event?"
    message={deleting.rrule
      ? `"${deleting.title}" repeats. Deleting it removes the whole series, not just this occurrence.`
      : `Delete "${deleting.title}"? This cannot be undone.`}
    confirmLabel="Delete event"
    busy={deleteBusy}
    onconfirm={confirmDelete}
    onclose={() => (deleteBusy ? undefined : (deleting = null))}
  />
{/if}

{#if dayDetail}
  {@const detailDay = dayDetail}
  {@const detailList = occurrencesOnDay(filteredOccurrences, detailDay)}
  <Modal
    title={formatDayLong(detailDay)}
    subtitle={`${detailList.length} event${detailList.length === 1 ? "" : "s"} on this day`}
    onclose={() => (dayDetail = null)}
  >
    {#if detailList.length === 0}
      <p class="py-4 text-center text-[13px] text-muted">Nothing scheduled on this day.</p>
    {:else}
      <div class="space-y-1.5">
        {#each detailList as occ (occ.key)}
          <button
            type="button"
            class="flex w-full items-center gap-2.5 rounded-lg border border-line bg-surface px-3 py-2 text-left transition hover:border-linestrong hover:bg-surface2/40"
            onclick={() => {
              dayDetail = null;
              detailOcc = occ;
            }}
          >
            <span class="w-[78px] shrink-0 text-[11px] font-medium tabular-nums text-muted">
              {occ.allDay ? "All day" : formatTimeShort(occ.startAt)}
            </span>
            <span class="h-6 w-1 shrink-0 rounded-full" style="background:{occurrenceColor(occ)}"></span>
            <span class="min-w-0 flex-1">
              <span class="block truncate text-[12.5px] font-medium text-ink">{occ.title}</span>
              <span class="flex items-center gap-1 text-[11px] text-muted">
                <span class="truncate">{occ.bookName}</span>
                {#if occ.source === "ics"}<span class="chip-teal !px-1 !py-0 !text-[10px]">ICS</span>{/if}
              </span>
            </span>
          </button>
        {/each}
      </div>
    {/if}
    {#snippet footer()}
      <div class="text-[11px] text-muted">{formatDayLong(detailDay)}</div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary" onclick={() => (dayDetail = null)}>Close</button>
        {#if hasWritableBook}
          <button
            class="btn-accent"
            onclick={() => {
              const d = dayDetail;
              dayDetail = null;
              if (d) openNew(d);
            }}
          >
            <Plus size={14} /> New event
          </button>
        {/if}
      </div>
    {/snippet}
  </Modal>
{/if}

{#if managerOpen}
  <CalendarManagerModal
    onclose={() => (managerOpen = false)}
    onchanged={() => {
      void loadBooks(true);
      void reloadEvents(true);
      void loadBirthdays();
    }}
  />
{/if}
