// Global custom dropdown layer for every native <select> in the app.
//
// Android WebView renders native select popups as a huge OS dialog with radio
// buttons, ignoring the app theme. This coordinator intercepts pointer/touch/
// keyboard opening of select elements and shows one shared, themed popover
// (PrettySelectMenu) instead. The original <select> stays in the DOM, so all
// existing bind:value and onchange handlers keep working: we set select.value
// and dispatch input + change events when an option is chosen.

export interface PrettySelectOption {
  value: string;
  label: string;
  group: string;
  disabled: boolean;
  color: string;
  icon: string;
}

export type PrettySelectMode = "below" | "above" | "sheet";

export interface PrettySelectState {
  id: number;
  select: HTMLSelectElement;
  options: PrettySelectOption[];
  selectedValue: string;
  search: string;
  highlighted: number;
  label: string;
  searchable: boolean;
  left: number;
  top: number;
  width: number;
  maxHeight: number;
  mode: PrettySelectMode;
}

class PrettySelectStore {
  state = $state<PrettySelectState | null>(null);
  private nextId = 1;
  private lastOpenedAt = 0;
  private installed = false;

  private skipSelect(sel: HTMLSelectElement): boolean {
    if (sel.disabled || sel.multiple || sel.size > 1) return true;
    if (sel.dataset.nativeSelect === "true") return true;
    if (sel.getClientRects().length === 0) return true;
    return false;
  }

  private labelFor(sel: HTMLSelectElement): string {
    const aria = sel.getAttribute("aria-label");
    if (aria && aria.trim()) return aria.trim();
    if (sel.title && sel.title.trim()) return sel.title.trim();
    const labelledBy = sel.getAttribute("aria-labelledby");
    if (labelledBy) {
      const txt = labelledBy
        .split(/\s+/)
        .map((id) => document.getElementById(id)?.textContent || "")
        .join(" ")
        .trim();
      if (txt) return txt;
    }
    const labels = sel.labels;
    if (labels && labels.length > 0) {
      const txt = (labels[0].querySelector(".label")?.textContent || labels[0].textContent || "").trim();
      if (txt) return txt.slice(0, 80);
    }
    return "Choose an option";
  }

  private readOptions(sel: HTMLSelectElement): PrettySelectOption[] {
    return Array.from(sel.options).map((opt) => ({
      value: opt.value,
      label: (opt.textContent || "").trim() || opt.value || "—",
      group:
        opt.parentElement instanceof HTMLOptGroupElement
          ? (opt.parentElement.label || "").trim()
          : "",
      disabled: opt.disabled,
      color: opt.dataset.color || "",
      icon: opt.dataset.icon || "",
    }));
  }

  private firstEnabledIndex(options: PrettySelectOption[], search: string): number {
    const q = search.trim().toLowerCase();
    return options.findIndex(
      (o) => !o.disabled && (!q || `${o.label} ${o.value} ${o.group}`.toLowerCase().includes(q)),
    );
  }

  filtered(): PrettySelectOption[] {
    const s = this.state;
    if (!s) return [];
    const q = s.search.trim().toLowerCase();
    if (!q) return s.options;
    return s.options.filter((o) => `${o.label} ${o.value} ${o.group}`.toLowerCase().includes(q));
  }

  open(sel: HTMLSelectElement, initialSearch = ""): void {
    if (this.skipSelect(sel)) return;
    const options = this.readOptions(sel);
    if (options.length === 0) return;
    let selectedValue = sel.value;
    const selectedOption = sel.options[sel.selectedIndex];
    if (!selectedOption && options.length > 0) selectedValue = options[0].value;
    const search = initialSearch;
    let highlighted = -1;
    if (search.trim()) {
      const q = search.trim().toLowerCase();
      highlighted = options
        .filter((o) => `${o.label} ${o.value} ${o.group}`.toLowerCase().includes(q))
        .findIndex((o) => !o.disabled);
    } else {
      highlighted = options.findIndex((o) => o.value === selectedValue && !o.disabled);
    }
    if (highlighted < 0) highlighted = this.firstEnabledIndex(options, search);
    if (highlighted < 0) highlighted = options.findIndex((o) => !o.disabled);
    this.state = {
      id: this.nextId++,
      select: sel,
      options,
      selectedValue,
      search,
      highlighted,
      label: this.labelFor(sel),
      searchable: options.length >= 7,
      left: 8,
      top: 0,
      width: 240,
      maxHeight: 320,
      mode: "below",
    };
    this.lastOpenedAt = Date.now();
    sel.dataset.prettySelectOpen = "true";
    this.updateGeometry();
  }

