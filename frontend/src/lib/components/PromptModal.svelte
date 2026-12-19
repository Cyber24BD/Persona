<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { errorMessage } from "../format";
  import { focusOnMount } from "../actions";

  let {
    title,
    subtitle = "",
    label = "Name",
    value = "",
    placeholder = "",
    confirmLabel = "Save",
    onsubmit,
    onclose,
  }: {
    title: string;
    subtitle?: string;
    label?: string;
    value?: string;
    placeholder?: string;
    confirmLabel?: string;
    onsubmit: (value: string) => Promise<void> | void;
    onclose: () => void;
  } = $props();

  let text = $state(untrack(() => value));
  let busy = $state(false);
  let error = $state("");

  async function submit(e?: Event) {
    e?.preventDefault();
    const clean = text.trim();
    if (!clean) {
      error = "Please enter a name.";
      return;
    }
    busy = true;
    error = "";
    try {
      await onsubmit(clean);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal {title} {subtitle} onclose={busy ? () => {} : onclose}>
  <form onsubmit={submit}>
    <label class="label" for="prompt-modal-input">{label}</label>
    <input id="prompt-modal-input" class="input" aria-label={label} bind:value={text} {placeholder} use:focusOnMount />
    {#if error}<p class="mt-2 text-xs text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={submit} disabled={busy || !text.trim()}>{busy ? "Saving…" : confirmLabel}</button>
    </div>
  {/snippet}
</Modal>
