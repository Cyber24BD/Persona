<script lang="ts">
  import Modal from "./Modal.svelte";
  import type { EventOccurrence } from "../../../bindings/persona/internal/modules/schedule/models";
  import {
    linkModuleLabel,
    occurrenceColor,
    occurrenceDayLabel,
    occurrenceTimeRange,
    reminderLabel,
    repeatSummary,
    tint,
  } from "../schedule";
  import { categoryMeta } from "../scheduleCategories";
  import { todayISO } from "../tasks";
  import {
    CalendarDays,
    MapPin,
    AlignLeft,
    Repeat,
    Bell,
    Link2,
    Lock,
    Pencil,
    Trash2,
    ExternalLink,
  } from "lucide-svelte";

  let {
    occ,
    onclose,
    onedit,
    ondelete,
  }: {
    occ: EventOccurrence;
    onclose: () => void;
    onedit?: () => void;
    ondelete?: () => void;
  } = $props();

  const isICS = $derived(occ.source === "ics" || occ.bookKind === "ics");
  const color = $derived(occurrenceColor(occ));
  const reminders = $derived(occ.reminderMinutes ?? []);
  const links = $derived(occ.links ?? []);
  const isRepeating = $derived(!!occ.rrule);
  const today = $derived(todayISO());
  const category = $derived(categoryMeta(occ.category));
  const CategoryIcon = $derived(category.icon);
</script>

<Modal title={occ.title} subtitle={occ.bookName} onclose={onclose}>
  <div class="space-y-3.5">
    <div class="flex items-start gap-3 rounded-xl border border-line bg-surface2/40 p-3">
      <span class="mt-0.5 h-9 w-1.5 shrink-0 rounded-full" style="background:{color}"></span>
      <div class="min-w-0 flex-1 space-y-1.5 text-[13px]">
        <div class="flex items-start gap-2 text-ink">
          <CalendarDays size={15} class="mt-0.5 shrink-0 text-muted" />
          <span class="font-medium">{occurrenceDayLabel(occ, today)}</span>
          {#if !occ.allDay}
            <span class="ml-auto shrink-0 text-[12px] text-muted">{occurrenceTimeRange(occ)}</span>
          {:else}
            <span class="chip-neutral ml-auto shrink-0">All day</span>
          {/if}
        </div>
        {#if isRepeating}
          <div class="flex items-start gap-2 text-[12px] text-muted">
            <Repeat size={14} class="mt-0.5 shrink-0" />
            <span>{repeatSummary(occ.rrule, occ.rruleUntil, occ.allDay)}</span>
          </div>
        {/if}
        <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
          <span
            class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-semibold"
            style="background:{tint(category.color)};color:{category.color}"
          >
            <CategoryIcon size={11} />
            {category.name}
          </span>
          <span class="chip-neutral">{occ.bookName}</span>
        </div>
      </div>
    </div>

    {#if isICS}
      <div class="flex items-start gap-2 rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[12px] text-muted">
        <Lock size={13} class="mt-0.5 shrink-0" />
        <span>Read-only event synced from an ICS subscription. Edit or remove the subscription to change it.</span>
      </div>
    {/if}

    {#if occ.location}
      <div class="flex items-start gap-2 text-[13px] text-ink2">
        <MapPin size={15} class="mt-0.5 shrink-0 text-muted" />
        <span class="break-words">{occ.location}</span>
      </div>
    {/if}

    {#if reminders.length > 0}
      <div>
        <div class="mb-1 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">
          <Bell size={12} /> Reminders
        </div>
        <div class="flex flex-wrap gap-1.5">
          {#each reminders as m (m)}
            <span class="chip-teal">{reminderLabel(m)}</span>
          {/each}
        </div>
      </div>
    {/if}

    {#if occ.description}
      <div>
        <div class="mb-1 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">
          <AlignLeft size={12} /> Description
        </div>
        <p class="whitespace-pre-wrap break-words rounded-lg border border-line bg-surface px-3 py-2 text-[13px] leading-relaxed text-ink2">{occ.description}</p>
      </div>
    {/if}

    {#if links.length > 0}
      <div>
        <div class="mb-1 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted">
          <Link2 size={12} /> Linked items
        </div>
        <div class="flex flex-wrap gap-1.5">
          {#each links as l (l.id)}
            <span
              class="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-[11.5px] font-medium {l.found ? 'border-line bg-surface text-ink2' : 'border-dashed border-line bg-surface2/50 text-muted'}"
              title={l.found ? l.label : "This linked item no longer exists"}
            >
              <span class="text-[10px] font-semibold uppercase tracking-[0.06em] text-muted">{linkModuleLabel(l.module)}</span>
              <span class="max-w-[200px] truncate">{l.label}</span>
              {#if l.found}<ExternalLink size={10} class="shrink-0 text-muted" />{/if}
            </span>
          {/each}
        </div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if isRepeating}Repeating series{:else if isICS}ICS calendar{:else if occ.bookKind === "google"}Google Calendar{:else if occ.bookKind === "caldav"}CalDAV calendar{:else}Local event{/if}
    </div>
    <div class="flex items-center gap-2">
      {#if !isICS}
        {#if ondelete}
          <button class="btn-danger" onclick={ondelete}>
            <Trash2 size={14} /> Delete
          </button>
        {/if}
        {#if onedit}
          <button class="btn-accent" onclick={onedit}>
            <Pencil size={14} /> Edit event
          </button>
        {/if}
      {:else}
        <button class="btn-secondary" onclick={onclose}>Close</button>
      {/if}
    </div>
  {/snippet}
</Modal>
