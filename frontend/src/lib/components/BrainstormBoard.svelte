<script lang="ts">
  import { onDestroy, tick, untrack } from "svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { BrainstormCard } from "../../../bindings/persona/internal/modules/notes/models";
  import { cardColors, convertedModuleLabel } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Plus,
    GripVertical,
    Trash2,
    Palette,
    ChevronDown,
    Lightbulb,
    StickyNote,
    ListChecks,
    FolderKanban,
    GraduationCap,
    Check,
  } from "lucide-svelte";

  let {
    noteId,
    initialCards,
    onmutated,
    onopennote,
    onopenskill,
  }: {
    noteId: number;
    initialCards: BrainstormCard[];
    onmutated?: () => void;
    onopennote?: (id: number) => void;
    onopenskill?: (id: number) => void;
  } = $props();

  let cards = $state<BrainstormCard[]>(untrack(() => (initialCards ?? []).map((c) => ({ ...c }))));
  let selectedColor = $state(cardColors[0].value);
  let busyAdd = $state(false);
  let colorMenu = $state<number | null>(null);
  let convertMenu = $state<number | null>(null);
  let deleting = $state<BrainstormCard | null>(null);
  let deleteBusy = $state(false);
  let drag = $state<{ id: number; startX: number; startY: number; origX: number; origY: number; moved: boolean } | null>(null);

  const saveTimers: Record<number, ReturnType<typeof setTimeout>> = {};

  const canvasW = $derived(Math.max(760, 0, ...cards.map((c) => c.x + 300)));
  const canvasH = $derived(Math.max(440, 0, ...cards.map((c) => c.y + 260)));

  const convertTargets: { target: string; label: string; icon: typeof StickyNote }[] = [
    { target: "note", label: "Note", icon: StickyNote },
    { target: "task", label: "Task", icon: ListChecks },
    { target: "project", label: "Project", icon: FolderKanban },
    { target: "skill", label: "Skill", icon: GraduationCap },
  ];

  onDestroy(() => {
    for (const key of Object.keys(saveTimers)) {
      const id = Number(key);
      clearTimeout(saveTimers[id]);
      delete saveTimers[id];
      const card = cards.find((c) => c.id === id);
      if (card) void persistCard(card);
    }
  });

  async function addCard() {
    if (busyAdd) return;
    busyAdd = true;
    colorMenu = null;
    convertMenu = null;
    try {
      const n = cards.length;
      const x = 24 + (n % 4) * 254;
      const y = 24 + Math.floor(n / 4) * 176;
      const created = await NotesService.CreateCard(noteId, "", selectedColor, x, y);
      cards = [...cards, { ...created }];
      onmutated?.();
      await tick();
      const el = document.getElementById(`idea-${created.id}`) as HTMLTextAreaElement | null;
      el?.focus();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      busyAdd = false;
    }
  }

  function scheduleCardSave(card: BrainstormCard) {
    if (saveTimers[card.id]) clearTimeout(saveTimers[card.id]);
    saveTimers[card.id] = setTimeout(() => {
      delete saveTimers[card.id];
      void persistCard(card);
    }, 700);
  }

  async function persistCard(card: BrainstormCard) {
    try {
      const saved = await NotesService.UpdateCard({
        id: card.id,
        noteId,
        text: card.text,
        color: card.color,
        x: card.x,
        y: card.y,
      });
      card.updatedAt = saved.updatedAt;
      onmutated?.();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function flushCardTimer(id: number) {
    if (saveTimers[id]) {
      clearTimeout(saveTimers[id]);
      delete saveTimers[id];
    }
  }

  async function blurCard(card: BrainstormCard) {
    flushCardTimer(card.id);
    await persistCard(card);
  }

  async function setColor(card: BrainstormCard, color: string) {
    const prev = card.color;
    card.color = color;
    colorMenu = null;
    try {
      const saved = await NotesService.UpdateCard({
        id: card.id,
        noteId,
        text: card.text,
        color,
        x: card.x,
        y: card.y,
      });
      card.color = saved.color;
      card.updatedAt = saved.updatedAt;
      onmutated?.();
    } catch (e) {
      card.color = prev;
      toasts.error(errorMessage(e));
    }
  }

  async function convert(card: BrainstormCard, target: string) {
    convertMenu = null;
    if (card.convertedToModule) return;
    flushCardTimer(card.id);
    try {
      const res = await NotesService.ConvertCard(card.id, target);
      card.convertedToModule = res.card.convertedToModule;
      card.convertedToId = res.card.convertedToId;
      card.updatedAt = res.card.updatedAt;
      toasts.success(`Converted to ${convertedModuleLabel(res.toModule).toLowerCase()} #${res.toId}`);
      onmutated?.();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    const id = deleting.id;
    flushCardTimer(id);
    try {
      await NotesService.DeleteCard(id);
      cards = cards.filter((c) => c.id !== id);
      deleting = null;
      toasts.success("Idea deleted");
      onmutated?.();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  function startDrag(e: PointerEvent, card: BrainstormCard) {
    if (e.button !== 0) return;
    e.preventDefault();
    colorMenu = null;
    convertMenu = null;
    drag = {
      id: card.id,
      startX: e.clientX,
      startY: e.clientY,
      origX: card.x,
      origY: card.y,
      moved: false,
    };
  }

  function onPointerMove(e: PointerEvent) {
    if (!drag) return;
    const dx = e.clientX - drag.startX;
    const dy = e.clientY - drag.startY;
    if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
    const card = cards.find((c) => c.id === drag?.id);
    if (!card) return;
    card.x = Math.max(0, Math.min(20000, drag.origX + dx));
    card.y = Math.max(0, Math.min(20000, drag.origY + dy));
  }

  async function onPointerUp() {
    if (!drag) return;
    const d = drag;
    drag = null;
    if (!d.moved) return;
    const card = cards.find((c) => c.id === d.id);
    if (!card) return;
    try {
      const saved = await NotesService.MoveCard(d.id, card.x, card.y);
      card.x = saved.x;
      card.y = saved.y;
      card.updatedAt = saved.updatedAt;
      onmutated?.();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  function toggleColorMenu(e: MouseEvent, id: number) {
    e.stopPropagation();
    colorMenu = colorMenu === id ? null : id;
    convertMenu = null;
  }

  function toggleConvertMenu(e: MouseEvent, id: number) {
    e.stopPropagation();
    convertMenu = convertMenu === id ? null : id;
    colorMenu = null;
  }
</script>

<svelte:window
  onpointermove={onPointerMove}
  onpointerup={onPointerUp}
  onpointercancel={onPointerUp}
  onclick={() => {
    colorMenu = null;
    convertMenu = null;
  }}
/>

<div class="flex min-h-0 flex-1 flex-col">
  <div class="flex flex-wrap items-center justify-between gap-2 pb-3">
    <div class="flex flex-wrap items-center gap-2">
      <button class="btn-accent btn-sm" onclick={addCard} disabled={busyAdd}>
        <Plus size={14} /> {busyAdd ? "Adding…" : "Add idea"}
      </button>
      <div class="flex items-center gap-1 rounded-lg border border-line bg-surface px-2 py-1" role="group" aria-label="Color for new ideas">
        <span class="pr-1 text-[11px] text-muted">New idea color</span>
        {#each cardColors as c (c.value)}
          <button
            type="button"
            class="flex h-5 w-5 items-center justify-center rounded-full border border-black/10 transition hover:scale-110"
            style="background:{c.value}"
            title={c.label}
            aria-label={`${c.label} for new ideas`}
            aria-pressed={selectedColor === c.value}
            onclick={() => (selectedColor = c.value)}
          >
            {#if selectedColor === c.value}<Check size={11} class="text-black/70" />{/if}
          </button>
        {/each}
      </div>
    </div>
    <span class="hidden text-[11px] text-muted md:inline">Drag cards by the top bar · changes save automatically</span>
  </div>

  <div class="dot-grid relative min-h-0 flex-1 overflow-auto rounded-[10px] border border-line bg-surface">
    {#if cards.length === 0}
      <div class="flex h-full min-h-[300px] items-center justify-center p-6">
        <div class="flex flex-col items-center text-center">
          <span class="flex h-11 w-11 items-center justify-center rounded-xl border border-line bg-rosesoft text-rose">
            <Lightbulb size={20} />
          </span>
          <div class="mt-3 text-sm font-semibold text-ink">No ideas yet</div>
          <p class="mt-1 max-w-xs text-[12.5px] leading-relaxed text-muted">
            Add idea cards, arrange them on the canvas, then convert the best ones into notes, tasks, projects or skills.
          </p>
          <button class="btn-accent btn-sm mt-4" onclick={addCard} disabled={busyAdd}>
            <Plus size={14} /> Add idea
          </button>
        </div>
      </div>
    {:else}
      <div class="relative" style="width:{canvasW}px; height:{canvasH}px">
        {#each cards as card (card.id)}
          <div
            class="absolute flex w-[240px] flex-col rounded-[10px] border border-black/10 shadow-card transition-shadow {drag?.id === card.id ? 'z-30 shadow-pop' : 'z-10'}"
            style="left:{card.x}px; top:{card.y}px; background:{card.color}; color:#241f26;"
          >
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div
              class="flex cursor-grab touch-none select-none items-center justify-between gap-1 rounded-t-[9px] border-b border-black/5 px-2 py-1.5 active:cursor-grabbing"
              onpointerdown={(e) => startDrag(e, card)}
            >
              <span class="flex items-center gap-1 text-[10px] font-semibold uppercase tracking-[0.1em] opacity-60">
                <GripVertical size={12} /> Idea
              </span>
              <button
                type="button"
                class="flex h-6 w-6 items-center justify-center rounded text-black/50 transition hover:bg-black/10 hover:text-bad"
                title="Delete idea"
                aria-label="Delete idea"
                onpointerdown={(e) => e.stopPropagation()}
                onclick={(e) => {
                  e.stopPropagation();
                  deleting = card;
                }}
              >
                <Trash2 size={13} />
              </button>
            </div>

            <textarea
              id={`idea-${card.id}`}
              class="min-h-[84px] w-full resize-none bg-transparent px-2.5 py-2 text-[13px] leading-snug outline-none placeholder:text-black/40"
              style="color:#241f26;"
              value={card.text}
              rows={4}
              placeholder="Write an idea…"
              aria-label="Idea text"
              spellcheck="true"
              oninput={(e) => {
                card.text = (e.currentTarget as HTMLTextAreaElement).value;
                scheduleCardSave(card);
              }}
              onblur={() => void blurCard(card)}
            ></textarea>

            <div class="flex items-center justify-between gap-1 border-t border-black/5 px-2 py-1.5">
              {#if card.convertedToModule}
                <span class="inline-flex min-w-0 items-center gap-1 text-[10.5px] font-medium text-black/70">
                  {#if card.convertedToModule === "notes" && onopennote}
                    <button
                      type="button"
                      class="truncate underline decoration-black/30 underline-offset-2 hover:text-black"
                      title="Open converted note"
                      onclick={() => onopennote(card.convertedToId)}
                    >
                      → {convertedModuleLabel(card.convertedToModule)} #{card.convertedToId}
                    </button>
                  {:else if card.convertedToModule === "skills" && onopenskill}
                    <button
                      type="button"
                      class="truncate underline decoration-black/30 underline-offset-2 hover:text-black"
                      title="Open converted skill"
                      onclick={() => onopenskill(card.convertedToId)}
                    >
                      → {convertedModuleLabel(card.convertedToModule)} #{card.convertedToId}
                    </button>
                  {:else}
                    <span class="truncate">→ {convertedModuleLabel(card.convertedToModule)} #{card.convertedToId}</span>
                  {/if}
                </span>
              {:else}
                <div class="relative flex items-center gap-0.5">
                  <button
                    type="button"
                    class="flex h-7 items-center gap-1 rounded px-1.5 text-[11px] font-medium text-black/60 transition hover:bg-black/10 hover:text-black"
                    title="Card color"
                    aria-label="Card color"
                    aria-expanded={colorMenu === card.id}
                    onclick={(e) => toggleColorMenu(e, card.id)}
                  >
                    <Palette size={13} />
                    <span class="h-3 w-3 rounded-full border border-black/15" style="background:{card.color}"></span>
                  </button>
                  <button
                    type="button"
                    class="flex h-7 items-center gap-1 rounded px-1.5 text-[11px] font-semibold text-black/60 transition hover:bg-black/10 hover:text-black"
                    title="Convert idea"
                    aria-label="Convert idea"
                    aria-expanded={convertMenu === card.id}
                    onclick={(e) => toggleConvertMenu(e, card.id)}
                  >
                    Convert <ChevronDown size={12} />
                  </button>

                  {#if colorMenu === card.id}
                    <div
                      class="absolute bottom-full left-0 z-40 mb-1 grid w-[168px] grid-cols-7 gap-1 rounded-lg border border-line bg-surface p-2 shadow-pop"
                      role="menu"
                      tabindex="-1"
                    >
                      {#each cardColors as c (c.value)}
                        <button
                          type="button"
                          class="flex h-5 w-5 items-center justify-center rounded-full border border-black/10 transition hover:scale-110"
                          style="background:{c.value}"
                          title={c.label}
                          aria-label={c.label}
                          onclick={() => void setColor(card, c.value)}
                        >
                          {#if card.color === c.value}<Check size={11} class="text-black/70" />{/if}
                        </button>
                      {/each}
                    </div>
                  {/if}

                  {#if convertMenu === card.id}
                    <div
                      class="absolute bottom-full left-0 z-40 mb-1 w-40 rounded-lg border border-line bg-surface p-1 shadow-pop"
                      role="menu"
                      tabindex="-1"
                    >
                      {#each convertTargets as t (t.target)}
                        {@const TIcon = t.icon}
                        <button
                          type="button"
                          class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[12px] font-medium text-ink transition hover:bg-surface2"
                          onclick={() => void convert(card, t.target)}
                        >
                          <TIcon size={14} class="text-muted" /> {t.label}
                        </button>
                      {/each}
                    </div>
                  {/if}
                </div>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

{#if deleting}
  <ConfirmDialog
    title="Delete idea"
    message="Delete this idea card? This cannot be undone."
    confirmLabel="Delete idea"
    busy={deleteBusy}
    onclose={() => (deleting = null)}
    onconfirm={confirmDelete}
  />
{/if}
