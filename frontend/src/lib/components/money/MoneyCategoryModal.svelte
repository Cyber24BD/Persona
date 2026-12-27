<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Category, CategoryInput } from "../../../../bindings/persona/internal/modules/money/models";
  import { categoryLabel, categoryToInput, defaultCategoryInput, palette } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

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

<Modal title={category ? "Edit category" : "Add category"} onclose={onclose}>
  <div class="space-y-4">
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
          {#each parentOptions as c (c.id)}<option value={c.id}>{categoryLabel(c)}</option>{/each}
        </select>
      </label>
    </div>
    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap gap-2">
        {#each palette as c}
          <button type="button" class="h-7 w-7 rounded-full border-2 transition {form.color === c ? 'scale-110 border-ink' : 'border-transparent hover:scale-105'}" style="background:{c}" aria-label="Color {c}" onclick={() => (form.color = c)}></button>
        {/each}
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
