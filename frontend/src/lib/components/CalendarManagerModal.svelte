<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import { focusOnMount } from "../actions";
  import * as ScheduleService from "../../../bindings/persona/scheduleservice";
  import type { CalendarBook } from "../../../bindings/persona/internal/modules/schedule/models";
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
  } from "lucide-svelte";

  let {
    onclose,
    onchanged,
  }: {
    onclose: () => void;
    onchanged?: () => void;
  } = $props();

  type Mode = "list" | "add-local" | "add-ics" | "edit";

  let books = $state<CalendarBook[]>([]);
  let loading = $state(true);
  let mode = $state<Mode>("list");
  let editing = $state<CalendarBook | null>(null);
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

  onMount(() => {
    void load();
  });

  async function load(silent = false) {
    if (!silent) loading = true;
    try {
      books = (await ScheduleService.ListCalendarBooks()) ?? [];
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

  function openAddLocal() {
    error = "";
    formError = "";
    editing = null;
    name = "";
    color = nextColor();
    visible = true;
    mode = "add-local";
  }

  function openAddICS() {
    error = "";
    formError = "";
    editing = null;
    name = "";
    url = "";
    color = nextColor();
    refreshMinutes = 60;
    visible = true;
    mode = "add-ics";
  }

  function openEdit(b: CalendarBook) {
    error = "";
    formError = "";
    editing = b;
    name = b.name;
    color = b.color || calendarColors[0];
    url = b.subscription?.url ?? "";
    refreshMinutes = b.subscription?.refreshMinutes || 60;
    visible = b.visible;
    mode = "edit";
  }

  function backToList() {
    mode = "list";
    editing = null;
    formError = "";
    void load(true);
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

  async function syncBook(b: CalendarBook) {
    if (busyId != null) return;
    error = "";
    busyId = b.id;
    try {
      const updated = await ScheduleService.SyncICSSubscription(b.id);
      if (updated.subscription?.lastError) {
        toasts.error(errorMessage(updated.subscription.lastError));
      } else {
        toasts.success(`"${b.name}" synced`);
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
      const wasICS = deleting.kind === "ics";
      await ScheduleService.DeleteCalendarBook(deleting.id);
      deleting = null;
      toasts.success(wasICS ? `"${label}" unsubscribed` : `"${label}" deleted`);
      onchanged?.();
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function syncSummary(b: CalendarBook): string {
    const sub = b.subscription;
    if (!sub) return "";
    if (!sub.lastSyncedAt) return "Not synced yet";
    const d = new Date(sub.lastSyncedAt);
    if (isNaN(d.getTime())) return `Synced ${sub.lastSyncedAt}`;
    return `Synced ${d.toLocaleDateString(undefined, { month: "short", day: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })}`;
  }

  const modalTitle = $derived(
    mode === "add-local"
      ? "Add calendar book"
      : mode === "add-ics"
        ? "Add ICS subscription"
        : mode === "edit" && editing
          ? editing.kind === "ics"
            ? "Edit ICS subscription"
            : "Edit calendar book"
          : "Calendars",
  );

  const modalSubtitle = $derived(
    mode === "add-ics"
      ? "ICS feeds are read-only and refresh automatically in the background."
      : mode === "edit" && editing?.kind === "ics"
        ? "Changing the URL clears the cached sync and fetches the new feed."
        : mode === "list"
          ? "Local calendar books and read-only ICS subscriptions."
          : "",
  );
</script>

<Modal title={modalTitle} subtitle={modalSubtitle} onclose={saving ? () => {} : onclose} wide>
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
        <p class="mt-1 text-[12px] text-muted">Add a local calendar book, or subscribe to a read-only ICS feed.</p>
      </div>
    {:else}
      <div class="divide-y divide-line rounded-lg border border-line">
        {#each books as b (b.id)}
          {@const isICS = b.kind === "ics"}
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
                {:else}
                  <span class="chip-neutral">Local</span>
                {/if}
                {#if !b.visible}
                  <span class="chip-neutral">Hidden</span>
                {/if}
              </div>
              <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted">
                <span>{b.eventCount} event{b.eventCount === 1 ? "" : "s"}</span>
                {#if isICS && b.subscription}
                  <span>· {syncSummary(b)}</span>
                  <span>· every {b.subscription.refreshMinutes}m</span>
                {/if}
              </div>
              {#if isICS && b.subscription?.lastError}
                <div class="mt-1.5 flex items-start gap-1.5 rounded-md bg-badsoft px-2 py-1.5 text-[11px] leading-snug text-bad">
                  <AlertTriangle size={12} class="mt-0.5 shrink-0" />
                  <span class="min-w-0 break-words">{b.subscription.lastError}</span>
                </div>
              {/if}
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
              {#if isICS}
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
    <form
      class="space-y-4"
      onsubmit={(e) => (mode === "add-ics" || (mode === "edit" && editing?.kind === "ics") ? saveICS(e) : saveLocal(e))}
    >
      <div>
        <label class="label" for="calendar-name">
          {mode === "add-ics" || (mode === "edit" && editing?.kind === "ics") ? "Subscription name" : "Calendar name"}
        </label>
        <input
          id="calendar-name"
          class="input"
          bind:value={name}
          placeholder={mode === "add-ics" ? "For example: Team holidays, Work calendar" : "For example: Work, Personal, Family"}
          use:focusOnMount
        />
      </div>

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
        <div>
          <label class="label" for="calendar-refresh">Refresh interval</label>
          <select id="calendar-refresh" class="input" bind:value={refreshMinutes}>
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

      {#if mode === "edit"}
        <label class="flex min-h-8 cursor-pointer items-center gap-2 rounded-[8px] border border-line bg-surface px-3 py-2.5 text-[13px] text-ink2">
          <input type="checkbox" class="h-4 w-4 accent-[var(--teal)]" aria-label="Show this calendar in the schedule" bind:checked={visible} />
          Show this calendar in the schedule
        </label>
      {/if}

      {#if mode === "add-ics"}
        <p class="rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11.5px] leading-relaxed text-muted">
          Persona saves the subscription and tries to sync it immediately. If the feed is unreachable, it stays saved with the error shown so you can retry later.
        </p>
      {/if}

      {#if formError}
        <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{formError}</p>
      {/if}
    </form>
  {/if}

  {#snippet footer()}
    {#if mode === "list"}
      <div class="text-[11px] text-muted">
        {localCount} local · {icsCount} ICS
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary" onclick={onclose}>Close</button>
      </div>
    {:else}
      <div>
        <button class="btn-ghost" onclick={backToList} disabled={saving}>
          <ChevronLeft size={14} /> Back to calendars
        </button>
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary" onclick={backToList} disabled={saving}>Cancel</button>
        <button
          class="btn-accent"
          disabled={saving || !name.trim() || (mode === "add-ics" && !url.trim()) || (mode === "edit" && editing?.kind === "ics" && !url.trim())}
          onclick={(e) => (mode === "add-ics" || (mode === "edit" && editing?.kind === "ics") ? saveICS(e) : saveLocal(e))}
        >
          {saving
            ? "Saving…"
            : mode === "add-ics"
              ? "Add & sync"
              : mode === "edit" && editing?.kind === "ics"
                ? "Save subscription"
                : mode === "edit"
                  ? "Save calendar"
                  : "Create calendar"}
        </button>
      </div>
    {/if}
  {/snippet}
</Modal>

{#if deleting}
  <ConfirmDialog
    title={deleting.kind === "ics" ? "Remove ICS subscription?" : "Delete calendar book?"}
    message={deleting.kind === "ics"
      ? `"${deleting.name}" and all of its synced events will be removed from Persona. The online feed is not changed.`
      : `"${deleting.name}" and its ${deleting.eventCount} event${deleting.eventCount === 1 ? "" : "s"} will be permanently deleted.`}
    confirmLabel={deleting.kind === "ics" ? "Remove" : "Delete calendar"}
    busy={deleteBusy}
    onconfirm={confirmDelete}
    onclose={() => (deleteBusy ? undefined : (deleting = null))}
  />
{/if}
