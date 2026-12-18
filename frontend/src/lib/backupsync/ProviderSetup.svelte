<script lang="ts">
  import type { SetupHelp } from "../../../bindings/persona/internal/backupsync/models";
  import { toasts } from "../toast.svelte";
  import {
    Check,
    ClipboardCopy,
    Database,
    ListChecks,
    ShieldCheck,
  } from "lucide-svelte";

  let { setup }: { setup: SetupHelp | null | undefined } = $props();

  let copied = $state("");

  const provider = $derived(setup?.provider === "firebase" ? "firebase" : "supabase");
  const steps = $derived(
    (provider === "firebase" ? setup?.firebaseSteps : setup?.supabaseSteps) ?? [],
  );
  const notes = $derived(setup?.securityNotes ?? []);

  function copy(text: string, label: string) {
    if (!text) return;
    void navigator.clipboard
      .writeText(text)
      .then(() => {
        copied = label;
        toasts.success("Copied");
        setTimeout(() => {
          if (copied === label) copied = "";
        }, 1800);
      })
      .catch(() => toasts.error("Could not copy to the clipboard"));
  }
</script>

<div class="space-y-4">
  <div>
    <div class="flex items-center gap-1.5 text-[12px] font-semibold text-ink">
      <ListChecks size={14} class="text-teal" />
      {provider === "firebase" ? "Firebase setup" : "Supabase setup"}
    </div>
    <ol class="mt-2 space-y-1.5 pl-4 text-[11.5px] leading-relaxed text-muted list-decimal">
      {#each steps as step (step)}
        <li>{step}</li>
      {/each}
    </ol>
  </div>

  {#if provider === "supabase"}
    <div>
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-1.5 text-[11.5px] font-semibold text-ink2">
          <Database size={13} class="text-teal" /> Supabase SQL
        </div>
        <button class="btn-ghost !h-6 !px-1.5 !text-[11px]" onclick={() => copy(setup?.supabaseSql ?? "", "sql")}>
          {#if copied === "sql"}<Check size={11} class="text-ok" />{:else}<ClipboardCopy size={11} />{/if}
          Copy SQL
        </button>
      </div>
      <pre class="mt-1.5 max-h-56 overflow-auto rounded-lg border border-line bg-bg/60 p-2.5 font-mono text-[10.5px] leading-relaxed text-ink2 select-all">{setup?.supabaseSql ?? ""}</pre>
    </div>
  {:else}
    <div>
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-1.5 text-[11.5px] font-semibold text-ink2">
          <Database size={13} class="text-warn" /> Firestore rules
        </div>
        <button class="btn-ghost !h-6 !px-1.5 !text-[11px]" onclick={() => copy(setup?.firebaseRules ?? "", "rules")}>
          {#if copied === "rules"}<Check size={11} class="text-ok" />{:else}<ClipboardCopy size={11} />{/if}
          Copy rules
        </button>
      </div>
      <pre class="mt-1.5 max-h-40 overflow-auto rounded-lg border border-line bg-bg/60 p-2.5 font-mono text-[10.5px] leading-relaxed text-ink2 select-all">{setup?.firebaseRules ?? ""}</pre>
    </div>
    <div>
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-1.5 text-[11.5px] font-semibold text-ink2">
          <Database size={13} class="text-warn" /> Firebase Storage rules
        </div>
        <button class="btn-ghost !h-6 !px-1.5 !text-[11px]" onclick={() => copy(setup?.firebaseStorageRules ?? "", "storage")}>
          {#if copied === "storage"}<Check size={11} class="text-ok" />{:else}<ClipboardCopy size={11} />{/if}
          Copy storage rules
        </button>
      </div>
      <pre class="mt-1.5 max-h-40 overflow-auto rounded-lg border border-line bg-bg/60 p-2.5 font-mono text-[10.5px] leading-relaxed text-ink2 select-all">{setup?.firebaseStorageRules ?? ""}</pre>
    </div>
  {/if}

  <div class="rounded-lg border border-line bg-bg/40 px-3 py-2.5">
    <div class="flex items-center gap-1.5 text-[11.5px] font-semibold text-ink2">
      <ShieldCheck size={13} class="text-ok" /> Security notes
    </div>
    <ul class="mt-1.5 list-disc space-y-1 pl-4 text-[11px] leading-relaxed text-muted">
      {#each notes as note (note)}
        <li>{note}</li>
      {/each}
    </ul>
  </div>
</div>
