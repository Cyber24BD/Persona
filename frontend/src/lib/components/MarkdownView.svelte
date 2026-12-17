<script lang="ts">
  import { renderMarkdown } from "../markdown";

  let {
    content = "",
    onWikiLink,
    className = "",
  }: {
    content?: string;
    onWikiLink?: (title: string) => void;
    className?: string;
  } = $props();

  const html = $derived(renderMarkdown(content));

  function handleClick(handler: ((title: string) => void) | undefined, e: MouseEvent) {
    const target = e.target as HTMLElement | null;
    const a = target?.closest("a");
    if (!a) return;
    const href = a.getAttribute("href") ?? "";
    if (href.startsWith("#wiki:")) {
      e.preventDefault();
      let title = href.slice("#wiki:".length);
      try {
        title = decodeURIComponent(title);
      } catch {
        // keep raw title
      }
      handler?.(title);
    } else if (/^https?:/i.test(href)) {
      e.preventDefault();
      try {
        window.open(href, "_blank", "noopener,noreferrer");
      } catch {
        // ignore blocked popups
      }
    }
  }

  // Attach the click handler through an action so the rendered prose keeps
  // native link semantics without fighting Svelte's static-element checks.
  function links(node: HTMLElement, handler: ((title: string) => void) | undefined) {
    let current = handler;
    const listener = (e: MouseEvent) => handleClick(current, e);
    node.addEventListener("click", listener);
    return {
      update(next: ((title: string) => void) | undefined) {
        current = next;
      },
      destroy() {
        node.removeEventListener("click", listener);
      },
    };
  }
</script>

<div class="markdown-body {className}" use:links={onWikiLink}>{@html html}</div>
