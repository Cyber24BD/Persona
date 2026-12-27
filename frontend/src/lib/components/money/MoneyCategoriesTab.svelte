<script lang="ts">
  import ConfirmDialog from "../ConfirmDialog.svelte";
  import MoneyCategoryIcon from "./MoneyCategoryIcon.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Category } from "../../../../bindings/persona/internal/modules/money/models";
  import { categoryToInput } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";
  import { CornerDownRight, Info, Pencil, Plus, Trash2 } from "lucide-svelte";

  let {
    refreshKey = 0,
    categories = [],
    onNew,
    onEdit,
    onRefresh,
  }: {
    refreshKey?: number;
    categories: Category[];
    onNew: (kind: string, parentId: number) => void;
    onEdit: (c: Category) => void;
    onRefresh: () => void;
  } = $props();

  let showArchived = $state(false);
  let kindFilter = $state("all");
  let deleting = $state<Category | null>(null);
  let deleteBusy = $state(false);
  let toggleBusy = $state<number | null>(null);

  const visible = $derived((categories ?? []).filter((c) => (showArchived || !c.archived) && (kindFilter === "all" || c.kind === kindFilter || c.kind === "both")));
  const expenseCount = $derived((categories ?? []).filter((c) => !c.archived && (c.kind === "expense" || c.kind === "both")).length);
  const incomeCount = $derived((categories ?? []).filter((c) => !c.archived && (c.kind === "income" || c.kind === "both")).length);
  const subCount = $derived((categories ?? []).filter((c) => !c.archived && c.parentId > 0).length);

  async function remove() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      await MoneyService.DeleteCategory(deleting.id);
      toasts.success("Category deleted");
      deleting = null;
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  async function toggleArchived(c: Category) {
    if (toggleBusy != null) return;
    toggleBusy = c.id;
    try {
      await MoneyService.UpdateCategory({ ...categoryToInput(c), archived: !c.archived });
      toasts.success(c.archived ? "Category restored" : "Category archived");
      onRefresh();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      toggleBusy = null;
    }
  }
</script>

<div class="space-y-4">
  <div class="card flex flex-wrap items-center justify-between gap-3 p-4">
    <div class="flex flex-wrap items-center gap-2 text-[11px] text-muted">
      <span class="chip chip-bad">{expenseCount} expense</span>
      <span class="chip chip-ok">{incomeCount} income</span>
      <span class="chip chip-neutral">{subCount} subcategories</span>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <label class="flex items-center gap-2 text-[12px] text-ink2"><input type="checkbox" bind:checked={showArchived} /> Archived</label>
      <select class="input !w-auto !py-1.5 !text-[12px]" bind:value={kindFilter}>
        <option value="all">All kinds</option>
        <option value="expense">Expense</option>
        <option value="income">Income</option>
        <option value="both">Both</option>
      </select>
      <button class="btn-secondary btn-sm" onclick={() => onNew("expense", 0)}><Plus size={13} /> Expense</button>
      <button class="btn-accent btn-sm" onclick={() => onNew("income", 0)}><Plus size={13} /> Income</button>
    </div>
  </div>

  {#if visible.length === 0}
    <div class="card px-5 py-10 text-center">
      <p class="text-[13px] font-medium text-ink">No categories</p>
      <p class="mt-1 text-[12px] text-muted">Add categories and nest subcategories whenever you need them.</p>
    </div>
  {:else}
    <div class="card overflow-hidden">
      <div class="hidden border-b border-line bg-surface2/40 px-4 py-2 text-[10.5px] font-semibold uppercase tracking-[0.1em] text-muted sm:grid sm:grid-cols-[minmax(0,1fr)_84px_92px_100px_124px]">
        <span>Category</span><span>Kind</span><span>Children</span><span>Status</span><span class="text-right">Actions</span>
      </div>
      <div class="divide-y divide-line">
        {#each visible as c (c.id)}
          <div class="flex flex-wrap items-center gap-x-2 gap-y-2 px-4 py-2.5 transition hover:bg-surface2/30 sm:grid sm:grid-cols-[minmax(0,1fr)_84px_92px_100px_124px] sm:gap-0 {c.archived ? 'opacity-55' : ''}">
            <div class="flex min-w-[170px] flex-1 items-center gap-2.5 sm:min-w-0" style="padding-left:{Math.min(c.depth, 6) * 14}px">
              {#if c.depth > 0}<CornerDownRight size={12} class="shrink-0 text-muted" />{/if}
              <MoneyCategoryIcon icon={c.icon} color={c.color} size={16} tile={30} rounded="rounded-[9px]" />
              <div class="min-w-0">
                <div class="truncate text-[12.5px] font-medium text-ink" title={c.name}>{c.name}</div>
                {#if c.path && c.path !== c.name}<div class="truncate text-[10px] text-muted" title={c.path}>{c.path}</div>{/if}
              </div>
            </div>
            <div class="shrink-0"><span class="chip {c.kind === 'income' ? 'chip-ok' : c.kind === 'expense' ? 'chip-bad' : 'chip-info'}">{c.kind}</span></div>
            <div class="hidden text-[11px] text-muted sm:block">{c.childCount} child{c.childCount === 1 ? "" : "ren"}</div>
            <div class="hidden sm:block">{#if c.archived}<span class="chip chip-neutral">Archived</span>{:else}<span class="chip chip-ok">Active</span>{/if}</div>
            <div class="ml-auto flex shrink-0 items-center gap-1 sm:ml-0 sm:justify-end">
              <button class="icon-btn !h-7 !w-7" title="Add subcategory" aria-label="Add subcategory to {c.name}" onclick={() => onNew(c.kind === "income" ? "income" : "expense", c.id)}><Plus size={12} /></button>
              <button class="icon-btn !h-7 !w-7" title="Edit" aria-label="Edit category" onclick={() => onEdit(c)}><Pencil size={12} /></button>
              <button class="icon-btn !h-7 !w-7" title={c.archived ? "Restore" : "Archive"} aria-label={c.archived ? "Restore category" : "Archive category"} onclick={() => toggleArchived(c)} disabled={toggleBusy === c.id}><Info size={12} /></button>
              <button class="icon-btn !h-7 !w-7 hover:!border-bad/40 hover:!text-bad" title="Delete" aria-label="Delete category" onclick={() => (deleting = c)}><Trash2 size={12} /></button>
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

{#if deleting}
  <ConfirmDialog
    title="Delete category?"
    message={`${deleting.name}${deleting.childCount ? ` and its ${deleting.childCount} direct subcategor${deleting.childCount === 1 ? "y" : "ies"}` : ""}. Transactions and budgets stay but become uncategorized. This cannot be undone.`}
    confirmLabel="Delete category"
    busy={deleteBusy}
    onconfirm={remove}
    onclose={() => (deleting = null)}
  />
{/if}
