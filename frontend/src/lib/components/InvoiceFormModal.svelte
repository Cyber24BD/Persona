<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Client, Invoice, InvoiceItemInput, Product } from "../../../bindings/persona/internal/modules/business/models";
  import { invoiceToInput } from "../business";
  import { todayISO, addDays } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Plus, Trash2, X } from "lucide-svelte";

  let {
    invoice = null,
    clients,
    products,
    onclose,
    onsaved,
  }: {
    invoice?: Invoice | null;
    clients: Client[];
    products: Product[];
    onclose: () => void;
    onsaved?: (inv: Invoice) => void;
  } = $props();

  const initial = untrack(() => invoice);
  const isEdit = initial != null;
  const base = untrack(() => {
    if (initial) return invoiceToInput(initial);
    const issue = todayISO();
    return {
      id: 0,
      clientId: 0,
      issueDate: issue,
      dueDate: addDays(issue, 14),
      status: "draft",
      taxPct: 0,
      discount: 0,
      notesMd: "",
      recurrence: "",
      recurrenceNext: "",
      recurrenceEnd: "",
      recurrenceParentId: 0,
      items: [] as InvoiceItemInput[],
    };
  });

  let clientId = $state(base.clientId);
  let issueDate = $state(base.issueDate);
  let dueDate = $state(base.dueDate);
  let status = $state(base.status);
  let taxPct = $state(base.taxPct);
  let discount = $state(base.discount);
  let notesMd = $state(base.notesMd);
  let recurrence = $state(base.recurrence ?? "");
  let recurrenceNext = $state(base.recurrenceNext ?? "");
  let recurrenceEnd = $state(base.recurrenceEnd ?? "");
  let items = $state<InvoiceItemInput[]>(
    base.items && base.items.length ? [...base.items] : [{ description: "", quantity: 1, unitPrice: 0, productId: 0 }],
  );
  let productPick = $state(0);
  let busy = $state(false);
  let error = $state("");

  const subtotal = $derived.by(() => {
    const s = items.reduce((acc, it) => acc + (Number(it.quantity) || 0) * (Number(it.unitPrice) || 0), 0);
    return Math.round(s * 100) / 100;
  });
  const total = $derived.by(() => {
    const sub = subtotal;
    const disc = Math.min(sub, Math.max(0, Number(discount) || 0));
    const taxable = sub - disc;
    const tax = Math.max(0, Math.min(100, Number(taxPct) || 0));
    return Math.round((taxable + (taxable * tax) / 100) * 100) / 100;
  });

  function addLine() {
    items.push({ description: "", quantity: 1, unitPrice: 0, productId: 0 });
  }

  function removeLine(i: number) {
    items.splice(i, 1);
  }

  function addFromProduct() {
    const pid = Number(productPick);
    if (!pid) return;
    const p = products.find((x) => x.id === pid);
    if (!p) return;
    items.push({ description: p.name, quantity: 1, unitPrice: p.price, productId: p.id });
    productPick = 0;
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (items.length === 0) {
      error = "Add at least one invoice line.";
      return;
    }
    if (items.some((it) => !it.description.trim())) {
      error = "Every line needs a description.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        clientId: Number(clientId) || 0,
        issueDate,
        dueDate,
        status,
        taxPct: Math.max(0, Math.min(100, Number(taxPct) || 0)),
        discount: Math.max(0, Number(discount) || 0),
        notesMd: notesMd.trim(),
        recurrence,
        recurrenceNext: recurrence ? recurrenceNext : "",
        recurrenceEnd: recurrence ? recurrenceEnd : "",
        recurrenceParentId: initial?.recurrenceParentId ?? 0,
        items: items.map((it) => ({
          description: it.description.trim(),
          quantity: Number(it.quantity) || 1,
          unitPrice: Math.max(0, Number(it.unitPrice) || 0),
          productId: Number(it.productId) || 0,
        })),
      };
      const saved = isEdit ? await BusinessService.UpdateInvoice(payload) : await BusinessService.CreateInvoice(payload);
      toasts.success(isEdit ? "Invoice saved" : `Invoice ${saved.number} created`);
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
  title={isEdit ? `Edit invoice ${initial?.number ?? ""}` : "New invoice"}
  subtitle={isEdit ? "" : "The invoice number is created automatically as INV-YYYY-NNNN."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="inv-client">Client</label>
        <select id="inv-client" class="input" bind:value={clientId}>
          <option value={0}>No client</option>
          {#each clients as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="inv-status">Status</label>
        <select id="inv-status" class="input" bind:value={status}>
          <option value="draft">Draft</option>
          <option value="sent">Sent</option>
          <option value="void">Void</option>
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="inv-issue">Issue date</label>
        <input id="inv-issue" type="date" class="input" aria-label="Issue date" bind:value={issueDate} use:focusOnMount />
      </div>
      <div>
        <label class="label" for="inv-due">Due date</label>
        <input id="inv-due" type="date" class="input" aria-label="Due date" bind:value={dueDate} />
      </div>
    </div>

    <div class="rounded-lg border border-line bg-surface2/40 p-3">
      <div class="grid gap-3 sm:grid-cols-3">
        <div>
          <label class="label" for="inv-recurrence">Repeats</label>
          <select id="inv-recurrence" class="input" bind:value={recurrence}>
            <option value="">One-time</option>
            <option value="weekly">Weekly</option>
            <option value="monthly">Monthly</option>
            <option value="quarterly">Quarterly</option>
            <option value="yearly">Yearly</option>
          </select>
        </div>
        {#if recurrence}
          <div>
            <label class="label" for="inv-rec-next">Next issue date</label>
            <input id="inv-rec-next" type="date" class="input" bind:value={recurrenceNext} />
          </div>
          <div>
            <label class="label" for="inv-rec-end">End date (optional)</label>
            <input id="inv-rec-end" type="date" class="input" bind:value={recurrenceEnd} />
          </div>
        {/if}
      </div>
      {#if recurrence}
        <p class="mt-2 text-[11px] leading-relaxed text-muted">
          Leave next issue date empty to calculate it from the issue date. Due copies are created as draft invoices with the same lines and due-date offset whenever invoices load.
        </p>
      {/if}
    </div>

    <div class="rounded-lg border border-line bg-surface2/40 p-3">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span class="label !mb-0">Lines</span>
        <div class="flex items-center gap-2">
          <select
            class="input !h-8 !w-auto !py-0 !text-[12px]"
            bind:value={productPick}
            aria-label="Add from product"
            onchange={addFromProduct}
          >
            <option value={0}>Add from product…</option>
            {#each products as p (p.id)}
              <option value={p.id}>{p.name} · {p.price.toFixed(2)}/{p.unit}</option>
            {/each}
          </select>
          <button type="button" class="btn-secondary btn-sm" onclick={addLine}>
            <Plus size={13} /> Line
          </button>
        </div>
      </div>
      <div class="space-y-2">
        {#each items as it, i (i)}
          <div class="grid grid-cols-12 items-start gap-2">
            <input
              class="input col-span-6 !h-9 !py-0 !text-[12.5px]"
              placeholder="Description"
              aria-label={`Line ${i + 1} description`}
              bind:value={it.description}
            />
            <input
              class="input col-span-2 !h-9 !py-0 !text-[12.5px]"
              type="number"
              min="0.01"
              step="0.01"
              aria-label={`Line ${i + 1} quantity`}
              bind:value={it.quantity}
            />
            <input
              class="input col-span-2 !h-9 !py-0 !text-[12.5px]"
              type="number"
              min="0"
              step="0.01"
              aria-label={`Line ${i + 1} unit price`}
              bind:value={it.unitPrice}
            />
            <div class="col-span-2 flex items-center justify-end gap-1">
              <span class="num text-[12px] text-ink2">{(((Number(it.quantity) || 0) * (Number(it.unitPrice) || 0)) || 0).toFixed(2)}</span>
              <button
                type="button"
                class="icon-btn !h-8 !w-8 shrink-0 !border-0 !bg-transparent !px-0"
                aria-label={`Remove line ${i + 1}`}
                disabled={items.length <= 1}
                onclick={() => removeLine(i)}
              >
                <X size={13} />
              </button>
            </div>
          </div>
        {/each}
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="inv-discount">Discount (amount)</label>
        <input id="inv-discount" type="number" min="0" step="0.01" class="input" aria-label="Discount amount" bind:value={discount} />
      </div>
      <div>
        <label class="label" for="inv-tax">Tax %</label>
        <input id="inv-tax" type="number" min="0" max="100" step="0.1" class="input" aria-label="Tax percent" bind:value={taxPct} />
      </div>
      <div class="flex flex-col justify-end rounded-lg border border-line bg-surface2/40 px-3 py-2">
        <div class="flex items-center justify-between text-[11.5px] text-muted">
          <span>Subtotal</span>
          <span class="num text-ink2">{subtotal.toFixed(2)}</span>
        </div>
        <div class="mt-1 flex items-center justify-between text-[13px] font-semibold text-ink">
          <span>Total</span>
          <span class="num">{total.toFixed(2)}</span>
        </div>
      </div>
    </div>

    <div>
      <label class="label" for="inv-notes">Notes</label>
      <textarea
        id="inv-notes"
        class="input min-h-[72px] resize-y !py-2"
        bind:value={notesMd}
        placeholder="Payment details, terms or a thank-you note."
      ></textarea>
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>
        {busy ? "Saving…" : isEdit ? "Save invoice" : "Create invoice"}
      </button>
    </div>
  {/snippet}
</Modal>
