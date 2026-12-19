<script lang="ts">
  import MarkdownView from "./MarkdownView.svelte";
  import { fileToBase64 } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Bold,
    Italic,
    Code,
    Link,
    Link2,
    List,
    ListOrdered,
    SquareCheck,
    Quote,
    SquareCode,
    Paperclip,
    Eye,
    Pencil,
    LoaderCircle,
  } from "lucide-svelte";

  let {
    body = $bindable(""),
    onedit,
    onattach,
    onlink,
    onwikilink,
    attaching = false,
  }: {
    body?: string;
    onedit?: () => void;
    onattach?: (fileName: string, mime: string, base64: string) => void | Promise<void>;
    onlink?: () => void;
    onwikilink?: (title: string) => void;
    attaching?: boolean;
  } = $props();

  let preview = $state(false);
  let ta = $state<HTMLTextAreaElement>();
  let fileEl = $state<HTMLInputElement>();

  function emitEdit() {
    onedit?.();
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
    body = body.slice(0, s) + text + body.slice(e);
    emitEdit();
    selectRange(s + selectStartOffset, s + selectEndOffset);
  }

  function wrap(before: string, after: string, placeholder: string) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = body.slice(s, e) || placeholder;
    const replacement = before + sel + after;
    body = body.slice(0, s) + replacement + body.slice(e);
    emitEdit();
    selectRange(s + before.length, s + before.length + sel.length);
  }

  function makeLink() {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = body.slice(s, e) || "link text";
    const replacement = `[${sel}](https://)`;
    body = body.slice(0, s) + replacement + body.slice(e);
    emitEdit();
    const urlStart = s + sel.length + 3;
    selectRange(urlStart, urlStart + 8);
  }

  function prefixHeading(level: number) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const lineStart = body.lastIndexOf("\n", s - 1) + 1;
    let lineEnd = body.indexOf("\n", el.selectionEnd);
    if (lineEnd === -1) lineEnd = body.length;
    const line = body.slice(lineStart, lineEnd);
    const existing = line.match(/^#{1,6}\s+/)?.[0] ?? "";
    const marker = "#".repeat(level) + " ";
    const next = existing === marker ? line.slice(existing.length) : marker + line.replace(/^#{1,6}\s+/, "");
    body = body.slice(0, lineStart) + next + body.slice(lineEnd);
    emitEdit();
    const caret = lineStart + Math.min(el.selectionStart - lineStart + (next.length - line.length), next.length);
    selectRange(caret, caret);
  }

  function prefixLines(prefix: string, numbered = false) {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const lineStart = body.lastIndexOf("\n", s - 1) + 1;
    let lineEnd = body.indexOf("\n", e);
    if (lineEnd === -1) lineEnd = body.length;
    const slice = body.slice(lineStart, lineEnd);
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
    body = body.slice(0, lineStart) + next + body.slice(lineEnd);
    emitEdit();
    selectRange(lineStart, lineStart + next.length);
  }

  function codeBlock() {
    const el = ta;
    if (!el) return;
    const s = el.selectionStart;
    const e = el.selectionEnd;
    const sel = body.slice(s, e);
    const replacement = "```\n" + sel + "\n```";
    body = body.slice(0, s) + replacement + body.slice(e);
    emitEdit();
    selectRange(s + 4, s + 4 + sel.length);
  }

  function onkeydown(e: KeyboardEvent) {
    if (preview) return;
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

  async function handleFile(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file || !onattach) return;
    if (file.size > 25 * 1024 * 1024) {
      toasts.error("Attachment is larger than the 25 MB limit.");
      return;
    }
    try {
      const base64 = await fileToBase64(file);
      await onattach(file.name, file.type || "", base64);
    } catch (err) {
      toasts.error(errorMessage(err));
    }
  }
</script>

<div class="flex min-h-0 flex-1 flex-col">
  <div class="flex flex-wrap items-center gap-0.5 border-b border-line bg-surface px-3 py-1.5" role="toolbar" aria-label="Markdown formatting">
    <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 1" aria-label="Heading 1" disabled={preview} onclick={() => prefixHeading(1)}>H1</button>
    <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 2" aria-label="Heading 2" disabled={preview} onclick={() => prefixHeading(2)}>H2</button>
    <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 3" aria-label="Heading 3" disabled={preview} onclick={() => prefixHeading(3)}>H3</button>
    <span class="mx-1 h-4 w-px bg-line"></span>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bold (Ctrl+B)" aria-label="Bold" disabled={preview} onclick={() => wrap("**", "**", "bold text")}><Bold size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Italic (Ctrl+I)" aria-label="Italic" disabled={preview} onclick={() => wrap("*", "*", "italic text")}><Italic size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Inline code (Ctrl+E)" aria-label="Inline code" disabled={preview} onclick={() => wrap("`", "`", "code")}><Code size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Link" aria-label="Insert link" disabled={preview} onclick={makeLink}><Link size={14} /></button>
    <span class="mx-1 h-4 w-px bg-line"></span>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bullet list" aria-label="Bullet list" disabled={preview} onclick={() => prefixLines("- ")}><List size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Numbered list" aria-label="Numbered list" disabled={preview} onclick={() => prefixLines("", true)}><ListOrdered size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Checkbox" aria-label="Checkbox" disabled={preview} onclick={() => prefixLines("- [ ] ")}><SquareCheck size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Quote" aria-label="Quote" disabled={preview} onclick={() => prefixLines("> ")}><Quote size={14} /></button>
    <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Code block" aria-label="Code block" disabled={preview} onclick={codeBlock}><SquareCode size={14} /></button>
    <span class="mx-1 h-4 w-px bg-line"></span>
    <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5" title="Link to a project, task or note" aria-label="Link to a record" onclick={() => onlink?.()}><Link2 size={14} /><span class="hidden sm:inline">Link</span></button>
    <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5" title="Attach a file (up to 25 MB)" aria-label="Attach file" disabled={attaching} onclick={() => fileEl?.click()}>
      {#if attaching}<LoaderCircle size={14} class="animate-spin" />{:else}<Paperclip size={14} />{/if}
      <span class="hidden sm:inline">{attaching ? "Adding…" : "Attach"}</span>
    </button>
    <input bind:this={fileEl} type="file" class="hidden" onchange={handleFile} />

    <button
      type="button"
      class="btn-ghost !ml-auto !h-8 !px-2 {preview ? '!bg-accentsoft !text-accent' : ''}"
      title={preview ? "Back to writing" : "Preview Markdown"}
      aria-label={preview ? "Back to writing" : "Preview Markdown"}
      aria-pressed={preview}
      onclick={() => (preview = !preview)}
    >
      {#if preview}<Pencil size={14} /><span>Write</span>{:else}<Eye size={14} /><span>Preview</span>{/if}
    </button>
  </div>

  {#if preview}
    <div class="min-h-0 flex-1 overflow-y-auto px-6 py-5">
      {#if body.trim()}
        <MarkdownView content={body} onWikiLink={onwikilink} />
      {:else}
        <p class="text-[13px] text-muted">Nothing to preview yet.</p>
      {/if}
    </div>
  {:else}
    <textarea
      bind:this={ta}
      class="min-h-[200px] flex-1 resize-none overflow-y-auto bg-transparent px-6 py-5 text-[14px] leading-relaxed text-ink outline-none placeholder:text-muted/60"
      value={body}
      placeholder="Write in Markdown… Use [[Note title]] to link notes."
      aria-label="Note body"
      spellcheck="true"
      oninput={(e) => {
        body = (e.currentTarget as HTMLTextAreaElement).value;
        emitEdit();
      }}
      onkeydown={onkeydown}
    ></textarea>
  {/if}
</div>
