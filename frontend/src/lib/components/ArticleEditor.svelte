<script lang="ts">
  import MarkdownView from "./MarkdownView.svelte";
  import { isSupportedVideoUrl } from "../markdown";
  import { toasts } from "../toast.svelte";
  import {
    Bold,
    Italic,
    Code,
    Link,
    List,
    ListOrdered,
    SquareCheck,
    Quote,
    SquareCode,
    Image as ImageIcon,
    Video,
    Eye,
    Pencil,
    Upload,
    X,
    Check,
    LoaderCircle,
  } from "lucide-svelte";

  let {
    value = $bindable(""),
    id = "",
    placeholder = "Write in Markdown…",
    minHeight = 220,
    ariaLabel = "Article content",
    onchange,
  }: {
    value?: string;
    id?: string;
    placeholder?: string;
    minHeight?: number;
    ariaLabel?: string;
    onchange?: () => void;
  } = $props();

  let mode = $state<"write" | "preview">("write");
  let ta = $state<HTMLTextAreaElement>();
  let fileEl = $state<HTMLInputElement>();
  let mediaPanel = $state<"image" | "video" | null>(null);
  let imageUrl = $state("");
  let imageAlt = $state("");
  let videoUrl = $state("");
  let videoCaption = $state("");
  let mediaError = $state("");
  let uploading = $state(false);

  function emitEdit() {
    onchange?.();
  }

  function selectRange(start: number, end: number) {
    queueMicrotask(() => {
      if (!ta) return;
      ta.focus();
      ta.setSelectionRange(start, end);
    });
  }

  function insertAtSelection(text: string, selectStartOffset = text.length, selectEndOffset = text.length) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    value = value.slice(0, s) + text + value.slice(e);
    emitEdit();
    selectRange(s + selectStartOffset, s + selectEndOffset);
  }

  function insertBlock(text: string) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const before = value.slice(0, s);
    const after = value.slice(e);
    const lead = before.length === 0 ? "" : before.endsWith("\n\n") ? "" : before.endsWith("\n") ? "\n" : "\n\n";
    const trail = after.length === 0 ? "\n" : after.startsWith("\n\n") ? "" : after.startsWith("\n") ? "\n" : "\n\n";
    const block = lead + text + trail;
    value = before + block + after;
    emitEdit();
    const caret = s + block.length;
    selectRange(caret, caret);
  }

  function wrap(before: string, after: string, placeholderText: string) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = value.slice(s, e) || placeholderText;
    const replacement = before + sel + after;
    value = value.slice(0, s) + replacement + value.slice(e);
    emitEdit();
    selectRange(s + before.length, s + before.length + sel.length);
  }

  function makeLink() {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = value.slice(s, e) || "link text";
    const replacement = `[${sel}](https://)`;
    value = value.slice(0, s) + replacement + value.slice(e);
    emitEdit();
    const urlStart = s + sel.length + 3;
    selectRange(urlStart, urlStart + 8);
  }

  function prefixHeading(level: number) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const lineStart = value.lastIndexOf("\n", s - 1) + 1;
    let lineEnd = value.indexOf("\n", el.selectionEnd);
    if (lineEnd === -1) lineEnd = value.length;
    const line = value.slice(lineStart, lineEnd);
    const existing = line.match(/^#{1,6}\s+/)?.[0] ?? "";
    const marker = "#".repeat(level) + " ";
    const next = existing === marker ? line.slice(existing.length) : marker + line.replace(/^#{1,6}\s+/, "");
    value = value.slice(0, lineStart) + next + value.slice(lineEnd);
    emitEdit();
    const caret = lineStart + Math.min(el.selectionStart - lineStart + (next.length - line.length), next.length);
    selectRange(caret, caret);
  }

  function prefixLines(prefix: string, numbered = false) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const lineStart = value.lastIndexOf("\n", s - 1) + 1;
    let lineEnd = value.indexOf("\n", e);
    if (lineEnd === -1) lineEnd = value.length;
    const slice = value.slice(lineStart, lineEnd);
    const lines = slice.split("\n");
    const allPrefixed = lines.every((l) => {
      if (l === "") return true;
      return numbered ? /^\d+\.\s/.test(l) : l.startsWith(prefix);
    });
    const next = lines
      .map((l, i) => {
        if (allPrefixed) {
          return numbered ? l.replace(/^\d+\.\s/, "") : l.startsWith(prefix) ? l.slice(prefix.length) : l;
        }
        if (l === "" && lines.length > 1) return l;
        return numbered ? `${i + 1}. ${l}` : prefix + l;
      })
      .join("\n");
    value = value.slice(0, lineStart) + next + value.slice(lineEnd);
    emitEdit();
    selectRange(lineStart, lineStart + next.length);
  }

  function codeBlock() {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = value.slice(s, e);
    const replacement = "```\n" + sel + "\n```";
    value = value.slice(0, s) + replacement + value.slice(e);
    emitEdit();
    selectRange(s + 4, s + 4 + sel.length);
  }

  function onkeydown(e: KeyboardEvent) {
    if (mode === "preview") return;
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const k = e.key.toLowerCase();
      if (k === "b") {
        e.preventDefault();
        wrap("**", "**", "bold text");
      } else if (k === "i") {
        e.preventDefault();
        wrap("*", "*", "italic text");
      } else if (k === "e") {
        e.preventDefault();
        wrap("`", "`", "code");
      }
    } else if (e.key === "Tab" && !e.shiftKey) {
      e.preventDefault();
      insertAtSelection("  ");
    }
  }

  function togglePreview() {
    mode = mode === "write" ? "preview" : "write";
    mediaPanel = null;
    mediaError = "";
  }

  function toggleMediaPanel(kind: "image" | "video") {
    if (mode !== "write") return;
    mediaError = "";
    if (mediaPanel === kind) {
      mediaPanel = null;
      return;
    }
    imageUrl = "";
    imageAlt = "";
    videoUrl = "";
    videoCaption = "";
    mediaPanel = kind;
  }

  function closeMediaPanel() {
    mediaPanel = null;
    mediaError = "";
    uploading = false;
  }

  function encodeImageUrl(url: string): string {
    return url.replace(/\s/g, "%20").replace(/\(/g, "%28").replace(/\)/g, "%29");
  }

  function insertImageUrl() {
    const url = imageUrl.trim();
    if (!url) {
      mediaError = "Enter an image URL or upload a file.";
      return;
    }
    if (!/^https?:\/\//i.test(url)) {
      mediaError = "Image URL must start with http:// or https://.";
      return;
    }
    const alt = (imageAlt.trim() || "Image").replace(/[[\]]/g, "");
    insertBlock(`![${alt}](${encodeImageUrl(url)})`);
    mediaPanel = null;
    mediaError = "";
  }

  function insertVideoUrl() {
    const url = videoUrl.trim();
    if (!url) {
      mediaError = "Enter a video URL.";
      return;
    }
    if (!isSupportedVideoUrl(url)) {
      mediaError = "Use a YouTube, Vimeo, Loom or direct .mp4 / .webm / .mov link.";
      return;
    }
    const caption = videoCaption.trim().replace(/"/g, "'");
    insertBlock(caption ? `@[video](<${url}> "${caption}")` : `@[video](<${url}>)`);
    mediaPanel = null;
    mediaError = "";
  }

  function readImageDataUrl(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onerror = () => reject(new Error("Could not read the image"));
      reader.onload = () => resolve(String(reader.result ?? ""));
      reader.readAsDataURL(file);
    });
  }

  async function handleImageFile(file: File, inlineError: boolean) {
    const fail = (message: string) => {
      if (inlineError) mediaError = message;
      else toasts.error(message);
    };
    const isImage = file.type.startsWith("image/") || /\.(png|jpe?g|gif|webp|avif|svg|bmp)$/i.test(file.name);
    if (!isImage) {
      fail("Please choose an image file.");
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      fail("Image is larger than the 5 MB limit.");
      return;
    }
    if (inlineError) mediaError = "";
    uploading = true;
    try {
      const dataUrl = await readImageDataUrl(file);
      if (!dataUrl.startsWith("data:image/")) {
        fail("Could not read that image.");
        return;
      }
      const alt = file.name.replace(/\.[^.]+$/, "").replace(/[[\]]/g, "").trim() || "Image";
      insertBlock(`![${alt}](${dataUrl})`);
      mediaPanel = null;
      mediaError = "";
    } catch {
      fail("Could not read that image.");
    } finally {
      uploading = false;
    }
  }

  function onFileChange(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (file) void handleImageFile(file, true);
  }

  function onPaste(e: ClipboardEvent) {
    const file = Array.from(e.clipboardData?.files ?? []).find((f) => f.type.startsWith("image/"));
    if (!file) return;
    e.preventDefault();
    void handleImageFile(file, false);
  }

  function onDragOver(e: DragEvent) {
    if (mode === "write" && Array.from(e.dataTransfer?.types ?? []).includes("Files")) {
      e.preventDefault();
    }
  }

  function onDrop(e: DragEvent) {
    const file = Array.from(e.dataTransfer?.files ?? []).find((f) => f.type.startsWith("image/"));
    if (!file) return;
    e.preventDefault();
    void handleImageFile(file, false);
  }
