<script lang="ts">
  import { onMount } from "svelte";
  import Modal from "./Modal.svelte";
  import ConfirmDialog from "./ConfirmDialog.svelte";
  import * as NotesService from "../../../bindings/persona/notesservice";
  import type { ObsidianVault, ObsidianVaultInput, ObsidianSyncStats } from "../../../bindings/persona/internal/modules/notes/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { AlertTriangle, CircleCheck, FolderOpen, LoaderCircle, Plus, RefreshCw, Save, Trash2 } from "lucide-svelte";

  let {
    onclose,
    onsynced,
  }: {
    onclose: () => void;
    onsynced?: () => void | Promise<void>;
  } = $props();

  let vaults = $state<ObsidianVault[]>([]);
  let loading = $state(true);
  let error = $state("");
  let selectedId = $state<number | null>(null);
  let isNew = $state(false);
  let form = $state<ObsidianVaultInput>(blankForm());
  let saving = $state(false);
  let syncing = $state(false);
  let formError = $state("");
  let deleting = $state<ObsidianVault | null>(null);
  let deleteBusy = $state(false);

  const selected = $derived(vaults.find((v) => v.id === selectedId) ?? null);
  const savedForm = $derived(!isNew && form.id > 0 ? selected : null);

  function blankForm(): ObsidianVaultInput {
    return { id: 0, name: "", path: "", enabled: true, pushLocal: false };
  }

  function fromVault(v: ObsidianVault): ObsidianVaultInput {
    return { id: v.id, name: v.name, path: v.path, enabled: v.enabled, pushLocal: v.pushLocal };
  }

  async function load(selectId?: number) {
    loading = true;
    error = "";
    try {
      vaults = (await NotesService.ListObsidianVaults()) ?? [];
      if (vaults.length === 0) {
        isNew = true;
        selectedId = null;
        form = blankForm();
        return;
      }
      const target = selectId != null ? vaults.find((v) => v.id === selectId) : selectedId != null ? vaults.find((v) => v.id === selectedId) : null;
      const v = target ?? vaults[0];
      selectedId = v.id;
      isNew = false;
      form = fromVault(v);
    } catch (e) {
      error = errorMessage(e);
    } finally {
      loading = false;
    }
  }

  function selectVault(v: ObsidianVault) {
    selectedId = v.id;
    form = fromVault(v);
    isNew = false;
    formError = "";
  }

  function startNew() {
    selectedId = null;
    form = blankForm();
    isNew = true;
    formError = "";
  }

  function baseName(raw: string): string {
    const parts = raw.replace(/\\/g, "/").split("/").filter(Boolean);
    return parts[parts.length - 1] ?? "";
  }

  async function pickFolder() {
    try {
      const dir = await NotesService.PickObsidianVaultFolder();
      if (!dir) return;
      form.path = dir;
      if (!form.name.trim()) form.name = baseName(dir);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function saveVault(e?: Event) {
    e?.preventDefault();
    if (saving) return;
    if (!form.path.trim()) {
      formError = "Choose or enter an Obsidian vault folder first";
      return;
    }
    saving = true;
    formError = "";
    try {
      const saved = await NotesService.SaveObsidianVault({ ...form, name: form.name.trim(), path: form.path.trim() });
      toasts.success("Vault saved");
      isNew = false;
      await load(saved.id);
    } catch (err) {
      formError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  function summary(stats: ObsidianSyncStats | null | undefined): string {
    if (!stats) return "No sync yet";
    const parts: string[] = [];
    if (stats.pulled) parts.push(`${stats.pulled} pulled`);
    if (stats.updated) parts.push(`${stats.updated} updated`);
    if (stats.pushed) parts.push(`${stats.pushed} pushed`);
    if (stats.deletedLocal) parts.push(`${stats.deletedLocal} local deleted`);
    if (stats.deletedRemote) parts.push(`${stats.deletedRemote} vault deleted`);
    if (stats.renamed) parts.push(`${stats.renamed} renamed`);
    if (stats.conflicts) parts.push(`${stats.conflicts} conflict${stats.conflicts === 1 ? "" : "s"}`);
    if (stats.skipped) parts.push(`${stats.skipped} skipped`);
    return parts.length ? parts.join(" · ") : "Everything is in sync";
  }

  function when(iso: string): string {
    if (!iso) return "Never";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  async function syncNow() {
    const id = form.id || selectedId || 0;
    if (id <= 0) {
      formError = "Save this vault before syncing";
      return;
    }
    if (syncing) return;
    syncing = true;
    formError = "";
    try {
      const res = await NotesService.SyncObsidianVault(id);
      const idx = vaults.findIndex((v) => v.id === id);
      if (idx >= 0) {
        const next = [...vaults];
        next[idx] = res.vault;
        vaults = next;
      }
      toasts.success(`Obsidian sync: ${summary(res.stats)}`);
      const syncErrors = res.stats.errors ?? [];
      if (syncErrors.length > 0) {
        toasts.info(`${syncErrors.length} file${syncErrors.length === 1 ? "" : "s"} skipped — review the sync details`);
      }
      await onsynced?.();
      await load(id);
    } catch (e) {
      toasts.error(errorMessage(e));
      await load(id);
    } finally {
      syncing = false;
    }
  }

  async function confirmDelete() {
    if (!deleting || deleteBusy) return;
    deleteBusy = true;
    try {
      const name = deleting.name;
      await NotesService.DeleteObsidianVault(deleting.id);
      deleting = null;
      toasts.success(`Vault "${name}" removed — notes and files kept`);
      await load();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleteBusy = false;
    }
  }

  onMount(() => {
    void load();
  });
</script>

<Modal
  title="Obsidian vault sync"
  subtitle="Two-way sync between Persona notes and a local Obsidian vault folder. Imported notes keep their folder paths for round-tripping."
  onclose={onclose}
  wide
>
  <div class="space-y-3">
    <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2.5 text-[11px] leading-relaxed text-muted">
      Only Markdown files are synced (hidden folders like <span class="font-mono">.obsidian</span> are skipped, 5,000 files max, 2 MB per note). Local edits push to the vault; vault edits pull in; deletes propagate both ways; if both sides changed the newer version wins and is listed as a conflict. Attachments stay as links. On Android, use <span class="font-medium text-ink2">Import folder</span> for a one-way copy.
    </div>

    {#if loading}
      <div class="flex items-center justify-center gap-2 py-12 text-xs text-muted">
        <LoaderCircle size={15} class="animate-spin" /> Loading vaults…
      </div>
    {:else if error}
      <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</div>
    {:else}
      <div class="grid gap-3 sm:grid-cols-[190px_minmax(0,1fr)]">
        <div class="space-y-1.5">
          <div class="flex items-center justify-between gap-2 px-0.5">
            <span class="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Vaults</span>
            <button type="button" class="btn-ghost !h-7 !px-2 !text-[11px]" onclick={startNew}>
              <Plus size={12} /> Add
            </button>
          </div>
          {#if vaults.length === 0}
            <p class="rounded-lg border border-dashed border-line px-2.5 py-3 text-[11px] leading-relaxed text-muted">
              No vault connected yet. Choose your Obsidian vault folder to start syncing.
            </p>
          {:else}
            <div class="max-h-[44vh] space-y-1 overflow-y-auto pr-1">
              {#each vaults as v (v.id)}
                <button
                  type="button"
                  class="flex w-full items-start gap-2 rounded-lg border px-2.5 py-2 text-left transition
                    {selectedId === v.id && !isNew ? 'border-accent bg-accentsoft/60' : 'border-transparent hover:bg-surface2'}"
                  onclick={() => selectVault(v)}
                >
                  <span class="mt-1 h-2 w-2 shrink-0 rounded-full {v.enabled ? 'bg-ok' : 'bg-muted'}"></span>
                  <span class="min-w-0 flex-1">
                    <span class="block truncate text-[12px] font-semibold text-ink">{v.name || baseName(v.path)}</span>
                    <span class="block truncate font-mono text-[10px] text-muted" title={v.path}>{v.path}</span>
                    <span class="mt-0.5 block text-[10px] text-muted">Last sync: {when(v.lastSyncAt)}</span>
                  </span>
                </button>
              {/each}
            </div>
          {/if}
        </div>

        <div class="min-w-0 rounded-lg border border-line bg-surface2/20 p-3">
          <form class="space-y-3" onsubmit={saveVault}>
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-[13px] font-semibold text-ink">{isNew ? "Connect a vault" : "Vault settings"}</h3>
              {#if savedForm}<span class="chip {savedForm.enabled ? 'chip-ok' : 'chip-neutral'}">{savedForm.enabled ? "enabled" : "disabled"}</span>{/if}
            </div>
            {#if formError}
              <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{formError}</div>
            {/if}
            <div>
              <label class="label" for="vault-path">Vault folder path</label>
              <div class="flex flex-wrap gap-2">
                <input id="vault-path" class="input !h-9 min-w-[180px] flex-1 text-xs" bind:value={form.path} placeholder="C:\Users\you\Documents\MyVault" />
                <button type="button" class="btn-secondary !h-9 !px-2.5 !text-[11.5px]" onclick={() => void pickFolder()}>
                  <FolderOpen size={13} /> Browse
                </button>
              </div>
            </div>
            <div class="grid gap-3 sm:grid-cols-2">
              <div>
                <label class="label" for="vault-name">Display name</label>
                <input id="vault-name" class="input !h-9 text-xs" maxlength="120" bind:value={form.name} placeholder="Defaults to the folder name" />
              </div>
              <div class="flex flex-col justify-end gap-1.5 pb-1">
                <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[12px] text-ink2" title="Sync enabled vaults automatically every 5 minutes while Persona is running">
                  <input type="checkbox" bind:checked={form.enabled} /> Auto-sync every 5 minutes
                </label>
                <label class="flex min-h-8 cursor-pointer items-start gap-2 text-[12px] text-ink2" title="Create vault files for Persona notes not already linked to this vault">
                  <input type="checkbox" class="mt-1" bind:checked={form.pushLocal} />
                  <span>Push new Persona notes into this vault</span>
                </label>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-2 border-t border-line pt-3">
              <button type="submit" class="btn-accent !h-8 !px-3 !text-[11.5px]" disabled={saving || syncing}>
                {#if saving}<LoaderCircle size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
                {saving ? "Saving…" : isNew ? "Save vault" : "Save changes"}
              </button>
              {#if !isNew && savedForm}
                <button type="button" class="btn-secondary !h-8 !px-3 !text-[11.5px]" onclick={() => void syncNow()} disabled={syncing || saving}>
                  {#if syncing}<LoaderCircle size={13} class="animate-spin" />{:else}<RefreshCw size={13} />{/if}
                  {syncing ? "Syncing…" : "Sync now"}
                </button>
                <button type="button" class="btn-ghost !h-8 !px-2.5 !text-[11.5px] !text-bad hover:!bg-badsoft ml-auto" onclick={() => (deleting = savedForm)}>
                  <Trash2 size={13} /> Remove vault
                </button>
              {/if}
            </div>
          </form>

          {#if savedForm}
            <div class="mt-3 rounded-lg border border-line bg-surface px-3 py-2.5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Last sync</span>
                <span class="text-[11px] text-muted">{when(savedForm.lastSyncAt)}</span>
              </div>
              {#if savedForm.lastError}
                <p class="mt-1.5 flex gap-1.5 rounded-md border border-bad/25 bg-badsoft px-2 py-1.5 text-[11px] text-bad">
                  <AlertTriangle size={12} class="mt-0.5 shrink-0" /> <span>{savedForm.lastError}</span>
                </p>
              {/if}
              {#if savedForm.lastSyncAt}
                <div class="mt-2 flex flex-wrap items-center gap-1.5">
                  <span class="chip-neutral">{savedForm.lastStats.totalFiles} files scanned</span>
                  {#if savedForm.lastStats.pulled}<span class="chip-ok">{savedForm.lastStats.pulled} pulled</span>{/if}
                  {#if savedForm.lastStats.updated}<span class="chip-ok">{savedForm.lastStats.updated} updated</span>{/if}
                  {#if savedForm.lastStats.pushed}<span class="chip-accent">{savedForm.lastStats.pushed} pushed</span>{/if}
                  {#if savedForm.lastStats.deletedLocal}<span class="chip-warn">{savedForm.lastStats.deletedLocal} local deleted</span>{/if}
                  {#if savedForm.lastStats.deletedRemote}<span class="chip-warn">{savedForm.lastStats.deletedRemote} vault deleted</span>{/if}
                  {#if savedForm.lastStats.renamed}<span class="chip-neutral">{savedForm.lastStats.renamed} renamed</span>{/if}
                  {#if savedForm.lastStats.conflicts}<span class="chip-warn">{savedForm.lastStats.conflicts} conflict{savedForm.lastStats.conflicts === 1 ? "" : "s"}</span>{/if}
                  {#if savedForm.lastStats.skipped}<span class="chip-neutral">{savedForm.lastStats.skipped} skipped</span>{/if}
                </div>
                <p class="mt-1.5 text-[11px] text-muted">
                  {#if savedForm.lastStats.conflicts > 0}
                    Newest version was kept for: {savedForm.lastStats.conflictNotes?.join(", ") || "conflicting notes"}.
                  {:else}
                    <CircleCheck size={11} class="mr-1 inline text-ok" />{summary(savedForm.lastStats)}.
                  {/if}
                </p>
                {#if (savedForm.lastStats.errors ?? []).length > 0}
                  <ul class="mt-1.5 space-y-0.5 text-[10.5px] text-warn">
                    {#each (savedForm.lastStats.errors ?? []).slice(0, 5) as err (err)}
                      <li class="flex gap-1.5"><span class="shrink-0">•</span><span class="break-all">{err}</span></li>
                    {/each}
                    {#if (savedForm.lastStats.errors ?? []).length > 5}
                      <li>+{(savedForm.lastStats.errors ?? []).length - 5} more</li>
                    {/if}
                  </ul>
                {/if}
              {:else}
                <p class="mt-1.5 text-[11px] text-muted">Save the vault, then click Sync now to import and link Markdown files.</p>
              {/if}
            </div>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">{vaults.length} vault{vaults.length === 1 ? "" : "s"} configured</div>
    <div class="flex items-center gap-2">
      <button type="button" class="btn-ghost !h-8 !px-2.5 !text-[11.5px]" onclick={onclose}>Close</button>
    </div>
  {/snippet}
</Modal>

{#if deleting}
  <ConfirmDialog
    title="Remove Obsidian vault?"
    message={`Remove "${deleting.name}" from Persona sync? Your vault files and imported notes are kept, but the link between them is cleared.`}
    confirmLabel="Remove vault"
    busy={deleteBusy}
    danger
    onconfirm={confirmDelete}
    onclose={() => (deleting = null)}
  />
{/if}
