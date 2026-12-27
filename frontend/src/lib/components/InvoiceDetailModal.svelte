<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Invoice, Payment } from "../../../bindings/persona/internal/modules/business/models";
  import { invoiceStatusMeta, money, recurrenceLabel } from "../business";
  import { formatDay, todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Pencil, Trash2, Plus, X, Download, Repeat } from "lucide-svelte";

  let {
    invoice,
    currency = "USD",
    onclose,
    onedit,
    ondelete,
    onchanged,
  }: {
    invoice: Invoice;
    currency?: string;
    onclose: () => void;
    onedit: (inv: Invoice) => void;
    ondelete: (inv: Invoice) => void;
    onchanged: () => void | Promise<void>;
  } = $props();

  const initialAmount = untrack(() => invoice.balance);
  let payDate = $state(todayISO());
  let payAmount = $state(initialAmount);
  let payMethod = $state("");
  let payNote = $state("");
  let paying = $state(false);
  let error = $state("");
  let deletingPayment = $state<Payment | null>(null);
  let deleteBusy = $state(false);
  let exporting = $state(false);

  async function exportInvoiceHTML() {
    if (exporting) return;
    exporting = true;
    error = "";
    try {
      const res = await BusinessService.ExportInvoiceHTML(invoice.id);
      toasts.success(`Invoice saved to exports/${res.fileName} — open it in a browser and print to PDF`);
    } catch (err) {
      error = errorMessage(err);
      toasts.error(error);
    } finally {
      exporting = false;
    }
  }

  // Keep the suggested payment amount in step with the balance after reloads.
  $effect(() => {
    payAmount = invoice.balance;
  });

  const payments = $derived(invoice.payments ?? []);
  const meta = $derived(invoiceStatusMeta(invoice.status));
  const canPay = $derived(invoice.status !== "draft" && invoice.status !== "void" && invoice.balance > 0.005);

  async function recordPayment(e?: Event) {
    e?.preventDefault();
    if (paying) return;
    const amount = Number(payAmount) || 0;
    if (amount <= 0) {
      error = "Payment amount must be more than zero.";
      return;
    }
    paying = true;
    error = "";
    try {
      await BusinessService.RecordPayment({
        invoiceId: invoice.id,
        date: payDate || todayISO(),
        amount,
        method: payMethod.trim(),
        note: payNote.trim(),
      });
      toasts.success("Payment recorded");
      payMethod = "";
      payNote = "";
      await onchanged();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      paying = false;
    }
  }

  async function confirmDeletePayment() {
    if (!deletingPayment || deleteBusy) return;
    deleteBusy = true;
    error = "";
    try {
      await BusinessService.DeletePayment(deletingPayment.id);
      deletingPayment = null;
      toasts.success("Payment removed");
      await onchanged();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      deleteBusy = false;
    }
  }
</script>

