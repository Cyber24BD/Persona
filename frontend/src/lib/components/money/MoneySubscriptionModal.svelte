<script lang="ts">
  import Modal from "../Modal.svelte";
  import * as MoneyService from "../../../../bindings/persona/moneyservice";
  import type { Subscription, SubscriptionInput, Wallet, Category, Currency } from "../../../../bindings/persona/internal/modules/money/models";
  import { addDaysISO, categoryLabel, categoryOptions, defaultSubscriptionInput, money, moneyInputValue, palette, subscriptionCycleLabel, subscriptionCycles, subscriptionToInput } from "../../money";
  import { errorMessage } from "../../format";
  import { toasts } from "../../toast.svelte";

  let {
    subscription = null,
    wallets = [],
    categories = [],
    currencies = [],
    baseCurrency = "USD",
    onclose,
    onsaved,
  }: {
    subscription?: Subscription | null;
    wallets: Wallet[];
    categories: Category[];
    currencies?: Currency[];
    baseCurrency?: string;
    onclose: () => void;
    onsaved: (s: Subscription) => void | Promise<void>;
  } = $props();

  function initial(): SubscriptionInput {
    if (subscription) return subscriptionToInput(subscription);
    return defaultSubscriptionInput(baseCurrency, wallets[0]?.id || 0);
  }
  let form = $state<SubscriptionInput>(initial());
  let busy = $state(false);
  let error = $state("");
  const cats = $derived(categoryOptions(categories, "expense"));
  const currencyCodes = $derived.by(() => {
    const codes = currencies.length > 0 ? currencies.map((c) => c.code) : wallets.map((w) => w.currency);
    if (!codes.includes(baseCurrency)) codes.unshift(baseCurrency);
    if (form.currency && !codes.includes(form.currency)) codes.push(form.currency);
    return codes.filter((v, i, a) => a.indexOf(v) === i);
  });
  const deadline = $derived.by(() => {
    if (form.cancelByDate) return form.cancelByDate;
    if (!form.nextBillingDate) return "";
    return addDaysISO(form.nextBillingDate, -(Number(form.reminderDays) || 0));
  });
  const deadlineIn = $derived.by(() => {
    if (!deadline) return "";
    const [y, m, d] = deadline.split("-").map(Number);
    const target = new Date(y, (m || 1) - 1, d || 1).getTime();
    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
    const diff = Math.round((target - today) / 86400000);
    if (diff < 0) return `${Math.abs(diff)}d ago`;
    if (diff === 0) return "today";
    return `in ${diff}d`;
  });

  async function save() {
    if (busy) return;
    error = "";
    if (!form.name.trim()) {
      error = "Subscription name is required.";
      return;
    }
    if (!(Number(form.amount) > 0)) {
      error = "Enter the subscription amount.";
      return;
    }
    if (!form.nextBillingDate) {
      error = "Next billing date is required.";
      return;
    }
    busy = true;
    try {
      const payload: SubscriptionInput = {
        ...form,
        name: form.name.trim(),
        amount: Number(form.amount),
        intervalCount: Math.max(1, Number(form.intervalCount) || 1),
        customDays: Number(form.customDays) || 0,
        reminderDays: Number(form.reminderDays) || 0,
        walletId: Number(form.walletId) || 0,
        categoryId: Number(form.categoryId) || 0,
      };
      const saved = subscription ? await MoneyService.UpdateSubscription(payload) : await MoneyService.CreateSubscription(payload);
      toasts.success(subscription ? "Subscription updated" : "Subscription tracked");
      await onsaved(saved);
      onclose();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={subscription ? "Edit subscription" : "Track subscription"} onclose={onclose} wide>
  <div class="space-y-4">
    <div class="grid gap-3 sm:grid-cols-2">
      <label class="block sm:col-span-2">
        <span class="label">Name</span>
        <input class="input" bind:value={form.name} placeholder="e.g. Netflix, Spotify, Gym" maxlength="200" />
      </label>
      <label class="block">
        <span class="label">Amount</span>
        <input class="input num" type="number" min="0" step="0.01" inputmode="decimal" value={moneyInputValue(form.amount)} oninput={(e) => (form.amount = Number((e.currentTarget as HTMLInputElement).value) || 0)} placeholder="0.00" />
      </label>
      <label class="block">
        <span class="label">Currency</span>
        <select class="input" bind:value={form.currency}>
          {#each currencyCodes as code}<option value={code}>{code}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Billing cycle</span>
        <select class="input" bind:value={form.cycle}>
          {#each subscriptionCycles as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Every N cycles</span>
        <input class="input num" type="number" min="1" max="99" bind:value={form.intervalCount} />
      </label>
      {#if form.cycle === "custom"}
        <label class="block">
          <span class="label">Custom cycle days</span>
          <input class="input num" type="number" min="1" max="3660" bind:value={form.customDays} />
        </label>
      {/if}
      <label class="block">
        <span class="label">Next billing date</span>
        <input class="input" type="date" bind:value={form.nextBillingDate} />
      </label>
      <label class="block">
        <span class="label">Started</span>
        <input class="input" type="date" bind:value={form.startDate} />
      </label>
      <label class="block">
        <span class="label">Cancel-by date <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" type="date" bind:value={form.cancelByDate} />
      </label>
      <label class="block">
        <span class="label">Ends <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" type="date" bind:value={form.endDate} />
      </label>
      <label class="block">
        <span class="label">Remind before renewal (days)</span>
        <input class="input num" type="number" min="0" max="60" bind:value={form.reminderDays} />
      </label>
      <label class="block">
        <span class="label">Wallet</span>
        <select class="input" bind:value={form.walletId}>
          <option value={0}>Default wallet</option>
          {#each wallets as w (w.id)}<option value={w.id}>{w.name} · {w.currency}</option>{/each}
        </select>
      </label>
      <label class="block">
        <span class="label">Category</span>
        <select class="input" bind:value={form.categoryId}>
          <option value={0}>Subscriptions (auto)</option>
          {#each cats as c (c.id)}<option value={c.id} data-icon={c.icon} data-color={c.color}>{categoryLabel(c)}</option>{/each}
        </select>
      </label>
      {#if subscription}
        <label class="block">
          <span class="label">Status</span>
          <select class="input" bind:value={form.status}>
            <option value="active">Active</option>
            <option value="paused">Paused</option>
            <option value="cancelled">Cancelled</option>
            <option value="ended">Ended</option>
          </select>
        </label>
      {/if}
      <label class="block sm:col-span-2">
        <span class="label">Manage URL <span class="normal-case tracking-normal text-muted">(optional)</span></span>
        <input class="input" bind:value={form.url} placeholder="https://…" maxlength="2048" />
      </label>
    </div>
    <div class="flex flex-wrap gap-x-4 gap-y-2 text-[12.5px] text-ink2">
      <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.autoRenew} /> Auto-renew</label>
      <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.autoPost} /> Auto-post charge</label>
      <label class="flex items-center gap-2"><input type="checkbox" bind:checked={form.notifyBeforeEnd} /> Notify me to cancel before renewal</label>
    </div>
    <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2 text-[11.5px] text-muted">
      {subscriptionCycleLabel(form.cycle, form.intervalCount, form.customDays)} · {money(Number(form.amount) || 0, form.currency)} · cancel by <span class="font-medium text-ink2">{deadline || "—"}</span>{deadlineIn ? ` (${deadlineIn})` : ""}
      {form.notifyBeforeEnd ? " · reminder enabled" : " · reminders muted"}
    </div>
    <div>
      <span class="label">Color</span>
      <div class="flex flex-wrap gap-2">
        {#each palette as c}
          <button type="button" class="h-7 w-7 rounded-full border-2 transition {form.color === c ? 'scale-110 border-ink' : 'border-transparent hover:scale-105'}" style="background:{c}" aria-label="Color {c}" onclick={() => (form.color = c)}></button>
        {/each}
      </div>
    </div>
    <label class="block">
      <span class="label">Notes</span>
      <textarea class="input min-h-[64px] resize-y" bind:value={form.notes} rows="2" placeholder="Plan, trial, cancellation steps…"></textarea>
    </label>
    {#if error}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </div>
  {#snippet footer()}
    <span class="text-[11px] text-muted">{form.status} · {form.autoPost ? "auto-posts" : "manual charge"}</span>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy}>{busy ? "Saving…" : subscription ? "Save subscription" : "Track subscription"}</button>
    </div>
  {/snippet}
</Modal>
