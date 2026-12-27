<script lang="ts">
  import MarkdownView from "./MarkdownView.svelte";
  import { fileToBase64 } from "../notes";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { editorHtmlToMarkdown, markdownToEditorHtml } from "../richMarkdown";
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
    Check,
    X,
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
  let editorEl = $state<HTMLElement>();
  let fileEl = $state<HTMLInputElement>();

  let linkPanelOpen = $state(false);
  let linkUrl = $state("https://");
  let linkText = $state("");
  let savedRange: Range | null = null;

  // Track the Markdown last loaded into / read from the contenteditable so
  // typing doesn't trigger a re-render that would move the caret.
  let syncedEl: HTMLElement | null = null;
  let lastDomMarkdown = "";

  $effect(() => {
    const el = editorEl;
    const source = body;
    if (!el || preview) return;
    if (el === syncedEl && source === lastDomMarkdown) return;
    el.innerHTML = markdownToEditorHtml(source);
    syncedEl = el;
    lastDomMarkdown = source;
  });

  function emitEdit() {
    onedit?.();
  }

  function syncFromEditor() {
    const el = editorEl;
    if (!el || preview) return;
    const md = editorHtmlToMarkdown(el);
    if (md === lastDomMarkdown) return;
    lastDomMarkdown = md;
    body = md;
    emitEdit();
  }

  function selectionInEditor(): Selection | null {
    const sel = window.getSelection();
    if (!sel || !editorEl) return null;
    if (sel.rangeCount === 0 || !sel.anchorNode || !editorEl.contains(sel.anchorNode)) return null;
    return sel;
  }

  function ensureSelection(): Selection | null {
    const el = editorEl;
    if (!el) return null;
    el.focus();
    const existing = selectionInEditor();
    if (existing) return existing;
    if (el.childNodes.length === 0) {
      const p = document.createElement("p");
      p.appendChild(document.createElement("br"));
      el.appendChild(p);
    }
    const sel = window.getSelection();
    if (!sel) return null;
    const range = document.createRange();
    range.selectNodeContents(el);
    range.collapse(false);
    sel.removeAllRanges();
    sel.addRange(range);
    return sel;
  }

  function exec(command: string, value?: string) {
    if (!ensureSelection()) return;
    document.execCommand("styleWithCSS", false, "false");
    document.execCommand(command, false, value);
    syncFromEditor();
  }

  function closestBlock(node: Node | null): HTMLElement | null {
    let el: HTMLElement | null =
      node instanceof Element ? (node as HTMLElement) : (node?.parentElement ?? null);
    while (el && el !== editorEl) {
      if (/^(H[1-6]|P|DIV|LI)$/.test(el.tagName)) return el;
      el = el.parentElement;
    }
    return null;
  }

  function closestElement(node: Node | null, selector: string): HTMLElement | null {
    let el: HTMLElement | null =
      node instanceof Element ? (node as HTMLElement) : (node?.parentElement ?? null);
    while (el && el !== editorEl) {
      if (el.matches(selector)) return el;
      el = el.parentElement;
    }
    return null;
  }

  function toggleHeading(level: number) {
    const sel = ensureSelection();
    if (!sel) return;
    const block = closestBlock(sel.anchorNode);
    const target = block?.tagName === `H${level}` ? "p" : `h${level}`;
    document.execCommand("styleWithCSS", false, "false");
    document.execCommand("formatBlock", false, target);
    syncFromEditor();
  }

  function toggleBlock(tag: "blockquote" | "pre") {
    const sel = ensureSelection();
    if (!sel || !editorEl) return;
    const existing = closestElement(sel.anchorNode, tag);
    if (existing && existing.parentNode) {
      if (tag === "blockquote") {
        const parent = existing.parentNode;
        while (existing.firstChild) parent.insertBefore(existing.firstChild, existing);
        parent.removeChild(existing);
      } else {
        const paragraph = document.createElement("p");
        paragraph.textContent = existing.textContent ?? "";
        existing.parentNode.replaceChild(paragraph, existing);
        const next = document.createRange();
        next.selectNodeContents(paragraph);
        next.collapse(false);
        sel.removeAllRanges();
        sel.addRange(next);
      }
    } else {
      document.execCommand("styleWithCSS", false, "false");
      document.execCommand("formatBlock", false, tag);
    }
    syncFromEditor();
  }

  function wrapInlineCode() {
    const sel = ensureSelection();
    if (!sel || !editorEl) return;
    const range = sel.getRangeAt(0);
    const startParent =
      range.startContainer instanceof Element ? range.startContainer : range.startContainer.parentElement;
    const existingCode = startParent?.closest("code");
    if (existingCode && editorEl.contains(existingCode) && existingCode.parentNode) {
      const text = document.createTextNode(existingCode.textContent ?? "");
      existingCode.parentNode.replaceChild(text, existingCode);
      const next = document.createRange();
      next.selectNodeContents(text);
      sel.removeAllRanges();
      sel.addRange(next);
      syncFromEditor();
      return;
    }
    const code = document.createElement("code");
    if (range.collapsed) {
      code.textContent = "code";
      range.insertNode(code);
    } else {
      code.textContent = range.toString() || "code";
      range.deleteContents();
      range.insertNode(code);
    }
    const next = document.createRange();
    next.selectNodeContents(code);
    sel.removeAllRanges();
    sel.addRange(next);
    syncFromEditor();
  }

  function addTaskCheckbox(li: HTMLLIElement, moveCaret: boolean) {
    const input = document.createElement("input");
    input.type = "checkbox";
    input.setAttribute("contenteditable", "false");
    input.className = "md-task-checkbox";
    li.classList.add("task-list-item");
    li.insertBefore(input, li.firstChild);
    if (moveCaret) {
      const sel = window.getSelection();
      if (sel) {
        const range = document.createRange();
        range.setStartAfter(input);
        range.collapse(true);
        sel.removeAllRanges();
        sel.addRange(range);
      }
    }
  }

  function toggleTaskList() {
    const sel = ensureSelection();
    if (!sel || !editorEl) return;
    const li = closestElement(sel.anchorNode, "li") as HTMLLIElement | null;
    if (li) {
      const checkbox = li.querySelector(':scope > input[type="checkbox"]') as HTMLInputElement | null;
      if (checkbox) {
        checkbox.remove();
        li.classList.remove("task-list-item");
      } else {
        addTaskCheckbox(li, false);
      }
      syncFromEditor();
      return;
    }
    document.execCommand("styleWithCSS", false, "false");
    document.execCommand("insertUnorderedList", false);
    const after = window.getSelection();
    const newLi = after?.anchorNode
      ? (closestElement(after.anchorNode, "li") as HTMLLIElement | null)
      : null;
    if (newLi && editorEl.contains(newLi)) addTaskCheckbox(newLi, true);
    syncFromEditor();
  }

  function openLinkPanel() {
    const sel = ensureSelection();
    if (!sel) return;
    const range = sel.getRangeAt(0);
    savedRange = range.cloneRange();
    linkText = range.toString() || "";
    linkUrl = "https://";
    linkPanelOpen = true;
  }

  function closeLinkPanel() {
    linkPanelOpen = false;
    savedRange = null;
  }

  function applyLink() {
    if (!editorEl) return;
    const raw = linkUrl.trim();
    if (!raw) return;
    const url = /^(https?:|mailto:|#)/i.test(raw) ? raw : `https://${raw}`;
    const text = linkText.trim() || url;
    const el = editorEl;
    el.focus();
    const sel = window.getSelection();
    if (!sel) return;
    let range: Range | null =
      savedRange && el.contains(savedRange.commonAncestorContainer) ? savedRange : null;
    if (!range) {
      range = document.createRange();
      range.selectNodeContents(el);
      range.collapse(false);
    }
    sel.removeAllRanges();
    sel.addRange(range);
    range.deleteContents();
    const anchor = document.createElement("a");
    anchor.setAttribute("href", url);
    anchor.textContent = text;
    range.insertNode(anchor);
    const after = document.createRange();
    after.setStartAfter(anchor);
    after.collapse(true);
    sel.removeAllRanges();
    sel.addRange(after);
    closeLinkPanel();
    syncFromEditor();
  }

  function keepSelection(e: Event) {
    e.preventDefault();
  }

  function handleEditorInput() {
    syncFromEditor();
  }

  function handleEditorClick(e: MouseEvent) {
    const target = e.target as HTMLElement | null;
    if (!target || !editorEl) return;
    const checkbox = target.closest('input[type="checkbox"]') as HTMLInputElement | null;
    if (checkbox && editorEl.contains(checkbox)) {
      // Let the native checkbox toggle, then sync in the change handler.
      return;
    }
    const anchor = target.closest("a") as HTMLAnchorElement | null;
    if (anchor && editorEl.contains(anchor)) {
      const href = anchor.getAttribute("href") ?? "";
      if ((e.ctrlKey || e.metaKey) && href.startsWith("#wiki:")) {
        e.preventDefault();
        let title = href.slice("#wiki:".length);
        try {
          title = decodeURIComponent(title);
        } catch {
          // keep raw title
        }
        onwikilink?.(title);
        return;
      }
      e.preventDefault();
      return;
    }
    const media = target.closest(".media-embed") as HTMLElement | null;
    if (media && editorEl.contains(media)) e.preventDefault();
  }

  function handleEditorKeydown(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const k = e.key.toLowerCase();
      if (k === "b") {
        e.preventDefault();
        exec("bold");
        return;
      }
      if (k === "i") {
        e.preventDefault();
        exec("italic");
        return;
      }
      if (k === "e") {
        e.preventDefault();
        wrapInlineCode();
        return;
      }
    }
    if (e.key === "Tab" && !e.shiftKey) {
      e.preventDefault();
      if (ensureSelection()) document.execCommand("insertText", false, "  ");
      syncFromEditor();
    }
  }

  function handleEditorPaste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData("text/plain");
    if (text == null) return;
    e.preventDefault();
    if (!ensureSelection()) return;
    document.execCommand("insertText", false, text);
    syncFromEditor();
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
  <div class="flex shrink-0 items-center gap-1 border-b border-line bg-surface py-1.5 pl-2 pr-1.5" role="toolbar" aria-label="Markdown formatting">
    <div class="no-scrollbar flex min-w-0 flex-1 items-center overflow-x-auto overscroll-x-contain" role="group" aria-label="Formatting tools">
      <div class="flex shrink-0 items-center gap-0.5">
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 1" aria-label="Heading 1" disabled={preview} onmousedown={keepSelection} onclick={() => toggleHeading(1)}>H1</button>
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 2" aria-label="Heading 2" disabled={preview} onmousedown={keepSelection} onclick={() => toggleHeading(2)}>H2</button>
        <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5 !text-[11px] font-semibold" title="Heading 3" aria-label="Heading 3" disabled={preview} onmousedown={keepSelection} onclick={() => toggleHeading(3)}>H3</button>
        <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bold (Ctrl+B)" aria-label="Bold" disabled={preview} onmousedown={keepSelection} onclick={() => exec("bold")}><Bold size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Italic (Ctrl+I)" aria-label="Italic" disabled={preview} onmousedown={keepSelection} onclick={() => exec("italic")}><Italic size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Inline code (Ctrl+E)" aria-label="Inline code" disabled={preview} onmousedown={keepSelection} onclick={wrapInlineCode}><Code size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Link" aria-label="Insert link" disabled={preview} onmousedown={keepSelection} onclick={openLinkPanel}><Link size={14} /></button>
        <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Bullet list" aria-label="Bullet list" disabled={preview} onmousedown={keepSelection} onclick={() => exec("insertUnorderedList")}><List size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Numbered list" aria-label="Numbered list" disabled={preview} onmousedown={keepSelection} onclick={() => exec("insertOrderedList")}><ListOrdered size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Checkbox" aria-label="Checkbox" disabled={preview} onmousedown={keepSelection} onclick={toggleTaskList}><SquareCheck size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Quote" aria-label="Quote" disabled={preview} onmousedown={keepSelection} onclick={() => toggleBlock("blockquote")}><Quote size={14} /></button>
        <button type="button" class="btn-ghost !h-8 !w-8 !px-0" title="Code block" aria-label="Code block" disabled={preview} onmousedown={keepSelection} onclick={() => toggleBlock("pre")}><SquareCode size={14} /></button>
        {#if onlink}
          <span class="mx-0.5 h-4 w-px shrink-0 bg-line"></span>
          <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5" title="Link to a project, task or note" aria-label="Link to a record" onclick={() => onlink?.()}><Link2 size={14} /><span class="hidden sm:inline">Link</span></button>
        {/if}
        {#if onattach}
          <button type="button" class="btn-ghost !h-8 !min-w-8 !px-1.5" title="Attach a file (up to 25 MB)" aria-label="Attach file" disabled={attaching} onclick={() => fileEl?.click()}>
            {#if attaching}<LoaderCircle size={14} class="animate-spin" />{:else}<Paperclip size={14} />{/if}
            <span class="hidden sm:inline">{attaching ? "Adding…" : "Attach"}</span>
          </button>
          <input bind:this={fileEl} type="file" class="hidden" onchange={handleFile} />
        {/if}
      </div>
    </div>

    <span class="h-5 w-px shrink-0 bg-line"></span>
    <button
      type="button"
      class="btn-ghost !h-8 shrink-0 !px-2 {preview ? '!bg-accentsoft !text-accent' : ''}"
      title={preview ? "Back to editing" : "Preview note"}
      aria-label={preview ? "Back to editing" : "Preview note"}
      aria-pressed={preview}
      onclick={() => {
        closeLinkPanel();
        preview = !preview;
      }}
    >
      {#if preview}<Pencil size={14} /><span class="hidden min-[340px]:inline">Edit</span>{:else}<Eye size={14} /><span class="hidden min-[340px]:inline">Preview</span>{/if}
    </button>
  </div>

  {#if linkPanelOpen}
    <div class="shrink-0 border-b border-line bg-surface2/40 px-2.5 py-2">
      <div class="flex items-center gap-1.5">
        <span class="hidden shrink-0 text-[11px] font-semibold uppercase tracking-[0.1em] text-muted sm:inline">Link</span>
        <input
          class="input !h-8 min-w-0 flex-1 !px-2 !py-0 !text-[12px]"
          bind:value={linkText}
          placeholder="Text"
          aria-label="Link text"
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              applyLink();
            } else if (e.key === "Escape") closeLinkPanel();
          }}
        />
        <input
          class="input !h-8 min-w-0 flex-[1.35] !px-2 !py-0 !text-[12px]"
          bind:value={linkUrl}
          placeholder="https://example.com"
          aria-label="Link URL"
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              applyLink();
            } else if (e.key === "Escape") closeLinkPanel();
          }}
        />
        <button type="button" class="btn-accent btn-sm shrink-0 !px-2" onclick={applyLink} aria-label="Insert link" title="Insert link"><Check size={13} /><span class="hidden min-[380px]:inline">Insert</span></button>
        <button type="button" class="btn-ghost !h-8 !w-8 shrink-0 !px-0" aria-label="Cancel link" title="Cancel" onclick={closeLinkPanel}><X size={13} /></button>
      </div>
    </div>
  {/if}

  <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
    {#if preview}
      <div class="px-4 py-4 sm:px-6 sm:py-5">
        {#if body.trim()}
          <MarkdownView content={body} onWikiLink={onwikilink} />
        {:else}
          <p class="text-[13px] text-muted">Nothing to preview yet.</p>
        {/if}
      </div>
    {:else}
      <div
        bind:this={editorEl}
        class="markdown-body md-editor min-h-full bg-transparent px-4 py-4 text-[14px] leading-relaxed text-ink outline-none sm:px-6 sm:py-5"
        contenteditable="true"
        role="textbox"
        tabindex="0"
        aria-multiline="true"
        aria-label="Note body"
        spellcheck="true"
        data-placeholder="Write your note… Use [[Note title]] to link notes."
        onclick={handleEditorClick}
        oninput={handleEditorInput}
        onchange={handleEditorInput}
        onkeydown={handleEditorKeydown}
        onpaste={handleEditorPaste}
      ></div>
    {/if}
  </div>
</div>
