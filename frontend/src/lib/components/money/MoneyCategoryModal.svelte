<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "../Modal.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Category, CategoryInput } from "../../../../bindings/persona/internal/modules/money/models";
  import { categoryLabel, categoryToInput, defaultCategoryInput, palette } from "../../money";
  import { categoryIconOptions, isEmojiCategoryIcon, isLibraryCategoryIcon, suggestCategoryIcon } from "../../moneyIcons";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { Search, Sparkles } from "lucide-svelte";

  let {
    category = null,
    categories = [],
    defaultKind = "expense",
    defaultParentId = 0,
    onclose,
    onsaved,
  }: {
    category?: Category | null;
    categories: Category[];
    defaultKind?: string;
    defaultParentId?: number;
    onclose: () => void;
    onsaved: (c: Category) => void | Promise<void>;
  } = $props();

  function initial(): CategoryInput {
    if (category) return categoryToInput(category);
    const base = defaultCategoryInput(defaultKind === "both" ? "expense" : defaultKind, defaultParentId);
    const parent = categories.find((c) => c.id === defaultParentId);
    if (parent) base.kind = parent.kind === "both" ? base.kind : parent.kind;
    return base;
  }
  let form = $state<CategoryInput>(initial());
  let busy = $state(false);
  let error = $state("");
  let iconQuery = $state("");
  let customEmoji = $state(untrack(() => untrackInitialEmoji(category?.icon || "")));

  function untrackInitialEmoji(icon: string): string {
    return isEmojiCategoryIcon(icon) ? icon : "";
  }

  const filteredIcons = $derived.by(() => {
    const q = iconQuery.trim().toLowerCase();
    if (!q) return categoryIconOptions;
    return categoryIconOptions.filter((o) => `${o.label} ${o.key} ${o.group}`.toLowerCase().includes(q));
  });

  function pickIcon(key: string) {
    form.icon = key;
    customEmoji = "";
  }

  function applyEmoji(value: string) {
    customEmoji = value;
    const v = value.trim();
    if (v) form.icon = v;
    else if (isEmojiCategoryIcon(form.icon)) form.icon = "";
  }

  function autoSuggestIcon() {
    pickIcon(suggestCategoryIcon(form.name));
  }

  const blocked = $derived.by(() => {
    const set = new Set<number>();
    if (!category) return set;
    set.add(category.id);
    let changed = true;
    while (changed) {
      changed = false;
      for (const c of categories) {
        if (c.parentId && set.has(c.parentId) && !set.has(c.id)) {
          set.add(c.id);
          changed = true;
        }
      }
    }
    return set;
  });

  const parentOptions = $derived(categories.filter((c) => !blocked.has(c.id) && !c.archived));

  async function save() {
    if (busy) return;
    error = "";
    if (!form.name.trim()) {
      error = "Category name is required.";
      return;
    }
    busy = true;
    try {
      const payload: CategoryInput = { ...form, name: form.name.trim(), parentId: Number(form.parentId) || 0, sortOrder: Number(form.sortOrder) || 0 };
      const saved = category ? await MoneyService.UpdateCategory(payload) : await MoneyService.CreateCategory(payload);
      toasts.success(category ? "Category updated" : "Category added");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={category ? "Edit category" : "Add category"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="flex items-center gap-3 rounded-xl border border-line bg-surface2/30 p-3">
      <MoneyCategoryIcon icon={form.icon} color={form.color} size={22} tile={46} rounded="rounded-[13px]" />
      <div class="min-w-0 flex-1">
        <div class="eyebrow">Preview</div>
        <div class="truncate text-[13px] font-semibold text-ink">{form.name.trim() || "Category name"}</div>
        <div class="truncate text-[11px] text-muted">{form.kind} · {form.parentId ? "subcategory" : "top level"}{form.icon ? ` · ${isLibraryCategoryIcon(form.icon) ? form.icon : "custom icon"}` : " · default tag"}</div>
      </div>
    </div>
    <label class="block">
      <span class="label">Name</span>
      <input class="input" bind:value={form.name} placeholder="e.g. Dining Out" maxlength="200" />
    </label>
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block">
        <span class="label">Kind</span>
        <select class="input" bind:value={form.kind}>
          <option value="expense">Expense</option>
          <option value="income">Income</option>
          <option value="both">Both</option>
        </select>
      </label>
      <label class="block">
        <span class="label">Parent category</span>
        <select class="input" bind:value={form.parentId}>
          <option value={0}>None (top level)</option>
          {#each parentOptions as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{categoryLabel(c)}</option>{/each}
        </select>
      </label>
    </div>
    <div>
      <div class="mb-1.5 flex flex-wrap items-center justify-between gap-2">
        <span class="label !mb-0">Icon</span>
        <div class="flex items-center gap-1.5">
          <button type="button" class="btn-ghost btn-sm" onclick={autoSuggestIcon} title="Suggest an icon from the name"><Sparkles size={12} /> Auto</button>
          <button type="button" class="btn-ghost btn-sm" onclick={() => pickIcon("")} title="Use the default tag icon">Default</button>
        </div>
      </div>
      <div class="relative">
        <Search size={13} class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
        <input class="input !py-2 !pl-8 !text-[12px]" bind:value={iconQuery} placeholder="Search icons… (food, home, travel, health…)" aria-label="Search icons" />
      </div>
      <div class="mt-2 max-h-[214px] overflow-y-auto overscroll-contain rounded-xl border border-line bg-surface p-2">
        {#if filteredIcons.length === 0}
          <p class="px-2 py-5 text-center text-[12px] text-muted">No icons match “{iconQuery}”. Try another word or use a custom emoji below.</p>
        {:else}
          <div class="grid grid-cols-7 gap-1.5 min-[420px]:grid-cols-9 sm:grid-cols-11">
            {#each filteredIcons as opt (opt.key)}
              {@const Icon = opt.icon}
              {@const selected = form.icon === opt.key}
              <button
                type="button"
                class="flex aspect-square items-center justify-center rounded-[9px] border transition active:scale-95 {selected ? 'border-accent bg-accentsoft text-accent shadow-sm' : 'border-transparent bg-surface2/50 text-ink2 hover:border-linestrong hover:bg-surface2 hover:text-ink'}"
                title={opt.label}
                aria-label={`Icon: ${opt.label}`}
                aria-pressed={selected}
                onclick={() => pickIcon(opt.key)}
              >
                <Icon size={17} strokeWidth={selected ? 2.2 : 1.9} />
              </button>
            {/each}
          </div>
        {/if}
      </div>
      <div class="mt-2 grid gap-2 sm:grid-cols-[1fr_auto]">
        <label class="block">
          <span class="label">Custom emoji / symbol <span class="normal-case tracking-normal text-muted">(optional)</span></span>
          <input class="input !py-2 !text-[13px]" value={customEmoji} oninput={(e) => applyEmoji((e.currentTarget as HTMLInputElement).value)} placeholder="e.g. 🍜 🚗 🏡 ✈️" maxlength="8" aria-label="Custom emoji icon" />
        </label>
        <div class="flex items-end">
          <MoneyCategoryIcon icon={form.icon} color={form.color} size={18} tile={38} rounded="rounded-[11px]" />
        </div>
      </div>
    </div>
    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap gap-2">
        {#each palette as c}
          <button type="button" class="h-7 w-7 rounded-full border-2 transition {form.color === c ? 'scale-110 border-ink' : 'border-transparent hover:scale-105'}" style="background:{c}" aria-label="Color {c}" onclick={() => (form.color = c)}></button>
        {/each}
        <label class="inline-flex h-7 cursor-pointer items-center gap-1 rounded-full border border-line bg-surface px-2 text-[10.5px] text-muted" title="Custom color">
          <input type="color" class="h-5 w-5 cursor-pointer border-0 bg-transparent p-0" value={form.color} oninput={(e) => (form.color = (e.currentTarget as HTMLInputElement).value)} aria-label="Custom category color" />
          Custom
        </label>
      </div>
    </div>
    <label class="flex items-center gap-2 text-[12.5px] text-ink2"><input type="checkbox" bind:checked={form.archived} /> Archived</label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{form.kind} · {form.parentId ? "subcategory" : "top level"}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : category ? "Save category" : "Add category"}</button>
    </div>
  {/snippet}
</Modal>
