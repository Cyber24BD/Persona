<script lang="ts">
  import Modal from "./Modal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { MoneyCategory } from "../../../bindings/persona/internal/modules/business/models";
  import { moneyColors } from "../business";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Plus, Trash2 } from "lucide-svelte";

  let {
    categories,
    onclose,
    onchanged,
  }: {
    categories: MoneyCategory[];
    onclose: () => void;
    onchanged: () => void | Promise<void>;
  } = $props();

  let names = $state<Record<number, string>>({});
  let colors = $state<Record<number, string>>({});
  let newName = $state("");
  let newColor = $state(moneyColors[0]);
  let busy = $state(false);
  let error = $state("");

  $effect(() => {
    for (const c of categories) {
      if (names[c.id] === undefined) names[c.id] = c.name;
      if (colors[c.id] === undefined) colors[c.id] = c.color;
    }
  });

  async function run(fn: () => Promise<unknown>, success?: string) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await fn();
      if (success) toasts.success(success);
      await onchanged();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }

  async function addCategory(e?: Event) {
    e?.preventDefault();
    if (!newName.trim()) return;
    await run(async () => {
      await BusinessService.CreateMoneyCategory({ id: 0, name: newName.trim(), color: newColor });
      newName = "";
      newColor = moneyColors[(moneyColors.indexOf(newColor) + 1) % moneyColors.length];
    }, "Category added");
  }

  async function saveRow(c: MoneyCategory) {
    const name = (names[c.id] ?? "").trim();
    const color = colors[c.id] || c.color;
    if ((!name || name === c.name) && color === c.color) {
      names[c.id] = c.name;
      return;
    }
    if (!name) {
      names[c.id] = c.name;
      return;
    }
    await run(() => BusinessService.UpdateMoneyCategory({ id: c.id, name, color }), "Category saved");
  }

  async function remove(c: MoneyCategory) {
    await run(() => BusinessService.DeleteMoneyCategory(c.id), "Category deleted");
  }
</script>

<Modal
  title="Money categories"
  subtitle="Categories help group income and expenses. Deleting one keeps its entries."
  onclose={busy ? () => {} : onclose}
  wide
>
  <div class="space-y-2">
    {#each categories as c (c.id)}
      <div class="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface2/40 px-2.5 py-2">
        <input
          type="color"
          class="h-9 w-10 cursor-pointer rounded border border-line bg-transparent p-0"
          value={colors[c.id] ?? c.color}
          aria-label={`Color for ${c.name}`}
          oninput={(e) => (colors[c.id] = (e.currentTarget as HTMLInputElement).value)}
          onchange={() => saveRow(c)}
        />
        <input
          class="input !h-8 min-w-[140px] flex-1 !py-0 !text-[12.5px]"
          bind:value={names[c.id]}
          aria-label={`Category name ${c.name}`}
          onblur={() => saveRow(c)}
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              saveRow(c);
            }
          }}
        />
        <button
          class="btn-danger"
          aria-label={`Delete category ${c.name}`}
          disabled={busy}
          onclick={() => remove(c)}
        >
          <Trash2 size={13} />
        </button>
      </div>
    {:else}
      <p class="text-[12.5px] text-muted">No categories yet. Add one below.</p>
    {/each}
  </div>

  <form class="mt-4 flex flex-wrap items-center gap-2" onsubmit={addCategory}>
    <input
      type="color"
      class="h-9 w-10 cursor-pointer rounded border border-line bg-transparent p-0"
      bind:value={newColor}
      aria-label="New category color"
    />
    <input class="input !h-9 min-w-[140px] flex-1 !text-[13px]" bind:value={newName} placeholder="New category name" aria-label="New category name" />
    <button type="submit" class="btn-accent" disabled={busy || !newName.trim()}>
      <Plus size={14} /> Add
    </button>
  </form>
  {#if error}
    <p class="mt-3 rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
  {/if}
  {#snippet footer()}
    <div></div>
    <button class="btn-secondary" onclick={onclose} disabled={busy}>Close</button>
  {/snippet}
</Modal>