  close(restoreFocus = true): void {
    const s = this.state;
    if (!s) return;
    try {
      delete s.select.dataset.prettySelectOpen;
    } catch {
      // select may have been removed with its modal
    }
    this.state = null;
    if (restoreFocus && s.select.isConnected) {
      // Avoid scrolling the page; the keyboard layer already handles focus.
      try {
        s.select.focus({ preventScroll: true });
      } catch {
        // ignore focus failures on detached elements
      }
    }
  }

  commit(value: string): void {
    const s = this.state;
    if (!s) return;
    const sel = s.select;
    const target = Array.from(sel.options).find((o) => o.value === value && !o.disabled);
    // Close first so UI handlers that open modals/menus don't fight the layer.
    this.close(false);
    if (!target) return;
    sel.value = value;
    sel.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    sel.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
    try {
      sel.focus({ preventScroll: true });
    } catch {
      // ignore
    }
  }

  setSearch(value: string): void {
    const s = this.state;
    if (!s) return;
    s.search = value;
    let idx = this.firstEnabledIndex(s.options, value);
    // firstEnabledIndex works on the unfiltered list; for a search we want the
    // first filtered enabled option instead.
    const q = value.trim().toLowerCase();
    if (q) {
      const filtered = s.options.filter((o) => `${o.label} ${o.value} ${o.group}`.toLowerCase().includes(q));
      idx = filtered.findIndex((o) => !o.disabled);
      if (idx < 0) idx = 0;
    }
    s.highlighted = idx;
  }

  moveHighlight(delta: number): void {
    const s = this.state;
    if (!s) return;
    const list = this.filtered();
    if (list.length === 0) {
      s.highlighted = 0;
      return;
    }
    let idx = Math.max(0, Math.min(list.length - 1, s.highlighted));
    for (let step = 0; step < list.length; step++) {
      idx = (idx + delta + list.length) % list.length;
      if (!list[idx]?.disabled) break;
    }
    s.highlighted = idx;
  }

  setHighlight(index: number): void {
    const s = this.state;
    if (!s) return;
    const list = this.filtered();
    if (index >= 0 && index < list.length && !list[index].disabled) s.highlighted = index;
  }

  selectHighlighted(): void {
    const s = this.state;
    if (!s) return;
    const list = this.filtered();
    const opt = list[s.highlighted] || list.find((o) => !o.disabled);
    if (opt && !opt.disabled) this.commit(opt.value);
  }

  updateGeometry(): void {
    const s = this.state;
    if (!s) return;
    const sel = s.select;
    if (!sel.isConnected) {
      this.close(false);
      return;
    }
    const rect = sel.getBoundingClientRect();
    const vv = window.visualViewport;
    const viewW = vv ? vv.width : document.documentElement.clientWidth || window.innerWidth;
    const viewH = vv ? vv.height : window.innerHeight;
    const viewTop = vv ? Math.max(0, vv.offsetTop) : 0;
    const viewBottom = viewTop + viewH;

    // If the trigger itself is scrolled out of view, close instead of floating.
    if (rect.bottom < viewTop - 8 || rect.top > viewBottom + 8) {
      this.close(false);
      return;
    }

    const width = Math.min(Math.max(rect.width, 236), Math.max(200, viewW - 16));
    const left = Math.min(Math.max(8, rect.left), Math.max(8, viewW - width - 8));
    const below = viewBottom - rect.bottom - 8;
    const above = rect.top - viewTop - 8;
    let mode: PrettySelectMode = "below";
    let maxHeight = 340;
    let top = rect.bottom + 6;

    if (below >= 196) {
      mode = "below";
      maxHeight = Math.min(340, below);
      top = rect.bottom + 6;
    } else if (above >= 196) {
      mode = "above";
      maxHeight = Math.min(340, above);
      top = rect.top - 6;
    } else {
      // Very little vertical room (soft keyboard open): show a compact sheet at
      // the bottom of the visible viewport instead of a giant OS dialog.
      mode = "sheet";
      maxHeight = Math.min(320, Math.max(180, viewH - 24));
      top = Math.max(viewTop + 12, viewBottom - maxHeight - 12);
    }

    s.left = Math.round(left);
    s.top = Math.round(top);
    s.width = Math.round(width);
    s.maxHeight = Math.round(maxHeight);
    s.mode = mode;
  }

