// focusOnMount is a Svelte action that focuses an input when it mounts.
export function focusOnMount(node: HTMLInputElement | HTMLTextAreaElement) {
  queueMicrotask(() => {
    if (!node.isConnected) return;
    node.focus();
    if (node instanceof HTMLInputElement && (node.type === "text" || node.type === "search" || node.type === "url" || node.type === "email")) {
      node.select();
    }
  });
}
