<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BookmarksService from "../../../bindings/persona/bookmarksservice";
  import type { Bookmark, Collection, MetadataPreview } from "../../../bindings/persona/internal/modules/bookmarks/models";
  import { bookmarkTitle, contentTypeOptions, flattenCollectionTree, readingTimeLabel, linkStatusMeta } from "../bookmarks";
  import { parseTags } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check, Globe, Image as ImageIcon, LoaderCircle, Sparkles } from "lucide-svelte";

  let {
    bookmark = null,
    collections = [],
    defaultCollectionId = 0,
    onclose,
    onsaved,
  }: {
    bookmark?: Bookmark | null;
    collections?: Collection[];
    defaultCollectionId?: number;
    onclose: () => void;
    onsaved?: (b: Bookmark, fetchMetadata: boolean) => void;
  } = $props();

  const initial = untrack(() => bookmark);
  const isEdit = initial != null;

  let url = $state(initial?.url ?? "");
  let title = $state(initial?.title ?? "");
  let description = $state(initial?.description ?? "");
  let notesMd = $state(initial?.notesMd ?? "");
  let collectionId = $state(initial?.collectionId ?? untrack(() => defaultCollectionId));
  let status = $state(initial?.status ?? "unread");
  let contentType = $state(initial?.contentType ?? "article");
  let favorite = $state(initial?.favorite ?? false);
  let tagsInput = $state((initial?.tags ?? []).join(", "));
  let autoFetch = $state(!isEdit);

  let fetched = $state<MetadataPreview | null>(null);
  let fetchedFavicon = $state("");
  let fetchedImage = $state("");
  let fetching = $state(false);
  let fetchError = $state("");
  let busy = $state(false);
  let error = $state("");

  const collectionOptions = $derived(flattenCollectionTree(collections));

  async function fetchDetails() {
    if (fetching) return;
    if (!url.trim()) {
      fetchError = "Enter a URL first.";
      return;
    }
    fetching = true;
    fetchError = "";
    try {
      const res = await BookmarksService.PreviewBookmarkMetadata(url.trim());
      fetched = res;
      if (res.title) title = res.title;
      if (res.description) description = res.description;
      if (res.contentType) contentType = res.contentType;
      fetchedFavicon = res.faviconUrl || "";
      fetchedImage = res.imageUrl || "";
      url = res.url || url;
      toasts.success("Page details fetched");
    } catch (err) {
      fetchError = errorMessage(err);
    } finally {
      fetching = false;
    }
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!url.trim()) {
      error = "URL is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const input = {
        id: isEdit ? initial!.id : 0,
        url: url.trim(),
        title: title.trim(),
        description: description.trim(),
        notesMd: notesMd.trim(),
        siteName: fetched?.siteName || initial?.siteName || "",
        author: fetched?.author || initial?.author || "",
        faviconUrl: fetchedFavicon || initial?.faviconUrl || "",
        imageUrl: fetchedImage || initial?.imageUrl || "",
        contentType,
        collectionId: Number(collectionId) || 0,
        favorite,
        status,
        source: initial?.source || "manual",
        tags: parseTags(tagsInput),
      };
      const saved = isEdit
        ? await BookmarksService.UpdateBookmark(input)
        : await BookmarksService.CreateBookmark(input);
      toasts.success(isEdit ? "Bookmark saved" : "Bookmark added");
      onsaved?.(saved, autoFetch);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit bookmark" : "Add bookmark"}
  subtitle={isEdit ? "Edit the link, description, collection, tags and reading state." : "Save a link with automatic page details, reading state, highlights and link-health checks."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-4" onsubmit={save}>
    <div>
      <label class="label" for="bookmark-url">URL</label>
      <div class="flex flex-wrap items-center gap-2">
        <input
          id="bookmark-url"
          class="input min-w-[220px] flex-1"
          bind:value={url}
          placeholder="https://example.com/article"
          use:focusOnMount
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              void fetchDetails();
            }
          }}
        />
        <button type="button" class="btn-secondary shrink-0" onclick={() => void fetchDetails()} disabled={fetching || busy}>
          {#if fetching}<LoaderCircle size={14} class="animate-spin" />{:else}<Globe size={14} />{/if}
          {fetching ? "Fetching…" : "Fetch details"}
        </button>
      </div>
      {#if fetchError}<p class="mt-1.5 text-[11.5px] text-bad">{fetchError}</p>{/if}
    </div>

    {#if fetched}
      <div class="flex gap-3 rounded-lg border border-line bg-surface2/40 p-2.5">
        {#if fetchedImage}
          <img src={fetchedImage} alt="" class="h-16 w-24 shrink-0 rounded-md border border-line object-cover" referrerpolicy="no-referrer" />
        {:else}
          <div class="flex h-16 w-24 shrink-0 items-center justify-center rounded-md border border-line bg-surface text-muted">
            <ImageIcon size={19} />
          </div>
        {/if}
        <div class="min-w-0 flex-1">
          <div class="truncate text-[12.5px] font-semibold text-ink">{fetched.title || fetched.domain || fetched.url}</div>
          <p class="mt-0.5 line-clamp-2 text-[11.5px] leading-snug text-muted">{fetched.description || "No description found on the page."}</p>
          <div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-[10px] text-muted">
            {#if fetched.domain}<span>{fetched.domain}</span>{/if}
            {#if fetched.readingTimeMin}<span>· {readingTimeLabel(fetched.readingTimeMin)}</span>{/if}
            {#if fetched.wordCount}<span>· {fetched.wordCount} words</span>{/if}
            <span class="chip {linkStatusMeta(fetched.linkStatus, fetched.linkStatusCode).chip} !text-[9px]">{linkStatusMeta(fetched.linkStatus, fetched.linkStatusCode).label}</span>
          </div>
        </div>
      </div>
    {/if}

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="bookmark-title">Title</label>
        <input id="bookmark-title" class="input" bind:value={title} placeholder="Leave empty to fetch from the page" />
      </div>
      <div>
        <label class="label" for="bookmark-collection">Collection</label>
        <select id="bookmark-collection" class="input" bind:value={collectionId}>
          <option value={0}>No collection (unfiled)</option>
          {#each collectionOptions as c (c.collection.id)}
            <option value={c.collection.id}>{c.path}</option>
          {/each}
        </select>
      </div>
    </div>

    <div>
      <label class="label" for="bookmark-description">Description</label>
      <textarea
        id="bookmark-description"
        class="input min-h-[68px] resize-y"
        bind:value={description}
        placeholder="Short summary of why this link is useful…"
      ></textarea>
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <label class="label" for="bookmark-status">Reading status</label>
        <select id="bookmark-status" class="input" bind:value={status}>
          <option value="unread">Unread</option>
          <option value="reading">Reading</option>
          <option value="read">Read</option>
          <option value="archived">Archived</option>
        </select>
      </div>
      <div>
        <label class="label" for="bookmark-type">Content type</label>
        <select id="bookmark-type" class="input" bind:value={contentType}>
          {#each contentTypeOptions as t (t.value)}
            <option value={t.value}>{t.label}</option>
          {/each}
        </select>
      </div>
    </div>

    <div>
      <label class="label" for="bookmark-tags">Tags</label>
      <input id="bookmark-tags" class="input" bind:value={tagsInput} placeholder="research, ai, design (comma separated)" />
    </div>

    <div>
      <label class="label" for="bookmark-notes">Personal notes</label>
      <textarea
        id="bookmark-notes"
        class="input min-h-[88px] resize-y"
        bind:value={notesMd}
        placeholder="Why did you save this? What do you want to remember?"
      ></textarea>
    </div>

    <div class="flex flex-wrap items-center gap-4">
      <label class="inline-flex cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
        <input type="checkbox" class="accent-[var(--accent)]" bind:checked={favorite} />
        <Check size={14} class="text-rose" /> Favorite
      </label>
      <label class="inline-flex cursor-pointer items-center gap-2 text-[12.5px] text-ink2">
        <input type="checkbox" class="accent-[var(--accent)]" bind:checked={autoFetch} />
        <Sparkles size={14} class="text-accent" /> Fetch page details after saving
      </label>
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {isEdit ? bookmarkTitle(initial!) : "Metadata fetch never touches local/private network addresses."}
    </div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !url.trim()}>
        {busy ? "Saving…" : isEdit ? "Save bookmark" : "Add bookmark"}
      </button>
    </div>
  {/snippet}
</Modal>
