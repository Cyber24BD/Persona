<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BookmarksService from "../../../bindings/persona/bookmarksservice";
  import type { Collection } from "../../../bindings/persona/internal/modules/bookmarks/models";
  import { bookmarkColors, collectionIcons, descendantCollectionIds, flattenCollectionTree } from "../bookmarks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check } from "lucide-svelte";

  let {
    collection = null,
    collections = [],
    defaultParentId = 0,
    onclose,
    onsaved,
  }: {
    collection?: Collection | null;
    collections?: Collection[];
    defaultParentId?: number;
    onclose: () => void;
    onsaved?: (c: Collection) => void;
  } = $props();

  const initial = untrack(() => collection);
  const isEdit = initial != null;

  let parentId = $state(initial?.parentId ?? untrack(() => defaultParentId));
  let name = $state(initial?.name ?? "");
  let description = $state(initial?.description ?? "");
  let color = $state(initial?.color || bookmarkColors[0]);
  let icon = $state(initial?.icon || "folder");
  let busy = $state(false);
  let error = $state("");

  const parentOptions = $derived.by(() => {
    const blocked = initial ? descendantCollectionIds(collections, initial.id) : new Set<number>();
    return flattenCollectionTree(collections).filter(
      (opt) => opt.collection.id !== initial?.id && !blocked.has(opt.collection.id),
    );
  });

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Collection name is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const input = {
        id: isEdit ? initial!.id : 0,
        name: name.trim(),
        description: description.trim(),
        color,
        icon,
        position: isEdit ? initial!.position : 0,
        parentId: Number(parentId) || 0,
      };
      const saved = isEdit
        ? await BookmarksService.UpdateCollection(input)
        : await BookmarksService.CreateCollection(input);
      toasts.success(isEdit ? "Collection saved" : "Collection created");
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
  title={isEdit ? "Edit collection" : defaultParentId > 0 ? "New subcollection" : "New collection"}
  subtitle={isEdit
    ? "Rename, recolor, choose an icon or move this folder under another collection."
    : defaultParentId > 0
      ? "Create a nested subfolder inside the selected collection."
      : "Group bookmarks by topic, project or reading list. Collections can contain nested subfolders."}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="bookmark-collection-parent">Parent collection</label>
      <select id="bookmark-collection-parent" class="input" bind:value={parentId}>
        <option value={0}>Top level (no parent)</option>
        {#each parentOptions as opt (opt.collection.id)}
          <option value={opt.collection.id}>{opt.path}</option>
        {/each}
      </select>
      <p class="mt-1 text-[11px] text-muted">Choose a collection to nest this folder inside it. Nested folders can have their own bookmarks and subfolders.</p>
    </div>

    <div>
      <label class="label" for="bookmark-collection-name">Name</label>
      <input
        id="bookmark-collection-name"
        class="input"
        bind:value={name}
        placeholder="For example: AI research, Design, Weekend reading"
        use:focusOnMount
      />
    </div>

    <div>
      <label class="label" for="bookmark-collection-desc">Description</label>
      <textarea
        id="bookmark-collection-desc"
        class="input min-h-[72px] resize-y"
        bind:value={description}
        placeholder="What belongs in this collection?"
      ></textarea>
    </div>

    <div>
      <span class="label">Icon</span>
      <div class="flex flex-wrap gap-1.5">
        {#each collectionIcons as item (item.value)}
          {@const Icon = item.icon}
          <button
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-lg border transition {icon === item.value ? 'border-accent/50 bg-accentsoft text-accent' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
            title={item.label}
            aria-label={item.label}
            aria-pressed={icon === item.value}
            onclick={() => (icon = item.value)}
          >
            <Icon size={15} />
          </button>
        {/each}
      </div>
    </div>

    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap items-center gap-1.5">
        {#each bookmarkColors as c (c)}
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
            style="background:{c};--tw-ring-color:{c}"
            aria-label={`Color ${c}`}
            aria-pressed={color === c}
            onclick={() => (color = c)}
          >
            {#if color === c}<Check size={13} class="text-white" />{/if}
          </button>
        {/each}
        <label class="ml-1 inline-flex min-h-8 cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 text-[11px] text-muted hover:border-linestrong hover:text-ink">
          <input
            type="color"
            class="h-8 w-8 cursor-pointer border-0 bg-transparent p-0"
            value={color}
            aria-label="Custom collection color"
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
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>
        {busy ? "Saving…" : isEdit ? "Save collection" : "Create collection"}
      </button>
    </div>
  {/snippet}
</Modal>
