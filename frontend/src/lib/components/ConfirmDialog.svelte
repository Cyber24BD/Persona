<script lang="ts">
  import Modal from "./Modal.svelte";

  let {
    title,
    message,
    confirmLabel = "Delete",
    danger = true,
    busy = false,
    onconfirm,
    onclose,
  }: {
    title: string;
    message: string;
    confirmLabel?: string;
    danger?: boolean;
    busy?: boolean;
    onconfirm: () => void | Promise<void>;
    onclose: () => void;
  } = $props();
</script>

<Modal {title} {onclose}>
  <p class="text-[13px] leading-relaxed text-ink2">{message}</p>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button
        class={danger ? "btn !h-9 border border-bad/25 bg-badsoft !px-4 !text-[13px] !text-bad hover:border-bad/50" : "btn-accent"}
        onclick={onconfirm}
        disabled={busy}
      >
        {busy ? "Working…" : confirmLabel}
      </button>
    </div>
  {/snippet}
</Modal>