</script>

<div class="overflow-hidden rounded-[8px] border border-line bg-surface transition focus-within:border-accent/50">
  <div class="flex items-center gap-1 border-b border-line bg-surface2/40 py-1.5 pl-2 pr-1" role="toolbar" aria-label="Article formatting">
    <div class="no-scrollbar flex min-w-0 flex-1 items-center overflow-x-auto overscroll-x-contain" role="group" aria-label="Formatting tools">
      <div class="flex shrink-0 items-center gap-0.5">
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 1" aria-label="Heading 1" disabled={mode === "preview"} onclick={() => prefixHeading(1)}>H1</button>
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 2" aria-label="Heading 2" disabled={mode === "preview"} onclick={() => prefixHeading(2)}>H2</button>
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 3" aria-label="Heading 3" disabled={mode === "preview"} onclick={() => prefixHeading(3)}>H3</button>
        <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bold (Ctrl+B)" aria-label="Bold" disabled={mode === "preview"} onclick={() => wrap("**", "**", "bold text")}><Bold size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Italic (Ctrl+I)" aria-label="Italic" disabled={mode === "preview"} onclick={() => wrap("*", "*", "italic text")}><Italic size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Inline code (Ctrl+E)" aria-label="Inline code" disabled={mode === "preview"} onclick={() => wrap("`", "`", "code")}><Code size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Link" aria-label="Insert link" disabled={mode === "preview"} onclick={makeLink}><Link size={14} /></button>
        <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
        <button
          type="button"
          class="btn-ghost !h-8 !min-w-8 !px-1.5 {mediaPanel === 'image' ? '!bg-accentsoft !text-accent' : ''}"
          title="Insert image"
          aria-label="Insert image"
          aria-pressed={mediaPanel === "image"}
          disabled={mode === "preview"}
          onclick={() => toggleMediaPanel("image")}
        >
          <ImageIcon size={14} />
        </button>
        <button
          type="button"
          class="btn-ghost !h-8 !min-w-8 !px-1.5 {mediaPanel === 'video' ? '!bg-accentsoft !text-accent' : ''}"
          title="Embed video"
          aria-label="Embed video"
          aria-pressed={mediaPanel === "video"}
          disabled={mode === "preview"}
          onclick={() => toggleMediaPanel("video")}
        >
          <Video size={14} />
        </button>
        <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bullet list" aria-label="Bullet list" disabled={mode === "preview"} onclick={() => prefixLines("- ")}><List size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Numbered list" aria-label="Numbered list" disabled={mode === "preview"} onclick={() => prefixLines("", true)}><ListOrdered size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Checkbox" aria-label="Checkbox" disabled={mode === "preview"} onclick={() => prefixLines("- [ ] ")}><SquareCheck size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Quote" aria-label="Quote" disabled={mode === "preview"} onclick={() => prefixLines("> ")}><Quote size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Code block" aria-label="Code block" disabled={mode === "preview"} onclick={codeBlock}><SquareCode size={14} /></button>
      </div>
    </div>
    <span class="h-5 w-px shrink-0 bg-line"></span>
    <button
      type="button"
      class="btn-ghost !h-8 shrink-0 !px-2 {mode === 'preview' ? '!bg-accentsoft !text-accent' : ''}"
      title={mode === "preview" ? "Back to writing" : "Preview article"}
      aria-label={mode === "preview" ? "Back to writing" : "Preview article"}
      aria-pressed={mode === "preview"}
      onclick={togglePreview}
    >
      {#if mode === "preview"}<Pencil size={13} /><span class="hidden min-[340px]:inline">Write</span>{:else}<Eye size={13} /><span class="hidden min-[340px]:inline">Preview</span>{/if}
    </button>
  </div>

  {#if mediaPanel === "image"}
    <div class="border-b border-line bg-surface2/40 px-3 py-3">
      <div class="flex items-center justify-between gap-2">
        <p class="text-[12px] font-semibold text-ink">Insert image</p>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" aria-label="Close image panel" onclick={closeMediaPanel}><X size={13} /></button>
      </div>
      <div class="mt-2 flex flex-wrap items-center gap-2">
        <button type="button" class="btn-secondary btn-sm" disabled={uploading} onclick={() => fileEl?.click()}>
          {#if uploading}<LoaderCircle size={13} class="animate-spin" />{:else}<Upload size={13} />{/if}
          {uploading ? "Reading…" : "Upload image"}
        </button>
        <span class="text-[11px] text-muted">PNG, JPG, GIF, WebP · up to 5 MB</span>
        <input bind:this={fileEl} type="file" accept="image/*" class="hidden" onchange={onFileChange} />
      </div>
      <div class="mt-2 grid gap-2 sm:grid-cols-[1fr_150px_auto]">
        <input class="input !py-1.5 !text-[12px]" bind:value={imageUrl} placeholder="https://image-url…" aria-label="Image URL" />
        <input class="input !py-1.5 !text-[12px]" bind:value={imageAlt} placeholder="Alt text" aria-label="Image alt text" />
        <button type="button" class="btn-accent btn-sm" onclick={insertImageUrl}><Check size={13} /> Insert</button>
      </div>
      {#if mediaError}<p class="mt-1.5 text-[11px] text-bad">{mediaError}</p>{/if}
    </div>
  {:else if mediaPanel === "video"}
    <div class="border-b border-line bg-surface2/40 px-3 py-3">
      <div class="flex items-center justify-between gap-2">
        <p class="text-[12px] font-semibold text-ink">Embed video</p>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" aria-label="Close video panel" onclick={closeMediaPanel}><X size={13} /></button>
      </div>
      <div class="mt-2 grid gap-2 sm:grid-cols-[1fr_180px_auto]">
        <input class="input !py-1.5 !text-[12px]" bind:value={videoUrl} placeholder="YouTube, Vimeo, Loom or .mp4 link" aria-label="Video URL" />
        <input class="input !py-1.5 !text-[12px]" bind:value={videoCaption} placeholder="Caption (optional)" aria-label="Video caption" />
        <button type="button" class="btn-accent btn-sm" onclick={insertVideoUrl}><Check size={13} /> Embed</button>
      </div>
      <p class="mt-1.5 text-[11px] text-muted">Paste a YouTube, Vimeo or Loom link, or a direct .mp4 / .webm / .mov URL. Video links on their own line also embed automatically.</p>
      {#if mediaError}<p class="mt-1.5 text-[11px] text-bad">{mediaError}</p>{/if}
    </div>
  {/if}

  {#if mode === "preview"}
    <div class="px-3.5 py-3" style="min-height:{minHeight}px">
      {#if value.trim()}
        <MarkdownView content={value} />
      {:else}
        <p class="text-[13px] text-muted">Nothing to preview yet.</p>
      {/if}
    </div>
  {:else}
    <textarea
      bind:this={ta}
      id={id}
      class="block w-full resize-y bg-transparent px-3.5 py-3 text-[13.5px] leading-relaxed text-ink outline-none placeholder:text-muted/60"
      style="min-height:{minHeight}px"
      value={value}
      placeholder={placeholder}
      aria-label={ariaLabel}
      spellcheck="true"
      oninput={(e) => {
        value = (e.currentTarget as HTMLTextAreaElement).value;
        emitEdit();
      }}
      onkeydown={onkeydown}
      onpaste={onPaste}
      ondragover={onDragOver}
      ondrop={onDrop}
    ></textarea>
  {/if}
</div>
