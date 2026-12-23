<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as ScheduleService from "../../../bindings/persona/scheduleservice";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type {
    CalendarBook,
    Event,
    EventInput,
    EventLinkInput,
  } from "../../../bindings/persona/internal/modules/schedule/models";
  import {
    buildRepeatRule,
    calendarColors,
    defaultEventDates,
    emptyEventInput,
    eventToInput,
    linkModuleLabel,
    localDateTimeToISO,
    parseRRule,
    reminderLabel,
    reminderPresets,
    rfcDateKey,
    rfcTimeValue,
    allDayBounds,
    weekdayOptions,
    tint,
  } from "../schedule";
  import { emptyNoteFilter } from "../notes";
  import { CATEGORY_PRESETS, categoryKey, categoryMeta, normalizeCategoryName } from "../scheduleCategories";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check, Plus, Tag, Trash2 } from "lucide-svelte";

  let {
    event = null,
    defaults = {},
    books = [],
    onclose,
    onsaved,
  }: {
    event?: Event | null;
    defaults?: Partial<EventInput>;
    books?: CalendarBook[];
    onclose: () => void;
    onsaved?: (ev: Event) => void;
  } = $props();

  interface LinkOption {
    id: number;
    label: string;
  }

  const initial = untrack(() => event);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? eventToInput(initial) : emptyEventInput(defaults)));
  const writableBooks = $derived((books ?? []).filter((b) => b.kind !== "ics"));
  const bookLocked = untrack(() => initial?.source === "google" || initial?.source === "caldav");

  const fallbackStart = untrack(() => {
    if (base.startAt) return base.startAt;
    const d = defaultEventDates(todayISO(), 9);
    return d.startAt;
  });
  const fallbackEnd = untrack(() => {
    if (base.endAt) return base.endAt;
    if (base.startAt) return defaultEventDates(rfcDateKey(base.startAt), 9).endAt;
    return defaultEventDates(todayISO(), 9).endAt;
  });

  const bounds = untrack(() => allDayBounds(fallbackStart, fallbackEnd));
  const parsedRepeat = untrack(() => parseRRule(base.rrule, base.rruleUntil));
  const initialStartDate = untrack(() => (base.allDay ? bounds.startDate : rfcDateKey(fallbackStart) || todayISO()));

  let title = $state(base.title);
  let bookId = $state(
    base.bookId ||
      untrack(() => writableBooks.find((b) => b.visible)?.id ?? writableBooks[0]?.id ?? 0),
  );
  let allDay = $state(base.allDay);
  let startDate = $state(initialStartDate);
  let startTime = $state(base.allDay ? "09:00" : rfcTimeValue(fallbackStart));
  let endDate = $state(base.allDay ? bounds.endDate : rfcDateKey(fallbackEnd) || initialStartDate);
  let endTime = $state(base.allDay ? "10:00" : rfcTimeValue(fallbackEnd));
  let location = $state(base.location);
  let description = $state(base.description);
  let category = $state(normalizeCategoryName(base.category));
  let customCategoryOpen = $state(!CATEGORY_PRESETS.some((p) => p.key === categoryKey(base.category)));
  let color = $state(base.color ?? "");
  let repeatFreq = $state<string>(parsedRepeat.freq === "none" ? "none" : parsedRepeat.freq);
  let repeatInterval = $state(parsedRepeat.interval || 1);
  let repeatWeekdays = $state<number[]>(
    parsedRepeat.weekdays.length
      ? [...parsedRepeat.weekdays]
      : [new Date(initialStartDate + "T00:00:00").getDay()],
  );
  let repeatEnds = $state<"never" | "on" | "count">(
    base.rruleUntil ? "on" : parsedRepeat.hasCount ? "count" : "never",
  );
  let repeatUntil = $state(base.rruleUntil || "");
  let repeatCount = $state(parsedRepeat.hasCount ? parsedRepeat.count : 5);
  let reminders = $state<number[]>([...(base.reminderMinutes ?? [])]);
  let customReminder = $state("");
  let links = $state<EventLinkInput[]>((base.links ?? []).map((l) => ({ ...l })));
  let linkOptions = $state<Record<string, LinkOption[]>>({ projects: [], todos: [], notes: [], skills: [] });
  let linksLoading = $state(true);
  let busy = $state(false);
  let error = $state("");

  const linkModules = ["projects", "todos", "notes", "skills"];
  const customReminders = $derived(reminders.filter((m) => !reminderPresets.some((p) => p.minutes === m)));
  const activeCategory = $derived(categoryMeta(category));
  const isCustomCategory = $derived(customCategoryOpen || !activeCategory.preset);
  const previewColor = $derived(
    color ||
      (activeCategory.key !== "general" ? activeCategory.color : "") ||
      writableBooks.find((b) => b.id === bookId)?.color ||
      calendarColors[0],
  );

  onMount(() => {
    void loadLinkOptions();
  });

  async function loadLinkOptions() {
    linksLoading = true;
    try {
      const [projs, tasks, notes, skills] = await Promise.allSettled([
        ProjectsService.ListProjects({ status: "all", search: "", category: "", tag: "" }),
        TodosService.ListTasks({
          view: "all",
          projectId: 0,
          boardId: 0,
          columnId: 0,
          tag: "",
          priority: 0,
          search: "",
          today: "",
        }),
        NotesService.ListNotes(emptyNoteFilter({ view: "all" })),
        SkillsService.ListSkills({ status: "", category: "", search: "", includeArchived: false }),
      ]);
      linkOptions = {
        projects:
          projs.status === "fulfilled"
            ? (projs.value ?? []).map((p) => ({ id: p.id, label: p.name }))
            : [],
        todos:
          tasks.status === "fulfilled"
            ? (tasks.value ?? []).map((t) => ({ id: t.id, label: t.title }))
            : [],
        notes:
          notes.status === "fulfilled"
            ? (notes.value ?? []).map((n) => ({
                id: n.id,
                label: (n.title ?? "").trim() || "Untitled note",
              }))
            : [],
        skills:
          skills.status === "fulfilled"
            ? (skills.value ?? []).map((s) => ({ id: s.id, label: s.name }))
            : [],
      };
    } finally {
      linksLoading = false;
    }
  }

  function optionsFor(module: string, currentId: number): LinkOption[] {
    const options = linkOptions[module] ?? [];
    if (currentId > 0 && !options.some((o) => o.id === currentId)) {
      return [...options, { id: currentId, label: `Current item #${currentId}` }];
    }
    return options;
  }

  function toggleAllDay() {
    allDay = !allDay;
    if (allDay) {
      if (endDate < startDate) endDate = startDate;
    }
  }

  function selectCategory(name: string) {
    category = normalizeCategoryName(name);
    customCategoryOpen = false;
    if (categoryKey(category) === "birthday") {
      if (!allDay) {
        allDay = true;
        if (endDate < startDate) endDate = startDate;
      }
      if (repeatFreq === "none") {
        repeatFreq = "yearly";
        repeatInterval = 1;
        repeatEnds = "never";
        repeatUntil = "";
      }
    }
  }

  function openCustomCategory() {
    customCategoryOpen = true;
    if (activeCategory.preset) category = "";
  }

  function togglePreset(minutes: number) {
    if (reminders.includes(minutes)) reminders = reminders.filter((m) => m !== minutes);
    else reminders = [...reminders, minutes].sort((a, b) => a - b);
  }

  function addCustomReminder() {
    const n = Number(customReminder);
    if (!Number.isFinite(n) || n < 0 || n > 43200) {
      error = "Custom reminder must be between 0 and 43200 minutes (30 days).";
      return;
    }
    const mins = Math.round(n);
    if (!reminders.includes(mins)) reminders = [...reminders, mins].sort((a, b) => a - b);
    customReminder = "";
    error = "";
  }

  function removeReminder(minutes: number) {
    reminders = reminders.filter((m) => m !== minutes);
  }

  function toggleWeekday(day: number) {
    if (repeatWeekdays.includes(day)) repeatWeekdays = repeatWeekdays.filter((d) => d !== day);
    else repeatWeekdays = [...repeatWeekdays, day];
  }

  function addLink() {
    links = [...links, { module: "projects", entityId: 0 }];
  }

  function removeLink(index: number) {
    links = links.filter((_, i) => i !== index);
  }

  function updateLinkModule(index: number, module: string) {
    links = links.map((l, i) => (i === index ? { module, entityId: 0 } : l));
  }

  function updateLinkEntity(index: number, entityId: number) {
    links = links.map((l, i) => (i === index ? { ...l, entityId } : l));
  }

  async function save() {
    if (busy) return;
    error = "";
    if (!title.trim()) {
      error = "Event title is required.";
      return;
    }
    if (!bookId) {
      error = "Choose a calendar first.";
      return;
    }
    if (!startDate) {
      error = "Start date is required.";
      return;
    }
    if (!allDay && (!startTime || !endTime)) {
      error = "Start and end times are required.";
      return;
    }
    if (endDate < startDate) {
      error = "End date cannot be before the start date.";
      return;
    }
    const startAt = allDay ? startDate : localDateTimeToISO(startDate, startTime);
    const endAtInput = allDay ? endDate : localDateTimeToISO(endDate || startDate, endTime);
    if (!allDay && new Date(endAtInput).getTime() <= new Date(startAt).getTime()) {
      error = "End must be after start.";
      return;
    }
    if (repeatFreq !== "none" && repeatEnds === "on") {
      if (!repeatUntil) {
        error = "Choose an end date for the repeat, or set it to never end.";
        return;
      }
      if (repeatUntil < startDate) {
        error = "Repeat end date cannot be before the start date.";
        return;
      }
    }
    if (links.some((l) => !l.module || l.entityId <= 0)) {
      error = "Choose a linked item for each link, or remove the empty link.";
      return;
    }
    const { rrule, rruleUntil } = buildRepeatRule(
      repeatFreq,
      repeatInterval,
      repeatWeekdays,
      repeatEnds,
      repeatUntil,
      repeatCount,
    );
    const payload: EventInput = {
      id: initial?.id ?? 0,
      bookId,
      title: title.trim(),
      description: description.trim(),
      location: location.trim(),
      category: normalizeCategoryName(category),
      startAt,
      endAt: endAtInput,
      allDay,
      color,
      rrule,
      rruleUntil,
      reminderMinutes: [...reminders].sort((a, b) => a - b),
      links: links.map((l) => ({ module: l.module, entityId: l.entityId })),
    };
    busy = true;
    try {
      const saved = isEdit
        ? await ScheduleService.UpdateEvent(payload)
        : await ScheduleService.CreateEvent(payload);
      toasts.success(isEdit ? "Event saved" : "Event created");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit event" : "New event"}
  subtitle={isEdit && initial?.rrule ? "Changes apply to the whole repeating series." : ""}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form
    class="space-y-4"
    onsubmit={(e) => {
      e.preventDefault();
      void save();
    }}
  >
    <div class="flex items-start gap-3">
      <span class="mt-5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl" style="background:{tint(previewColor)}">
        <span class="h-3 w-3 rounded-full" style="background:{previewColor}"></span>
      </span>
      <div class="min-w-0 flex-1">
        <label class="label" for="event-title">Title</label>
        <input id="event-title" class="input" bind:value={title} placeholder="What is happening?" use:focusOnMount />
      </div>
    </div>

    <div>
      <span class="label">Category</span>
      <div class="flex flex-wrap gap-1.5" role="group" aria-label="Event category">
        {#each CATEGORY_PRESETS as c (c.key)}
          {@const Icon = c.icon}
          {@const active = !customCategoryOpen && activeCategory.key === c.key}
          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[11.5px] font-medium transition
              {active ? '' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            style={active ? `border-color:${c.color};background:${tint(c.color)};color:${c.color}` : ""}
            aria-pressed={active}
            onclick={() => selectCategory(c.name)}
          >
            <Icon size={13} />
            {c.name}
          </button>
        {/each}
        <button
          type="button"
          class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[11.5px] font-medium transition
            {isCustomCategory ? '' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
          style={isCustomCategory ? `border-color:${activeCategory.color};background:${tint(activeCategory.color)};color:${activeCategory.color}` : ""}
          aria-pressed={isCustomCategory}
          onclick={openCustomCategory}
        >
          <Tag size={13} />
          Custom
        </button>
      </div>
      {#if isCustomCategory}
        <input
          id="event-category"
          class="input mt-2 !h-9"
          bind:value={category}
          maxlength="60"
          placeholder="e.g. Volunteering, Music, Clients…"
          aria-label="Custom category"
          autocomplete="off"
        />
      {/if}
      {#if customCategoryOpen && category.trim() === ""}
        <p class="mt-1.5 text-[11px] leading-relaxed text-muted">Leave blank to use General.</p>
      {:else if activeCategory.key === "birthday"}
        <p class="mt-1.5 text-[11px] leading-relaxed text-muted">Birthday preset: all-day and repeats yearly. You can still adjust time or repeat below.</p>
      {/if}
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="event-book">Calendar</label>
        <select id="event-book" class="input" bind:value={bookId} disabled={bookLocked}>
          {#if writableBooks.length === 0}
            <option value={0}>No writable calendars</option>
          {/if}
          {#each writableBooks as b (b.id)}
            <option value={b.id}>{b.name}{b.kind === "google" ? " · Google" : b.kind === "caldav" ? " · CalDAV" : ""}</option>
          {/each}
        </select>
        {#if bookLocked}
          <p class="mt-1 text-[11px] text-muted">Synced events stay in their calendar. To move one, delete it and create it in another calendar.</p>
        {/if}
      </div>
      <div>
        <span class="label">Time</span>
        <label class="flex h-[42px] cursor-pointer items-center gap-2 rounded-[8px] border border-line bg-surface px-3 text-sm text-ink2">
          <input type="checkbox" class="h-4 w-4 accent-[var(--teal)]" aria-label="All-day event" checked={allDay} onchange={toggleAllDay} />
          All-day event
        </label>
      </div>
    </div>

    {#if allDay}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="event-start-date">Start date</label>
          <input
            id="event-start-date"
            type="date"
            class="input"
            aria-label="Start date"
            bind:value={startDate}
            onchange={() => {
              if (endDate < startDate) endDate = startDate;
            }}
          />
        </div>
        <div>
          <label class="label" for="event-end-date">End date (inclusive)</label>
          <input id="event-end-date" type="date" class="input" aria-label="End date (inclusive)" bind:value={endDate} min={startDate} />
        </div>
      </div>
    {:else}
      <div class="grid gap-3 sm:grid-cols-2">
        <div class="grid grid-cols-[1fr_auto] gap-2">
          <div>
            <label class="label" for="event-start-date">Start date</label>
            <input
              id="event-start-date"
              type="date"
              class="input"
              aria-label="Start date"
              bind:value={startDate}
              onchange={() => {
                if (endDate < startDate) endDate = startDate;
              }}
            />
          </div>
          <div>
            <label class="label" for="event-start-time">Time</label>
            <input id="event-start-time" type="time" class="input !px-2.5" aria-label="Start time" bind:value={startTime} />
          </div>
        </div>
        <div class="grid grid-cols-[1fr_auto] gap-2">
          <div>
            <label class="label" for="event-end-date">End date</label>
            <input id="event-end-date" type="date" class="input" aria-label="End date" bind:value={endDate} min={startDate} />
          </div>
          <div>
            <label class="label" for="event-end-time">Time</label>
            <input id="event-end-time" type="time" class="input !px-2.5" aria-label="End time" bind:value={endTime} />
          </div>
        </div>
      </div>
    {/if}

    <div class="rounded-lg border border-line bg-surface2/40 p-3">
      <div class="grid gap-3 sm:grid-cols-3">
        <div>
          <label class="label" for="event-repeat">Repeat</label>
          <select id="event-repeat" class="input" bind:value={repeatFreq}>
            <option value="none">Does not repeat</option>
            <option value="daily">Daily</option>
            <option value="weekly">Weekly</option>
            <option value="monthly">Monthly</option>
            <option value="yearly">Yearly</option>
          </select>
        </div>
        {#if repeatFreq !== "none"}
          <div>
            <label class="label" for="event-interval">Every</label>
            <div class="flex items-center gap-2">
              <input id="event-interval" type="number" min="1" max="999" class="input" aria-label="Repeat interval" bind:value={repeatInterval} />
              <span class="shrink-0 text-xs text-muted">
                {repeatFreq === "daily"
                  ? (repeatInterval === 1 ? "day" : "days")
                  : repeatFreq === "weekly"
                    ? (repeatInterval === 1 ? "week" : "weeks")
                    : repeatFreq === "yearly"
                      ? (repeatInterval === 1 ? "year" : "years")
                      : repeatInterval === 1 ? "month" : "months"}
              </span>
            </div>
          </div>
          <div>
            <label class="label" for="event-ends">Ends</label>
            <select id="event-ends" class="input" bind:value={repeatEnds}>
              <option value="never">Never</option>
              <option value="on">On date</option>
              <option value="count">After count</option>
            </select>
          </div>
        {/if}
      </div>

      {#if repeatFreq === "weekly"}
        <div class="mt-3">
          <span class="label">Repeat on</span>
          <div class="flex flex-wrap gap-1.5">
            {#each weekdayOptions as w (w.value)}
              <button
                type="button"
                class="flex h-8 w-9 items-center justify-center rounded-lg border text-xs font-semibold transition
                  {repeatWeekdays.includes(w.value)
                    ? 'border-teal/50 bg-tealsoft text-teal'
                    : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
                aria-pressed={repeatWeekdays.includes(w.value)}
                aria-label={w.label}
                onclick={() => toggleWeekday(w.value)}
              >
                {w.short}
              </button>
            {/each}
          </div>
        </div>
      {/if}

      {#if repeatFreq !== "none" && repeatEnds === "on"}
        <div class="mt-3 max-w-[220px]">
          <label class="label" for="event-until">Repeat end date</label>
          <input id="event-until" type="date" class="input" bind:value={repeatUntil} min={startDate} />
        </div>
      {:else if repeatFreq !== "none" && repeatEnds === "count"}
        <div class="mt-3 max-w-[220px]">
          <label class="label" for="event-count">Occurrences</label>
          <input id="event-count" type="number" min="1" max="10000" class="input" bind:value={repeatCount} />
        </div>
      {/if}
    </div>

    <div>
      <label class="label" for="event-location">Location</label>
      <input id="event-location" class="input" bind:value={location} placeholder="Room, address or link" />
    </div>

    <div>
      <label class="label" for="event-description">Description</label>
      <textarea
        id="event-description"
        class="input min-h-[76px] resize-y !py-2"
        bind:value={description}
        placeholder="Agenda, notes or details…"
      ></textarea>
    </div>

    <div>
      <span class="label">Reminders</span>
      <div class="flex flex-wrap items-center gap-1.5">
        {#each reminderPresets as p (p.minutes)}
          <button
            type="button"
            class="inline-flex min-h-8 min-w-8 items-center justify-center gap-1 rounded-md border px-2 text-[11px] font-medium transition
              {reminders.includes(p.minutes)
                ? 'border-teal/50 bg-tealsoft text-teal'
                : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            aria-pressed={reminders.includes(p.minutes)}
            onclick={() => togglePreset(p.minutes)}
          >
            {#if reminders.includes(p.minutes)}<Check size={11} />{/if}
            {p.label}
          </button>
        {/each}
      </div>
      {#if customReminders.length > 0}
        <div class="mt-2 flex flex-wrap gap-1.5">
          {#each customReminders as m (m)}
            <span class="inline-flex items-center gap-1 rounded-md border border-teal/40 bg-tealsoft px-2 py-1 text-[11px] font-medium text-teal">
              {reminderLabel(m)}
              <button type="button" class="inline-flex h-8 w-8 items-center justify-center rounded hover:bg-teal/15" aria-label={`Remove ${reminderLabel(m)}`} onclick={() => removeReminder(m)}>
                ×
              </button>
            </span>
          {/each}
        </div>
      {/if}
      <div class="mt-2 flex max-w-[280px] items-center gap-2">
        <input
          type="number"
          min="0"
          max="43200"
          class="input !h-8 !py-1 text-xs"
          bind:value={customReminder}
          placeholder="Custom minutes before"
          aria-label="Custom reminder minutes"
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              addCustomReminder();
            }
          }}
        />
        <button type="button" class="btn-secondary btn-sm shrink-0" onclick={addCustomReminder}>
          <Plus size={13} /> Add
        </button>
      </div>
    </div>

    <div>
      <div class="mb-1.5 flex items-center justify-between">
        <span class="label !mb-0">Linked items</span>
        <button type="button" class="btn-ghost !h-8 !px-2" onclick={addLink}>
          <Plus size={13} /> Add link
        </button>
      </div>
      {#if links.length === 0}
        <p class="text-[12px] text-muted">Link a project, task, note or skill to this event.</p>
      {:else}
        <div class="space-y-2">
          {#each links as link, i (i)}
            <div class="flex items-center gap-2">
              <select
                class="input !h-8 !w-[118px] !py-1 text-xs"
                value={link.module}
                aria-label="Link type"
                onchange={(e) => updateLinkModule(i, (e.currentTarget as HTMLSelectElement).value)}
              >
                {#each linkModules as m (m)}
                  <option value={m}>{linkModuleLabel(m)}</option>
                {/each}
              </select>
              <select
                class="input !h-8 min-w-0 flex-1 !py-1 text-xs"
                value={link.entityId}
                aria-label={`Linked ${linkModuleLabel(link.module)}`}
                onchange={(e) => updateLinkEntity(i, Number((e.currentTarget as HTMLSelectElement).value))}
              >
                <option value={0}>{linksLoading ? "Loading…" : "Select…"}</option>
                {#each optionsFor(link.module, link.entityId) as opt (opt.id)}
                  <option value={opt.id}>{opt.label}</option>
                {/each}
              </select>
              <button type="button" class="btn-ghost !h-8 !w-8 !px-0 text-muted hover:text-bad" aria-label="Remove link" onclick={() => removeLink(i)}>
                <Trash2 size={14} />
              </button>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          class="inline-flex min-h-8 items-center gap-1.5 rounded-md border px-2 text-[11px] font-medium transition
            {color === '' ? 'border-teal/50 bg-tealsoft text-teal' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
          aria-pressed={color === ''}
          onclick={() => (color = "")}
        >
          Calendar color
        </button>
        {#each calendarColors as c (c)}
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-full transition {color.toLowerCase() === c.toLowerCase() ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
            style="background:{c};--tw-ring-color:{c}"
            aria-label={`Override color ${c}`}
            aria-pressed={color.toLowerCase() === c.toLowerCase()}
            onclick={() => (color = c)}
          >
            {#if color.toLowerCase() === c.toLowerCase()}<Check size={12} class="text-white" />{/if}
          </button>
        {/each}
        <label class="ml-1 inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 text-[11px] text-muted hover:border-linestrong hover:text-ink">
          <input
            type="color"
            class="h-8 w-8 cursor-pointer border-0 bg-transparent p-0"
            value={color || previewColor}
            aria-label="Custom event color"
            oninput={(e) => (color = (e.currentTarget as HTMLInputElement).value)}
          />
          Custom
        </label>
      </div>
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if isEdit}Editing event #{initial?.id}{:else}Times use your local timezone{/if}
    </div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={() => void save()} disabled={busy || !title.trim() || bookId === 0}>
        {busy ? "Saving…" : isEdit ? "Save event" : "Create event"}
      </button>
    </div>
  {/snippet}
</Modal>
