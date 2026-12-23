<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import type { Automation, AutomationInput, Model, Provider } from "../../../bindings/persona/internal/ai/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    approvalPolicies,
    deliveryChipClass,
    deliveryLabels,
    scheduleKinds,
    scheduleLabel,
    weekdayOptions,
  } from "../automations";
  import { Bot, Bell, CalendarDays, BookOpen, Loader2, RefreshCw } from "lucide-svelte";

  let {
    automation = null,
    onclose,
    onsaved,
  }: {
    automation?: Automation | null;
    onclose: () => void;
    onsaved?: (a: Automation) => void;
  } = $props();

  const initial = untrack(() => automation);
  const isEdit = initial != null;

  let name = $state(initial?.name ?? "");
  let prompt = $state(initial?.prompt ?? "");
  let scheduleKind = $state(initial?.scheduleKind ?? "daily");
  let timeOfDay = $state(initial?.timeOfDay || "08:00");
  let weekday = $state(Number(initial?.weekday ?? 1));
  let dayOfMonth = $state(Number(initial?.dayOfMonth ?? 1));
  let providerId = $state(Number(initial?.providerId ?? 0));
  let model = $state(initial?.model ?? "");
  let approvalPolicy = $state(initial?.approvalPolicy ?? "read_only");
  let deliverNotification = $state(initial?.deliverNotification ?? true);
  let deliverToday = $state(initial?.deliverToday ?? true);
  let deliverJournal = $state(initial?.deliverJournal ?? false);
  let enabled = $state(initial?.enabled ?? true);

  let providers = $state<Provider[]>([]);
  let providerError = $state("");
  let models = $state<Model[]>([]);
  let modelsLoading = $state(false);
  let modelsError = $state("");
  let fetchToken = 0;
  let busy = $state(false);
  let error = $state("");

  const selectedProvider = $derived(providers.find((p) => p.id === Number(providerId)) ?? null);
  const scheduleHint = $derived(
    scheduleKinds.find((k) => k.value === scheduleKind)?.hint ?? "",
  );
  const policyHint = $derived(
    approvalPolicies.find((p) => p.value === approvalPolicy)?.hint ?? "",
  );
  const schedulePreview = $derived(
    scheduleLabel({
      scheduleKind,
      timeOfDay: timeOfDay || "08:00",
      weekday: Number(weekday) || 0,
      dayOfMonth: Number(dayOfMonth) || 1,
    }),
  );
  const deliveries = $derived(deliveryLabels({ deliverNotification, deliverToday, deliverJournal }));

  async function loadModels(pid: number, fetchLive = false) {
    const id = Number(pid) || 0;
    fetchToken++;
    const token = fetchToken;
    modelsError = "";
    if (id <= 0) {
      models = [];
      modelsLoading = false;
      return;
    }
    modelsLoading = true;
    try {
      const list = fetchLive ? await AIService.FetchModels(id) : await AIService.ListModels(id);
      if (token !== fetchToken) return;
      models = list ?? [];
    } catch (e) {
      if (token !== fetchToken) return;
      modelsError = errorMessage(e);
      if (!fetchLive) models = [];
    } finally {
      if (token === fetchToken) modelsLoading = false;
    }
  }

  async function onProviderChange(e: Event) {
    providerId = Number((e.currentTarget as HTMLSelectElement).value) || 0;
    await loadModels(providerId);
  }

  onMount(async () => {
    try {
      providers = (await AIService.ListProviders()) ?? [];
    } catch (e) {
      providerError = errorMessage(e);
    }
    if (Number(providerId) > 0) await loadModels(providerId);
  });

  function validate(): string {
    if (!name.trim()) return "Give the automation a name.";
    if (name.trim().length > 120) return "Name cannot exceed 120 characters.";
    if (!prompt.trim()) return "Describe what the automation should do.";
    if (prompt.trim().length > 40000) return "Prompt cannot exceed 40000 characters.";
    if (!scheduleKinds.some((k) => k.value === scheduleKind)) return "Choose a schedule.";
    const t = timeOfDay.trim();
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(t)) return "Time must be HH:MM in 24-hour time.";
    const wd = Number(weekday);
    if (!Number.isInteger(wd) || wd < 0 || wd > 6) return "Weekday must be Sunday through Saturday.";
    const dom = Math.round(Number(dayOfMonth) || 0);
    if (!Number.isInteger(dom) || dom < 1 || dom > 31) return "Day of month must be between 1 and 31.";
    if (model.trim().length > 200) return "Model cannot exceed 200 characters.";
    if (!deliverNotification && !deliverToday && !deliverJournal) {
      return "Enable at least one delivery: notification, Today or journal.";
    }
    return "";
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    const problem = validate();
    if (problem) {
      error = problem;
      return;
    }
    busy = true;
    error = "";
    const payload: AutomationInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      prompt: prompt.trim(),
      scheduleKind,
      timeOfDay: timeOfDay.trim(),
      weekday: Number(weekday) || 0,
      dayOfMonth: Math.round(Number(dayOfMonth) || 1),
      providerId: Number(providerId) || 0,
      model: model.trim(),
      approvalPolicy,
      deliverNotification,
      deliverToday,
      deliverJournal,
      enabled,
    };
    try {
      const saved = await AIService.SaveAutomation(payload);
      toasts.success(isEdit ? "Automation saved" : "Automation created");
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
  title={isEdit ? "Edit automation" : "New automation"}
  subtitle="Automations run headlessly on a schedule while Persona is open. Choose what it can do and where the result is delivered."
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="auto-name">Name</label>
      <input id="auto-name" class="input" bind:value={name} placeholder="For example: Morning brief" autocomplete="off" />
    </div>

    <div>
      <label class="label" for="auto-prompt">Prompt</label>
      <textarea
        id="auto-prompt"
        class="input min-h-[96px] resize-y !py-2"
        bind:value={prompt}
        placeholder="What should this automation do? Ask for a concise Markdown answer, for example: Summarize today's tasks, habits and calendar in 5 bullets."
      ></textarea>
      <p class="mt-1 text-[11px] text-muted">The model can use Persona tools according to the approval policy below and should finish with a concise Markdown answer.</p>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="auto-schedule">Schedule</label>
        <select id="auto-schedule" class="input" bind:value={scheduleKind}>
          {#each scheduleKinds as k (k.value)}
            <option value={k.value}>{k.label}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="auto-time">Time (local)</label>
        <input id="auto-time" type="time" class="input" bind:value={timeOfDay} />
      </div>
    </div>
    {#if scheduleKind === "weekly"}
      <div>
        <label class="label" for="auto-weekday">Weekday</label>
        <select id="auto-weekday" class="input" bind:value={weekday}>
          {#each weekdayOptions as d (d.value)}
            <option value={d.value}>{d.label}</option>
          {/each}
        </select>
      </div>
    {:else if scheduleKind === "monthly"}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class="label" for="auto-day">Day of month</label>
          <input id="auto-day" type="number" min="1" max="31" step="1" class="input" bind:value={dayOfMonth} />
        </div>
        <div class="flex items-end pb-2">
          <p class="text-[11px] leading-relaxed text-muted">Days 29–31 run on the last day in shorter months (for example February 28).</p>
        </div>
      </div>
    {/if}
    <p class="rounded-lg border border-line bg-surface2/50 px-3 py-2 text-[11.5px] text-muted">
      <span class="font-medium text-ink2">{schedulePreview}.</span> {scheduleHint}
    </p>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="auto-provider">Provider</label>
        <select
          id="auto-provider"
          class="input"
          bind:value={providerId}
          onchange={(e) => void onProviderChange(e)}
        >
          <option value={0}>Default enabled provider</option>
          {#each providers as p (p.id)}
            <option value={p.id}>{p.name}{p.enabled ? "" : " (disabled)"}</option>
          {/each}
        </select>
        {#if providerError}
          <p class="mt-1 text-[11px] text-bad">{providerError}</p>
        {/if}
      </div>
      <div>
        <label class="label" for="auto-model">Model</label>
        <div class="flex gap-2">
          <input
            id="auto-model"
            class="input min-w-0 flex-1 font-mono !text-[12px]"
            bind:value={model}
            list="automation-model-options"
            placeholder={selectedProvider?.defaultModel ? `Provider default (${selectedProvider.defaultModel})` : "Provider default model"}
            autocomplete="off"
          />
          {#if Number(providerId) > 0}
            <button
              type="button"
              class="btn-secondary shrink-0 !px-2.5"
              onclick={() => void loadModels(providerId, true)}
              disabled={modelsLoading}
              title="Fetch the provider's model list"
              aria-label="Fetch models"
            >
              {#if modelsLoading}<Loader2 size={13} class="animate-spin" />{:else}<RefreshCw size={13} />{/if}
            </button>
          {/if}
        </div>
        <datalist id="automation-model-options">
          {#each models as m (m.modelId)}
            <option value={m.modelId}></option>
          {/each}
        </datalist>
        {#if modelsError}
          <p class="mt-1 text-[11px] text-bad">{modelsError}</p>
        {:else if models.length > 0}
          <p class="mt-1 text-[11px] text-muted">Pick from {models.length} cached models or type any model id.</p>
        {:else}
          <p class="mt-1 text-[11px] text-muted">Leave empty to use the provider's default model.</p>
        {/if}
      </div>
    </div>

    <div>
      <label class="label" for="auto-policy">Approval &amp; tool policy</label>
      <select id="auto-policy" class="input" bind:value={approvalPolicy}>
        {#each approvalPolicies as p (p.value)}
          <option value={p.value}>{p.label}</option>
        {/each}
      </select>
      <p class="mt-1 text-[11px] leading-relaxed text-muted">{policyHint}</p>
    </div>

    <div>
      <span class="label">Deliver results to</span>
      <div class="space-y-2">
        <label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-line bg-bg/40 px-3 py-2 text-[13px] text-ink2">
          <input type="checkbox" class="mt-1" bind:checked={deliverNotification} aria-label="Deliver notification" />
          <span class="min-w-0">
            <span class="flex items-center gap-1.5 font-medium text-ink"><Bell size={12} /> Notification</span>
            <span class="mt-0.5 block text-[11px] leading-relaxed text-muted">Show an in-app toast and a device notification when available.</span>
          </span>
        </label>
        <label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-line bg-bg/40 px-3 py-2 text-[13px] text-ink2">
          <input type="checkbox" class="mt-1" bind:checked={deliverToday} aria-label="Deliver to Today" />
          <span class="min-w-0">
            <span class="flex items-center gap-1.5 font-medium text-ink"><CalendarDays size={12} /> Today banner</span>
            <span class="mt-0.5 block text-[11px] leading-relaxed text-muted">Show the latest result in a dismissible card on Today.</span>
          </span>
        </label>
        <label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-line bg-bg/40 px-3 py-2 text-[13px] text-ink2">
          <input type="checkbox" class="mt-1" bind:checked={deliverJournal} aria-label="Deliver to journal draft" />
          <span class="min-w-0">
            <span class="flex items-center gap-1.5 font-medium text-ink"><BookOpen size={12} /> Journal draft</span>
            <span class="mt-0.5 block text-[11px] leading-relaxed text-muted">Save a successful result as a draft in today's journal.</span>
          </span>
        </label>
      </div>
      <div class="mt-2 flex flex-wrap items-center gap-1.5">
        {#if deliveries.length > 0}
          {#each deliveries as d (d)}
            <span class={deliveryChipClass(d)}>{d}</span>
          {/each}
        {:else}
          <span class="text-[11px] font-medium text-bad">Enable at least one delivery.</span>
        {/if}
      </div>
    </div>

    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" aria-label="Enabled" bind:checked={enabled} />
      <span><span class="font-medium text-ink">Enabled</span> <span class="text-[11px] text-muted">— run on schedule while Persona is open</span></span>
    </label>

    {#if error}
      <p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad" role="alert">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div class="min-w-0 flex-1 text-[11px] text-muted">
      <span class="inline-flex items-center gap-1.5"><Bot size={13} class="shrink-0" /> Results are recorded in run history.</span>
    </div>
    <div class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-2">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="button" class="btn-accent" onclick={() => void save()} disabled={busy}>
        {busy ? "Saving…" : isEdit ? "Save automation" : "Create automation"}
      </button>
    </div>
  {/snippet}
</Modal>
