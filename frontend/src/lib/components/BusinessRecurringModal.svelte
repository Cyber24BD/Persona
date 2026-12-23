<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type {
    Client,
    MoneyCategory,
    RecurringRule,
  } from "../../../bindings/persona/internal/modules/business/models";
  import { emptyRecurringRuleInput, recurringRuleToInput, ruleFrequencies } from "../business";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    rule = null,
    categories,
    clients,
    onclose,
    onsaved,
  }: {
    rule?: RecurringRule | null;
    categories: MoneyCategory[];
    clients: Client[];
    onclose: () => void;
    onsaved?: (r: RecurringRule) => void;
  } = $props();

  const initial = untrack(() => rule);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? recurringRuleToInput(initial) : emptyRecurringRuleInput({ nextDate: todayISO() })));

  let name = $state(base.name);
  let kind = $state(base.kind);
  let amount = $state(base.amount);
  let categoryId = $state(base.categoryId);
  let clientId = $state(base.clientId);
  let accountLabel = $state(base.accountLabel);
  let notesMd = $state(base.notesMd);
  let frequency = $state(base.frequency || "monthly");
  let nextDate = $state(base.nextDate || todayISO());
  let endDate = $state(base.endDate);
  let autoPost = $state(base.autoPost);
  let isSubscription = $state(base.isSubscription);
  let reminderDays = $state(base.reminderDays);
  let active = $state(base.active);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Name is required.";
      return;
    }
    const value = Number(amount) || 0;
    if (value <= 0) {
      error = "Amount must be more than zero.";
      return;
    }
    if (!nextDate) {
      error = "Next date is required.";
      return;
    }
    if (endDate && endDate < nextDate) {
      error = "End date must be on or after the next date.";
      return;
    }
    const reminder = Math.round(Number(reminderDays) || 0);
    if (reminder < 0 || reminder > 60) {
      error = "Reminder days must be between 0 and 60.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        name: name.trim(),
        kind,
        amount: Math.round(value * 100) / 100,
        categoryId: Number(categoryId) || 0,
        clientId: Number(clientId) || 0,
        accountLabel: accountLabel.trim(),
        notesMd: notesMd.trim(),
        frequency,
        nextDate,
        endDate,
        autoPost,
        isSubscription,
        reminderDays: reminder,
        active,
      };
      const saved = isEdit
        ? await BusinessService.UpdateRecurringRule(payload)
        : await BusinessService.CreateRecurringRule(payload);
      toasts.success(isEdit ? "Recurring rule saved" : "Recurring rule created");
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
  title={isEdit ? "Edit recurring rule" : "New bill or subscription"}
  subtitle="Recurring bills, subscriptions and repeating income can post to Money automatically and remind you before they are due."
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="grid gap-2 sm:grid-cols-2">
      <button
        type="button"
        class="flex items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-[13px] font-semibold transition
          {kind === 'expense' ? 'border-warn/40 bg-warnsoft text-warn' : 'border-line bg-surface text-muted hover:text-ink'}"
        aria-pressed={kind === "expense"}
        onclick={() => (kind = "expense")}
      >
        Expense
      </button>
      <button
        type="button"
        class="flex items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-[13px] font-semibold transition
          {kind === 'income' ? 'border-ok/40 bg-oksoft text-ok' : 'border-line bg-surface text-muted hover:text-ink'}"
        aria-pressed={kind === "income"}
        onclick={() => (kind = "income")}
      >
        Income
      </button>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="rule-name">Name</label>
        <input id="rule-name" class="input" bind:value={name} maxlength="200" placeholder="e.g. Netflix, Rent, Salary" />
      </div>
      <div>
        <label class="label" for="rule-amount">Amount</label>
        <input id="rule-amount" type="number" min="0.01" step="0.01" class="input" bind:value={amount} />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="rule-category">Category</label>
        <select id="rule-category" class="input" bind:value={categoryId}>
          <option value={0}>No category</option>
          {#each categories as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="rule-client">Client / payer</label>
        <select id="rule-client" class="input" bind:value={clientId}>
          <option value={0}>No client</option>
          {#each clients as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="rule-frequency">Frequency</label>
        <select id="rule-frequency" class="input" bind:value={frequency}>
          {#each ruleFrequencies as f (f.value)}
            <option value={f.value}>{f.label}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="rule-next">Next date</label>
        <input id="rule-next" type="date" class="input" bind:value={nextDate} />
      </div>
      <div>
        <label class="label" for="rule-end">End date (optional)</label>
        <input id="rule-end" type="date" class="input" bind:value={endDate} />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="rule-account">Account label</label>
        <input id="rule-account" class="input" bind:value={accountLabel} maxlength="120" placeholder="e.g. Visa, Checking" />
      </div>
      <div>
        <label class="label" for="rule-reminder">Remind before (days)</label>
        <input id="rule-reminder" type="number" min="0" max="60" step="1" class="input" bind:value={reminderDays} />
      </div>
    </div>

    <div>
      <label class="label" for="rule-notes">Notes</label>
      <textarea id="rule-notes" class="input min-h-[70px]" bind:value={notesMd} placeholder="Optional notes included on posted money entries"></textarea>
    </div>

    <div class="grid gap-2 sm:grid-cols-2">
      <label class="flex items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12.5px] text-ink2">
        <input type="checkbox" bind:checked={autoPost} />
        <span>
          <span class="block font-medium text-ink">Auto-post due occurrences</span>
          <span class="block text-[11px] text-muted">Creates money entries automatically when due.</span>
        </span>
      </label>
      <label class="flex items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12.5px] text-ink2">
        <input type="checkbox" bind:checked={isSubscription} />
        <span>
          <span class="block font-medium text-ink">Subscription</span>
          <span class="block text-[11px] text-muted">Include in the subscriptions summary and monthly/yearly totals. Price and frequency changes are logged for Analysis.</span>
        </span>
      </label>
      <label class="flex items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[12.5px] text-ink2">
        <input type="checkbox" bind:checked={active} />
        <span>
          <span class="block font-medium text-ink">Active</span>
          <span class="block text-[11px] text-muted">Paused rules do not post or remind.</span>
        </span>
      </label>
    </div>

    <p class="text-[11.5px] leading-relaxed text-muted">
      Monthly, quarterly and yearly dates clamp to the last day of shorter months (Jan 31 → Feb 28). Reminders fire once per occurrence when
      it enters the reminder window ({`0`}–60 days before).
    </p>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="hidden sm:block"></div>
    <div class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-2">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="button" class="btn-accent" onclick={save} disabled={busy}>
        {busy ? "Saving…" : isEdit ? "Save rule" : "Create rule"}
      </button>
    </div>
  {/snippet}
</Modal>
