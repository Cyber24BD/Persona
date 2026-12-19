// Shared handler for the Android hardware/gesture back button. The Android host
// dispatches a cancelable `persona:back` event; components register handlers so
// back closes overlays, editors and detail views before the host exits the app.

export type BackHandler = () => boolean;

type Entry = { handler: BackHandler; priority: number; seq: number };

const entries: Entry[] = [];
let seq = 0;

export function registerBackHandler(handler: BackHandler, priority = 10): () => void {
  const entry: Entry = { handler, priority, seq: ++seq };
  entries.push(entry);
  return () => {
    const index = entries.indexOf(entry);
    if (index >= 0) entries.splice(index, 1);
  };
}

function dispatchBack(): boolean {
  const ordered = [...entries].sort((a, b) => b.priority - a.priority || b.seq - a.seq);
  for (const entry of ordered) {
    try {
      if (entry.handler()) return true;
    } catch {
      // A failing handler must not block the remaining handlers.
    }
  }
  return false;
}

if (typeof window !== "undefined") {
  window.addEventListener("persona:back", (event) => {
    if (dispatchBack()) event.preventDefault();
  });
}
