<script lang="ts">
  import { onMount } from "svelte";
  import * as ProjectsService from "../../../bindings/persona/projectsservice";
  import type { TagCount } from "../../../bindings/persona/internal/modules/projects/models";
  import { Tags, X } from "lucide-svelte";

  let {
    tags = $bindable([]),
    id = "",
    placeholder = "Add a tag and press Enter…",
  }: {
    tags?: string[];
    id?: string;
    placeholder?: string;
  } = $props();

  let draft = $state("");
  let open = $state(false);
  let allTags = $state<TagCount[]>([]);
  let relatedTags = $state<TagCount[]>([]);
  let relatedFor = $state("");
  let rootEl = $state<HTMLDivElement | undefined>();
  let inputEl = $state<HTMLInputElement | undefined>();

  const selectedKeys = $derived(new Set((tags ?? []).map((t) => t.toLowerCase())));
  const query = $derived(draft.trim().replace(/^#/, "").toLowerCase());

  const suggestions = $derived.by(() => {
    const q = query;
    return allTags
      .filter((t) => !selectedKeys.has(t.name.toLowerCase()))
      .filter((t) => !q || t.name.toLowerCase().includes(q))
      .slice(0, 8);
  });

  const relatedSuggestions = $derived(
    relatedTags
      .filter((t) => !selectedKeys.has(t.name.toLowerCase()))
      .filter((t) => !query || t.name.toLowerCase().includes(query))
      .slice(0, 6),
  );

  const exactExists = $derived(suggestions.some((t) => t.name.toLowerCase() === query));
  const canCreate = $derived(query.length > 0 && !selectedKeys.has(query) && !exactExists);
  const hasMenu = $derived(suggestions.length > 0 || relatedSuggestions.length > 0 || canCreate);

  async function loadAllTags() {
    try {
      allTags = (await ProjectsService.ListProjectTags("")) ?? [];
    } catch {
      // keep the previous list
    }
  }

  async function loadRelated(tag: string) {
    const clean = tag.trim();
    relatedFor = clean;
    if (!clean) {
      relatedTags = [];
      return;
    }
    try {
      relatedTags = (await ProjectsService.RelatedProjectTags(clean)) ?? [];
    } catch {
      relatedTags = [];
    }
  }

  onMount(() => {
    void loadAllTags();
    const existing = tags ?? [];
    if (existing.length > 0) void loadRelated(existing[existing.length - 1]);
  });

  function onWindowDown(e: MouseEvent) {
    if (!open) return;
    const target = e.target as Node | null;
    if (rootEl && target && !rootEl.contains(target)) open = false;
  }

  function addTag(raw?: string) {
    const value = (raw ?? draft).trim().replace(/^#/, "").trim();
    if (!value) {
      draft = "";
      return;
    }
    if (!selectedKeys.has(value.toLowerCase())) {
      tags = [...(tags ?? []), value];
      void loadRelated(value);
    }
    draft = "";
    open = true;
    inputEl?.focus();
  }

  function removeTag(name: string) {
    tags = (tags ?? []).filter((t) => t !== name);
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addTag();
    } else if (e.key === "Backspace" && !draft) {
      const list = tags ?? [];
      if (list.length > 0) tags = list.slice(0, -1);
    } else if (e.key === "Escape") {
      open = false;
    }
  }

  function onInput() {
    open = true;
    if (draft.endsWith(",")) addTag();
  }
</script>

<svelte:window onmousedown={onWindowDown} />

<div class="relative" bind:this={rootEl}>
  <div class="input flex min-h-[42px] flex-wrap items-center gap-1.5 !py-1.5 focus-within:border-ink/60 focus-within:ring-2 focus-within:ring-ink/10">
    {#each tags ?? [] as tag (tag)}
      <span class="inline-flex h-8 items-center gap-0.5 rounded-md bg-accentsoft pl-1.5 pr-0 text-[11px] font-medium leading-4 text-accent">
        #{tag}
        <button
          type="button"
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md transition hover:bg-accent/15"
          aria-label={`Remove tag ${tag}`}
          onclick={(e) => {
            e.stopPropagation();
            removeTag(tag);
          }}
        >
          <X size={11} />
        </button>
      </span>
    {/each}
    <input
      bind:this={inputEl}
      {id}
      class="min-h-8 min-w-[92px] flex-1 bg-transparent py-0.5 text-[13px] text-ink outline-none placeholder:text-muted/70"
      bind:value={draft}
      {placeholder}
      autocomplete="off"
      onfocus={() => (open = true)}
      oninput={onInput}
      onkeydown={onKeydown}
      aria-label="Project tags"
    />
  </div>

  {#if open && hasMenu}
    <div class="absolute inset-x-0 top-full z-30 mt-1 max-h-[248px] overflow-y-auto rounded-[8px] border border-line bg-surface p-1 shadow-pop">
      {#if suggestions.length > 0}
        <div class="px-2 pb-1 pt-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Tags</div>
        {#each suggestions as t (t.name)}
          <button
            type="button"
            class="flex min-h-8 w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-[12px] text-ink2 transition hover:bg-surface2 hover:text-ink"
            onclick={() => addTag(t.name)}
          >
            <span class="truncate">#{t.name}</span>
            <span class="num shrink-0 text-[11px] text-muted">{t.count}</span>
          </button>
        {/each}
      {/if}

      {#if relatedSuggestions.length > 0}
        <div class="mt-1 flex items-center gap-1.5 border-t border-line px-2 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">
          <Tags size={11} /> Related to #{relatedFor}
        </div>
        {#each relatedSuggestions as t (t.name)}
          <button
            type="button"
            class="flex min-h-8 w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-[12px] text-ink2 transition hover:bg-surface2 hover:text-ink"
            onclick={() => addTag(t.name)}
          >
            <span class="truncate">#{t.name}</span>
            <span class="num shrink-0 text-[11px] text-muted">{t.count}</span>
          </button>
        {/each}
      {/if}

      {#if canCreate}
        <button
          type="button"
          class="mt-1 flex min-h-8 w-full items-center gap-2 rounded-md border-t border-line px-2 py-1.5 text-left text-[12px] font-medium text-accent transition hover:bg-accentsoft"
          onclick={() => addTag(draft)}
        >
          <Tags size={12} /> Add “{draft.trim().replace(/^#/, "")}”
        </button>
      {/if}
    </div>
  {/if}
</div>
