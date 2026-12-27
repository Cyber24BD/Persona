<script lang="ts">
  import { onMount, tick } from "svelte";
  import { Check, Search, X } from "lucide-svelte";
  import { prettySelect, type PrettySelectOption } from "../stores/prettySelect.svelte";
  import { registerBackHandler } from "../back.svelte";
  import MoneyCategoryIcon from "./money/MoneyCategoryIcon.svelte";

  const menu = $derived(prettySelect.state);
  const filtered = $derived(prettySelect.filtered());
  const searchable = $derived(menu?.searchable ?? false);

  interface Row {
    kind: "group" | "option";
    key: string;
    group?: string;
    option?: PrettySelectOption;
    index?: number;
  }

  const rows = $derived.by<Row[]>(() => {
    const list = filtered;
    const out: Row[] = [];
    let prevGroup = "";
    list.forEach((opt, index) => {
      if (opt.group && opt.group !== prevGroup) {
        out.push({ kind: "group", key: `group-${index}-${opt.group}`, group: opt.group });
      }
      prevGroup = opt.group;
      out.push({ kind: "option", key: `option-${index}-${opt.value}-${opt.label}`, option: opt, index });
    });
    return out;
  });

  const panelStyle = $derived.by(() => {
    const s = menu;
    if (!s) return "";
    return `left:${s.left}px;top:${s.top}px;width:${s.width}px;max-height:${s.maxHeight}px;`;
  });

  let panelEl = $state<HTMLDivElement>();
  let searchEl = $state<HTMLInputElement>();
  let listEl = $state<HTMLDivElement>();

  onMount(() => prettySelect.install());

  // Android hardware/gesture back closes the dropdown before the parent modal.
  $effect(() => {
    if (!menu) return;
    return registerBackHandler(() => {
      prettySelect.close(true);
      return true;
    }, 40);
  });

  // Focus the panel (not the search field) so opening by touch doesn't raise the
  // soft keyboard, while keyboard users can immediately use arrows/Enter.
  $effect(() => {
    const id = menu?.id;
    if (!id) return;
    void tick().then(() => {
      panelEl?.focus({ preventScroll: true });
      scrollHighlighted();
    });
  });

  $effect(() => {
    if (!menu) return;
    void menu.highlighted;
    void menu.search;
    void tick().then(scrollHighlighted);
  });

  function scrollHighlighted() {
    if (!menu || !listEl) return;
    const el = listEl.querySelector<HTMLElement>(`[data-option-index="${menu.highlighted}"]`);
    el?.scrollIntoView({ block: "nearest" });
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (!menu) return;
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      prettySelect.close(true);
      return;
    }
    if (e.key === "Tab") {
      // Commit nothing; let focus return to the trigger and the browser move on.
      prettySelect.close(true);
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      prettySelect.moveHighlight(1);
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      prettySelect.moveHighlight(-1);
      return;
    }
    const inSearch = document.activeElement === searchEl;
    if (e.key === "Home" && !inSearch) {
      e.preventDefault();
      const first = filtered.findIndex((o) => !o.disabled);
      if (first >= 0) prettySelect.setHighlight(first);
      return;
    }
    if (e.key === "End" && !inSearch) {
      e.preventDefault();
      const last = filtered.length - 1;
      if (last >= 0) {
        for (let i = last; i >= 0; i--) {
          if (!filtered[i].disabled) {
            prettySelect.setHighlight(i);
            break;
          }
        }
      }
      return;
    }
    if (e.key === "Enter" || (e.key === " " && !inSearch)) {
      e.preventDefault();
      prettySelect.selectHighlighted();
      return;
    }
    // Type-to-search while the panel (not search input) has focus.
    if (
      e.key.length === 1 &&
      !e.ctrlKey &&
      !e.metaKey &&
      !e.altKey &&
      !inSearch
    ) {
      e.preventDefault();
      const next = `${menu.search}${e.key}`;
      prettySelect.setSearch(next);
      void tick().then(() => {
        searchEl?.focus({ preventScroll: true });
        if (searchEl) searchEl.setSelectionRange(next.length, next.length);
      });
    }
  }

  function clearSearch() {
    prettySelect.setSearch("");
    void tick().then(() => searchEl?.focus({ preventScroll: true }));
  }
</script>

<svelte:window onkeydown={onWindowKeydown} />

