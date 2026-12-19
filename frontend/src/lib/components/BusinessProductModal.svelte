<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Product, ProductInput } from "../../../bindings/persona/internal/modules/business/models";
  import { emptyProductInput, productToInput } from "../business";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    product = null,
    onclose,
    onsaved,
  }: {
    product?: Product | null;
    onclose: () => void;
    onsaved?: (p: Product) => void;
  } = $props();

  const initial = untrack(() => product);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? productToInput(initial) : emptyProductInput()));

  let name = $state(base.name);
  let description = $state(base.description);
  let price = $state(base.price);
  let unit = $state(base.unit || "unit");
  let active = $state(base.active);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Product name is required.";
      return;
    }
    if (Number(price) < 0 || Number.isNaN(Number(price))) {
      error = "Price must be zero or more.";
      return;
    }
    busy = true;
    error = "";
    const payload: ProductInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      description: description.trim(),
      price: Math.round((Number(price) || 0) * 100) / 100,
      unit: unit.trim() || "unit",
      active,
    };
    try {
      const saved = isEdit ? await BusinessService.UpdateProduct(payload) : await BusinessService.CreateProduct(payload);
      toasts.success(isEdit ? "Product saved" : "Product created");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit product" : "New product"}
  subtitle={isEdit ? "" : "Products and services can be added to invoice lines."}
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="product-name">Name</label>
      <input id="product-name" class="input" bind:value={name} placeholder="For example: Consulting" use:focusOnMount />
    </div>
    <div>
      <label class="label" for="product-description">Description</label>
      <textarea
        id="product-description"
        class="input min-h-[72px] resize-y !py-2"
        bind:value={description}
        placeholder="What is included?"
      ></textarea>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="product-price">Price</label>
        <input id="product-price" type="number" min="0" step="0.01" class="input" aria-label="Price" bind:value={price} />
      </div>
      <div>
        <label class="label" for="product-unit">Unit</label>
        <input id="product-unit" class="input" bind:value={unit} placeholder="hour, item, project…" />
      </div>
    </div>
    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" class="accent-[var(--accent)]" aria-label="Active" bind:checked={active} />
      Active (shown in lists and invoice line pickers)
    </label>
    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>
        {busy ? "Saving…" : isEdit ? "Save product" : "Create product"}
      </button>
    </div>
  {/snippet}
</Modal>
