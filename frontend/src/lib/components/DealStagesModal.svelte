<script lang="ts">
  import Modal from "./Modal.svelte";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { DealStage } from "../../../bindings/persona/internal/modules/business/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { ArrowUp, ArrowDown, Trash2, Plus, Trophy, XCircle } from "lucide-svelte";

  let {
    stages,
    onclose,
    onchanged,
  }: {
    stages: DealStage[];
    onclose: () => void;
    onchanged: () => void | Promise<void>;
  } = $props();

  let names = $state<Record<number, string>>({});
  let newName = $state("");
  let busy = $state(false);
  let error = $state("");

  $effect(() => {
    for (const st of stages) {
      if (names[st.id] === undefined) names[st.id] = st.name;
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

  async function addStage(e?: Event) {
    e?.preventDefault();
    if (!newName.trim()) return;
    await run(async () => {
      await BusinessService.CreateDealStage({ id: 0, name: newName.trim(), isWon: false, isLost: false });
      newName = "";
    }, "Stage added");
  }

  async function saveRow(st: DealStage) {
    const name = (names[st.id] ?? "").trim();
    if (!name || name === st.name) {
      names[st.id] = st.name;
      return;
    }
    await run(() => BusinessService.UpdateDealStage({ id: st.id, name, isWon: st.isWon, isLost: st.isLost }), "Stage renamed");
  }

  async function toggleFlag(st: DealStage, flag: "isWon" | "isLost") {
    const next = { isWon: st.isWon, isLost: st.isLost };
    next[flag] = !st[flag];
    if (next.isWon) next.isLost = false;
    if (next.isLost) next.isWon = false;
    await run(() => BusinessService.UpdateDealStage({ id: st.id, name: st.name, ...next }));
  }

  async function move(st: DealStage, index: number, dir: -1 | 1) {
    const target = index + dir;
    if (target < 0 || target >= stages.length) return;
    await run(() => BusinessService.MoveDealStage(st.id, target));
  }

  async function remove(st: DealStage) {
    await run(() => BusinessService.DeleteDealStage(st.id), "Stage deleted");
  }
</script>

<Modal
  title="Pipeline stages"
  subtitle="Rename stages, mark Won and Lost stages, or change their order."
  onclose={busy ? () => {} : onclose}
  wide
>
  <div class="space-y-2">
    {#each stages as st, i (st.id)}
      <div class="flex flex-wrap items-center gap-2 rounded-lg border border-line bg-surface2/40 px-2.5 py-2">
        <div class="flex flex-col">
          <button
            class="icon-btn !h-6 !w-6 !border-0 !bg-transparent !px-0"
            title="Move up"
            aria-label={`Move ${st.name} up`}
            disabled={busy || i === 0}
            onclick={() => move(st, i, -1)}
          >
            <ArrowUp size={13} />
          </button>
          <button
            class="icon-btn !h-6 !w-6 !border-0 !bg-transparent !px-0"
            title="Move down"
            aria-label={`Move ${st.name} down`}
            disabled={busy || i === stages.length - 1}
            onclick={() => move(st, i, 1)}
          >
            <ArrowDown size={13} />
          </button>
        </div>
        <input
          class="input !h-8 min-w-[120px] flex-1 !py-0 !text-[12.5px]"
          bind:value={names[st.id]}
          aria-label={`Stage name ${st.name}`}
          onblur={() => saveRow(st)}
          onkeydown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              saveRow(st);
            }
          }}
        />
        <button
          class="btn-sm {st.isWon ? 'chip-ok' : 'btn-ghost'} !border {st.isWon ? 'border-ok/30' : 'border-line'}"
          title="Mark as won stage"
          disabled={busy}
          onclick={() => toggleFlag(st, "isWon")}
        >
          <Trophy size={12} /> Won
        </button>
        <button
          class="btn-sm {st.isLost ? 'chip-bad' : 'btn-ghost'} !border {st.isLost ? 'border-bad/30' : 'border-line'}"
          title="Mark as lost stage"
          disabled={busy}
          onclick={() => toggleFlag(st, "isLost")}
        >
          <XCircle size={12} /> Lost
        </button>
        <span class="text-[11px] text-muted">{st.dealCount} {st.dealCount === 1 ? "deal" : "deals"}</span>
        <button
          class="btn-danger"
          title={st.dealCount > 0 ? "Move deals out of this stage first" : "Delete stage"}
          disabled={busy || st.dealCount > 0 || stages.length <= 1}
          onclick={() => remove(st)}
        >
          <Trash2 size={13} />
        </button>
      </div>
    {/each}
  </div>

  <form class="mt-4 flex items-center gap-2" onsubmit={addStage}>
    <input class="input !h-9 flex-1 !text-[13px]" bind:value={newName} placeholder="New stage name" aria-label="New stage name" />
    <button type="submit" class="btn-accent" disabled={busy || !newName.trim()}>
      <Plus size={14} /> Add stage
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