{#if menu}
  <div class="pretty-select-layer" role="presentation">
    <button
      type="button"
      class="absolute inset-0 h-full w-full cursor-default {menu.mode === 'sheet' ? 'bg-ink/15' : 'bg-transparent'}"
      tabindex="-1"
      aria-label="Close options"
      onclick={() => prettySelect.close(true)}
    ></button>
    <div
      bind:this={panelEl}
      class="pretty-select-panel {menu.mode === 'above' ? 'from-above' : menu.mode === 'sheet' ? 'from-sheet' : 'from-below'}"
      style={panelStyle}
      role="dialog"
      aria-modal="true"
      aria-label={menu.label}
      tabindex="-1"
    >
      {#if searchable}
        <div class="flex shrink-0 items-center gap-2 border-b border-line bg-surface px-3">
          <Search size={14} class="shrink-0 text-muted" aria-hidden="true" />
          <input
            bind:this={searchEl}
            class="min-h-10 min-w-0 flex-1 bg-transparent text-[13px] text-ink outline-none placeholder:text-muted/70"
            value={menu.search}
            oninput={(e) => prettySelect.setSearch((e.currentTarget as HTMLInputElement).value)}
            placeholder="Search options…"
            aria-label="Search options"
            autocomplete="off"
            spellcheck="false"
          />
          {#if menu.search}
            <button
              type="button"
              class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted transition hover:bg-surface2 hover:text-ink"
              aria-label="Clear search"
              onclick={clearSearch}
            >
              <X size={13} />
            </button>
          {/if}
        </div>
      {/if}

      <div bind:this={listEl} class="pretty-select-list min-h-0 flex-1 overflow-y-auto overscroll-contain p-1.5" role="listbox" aria-label={menu.label}>
        {#if rows.length === 0}
          <div class="px-3 py-6 text-center text-[12px] text-muted">No options match “{menu.search}”</div>
        {:else}
          {#each rows as row (row.key)}
            {#if row.kind === "group"}
              <div class="px-2.5 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">{row.group}</div>
            {:else if row.option}
              {@const opt = row.option}
              {@const idx = row.index ?? 0}
              {@const selected = opt.value === menu.selectedValue}
              {@const active = idx === menu.highlighted}
              <button
                type="button"
                role="option"
                aria-selected={selected}
                data-option-index={idx}
                disabled={opt.disabled}
                class="pretty-select-option flex w-full items-center gap-2.5 rounded-[9px] px-2.5 py-2 text-left text-[12.5px] transition
                  {opt.disabled ? 'cursor-not-allowed opacity-40' : active ? 'bg-accentsoft text-ink' : selected ? 'bg-surface2/70 text-ink' : 'text-ink2 hover:bg-surface2/60 hover:text-ink'}"
                onclick={() => prettySelect.commit(opt.value)}
                onmouseenter={() => prettySelect.setHighlight(idx)}
              >
                {#if opt.icon || opt.color}
                  <MoneyCategoryIcon icon={opt.icon} color={opt.color || "#64748b"} size={14} tile={26} rounded="rounded-[8px]" />
                {/if}
                <span class="min-w-0 flex-1 truncate {selected ? 'font-semibold' : 'font-medium'}" title={opt.label}>{opt.label}</span>
                {#if selected}
                  <span class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-accent text-white">
                    <Check size={12} strokeWidth={2.6} />
                  </span>
                {/if}
              </button>
            {/if}
          {/each}
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .pretty-select-layer {
    position: fixed;
    inset: 0;
    z-index: 90;
    pointer-events: none;
  }
  .pretty-select-layer > * {
    pointer-events: auto;
  }
  .pretty-select-panel {
    position: fixed;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border: 1px solid var(--line-strong);
    border-radius: 14px;
    background: var(--surface);
    box-shadow: var(--shadow-pop);
    outline: none;
    transform-origin: top left;
  }
  .pretty-select-panel.from-above {
    transform: translateY(-100%);
    transform-origin: bottom left;
    animation: pretty-above 150ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  .pretty-select-panel.from-below {
    animation: pretty-below 150ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  .pretty-select-panel.from-sheet {
    border-radius: 16px;
    animation: pretty-sheet 180ms cubic-bezier(0.22, 0.9, 0.3, 1) both;
  }
  .pretty-select-option {
    -webkit-tap-highlight-color: transparent;
  }
  .pretty-select-list {
    scrollbar-width: thin;
  }
  @keyframes pretty-above {
    from {
      opacity: 0;
      transform: translateY(calc(-100% + 5px));
    }
    to {
      opacity: 1;
      transform: translateY(-100%);
    }
  }
  @keyframes pretty-below {
    from {
      opacity: 0;
      transform: translateY(-5px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @keyframes pretty-sheet {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pretty-select-panel.from-above,
    .pretty-select-panel.from-below,
    .pretty-select-panel.from-sheet {
      animation: none;
    }
  }
</style>
