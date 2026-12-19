<script lang="ts">
  import type { Node } from "../../../bindings/persona/internal/modules/whiteboards/models";
  import { ExternalLink, Globe, ImageOff, Image as ImageIcon, Lock, LockOpen } from "lucide-svelte";
  import { parsePublicHttpsUrl } from "../safeUrl";

  let {
    node,
    interactive = false,
    oninteract,
  }: {
    node: Node;
    interactive?: boolean;
    oninteract?: () => void;
  } = $props();

  const url = $derived((node.body ?? "").trim());
  const safeUrl = $derived(parsePublicHttpsUrl(url)?.href ?? "");
  const isIframe = $derived(node.shape === "iframe");
  let failedUrl = $state("");
  const failed = $derived(failedUrl !== "" && failedUrl === url);
</script>

{#if !url}
  <div class="flex h-full w-full flex-col items-center justify-center gap-2 bg-[#fbfaf7] px-5 text-center text-[#64748b]">
    <span class="flex h-11 w-11 items-center justify-center rounded-xl border border-dashed border-black/15 bg-white">
      {#if isIframe}
        <Globe size={20} />
      {:else}
        <ImageIcon size={20} />
      {/if}
    </span>
    <div class="text-[12px] font-semibold text-[#334155]">{isIframe ? "Website / iframe embed" : "Image embed"}</div>
    <div class="text-[11px] leading-snug opacity-80">
      {isIframe ? "Paste a website URL in the inspector." : "Paste an image URL in the inspector."}
    </div>
  </div>
{:else if !safeUrl}
  <div class="flex h-full w-full flex-col items-center justify-center gap-2 bg-[#fef2f2] px-5 text-center text-[#b4291f]">
    <ImageOff size={20} />
    <div class="text-[11.5px] font-semibold">Unsupported URL</div>
    <div class="text-[10.5px] opacity-80">Use a public https:// address.</div>
  </div>
{:else if isIframe}
  <div class="relative h-full w-full bg-white">
    <iframe
      src={safeUrl}
      title={node.title || "Embedded website"}
      class="h-full w-full border-0 {interactive ? 'pointer-events-auto' : 'pointer-events-none'}"
      sandbox="allow-scripts allow-forms allow-popups allow-presentation"
      referrerpolicy="no-referrer"
      loading="lazy"
      allowfullscreen
    ></iframe>
    <div class="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-2 p-2">
      <span class="pointer-events-none inline-flex items-center gap-1 rounded-md border border-black/10 bg-white/92 px-1.5 py-0.5 text-[9.5px] font-semibold text-[#475569] shadow-sm backdrop-blur">
        <Globe size={10} /> Web
      </span>
      <div class="pointer-events-auto flex items-center gap-1">
        {#if oninteract}
          <button
            type="button"
            class="flex h-6 w-6 items-center justify-center rounded-md border border-black/10 bg-white/92 text-[#475569] shadow-sm backdrop-blur transition hover:text-[#1f2937]"
            title={interactive ? "Lock embed (stop interacting)" : "Interact with embed"}
            aria-label={interactive ? "Lock embed" : "Interact with embed"}
            aria-pressed={interactive}
            onpointerdown={(e) => e.stopPropagation()}
            onclick={(e) => {
              e.stopPropagation();
              oninteract?.();
            }}
          >
            {#if interactive}
              <LockOpen size={11} />
            {:else}
              <Lock size={11} />
            {/if}
          </button>
        {/if}
        <a
          class="flex h-6 w-6 items-center justify-center rounded-md border border-black/10 bg-white/92 text-[#475569] shadow-sm backdrop-blur transition hover:text-[#1f2937]"
          href={safeUrl}
          target="_blank"
          rel="noopener noreferrer"
          title="Open website in browser"
          aria-label="Open website in browser"
          onpointerdown={(e) => e.stopPropagation()}
          onclick={(e) => e.stopPropagation()}
        >
          <ExternalLink size={11} />
        </a>
      </div>
    </div>
    {#if interactive}
      <div class="pointer-events-none absolute bottom-2 left-1/2 -translate-x-1/2 rounded-full border border-black/10 bg-white/92 px-2 py-0.5 text-[9.5px] font-semibold text-[#475569] shadow-sm backdrop-blur">
        Interactive · click the lock button to return to the canvas
      </div>
    {/if}
  </div>
{:else}
  <div class="relative h-full w-full bg-[#f4f2ed]">
    {#if failed}
      <div class="flex h-full w-full flex-col items-center justify-center gap-2 px-5 text-center text-[#64748b]">
        <ImageOff size={20} />
        <div class="text-[11.5px] font-semibold text-[#334155]">Image could not load</div>
        <div class="max-w-[260px] truncate text-[10.5px] opacity-75">{url}</div>
        <a
          class="mt-1 inline-flex items-center gap-1 rounded-md border border-black/10 bg-white px-2 py-1 text-[10.5px] font-semibold text-[#334155] shadow-sm hover:text-ink"
          href={safeUrl}
          target="_blank"
          rel="noopener noreferrer"
          onpointerdown={(e) => e.stopPropagation()}
          onclick={(e) => e.stopPropagation()}
        >
          Open image <ExternalLink size={10} />
        </a>
      </div>
    {:else}
      <img
        src={safeUrl}
        alt={node.title || "Whiteboard image"}
        class="block h-full w-full object-contain"
        draggable="false"
        loading="lazy"
        onerror={() => (failedUrl = url)}
      />
    {/if}
    {#if node.title}
      <div class="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/62 via-black/28 to-transparent px-3 pb-2.5 pt-8 text-[11.5px] font-medium text-white">
        {node.title}
      </div>
    {:else if !failed}
      <div class="pointer-events-none absolute right-2 top-2 flex h-6 w-6 items-center justify-center rounded-md border border-black/10 bg-white/88 text-[#475569] opacity-0 shadow-sm backdrop-blur transition group-hover:opacity-100">
        <ImageIcon size={11} />
      </div>
    {/if}
  </div>
{/if}
