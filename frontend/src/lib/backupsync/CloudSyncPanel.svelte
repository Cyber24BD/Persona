<script lang="ts">
  import { onMount } from "svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProviderSetup from "./ProviderSetup.svelte";
  import PendingAttachments from "./PendingAttachments.svelte";
  import { cloudSync, syncSummaryText } from "./state.svelte";
  import { toasts } from "../toast.svelte";
  import {
    Check,
    ClipboardCopy,
    CloudUpload,
    KeyRound,
    Loader2,
    RefreshCw,
    Save,
    ShieldCheck,
    Trash2,
    TriangleAlert,
    Wifi,
  } from "lucide-svelte";

  let confirmAction = $state<"generate" | "replace" | "clear" | null>(null);
  let copied = $state("");

  onMount(() => {
    void cloudSync.load();
  });

  const status = $derived(cloudSync.status);
  const configured = $derived(status?.configured ?? false);
  const providerConfigured = $derived(status?.providerConfigured ?? false);
  const keyBusy = $derived(
    cloudSync.generatingKey || cloudSync.savingKey || cloudSync.clearingKey,
  );
  const syncing = $derived(cloudSync.syncingNow || (status?.syncing ?? false));

  function when(iso: string): string {
    if (!iso) return "Never";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function shortValue(v: string): string {
    if (!v) return "—";
    return v.length > 16 ? `${v.slice(0, 12)}…` : v;
  }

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

  function requestGenerate() {
    if (status?.syncKeyConfigured) {
      confirmAction = "generate";
    } else {
      void cloudSync.generateSyncKey();
    }
  }

  function requestSetKey() {
    if (!cloudSync.syncKeyInput.trim()) {
      void cloudSync.setSyncKey();
      return;
    }
    if (status?.syncKeyConfigured) {
      confirmAction = "replace";
    } else {
      void cloudSync.setSyncKey();
    }
  }

  async function runConfirm() {
    const action = confirmAction;
    confirmAction = null;
    if (action === "generate") await cloudSync.generateSyncKey();
    else if (action === "replace") await cloudSync.setSyncKey();
    else if (action === "clear") await cloudSync.clearSyncKey();
  }

  const confirmMessage = $derived.by(() => {
    if (confirmAction === "generate") {
      return "Generate a new Sync Key? The current key is replaced and local sync mappings are reset, so all data is uploaded into a new sync space. Your other devices must enter the new key to sync with this device again.";
    }
    if (confirmAction === "replace") {
      return "Use this different Sync Key? The current key is replaced and local sync mappings are reset, so all data is uploaded into that key's sync space. Make sure the key is from another device you trust.";
    }
    if (confirmAction === "clear") {
      return "Remove the Sync Key from this device? Synced data stays on this device, but Cloud Sync stops and local sync mappings are cleared. You can enter the same key again later.";
    }
    return "";
  });

  const confirmLabel = $derived(
    confirmAction === "generate"
      ? "Generate new key"
      : confirmAction === "replace"
        ? "Use this key"
        : "Remove Sync Key",
  );
</script>

<div class="space-y-4">
  {#if cloudSync.generatedKey}
    <div class="rounded-xl border border-warn/35 bg-warnsoft px-4 py-3">
      <div class="flex flex-wrap items-start justify-between gap-2">
        <div class="min-w-0">
          <div class="flex items-center gap-1.5 text-xs font-semibold text-ink">
            <KeyRound size={14} class="text-warn" /> Your new Sync Key
          </div>
          <p class="mt-0.5 text-[11.5px] leading-relaxed text-ink2">
            Copy this key now and store it safely. It is shown only once; Persona cannot recover it.
          </p>
        </div>
        <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={() => cloudSync.dismissGeneratedKey()}>
          Dismiss
        </button>
      </div>
      <div class="mt-2 flex flex-wrap items-center gap-2">
        <code class="min-w-0 flex-1 select-all break-all rounded-lg border border-warn/30 bg-surface px-2.5 py-2 font-mono text-[12px] text-ink">{cloudSync.generatedKey.key}</code>
        <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => copy(cloudSync.generatedKey?.key ?? "", "key")}>
          {#if copied === "key"}<Check size={13} class="text-ok" />{:else}<ClipboardCopy size={13} />{/if}
          Copy key
        </button>
      </div>
    </div>
  {/if}

  <!-- Status and controls -->
  <div class="card p-4">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <div class="flex items-center gap-1.5">
          <CloudUpload size={16} class="text-teal" />
          <h3 class="text-[13px] font-semibold text-ink">Cloud Sync</h3>
          {#if status?.syncing || cloudSync.syncingNow}
            <span class="chip-info"><Loader2 size={10} class="animate-spin" /> syncing</span>
          {:else if configured}
            <span class="chip-ok"><Check size={10} /> ready</span>
          {:else}
            <span class="chip-neutral">setup needed</span>
          {/if}
        </div>
        <p class="mt-1 max-w-2xl text-xs leading-relaxed text-muted">
          Optional multi-device sync through Supabase or Firebase. Every row, setting and attachment is encrypted on this
          device with AES-256-GCM before upload, so the provider only stores ciphertext. Your existing local zip backups
          keep working independently.
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          class={status?.enabled ? "btn-primary !h-8 !px-3 !text-xs" : "btn-secondary !h-8 !px-3 !text-xs"}
          aria-pressed={status?.enabled ?? false}
          onclick={() => void cloudSync.setEnabled(!(status?.enabled ?? false))}
        >
          {status?.enabled ? "Sync enabled" : "Sync disabled"}
        </button>
        <button
          class={status?.autoSync ? "btn-primary !h-8 !px-3 !text-xs" : "btn-secondary !h-8 !px-3 !text-xs"}
          aria-pressed={status?.autoSync ?? false}
          onclick={() => void cloudSync.setAutoSync(!(status?.autoSync ?? false))}
        >
          Auto-sync {status?.autoSync ? "on" : "off"}
        </button>
        <button
          class="btn-accent !h-8 !px-3 !text-xs"
          onclick={() => void cloudSync.syncNow()}
          disabled={!configured || syncing}
        >
          {#if cloudSync.syncingNow}
            <Loader2 size={13} class="animate-spin" />
          {:else}
            <RefreshCw size={13} />
          {/if}
          Sync now
        </button>
        <button
          class="btn-secondary !h-8 !px-3 !text-xs"
          onclick={() => void cloudSync.testConnection()}
          disabled={!providerConfigured || cloudSync.testing}
        >
          {#if cloudSync.testing}
            <Loader2 size={13} class="animate-spin" />
          {:else}
            <Wifi size={13} />
          {/if}
          Test connection
        </button>
      </div>
    </div>

    {#if status?.lastError}
      <div class="mt-3 flex items-start gap-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-[11.5px] text-bad">
        <TriangleAlert size={14} class="mt-0.5 shrink-0" />
        <div class="min-w-0 break-words">
          <span class="font-semibold">Last sync error:</span> {status.lastError}
        </div>
      </div>
    {/if}

    <div class="mt-3 grid gap-2 text-[11.5px] text-muted sm:grid-cols-2 lg:grid-cols-4">
      <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">Last sync</div>
        <div class="mt-0.5 text-ink2">{when(status?.lastSyncAt ?? "")}</div>
        {#if status?.lastSyncAt}
          <div class="mt-0.5 text-[10.5px] text-muted">{syncSummaryText(status.lastSummary)}</div>
        {/if}
      </div>
      <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">Provider</div>
        <div class="mt-0.5 capitalize text-ink2">{status?.provider ?? "—"}</div>
        <div class="mt-0.5 text-[10.5px] text-muted">
          {providerConfigured ? "Credentials saved" : "Not configured"}
        </div>
      </div>
      <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">Sync space</div>
        <div class="mt-0.5 font-mono text-[10.5px] text-ink2" title={status?.spaceId ?? ""}>
          {shortValue(status?.spaceId ?? "")}
        </div>
        <div class="mt-0.5 text-[10.5px] text-muted">{status?.syncKeyConfigured ? "Key saved in keychain" : "No Sync Key"}</div>
      </div>
      <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
        <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">This device</div>
        <div class="mt-0.5 font-mono text-[10.5px] text-ink2" title={status?.deviceId ?? ""}>
          {shortValue(status?.deviceId ?? "")}
        </div>
        <div class="mt-0.5 text-[10.5px] text-muted">
          {status?.pendingAttachments ?? 0} file{status?.pendingAttachments === 1 ? "" : "s"} waiting
        </div>
      </div>
    </div>
    <p class="mt-2 text-[11px] text-muted">
      Automatic sync checks every {status?.autoSyncIntervalSeconds ?? 60} seconds while Persona is open and only runs when
      Cloud Sync is enabled, auto-sync is on and both the provider and Sync Key are set.
    </p>
  </div>

  <div class="grid gap-4 lg:grid-cols-2">
    <!-- Provider configuration -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <ShieldCheck size={15} class="text-teal" />
        <h3 class="text-[13px] font-semibold text-ink">Provider</h3>
        {#if providerConfigured}
          <span class="chip-ok">configured</span>
        {:else}
          <span class="chip-neutral">not configured</span>
        {/if}
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Choose Supabase or Firebase. Credentials are stored in your OS keychain (or local secure fallback), never in the
        database, logs or backups.
      </p>

      <div class="mt-3 inline-flex items-center gap-1 rounded-[9px] border border-line bg-surface2/70 p-1" role="group" aria-label="Sync provider">
        <button
          class="min-h-9 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {cloudSync.provider === 'supabase' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
          aria-pressed={cloudSync.provider === "supabase"}
          onclick={() => (cloudSync.provider = "supabase")}
        >Supabase</button>
        <button
          class="min-h-9 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {cloudSync.provider === 'firebase' ? 'bg-surface text-ink shadow-sm' : 'text-muted hover:text-ink'}"
          aria-pressed={cloudSync.provider === "firebase"}
          onclick={() => (cloudSync.provider = "firebase")}
        >Firebase</button>
      </div>

      {#if cloudSync.provider === "supabase"}
        <div class="mt-3 space-y-3">
          <div>
            <label class="label" for="sync-supabase-url">Supabase project URL</label>
            <input
              id="sync-supabase-url"
              class="input !h-9 font-mono !text-[11.5px]"
              type="url"
              placeholder="https://your-project.supabase.co"
              bind:value={cloudSync.supabaseUrl}
              spellcheck="false"
              autocomplete="off"
            />
          </div>
          <div>
            <label class="label" for="sync-supabase-key">Anon public key</label>
            <input
              id="sync-supabase-key"
              class="input !h-9 font-mono !text-[11.5px]"
              type="password"
              placeholder={status?.supabaseKeyConfigured ? "Saved — leave blank to keep" : "Paste the anon public key"}
              bind:value={cloudSync.supabaseAnonKey}
              spellcheck="false"
              autocomplete="new-password"
            />
            <p class="mt-1 text-[11px] text-muted">Use the anon public key, never the service_role key.</p>
          </div>
        </div>
      {:else}
        <div class="mt-3 space-y-3">
          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label class="label" for="sync-firebase-project">Project ID</label>
              <input
                id="sync-firebase-project"
                class="input !h-9 font-mono !text-[11.5px]"
                type="text"
                placeholder="your-project-id"
                bind:value={cloudSync.firebaseProjectId}
                spellcheck="false"
                autocomplete="off"
              />
            </div>
            <div>
              <label class="label" for="sync-firebase-bucket">Storage bucket</label>
              <input
                id="sync-firebase-bucket"
                class="input !h-9 font-mono !text-[11.5px]"
                type="text"
                placeholder="your-project-id.appspot.com"
                bind:value={cloudSync.firebaseBucket}
                spellcheck="false"
                autocomplete="off"
              />
            </div>
          </div>
          <div>
            <label class="label" for="sync-firebase-key">Web API key</label>
            <input
              id="sync-firebase-key"
              class="input !h-9 font-mono !text-[11.5px]"
              type="password"
              placeholder={status?.firebaseApiKeyConfigured ? "Saved — leave blank to keep" : "Paste the Firebase Web API key"}
              bind:value={cloudSync.firebaseApiKey}
              spellcheck="false"
              autocomplete="new-password"
            />
            <p class="mt-1 text-[11px] text-muted">Anonymous authentication must be enabled in Firebase.</p>
          </div>
        </div>
      {/if}

      <div class="mt-3 flex flex-wrap items-center gap-2">
        <button
          class="btn-primary !h-8 !px-3 !text-xs"
          onclick={() => void cloudSync.saveProvider()}
          disabled={cloudSync.savingProvider}
        >
          {#if cloudSync.savingProvider}
            <Loader2 size={13} class="animate-spin" />
          {:else}
            <Save size={13} />
          {/if}
          Save provider
        </button>
      </div>
      <p class="mt-2 text-[11px] leading-relaxed text-muted">
        Changing the provider, project or URL starts a new sync target: Persona keeps your local data and clears local
        sync mappings so everything uploads fresh.
      </p>
    </div>

    <!-- Sync Key -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <KeyRound size={15} class="text-rose" />
        <h3 class="text-[13px] font-semibold text-ink">Sync Key</h3>
        {#if status?.syncKeyConfigured}
          <span class="chip-ok">saved</span>
        {:else}
          <span class="chip-neutral">not set</span>
        {/if}
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        One user-held key encrypts and identifies your sync space. Create it on your first device, then enter the same key
        on your other devices. It is never sent to the provider or stored in the database.
      </p>

      <div class="mt-3 space-y-2.5">
        <div class="flex flex-wrap items-center gap-2">
          <button
            class="btn-secondary !h-8 !px-3 !text-xs"
            onclick={requestGenerate}
            disabled={keyBusy}
          >
            {#if cloudSync.generatingKey}
              <Loader2 size={13} class="animate-spin" />
            {:else}
              <KeyRound size={13} />
            {/if}
            {status?.syncKeyConfigured ? "Generate new Sync Key" : "Generate Sync Key"}
          </button>
          {#if status?.syncKeyConfigured}
            <button
              class="btn-danger !h-8 !px-3 !text-xs"
              onclick={() => (confirmAction = "clear")}
              disabled={keyBusy}
            >
              {#if cloudSync.clearingKey}
                <Loader2 size={13} class="animate-spin" />
              {:else}
                <Trash2 size={13} />
              {/if}
              Clear key
            </button>
          {/if}
        </div>

        <div class="border-t border-line pt-2.5">
          <label class="label" for="sync-key-input">Use a Sync Key from another device</label>
          <div class="flex flex-wrap items-center gap-2">
            <input
              id="sync-key-input"
              class="input !h-9 min-w-[220px] flex-1 font-mono !text-[11.5px]"
              type="password"
              placeholder="PSK1-XXXX-XXXX-XXXX-XXXX"
              bind:value={cloudSync.syncKeyInput}
              spellcheck="false"
              autocomplete="off"
            />
            <button
              class="btn-secondary !h-8 !px-3 !text-xs"
              onclick={requestSetKey}
              disabled={keyBusy || !cloudSync.syncKeyInput.trim()}
            >
              {#if cloudSync.savingKey}
                <Loader2 size={13} class="animate-spin" />
              {:else}
                <Check size={13} />
              {/if}
              Use this key
            </button>
          </div>
          <p class="mt-1 text-[11px] text-muted">
            The full key is required. It looks like PSK1-XXXX-XXXX-XXXX-XXXX.
          </p>
        </div>
      </div>
    </div>
  </div>

  <div class="grid gap-4 lg:grid-cols-2">
    <div class="card p-4">
      <ProviderSetup setup={status?.setup} />
    </div>
    <div class="space-y-4">
      <PendingAttachments />
      <div class="card p-4">
        <div class="flex items-center gap-1.5">
          <ShieldCheck size={15} class="text-ok" />
          <h3 class="text-[13px] font-semibold text-ink">What syncs</h3>
        </div>
        <p class="mt-1 text-xs leading-relaxed text-muted">
          All user data and non-secret settings sync: projects, tasks, habits, notes, skills, schedule, business,
          whiteboards, AI chats and settings. Attachment metadata syncs immediately and files download on demand.
        </p>
        <p class="mt-2 text-[11px] leading-relaxed text-muted">
          Never synced: API keys, provider credentials, MCP secrets, the local backup folder/schedule, sync configuration,
          activity/audit logs, schema metadata and this device's IDs. Conflict resolution prefers the newest edit per
          item (last-writer-wins with a deterministic tie-breaker); deletes sync as tombstones across devices.
        </p>
      </div>
    </div>
  </div>
</div>

{#if confirmAction}
  <ConfirmDialog
    title={confirmAction === "clear" ? "Remove Sync Key?" : "Change Sync Key?"}
    message={confirmMessage}
    confirmLabel={confirmLabel}
    danger={true}
    busy={keyBusy}
    onconfirm={() => void runConfirm()}
    onclose={() => {
      if (!keyBusy) confirmAction = null;
    }}
  />
{/if}