  install(): void {
    if (this.installed || typeof document === "undefined") return;
    this.installed = true;

    const selectFrom = (target: EventTarget | null): HTMLSelectElement | null => {
      if (!(target instanceof Element)) return null;
      const el = target.closest("select");
      return el instanceof HTMLSelectElement ? el : null;
    };

    const onPointer = (ev: Event) => {
      const sel = selectFrom(ev.target);
      if (!sel || this.skipSelect(sel)) return;
      if (this.state?.select === sel) {
        ev.preventDefault();
        ev.stopPropagation();
        return;
      }
      ev.preventDefault();
      ev.stopPropagation();
      this.open(sel);
    };

    // pointerdown covers mouse/touch/pen; mousedown/touchstart are fallbacks for
    // older Android WebViews and stop the native picker before it opens.
    const onMouseDown = (ev: Event) => {
      const sel = selectFrom(ev.target);
      if (!sel || this.skipSelect(sel)) return;
      ev.preventDefault();
      ev.stopPropagation();
      if (Date.now() - this.lastOpenedAt > 280) this.open(sel);
    };
    document.addEventListener("pointerdown", onPointer, { capture: true, passive: false });
    document.addEventListener("mousedown", onMouseDown, true);
    document.addEventListener("touchstart", onPointer, { capture: true, passive: false });

    document.addEventListener(
      "click",
      (ev) => {
        const sel = selectFrom(ev.target);
        if (!sel || this.skipSelect(sel)) return;
        ev.preventDefault();
        ev.stopPropagation();
        if (Date.now() - this.lastOpenedAt > 350) this.open(sel);
      },
      true,
    );

    document.addEventListener(
      "keydown",
      (ev) => {
        if (this.state) return; // menu component handles keys while open
        const sel = selectFrom(ev.target);
        if (!sel || this.skipSelect(sel)) return;
        if (ev.key === "Tab" || ev.key === "Shift" || ev.key === "Control" || ev.key === "Meta") return;
        const appKey =
          ev.key === "Enter" ||
          ev.key === " " ||
          ev.key === "ArrowDown" ||
          ev.key === "ArrowUp" ||
          ev.key === "Home" ||
          ev.key === "End" ||
          (ev.altKey && ev.key === "ArrowDown") ||
          (ev.key.length === 1 && !ev.ctrlKey && !ev.metaKey && !ev.altKey);
        if (!appKey) return;
        ev.preventDefault();
        ev.stopPropagation();
        const initial = ev.key.length === 1 && ev.key !== " " ? ev.key : "";
        this.open(sel, initial);
      },
      true,
    );

    const refresh = () => {
      if (this.state) this.updateGeometry();
    };
    window.addEventListener("resize", refresh, { passive: true });
    window.addEventListener("scroll", refresh, { passive: true, capture: true });
    if (window.visualViewport) {
      window.visualViewport.addEventListener("resize", refresh, { passive: true });
      window.visualViewport.addEventListener("scroll", refresh, { passive: true });
    }
  }
}

export const prettySelect = new PrettySelectStore();

export function installPrettySelect(): void {
  prettySelect.install();
}