<Modal title={invoice.number} subtitle={invoice.clientName || "No client"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-2">
      <span class="{meta.chip}">{meta.label}</span>
      <span class="text-[12px] text-muted">Issued {formatDay(invoice.issueDate, true)}</span>
      <span class="text-[12px] text-muted">· Due {formatDay(invoice.dueDate, true)}</span>
      {#if invoice.recurrence}
        <span class="chip-violet">
          <Repeat size={11} /> {recurrenceLabel(invoice.recurrence)}
          {#if invoice.recurrenceNext} · next {formatDay(invoice.recurrenceNext, true)}{:else} · ended{/if}
        </span>
      {/if}
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <button class="btn-secondary btn-sm" onclick={() => void exportInvoiceHTML()} disabled={exporting} title="Write a print-ready HTML invoice to the exports folder">
          <Download size={13} /> {exporting ? "Exporting…" : "Export HTML"}
        </button>
        <button class="btn-secondary btn-sm" onclick={() => onedit(invoice)}>
          <Pencil size={13} /> Edit
        </button>
        <button class="btn-danger" onclick={() => ondelete(invoice)}>
          <Trash2 size={13} /> Delete
        </button>
      </div>
    </div>

    <div class="overflow-hidden rounded-lg border border-line">
      <table class="stack-table w-full border-collapse text-[13px]">
        <thead class="bg-surface2/60">
          <tr>
            <th class="th !py-2">Description</th>
            <th class="th !py-2 text-right">Qty</th>
            <th class="th !py-2 text-right">Unit price</th>
            <th class="th !py-2 text-right">Amount</th>
          </tr>
        </thead>
        <tbody>
          {#each invoice.items as it (it.id)}
            <tr class="border-t border-line">
              <td class="td !py-2" data-label="Item">{it.description}</td>
              <td class="td num !py-2 text-right" data-label="Qty">{it.quantity}</td>
              <td class="td num !py-2 text-right" data-label="Unit price">{money(it.unitPrice, currency)}</td>
              <td class="td num !py-2 text-right" data-label="Amount">{money(it.amount, currency)}</td>
            </tr>
          {:else}
            <tr><td class="td text-[12px] text-muted" colspan="4">No lines yet.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

    <div class="flex flex-col items-end gap-1 text-[13px]">
      <div class="flex w-full max-w-[260px] justify-between text-muted">
        <span>Subtotal</span><span class="num">{money(invoice.subtotal, currency)}</span>
      </div>
      {#if invoice.discount > 0}
        <div class="flex w-full max-w-[260px] justify-between text-muted">
          <span>Discount</span><span class="num">−{money(invoice.discount, currency)}</span>
        </div>
      {/if}
      {#if invoice.taxPct > 0}
        <div class="flex w-full max-w-[260px] justify-between text-muted">
          <span>Tax ({invoice.taxPct}%)</span>
          <span class="num">{money(invoice.total - invoice.subtotal + invoice.discount, currency)}</span>
        </div>
      {/if}
      <div class="flex w-full max-w-[260px] justify-between border-t border-line pt-1 font-semibold text-ink">
        <span>Total</span><span class="num">{money(invoice.total, currency)}</span>
      </div>
      <div class="flex w-full max-w-[260px] justify-between text-ok">
        <span>Paid</span><span class="num">{money(invoice.paid, currency)}</span>
      </div>
      <div class="flex w-full max-w-[260px] justify-between font-semibold text-ink">
        <span>Balance</span><span class="num">{money(invoice.balance, currency)}</span>
      </div>
    </div>

    {#if invoice.notesMd}
      <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12.5px] whitespace-pre-wrap text-ink2">{invoice.notesMd}</div>
    {/if}

    <div>
      <div class="label">Payments</div>
      {#if payments.length === 0}
        <p class="text-[12.5px] text-muted">No payments yet.</p>
      {:else}
        <div class="space-y-1.5">
          {#each payments as p (p.id)}
            <div class="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface2/30 px-3 py-2 text-[12.5px]">
              <span class="num font-semibold text-ink">{money(p.amount, currency)}</span>
              <span class="text-muted">{formatDay(p.date, true)}</span>
              {#if p.method}<span class="chip-neutral">{p.method}</span>{/if}
              {#if p.note}<span class="text-muted">{p.note}</span>{/if}
              <button
                class="btn-danger ml-auto"
                aria-label="Remove payment"
                onclick={() => (deletingPayment = p)}
              >
                <X size={13} />
              </button>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    {#if canPay}
      <form class="rounded-lg border border-line bg-surface2/40 p-3" onsubmit={recordPayment}>
        <div class="label">Record a payment</div>
        <div class="grid gap-2 sm:grid-cols-12">
          <input
            type="date"
            class="input !h-9 !py-0 !text-[12.5px] sm:col-span-3"
            bind:value={payDate}
            aria-label="Payment date"
          />
          <input
            type="number"
            min="0.01"
            step="0.01"
            class="input !h-9 !py-0 !text-[12.5px] sm:col-span-3"
            bind:value={payAmount}
            aria-label="Payment amount"
          />
          <input
            class="input !h-9 !py-0 !text-[12.5px] sm:col-span-3"
            placeholder="Method (bank, cash…)"
            bind:value={payMethod}
            aria-label="Payment method"
          />
          <button type="submit" class="btn-accent !h-9 sm:col-span-3" disabled={paying}>
            <Plus size={14} /> {paying ? "Saving…" : "Add"}
          </button>
          <input
            class="input !h-9 !py-0 !text-[12.5px] sm:col-span-12"
            placeholder="Note (optional)"
            bind:value={payNote}
            aria-label="Payment note"
          />
        </div>
        {#if invoice.status === "draft"}
          <p class="mt-2 text-[11.5px] text-muted">Recording a payment sends a draft invoice.</p>
        {/if}
      </form>
    {:else if invoice.status === "draft"}
      <p class="text-[12px] text-muted">Send the invoice (status: Sent) before you record payments.</p>
    {/if}

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </div>
  {#snippet footer()}
    <div></div>
    <button class="btn-secondary" onclick={onclose}>Close</button>
  {/snippet}
</Modal>

{#if deletingPayment}
  <ConfirmDialog
    title="Remove payment"
    message={`Remove the payment of ${money(deletingPayment.amount, currency)} from ${deletingPayment.date}? The invoice status will update.`}
    confirmLabel="Remove payment"
    busy={deleteBusy}
    onconfirm={confirmDeletePayment}
    onclose={() => (deletingPayment = null)}
  />
{/if}
