// Android/iOS keyboard and visual-viewport coordinator.
//
// Android WebView can either resize the layout viewport (adjustResize /
// interactive-widget=resizes-content) or overlay the keyboard without changing
// window.innerHeight. The app shell, fixed overlays and mobile panes all read
// --app-height / --keyboard-inset, so both modes behave the same and the focused
// field is always scrolled above the keyboard.
//
// It also drives the global `keyboard-open` class used to hide the bottom
// navigation, compact page chrome inside editors and pin modal sheets to the
// visible viewport.

const EDITABLE_INPUT_TYPES = new Set([
  "text",
  "search",
  "email",
  "password",
  "number",
  "tel",
  "url",
  "date",
  "time",
  "datetime-local",
  "month",
  "week",
]);

let installed = false;
let baselineHeight = 0;
let lastWidth = 0;
let lastKeyboard = false;
let viewportRaf = 0;
let scrollRaf = 0;
let settleTimer: ReturnType<typeof setTimeout> | null = null;
let focusTimer: ReturnType<typeof setTimeout> | null = null;
let focusTimer2: ReturnType<typeof setTimeout> | null = null;

export function isEditableElement(el: EventTarget | null): el is HTMLElement {
  if (!(el instanceof HTMLElement)) return false;
  if (el.isContentEditable) return true;
  if (el instanceof HTMLTextAreaElement) return true;
  if (el instanceof HTMLInputElement) return EDITABLE_INPUT_TYPES.has((el.type || "text").toLowerCase());
  if (el instanceof HTMLSelectElement) return false;
  return el.getAttribute("role") === "textbox";
}

function visibleMetrics() {
  const vv = window.visualViewport;
  const layoutHeight = window.innerHeight || document.documentElement.clientHeight || 0;
  const height = vv ? vv.height : layoutHeight;
  const top = vv ? Math.max(0, vv.offsetTop) : 0;
  const width = vv ? vv.width : document.documentElement.clientWidth || window.innerWidth;
  // Gap between the layout viewport and the visual viewport = overlaid keyboard.
  const keyboardInset = Math.max(0, layoutHeight - height - top);
  return { height, top, width, layoutHeight, keyboardInset };
}

function scheduleScrollFocused(delay = 0) {
  const run = () => {
    if (document.activeElement && isEditableElement(document.activeElement)) {
      ensureFocusedVisible(document.activeElement);
    }
  };
  if (delay > 0) {
    setTimeout(run, delay);
    return;
  }
  if (scrollRaf) cancelAnimationFrame(scrollRaf);
  scrollRaf = requestAnimationFrame(() => {
    scrollRaf = 0;
    run();
  });
}

/** Scrolls the focused field into the visible visual viewport, with breathing room. */
export function ensureFocusedVisible(el?: HTMLElement | null) {
  const target = el ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
  if (!target || !isEditableElement(target)) return;
  // A contenteditable body is usually taller than the viewport; the editor's
  // own scroll container and caret scrolling already handle it.
  if (target.isContentEditable && target.clientHeight > 180) return;
  const vv = window.visualViewport;
  const viewTop = vv ? Math.max(0, vv.offsetTop) : 0;
  const viewBottom = viewTop + (vv ? vv.height : window.innerHeight);
  const rect = target.getBoundingClientRect();
  const topSafe = viewTop + 12;
  const bottomSafe = viewBottom - 16;
  if (rect.top >= topSafe && rect.bottom <= bottomSafe) return;
  try {
    target.scrollIntoView({ block: "center", inline: "nearest", behavior: "smooth" });
  } catch {
    target.scrollIntoView();
  }
}

function applyViewport() {
  const { height, top, width, layoutHeight, keyboardInset } = visibleMetrics();
  const root = document.documentElement;

  // Track the largest stable viewport height so we can still detect a keyboard
  // when the Android host resizes the WebView instead of overlaying it.
  if (width !== lastWidth) {
    lastWidth = width;
    baselineHeight = height;
  } else if (height > baselineHeight) {
    baselineHeight = height;
  } else if (!baselineHeight) {
    baselineHeight = height;
  }

  const editing = isEditableElement(document.activeElement);
  const nativeResize = editing && baselineHeight - layoutHeight > 96;
  const overlaid = keyboardInset > 72;
  const keyboardOpen = overlaid || nativeResize;

  root.style.setProperty("--app-height", `${Math.max(1, Math.round(height))}px`);
  root.style.setProperty("--vv-top", `${Math.round(top)}px`);
  root.style.setProperty("--keyboard-inset", `${Math.round(keyboardInset)}px`);
  root.style.setProperty("--layout-height", `${Math.max(1, Math.round(layoutHeight))}px`);
  root.classList.toggle("keyboard-open", keyboardOpen);
  root.classList.toggle("editing", editing);

  if (keyboardOpen !== lastKeyboard) {
    lastKeyboard = keyboardOpen;
    // Wait for the keyboard animation / viewport settle before correcting scroll.
    scheduleScrollFocused(90);
    if (settleTimer) clearTimeout(settleTimer);
    settleTimer = setTimeout(() => scheduleScrollFocused(0), 280);
  } else if (keyboardOpen && editing) {
    scheduleScrollFocused(90);
  }
}

function scheduleApply() {
  if (viewportRaf) return;
  viewportRaf = requestAnimationFrame(() => {
    viewportRaf = 0;
    applyViewport();
  });
}

export function installKeyboardViewport(): void {
  if (installed || typeof window === "undefined") return;
  installed = true;

  baselineHeight = visibleMetrics().height;
  lastWidth = visibleMetrics().width;
  applyViewport();

  window.addEventListener("resize", scheduleApply, { passive: true });
  window.addEventListener("orientationchange", () => {
    lastWidth = 0;
    baselineHeight = 0;
    scheduleApply();
  }, { passive: true });
  if (window.visualViewport) {
    window.visualViewport.addEventListener("resize", scheduleApply, { passive: true });
    window.visualViewport.addEventListener("scroll", scheduleApply, { passive: true });
  }

  document.addEventListener("focusin", (ev) => {
    if (!isEditableElement(ev.target)) return;
    applyViewport();
    if (focusTimer) clearTimeout(focusTimer);
    if (focusTimer2) clearTimeout(focusTimer2);
    focusTimer = setTimeout(() => ensureFocusedVisible(ev.target as HTMLElement), 70);
    focusTimer2 = setTimeout(() => ensureFocusedVisible(ev.target as HTMLElement), 420);
  });

  document.addEventListener("focusout", () => {
    // Let the keyboard close animation finish before clearing keyboard state.
    setTimeout(() => {
      if (isEditableElement(document.activeElement)) return;
      applyViewport();
    }, 220);
  });
}
