<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Client, Deal, DealStage } from "../../../bindings/persona/internal/modules/business/models";
  import { dealToInput, emptyDealInput } from "../business";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    deal = null,
    stages,
    clients,
    defaultStageId = 0,
    onclose,
    onsaved,
  }: {
    deal?: Deal | null;
    stages: DealStage[];
    clients: Client[];
    defaultStageId?: number;
    onclose: () => void;
    onsaved?: (d: Deal) => void;
  } = $props();

  const initial = untrack(() => deal);
  const isEdit = initial != null;
  const firstStage = untrack(() => stages[0]?.id ?? 0);
  const base = untrack(() =>
    initial ? dealToInput(initial) : emptyDealInput(defaultStageId || firstStage),
  );

  let title = $state(base.title);
  let clientId = $state(base.clientId);
  let stageId = $state(base.stageId || firstStage);
  let value = $state(base.value);
  let probability = $state(base.probability);
  let expectedCloseDate = $state(base.expectedCloseDate);
  let notesMd = $state(base.notesMd);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Deal title is required.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        title: title.trim(),
        clientId: Number(clientId) || 0,
        stageId: Number(stageId) || 0,
        value: Math.round((Number(value) || 0) * 100) / 100,
        probability: Math.max(0, Math.min(100, Math.round(Number(probability) || 0))),
        expectedCloseDate: expectedCloseDate || "",
        notesMd: notesMd.trim(),
      };
      const saved = isEdit ? await BusinessService.UpdateDeal(payload) : await BusinessService.CreateDeal(payload);
      toasts.success(isEdit ? "Deal saved" : "Deal created");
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
  title={isEdit ? "Edit deal" : "New deal"}
  subtitle={isEdit ? "" : "Track a possible sale from first contact to won or lost."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="deal-title">Title</label>
      <input id="deal-title" class="input" bind:value={title} placeholder="For example: Website redesign" use:focusOnMount />
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="deal-client">Client</label>
        <select id="deal-client" class="input" bind:value={clientId}>
          <option value={0}>No client</option>
          {#each clients as c (c.id)}
            <option value={c.id}>{c.name}</option>
          {/each}
        </select>
      </div>
      <div>
        <label class="label" for="deal-stage">Stage</label>
        <select id="deal-stage" class="input" bind:value={stageId}>
          {#each stages as st (st.id)}
            <option value={st.id}>{st.name}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="deal-value">Value</label>
        <input id="deal-value" type="number" min="0" step="0.01" class="input" aria-label="Value" bind:value={value} />
      </div>
      <div>
        <label class="label" for="deal-probability">Probability %</label>
        <input id="deal-probability" type="number" min="0" max="100" step="5" class="input" aria-label="Probability %" bind:value={probability} />
      </div>
      <div>
        <label class="label" for="deal-close">Expected close</label>
        <input id="deal-close" type="date" class="input" aria-label="Expected close" bind:value={expectedCloseDate} />
      </div>
    </div>

    <div>
      <label class="label" for="deal-notes">Notes</label>
      <textarea
        id="deal-notes"
        class="input min-h-[84px] resize-y !py-2"
        bind:value={notesMd}
        placeholder="Scope, next steps, contacts. Markdown is supported."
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
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save deal" : "Create deal"}
      </button>
    </div>
  {/snippet}
</Modal>
