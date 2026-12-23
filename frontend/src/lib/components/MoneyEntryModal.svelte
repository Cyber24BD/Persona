<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type {
    Client,
    MoneyCategory,
    MoneyEntry,
  } from "../../../bindings/persona/internal/modules/business/models";
  import { emptyMoneyEntryInput, moneyEntryToInput } from "../business";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { LoaderCircle, Paperclip, X, TrendingUp, TrendingDown, Eye } from "lucide-svelte";

  let {
    entry = null,
    categories,
    clients,
    projects,
    onclose,
    onsaved,
  }: {
    entry?: MoneyEntry | null;
    categories: MoneyCategory[];
    clients: Client[];
    projects: { id: number; name: string }[];
    onclose: () => void;
    onsaved?: (m: MoneyEntry) => void;
  } = $props();

  const initial = untrack(() => entry);
  const isEdit = initial != null;
  const base = untrack(() =>
    initial ? moneyEntryToInput(initial) : emptyMoneyEntryInput({ date: todayISO() }),
  );

  let kind = $state(base.kind);
  let amount = $state(base.amount);
  let date = $state(base.date || todayISO());
  let categoryId = $state(base.categoryId);
  let clientId = $state(base.clientId);
  let projectId = $state(base.projectId);
  let accountLabel = $state(base.accountLabel);
  let notesMd = $state(base.notesMd);
  let removeReceipt = $state(false);
  let newReceiptName = $state("");
  let newReceiptMime = $state("");
  let newReceiptData = $state("");
  let fileInput = $state<HTMLInputElement>();
  let busy = $state(false);
  let error = $state("");
  let previewLoading = $state(false);
  let receiptPreview = $state<{ mime: string; url: string; name: string } | null>(null);

  const existingReceiptName = $derived(removeReceipt ? "" : (initial?.receiptFileName ?? ""));

  async function previewReceipt() {
    if (!initial?.receiptId || previewLoading) return;
    previewLoading = true;
    error = "";
    try {
      const data = await BusinessService.GetMoneyEntryReceipt(initial.id);
      const mime = data.mime || initial.receiptMime || "application/octet-stream";
      receiptPreview = {
        mime,
        url: `data:${mime};base64,${data.base64}`,
        name: data.fileName || initial.receiptFileName || "receipt",
      };
    } catch (e) {
      error = errorMessage(e);
    } finally {
      previewLoading = false;
    }
  }

  function onFile(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    if (file.size > 25 * 1024 * 1024) {
      error = "Receipt must be 25 MB or smaller.";
      input.value = "";
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      newReceiptName = file.name;
      newReceiptMime = file.type || "";
      newReceiptData = String(reader.result || "");
      removeReceipt = false;
      receiptPreview = null;
      error = "";
    };
    reader.onerror = () => (error = "Could not read that file.");
    reader.readAsDataURL(file);
  }

  function clearNewReceipt() {
    newReceiptName = "";
    newReceiptMime = "";
    newReceiptData = "";
    if (fileInput) fileInput.value = "";
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    const value = Number(amount) || 0;
    if (value <= 0) {
      error = "Amount must be more than zero.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        date,
        kind,
        amount: Math.round(value * 100) / 100,
        categoryId: Number(categoryId) || 0,
        clientId: Number(clientId) || 0,
        projectId: Number(projectId) || 0,
        accountLabel: accountLabel.trim(),
        notesMd: notesMd.trim(),
        recurringRuleId: initial?.recurringRuleId ?? 0,
      };
      let saved = isEdit ? await BusinessService.UpdateMoneyEntry(payload) : await BusinessService.CreateMoneyEntry(payload);
      if (newReceiptData) {
        saved = await BusinessService.SetMoneyEntryReceipt(saved.id, newReceiptName, newReceiptMime, newReceiptData);
      } else if (isEdit && removeReceipt && initial?.receiptId) {
        saved = await BusinessService.DeleteMoneyEntryReceipt(saved.id);
      }
      toasts.success(isEdit ? "Entry saved" : "Entry added");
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
  title={isEdit ? "Edit money entry" : "New money entry"}
  subtitle={isEdit ? "" : "Record income or an expense. Attach a receipt image or PDF if you have one."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="grid gap-2 sm:grid-cols-2">
      <button
        type="button"
        class="flex items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-[13px] font-semibold transition
          {kind === 'income' ? 'border-ok/40 bg-oksoft text-ok' : 'border-line bg-surface text-muted hover:text-ink'}"
        aria-pressed={kind === "income"}
        onclick={() => (kind = "income")}
      >
        <TrendingUp size={15} /> Income
      </button>
      <button
        type="button"
        class="flex items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-[13px] font-semibold transition
          {kind === 'expense' ? 'border-warn/40 bg-warnsoft text-warn' : 'border-line bg-surface text-muted hover:text-ink'}"
        aria-pressed={kind === "expense"}
        onclick={() => (kind = "expense")}
      >
        <TrendingDown size={15} /> Expense
      </button>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="money-amount">Amount</label>
        <input id="money-amount" type="number" min="0.01" step="0.01" class="input" aria-label="Amount" bind:value={amount} use:focusOnMount />
      </div>
      <div>
        <label class="label" for="money-date">Date</label>
        <input id="money-date" type="date" class="input" aria-label="Date" bind:value={date} />
      </div>
      <div>
        <label class="label" for="money-category">Category</label>
        <select id="money-category" class="input" bind:value={categoryId}>
          <option value={0}>No category</option>
          {#each categories as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="money-client">Client</label>
        <select id="money-client" class="input" bind:value={clientId}>
          <option value={0}>No client</option>
          {#each clients as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="money-project">Project</label>
        <select id="money-project" class="input" bind:value={projectId}>
          <option value={0}>No project</option>
          {#each projects as p (p.id)}
            <option value={p.id}>{p.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="money-account">Account</label>
        <input id="money-account" class="input" bind:value={accountLabel} placeholder="Bank, cash, card…" />
      </div>
    </div>

    <div>
      <label class="label" for="money-notes">Notes</label>
      <textarea
        id="money-notes"
        class="input min-h-[72px] resize-y !py-2"
        bind:value={notesMd}
        placeholder="What was this for? Markdown is supported."
      ></textarea>
    </div>

    <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2.5">
      <span class="label">Receipt</span>
      <div class="flex flex-wrap items-center gap-2">
        <input
          bind:this={fileInput}
          id="money-receipt"
          type="file"
          accept="image/*,application/pdf"
          class="hidden"
          onchange={onFile}
        />
        <label for="money-receipt" class="btn-secondary btn-sm cursor-pointer">
          <Paperclip size={13} /> Choose image or PDF
        </label>
        {#if newReceiptName}
          <span class="chip-info">{newReceiptName}</span>
          <button type="button" class="btn-danger" onclick={clearNewReceipt} aria-label="Remove chosen receipt">
            <X size={13} />
          </button>
        {:else if existingReceiptName}
          <span class="chip-teal">{existingReceiptName}</span>
          {#if initial?.receiptPending}
            <span class="chip-warn">ready to sync</span>
          {/if}
          <button type="button" class="btn-secondary btn-sm" onclick={() => void previewReceipt()} disabled={previewLoading}>
            {#if previewLoading}<LoaderCircle size={13} class="animate-spin" />{:else}<Eye size={13} />{/if}
            Preview
          </button>
          <button type="button" class="btn-ghost !text-bad" onclick={() => { removeReceipt = true; receiptPreview = null; }}>
            Remove
          </button>
        {:else if removeReceipt && initial?.receiptFileName}
          <span class="text-[12px] text-muted">Receipt will be removed when you save.</span>
          <button type="button" class="btn-ghost" onclick={() => (removeReceipt = false)}>Undo</button>
        {:else}
          <span class="text-[12px] text-muted">Optional. Up to 25 MB.</span>
        {/if}
      </div>
      {#if initial?.receiptPending && existingReceiptName}
        <p class="mt-1.5 text-[11px] text-muted">
          The receipt file is ready to sync. Preview downloads it on demand when Cloud Sync is connected.
        </p>
      {/if}
      {#if receiptPreview && !removeReceipt}
        <div class="mt-2 rounded-lg border border-line bg-surface p-2">
          {#if receiptPreview.mime.startsWith("image/")}
            <img src={receiptPreview.url} alt={receiptPreview.name} class="max-h-48 max-w-full rounded-md object-contain" />
          {:else}
            <a class="btn-secondary btn-sm" href={receiptPreview.url} download={receiptPreview.name} target="_blank" rel="noopener noreferrer">
              Open {receiptPreview.name}
            </a>
          {/if}
        </div>
      {/if}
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
        {busy ? "Saving…" : isEdit ? "Save entry" : "Add entry"}
      </button>
    </div>
  {/snippet}
</Modal>
