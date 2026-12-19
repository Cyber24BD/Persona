<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import { backup } from "../stores/backup.svelte";
  import { app } from "../stores/app.svelte";
  import CloudSyncPanel from "../backupsync/CloudSyncPanel.svelte";
  import type { Manifest, RestoreResult } from "../../../bindings/persona/internal/backup/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Archive,
    CalendarClock,
    CheckCircle2,
    CloudUpload,
    Download,
    FileArchive,
    FolderOpen,
    HardDriveDownload,
    History,
    Loader2,
    RefreshCw,
    RotateCcw,
    Save,
    ShieldCheck,
    TriangleAlert,
    Upload,
  } from "lucide-svelte";

  const weekdays = ["sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"];

  let pendingPath = $state("");
  let pendingManifest = $state<Manifest | null>(null);
  let validating = $state(false);
  let restoring = $state(false);
  let restored = $state<RestoreResult | null>(null);

  onMount(() => {
    void backup.load();
  });

  const folderSet = $derived(backup.schedule.folder.trim() !== "");
  const isAndroid = $derived(app.status?.platform === "android");
  const busy = $derived(backup.backingUp || restoring || validating);

  function when(iso: string): string {
    if (!iso) return "Never";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  function size(bytes: number): string {
    if (!bytes || bytes < 1024) return `${bytes || 0} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  function shortHash(hash: string): string {
    return hash ? `${hash.slice(0, 12)}…` : "—";
  }

  function rowSummary(m: Manifest): string {
    const entries = Object.entries(m.rowCounts ?? {})
      .map(([name, n]) => [name, n ?? 0] as const)
      .filter(([, n]) => n > 0);
    if (entries.length === 0) return "No records";
    return entries.map(([name, n]) => `${name}: ${n}`).join(" · ");
  }

  function restoreMessage(m: Manifest, path: string): string {
    const name = path.split(/[\\/]/).pop() || path;
    return `Restore "${name}"? This replaces ALL current data in Persona: tasks, projects, notes, habits, settings, attachments and more. A safety backup of your current data is made first.

Backup made: ${when(m.createdAt)} · Persona ${m.appVersion} · schema ${m.schemaVersion}
Contents: ${m.attachmentCount} attachment${m.attachmentCount === 1 ? "" : "s"} · ${rowSummary(m)}
Database SHA-256: ${shortHash(m.databaseSha256)}

Persona reloads after the restore.`;
  }

  async function prepareRestore(path: string) {
    const trimmed = path.trim();
    if (!trimmed || validating) return;
    validating = true;
    try {
      const manifest = await backup.validate(trimmed);
      pendingPath = trimmed;
      pendingManifest = manifest;
      restored = null;
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      validating = false;
    }
  }

  async function chooseBackupFile() {
    const path = await backup.pickBackupFile();
    if (path) await prepareRestore(path);
  }

  async function confirmRestore() {
    if (!pendingPath || restoring) return;
    restoring = true;
    try {
      const res = await backup.restore(pendingPath);
      restored = res;
      pendingPath = "";
      pendingManifest = null;
      toasts.success("Restore complete. Reloading Persona…");
      setTimeout(() => {
        window.location.reload();
      }, 1200);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      restoring = false;
    }
  }

  async function saveFolder() {
    await backup.saveFolder(backup.schedule.folder);
  }
</script>

<PageHeader
  eyebrow="System"
  title="Backup & Data"
  subtitle="Back up everything to one zip file in a folder you choose: the database, attachments and your non-secret settings. Restore from any backup, export notes as Markdown, or sync devices through Supabase or Firebase."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void backup.load()} disabled={backup.loading}>
      <RefreshCw size={15} class={backup.loading ? "animate-spin" : ""} /> Refresh
    </button>
    <button class="btn-accent" onclick={() => void backup.backupNow()} disabled={!folderSet || busy}>
      {#if backup.backingUp}<Loader2 size={15} class="animate-spin" />{:else}<CloudUpload size={15} />{/if}
      Backup now
    </button>
  {/snippet}
</PageHeader>

{#if backup.error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{backup.error}</div>
{/if}

{#if restored}
  <div class="mb-4 flex items-start gap-2.5 rounded-xl border border-ok/30 bg-oksoft px-4 py-3 text-xs text-ink2">
    <CheckCircle2 size={16} class="mt-0.5 shrink-0 text-ok" />
    <div class="min-w-0">
      <div class="font-semibold text-ink">Data restored</div>
      <div class="mt-0.5">Persona is reloading. Your pre-restore data is saved in a safety backup:</div>
      <div class="mt-1 break-all font-mono text-[11px] text-muted">{restored.safetyBackup}</div>
    </div>
  </div>
{/if}

<CloudSyncPanel />

<div class="mt-4 grid gap-4 lg:grid-cols-[minmax(0,400px)_minmax(0,1fr)]">
  <!-- Left column: folder, schedule, notes export -->
  <div class="space-y-4">
    <!-- Folder target -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <HardDriveDownload size={15} class="text-teal" />
        <h3 class="text-[13px] font-semibold text-ink">Backup folder</h3>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        {#if isAndroid}
          On Android, backups are stored in Persona's app folder on this device. Use the button below to set it; you can restore any
          backup zip you pick from device storage.
        {:else}
          Every backup is one zip file in this folder. Pick any folder, including a Google Drive, Dropbox or OneDrive folder that syncs to the cloud.
        {/if}
      </p>
      <label class="label mt-3" for="backup-folder">Folder path</label>
      <input
        id="backup-folder"
        class="input font-mono !text-[11.5px]"
        type="text"
        aria-label="Backup folder path"
        placeholder="No backup folder chosen"
        bind:value={backup.schedule.folder}
        spellcheck="false"
      />
      <div class="mt-2.5 flex flex-wrap gap-2">
        <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void backup.pickFolder()} disabled={backup.savingFolder || backup.loading}>
          <FolderOpen size={13} /> {isAndroid ? "Use app folder" : "Choose folder…"}
        </button>
        <button class="btn-primary !h-8 !px-3 !text-xs" onclick={() => void saveFolder()} disabled={backup.savingFolder}>
          {#if backup.savingFolder}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
          Save folder
        </button>
      </div>
      <div class="mt-3 grid gap-2 text-[11.5px] text-muted sm:grid-cols-2">
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">Last backup</div>
          <div class="mt-0.5 text-ink2">{when(backup.schedule.lastBackupAt)}</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
          <div class="text-[10px] font-semibold uppercase tracking-[0.08em]">This app</div>
          <div class="mt-0.5 text-ink2">v{backup.status?.appVersion ?? "—"} · schema {backup.status?.schemaVersion ?? "—"}</div>
        </div>
      </div>
      <div class="mt-2 truncate font-mono text-[10.5px] text-muted" title={backup.status?.dataDir ?? ""}>
        Data folder: {backup.status?.dataDir ?? "—"}
      </div>
    </div>

    <!-- Schedule -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <CalendarClock size={15} class="text-teal" />
        <h3 class="text-[13px] font-semibold text-ink">Schedule</h3>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Automatic backups run while Persona is open. Old backups are removed by retention, and only Persona backup files are touched.
      </p>
      <div class="mt-3 space-y-3">
        <div>
          <label class="label" for="backup-schedule">When to back up</label>
          <select id="backup-schedule" class="input !h-9 !text-xs" bind:value={backup.schedule.schedule}>
            <option value="off">Off — manual backups only</option>
            <option value="on_start">On app start, if the last backup is older than 24 hours</option>
            <option value="daily">Daily at a set time</option>
            <option value="weekly">Weekly on a set day and time</option>
          </select>
        </div>
        {#if backup.schedule.schedule === "daily" || backup.schedule.schedule === "weekly"}
          <div class="flex flex-wrap items-end gap-2">
            {#if backup.schedule.schedule === "weekly"}
              <div>
                <label class="label" for="backup-weekday">Day</label>
                <select id="backup-weekday" class="input !h-9 !w-auto text-xs capitalize" aria-label="Backup weekday" bind:value={backup.schedule.weekday}>
                  {#each weekdays as d (d)}
                    <option value={d} class="capitalize">{d}</option>
                  {/each}
                </select>
              </div>
            {/if}
            <div>
              <label class="label" for="backup-time">Time</label>
              <input id="backup-time" class="input !h-9 !w-auto text-xs" type="time" aria-label="Backup time" bind:value={backup.schedule.time} />
            </div>
          </div>
        {/if}
        <div>
          <label class="label" for="backup-retention">Keep newest backups</label>
          <input
            id="backup-retention"
            class="input !h-9 !w-28 text-xs"
            type="number"
            aria-label="Keep newest backups"
            min="1"
            max="100"
            step="1"
            bind:value={backup.schedule.retention}
          />
          <p class="mt-1 text-[11px] text-muted">Older persona-backup zip files in the folder are deleted. Safety backups and other files stay.</p>
        </div>
        <button class="btn-primary !h-8 !px-3 !text-xs" onclick={() => void backup.saveSchedule()} disabled={backup.savingSchedule}>
          {#if backup.savingSchedule}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
          Save schedule
        </button>
      </div>
    </div>

    <!-- Notes Markdown export -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <Download size={15} class="text-rose" />
        <h3 class="text-[13px] font-semibold text-ink">Export notes as Markdown</h3>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Write every active note to one zip of .md files inside the exports folder. Brainstorm ideas are added as a list.
      </p>
      <button class="btn-secondary mt-3 !h-8 !px-3 !text-xs" onclick={() => void backup.exportNotes()} disabled={backup.exportingNotes}>
        {#if backup.exportingNotes}<Loader2 size={13} class="animate-spin" />{:else}<Download size={13} />{/if}
        Export notes (.zip)
      </button>
      {#if backup.notesExport}
        <div class="mt-2.5 rounded-lg border border-line bg-bg/40 px-3 py-2 text-[11.5px]">
          <div class="flex items-center gap-1.5 text-ink2">
            <CheckCircle2 size={12} class="text-ok" />
            {backup.notesExport.count} note{backup.notesExport.count === 1 ? "" : "s"} exported to
          </div>
          <div class="mt-1 break-all font-mono text-[10.5px] text-muted">{backup.notesExport.path}</div>
        </div>
      {/if}
    </div>
  </div>

  <!-- Right column: backups + restore -->
  <div class="space-y-4">
    {#if backup.lastResult}
      <div class="card flex items-start gap-2.5 border-ok/30 bg-oksoft p-3.5">
        <ShieldCheck size={16} class="mt-0.5 shrink-0 text-ok" />
        <div class="min-w-0 text-xs">
          <div class="font-semibold text-ink">Backup saved: {backup.lastResult.fileName}</div>
          <div class="mt-0.5 text-muted">
            {size(backup.lastResult.sizeBytes)} · {backup.lastResult.manifest.attachmentCount} attachments ·
            {shortHash(backup.lastResult.manifest.databaseSha256)}
            {#if backup.lastResult.removed > 0} · removed {backup.lastResult.removed} old backup{backup.lastResult.removed === 1 ? "" : "s"}{/if}
          </div>
          <div class="mt-1 break-all font-mono text-[10.5px] text-muted">{backup.lastResult.path}</div>
        </div>
      </div>
    {/if}

    <!-- Backups in folder -->
    <div class="card p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-1.5">
          <History size={15} class="text-teal" />
          <h3 class="text-[13px] font-semibold text-ink">Backups in folder</h3>
        </div>
        <div class="flex items-center gap-2">
          <span class="chip-neutral">{backup.backups.length} file{backup.backups.length === 1 ? "" : "s"}</span>
          <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void chooseBackupFile()} disabled={busy}>
            {#if validating}<Loader2 size={13} class="animate-spin" />{:else}<Upload size={13} />{/if}
            Restore from file…
          </button>
        </div>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-muted">
        Restoring checks the zip contents, the database checksum and the schema version before anything changes.
      </p>

      {#if !folderSet}
        <div class="mt-4 rounded-xl border border-dashed border-line bg-bg/40 p-8 text-center">
          <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-tealsoft text-teal"><Archive size={20} /></div>
          <h3 class="mt-3 text-sm font-semibold text-ink">No backup folder yet</h3>
          <p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-muted">
            Choose a folder on the left to start. You can also restore an existing backup zip from any location with “Restore from file…”.
          </p>
        </div>
      {:else if backup.backups.length === 0}
        <div class="mt-4 rounded-xl border border-dashed border-line bg-bg/40 p-8 text-center">
          <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-tealsoft text-teal"><CloudUpload size={20} /></div>
          <h3 class="mt-3 text-sm font-semibold text-ink">No backups in this folder</h3>
          <p class="mx-auto mt-1 max-w-sm text-xs leading-relaxed text-muted">
            Use “Backup now” to write the first zip backup to this folder.
          </p>
        </div>
      {:else}
        <div class="mt-3 divide-y divide-line overflow-hidden rounded-xl border border-line">
          {#each backup.backups as b (b.name)}
            <div class="flex flex-wrap items-center gap-3 px-3 py-2.5">
              <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {b.safety ? 'bg-warnsoft text-warn' : 'bg-tealsoft text-teal'}">
                <FileArchive size={15} />
              </div>
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="truncate font-mono text-[12px] font-medium text-ink">{b.name}</span>
                  {#if b.safety}<span class="chip-warn"><TriangleAlert size={10} /> safety</span>{/if}
                </div>
                <div class="mt-0.5 text-[11px] text-muted">{size(b.sizeBytes)} · {when(b.modifiedAt)}</div>
              </div>
              <button
                class="btn-secondary !h-8 !px-3 !text-[11px]"
                onclick={() => void prepareRestore(b.path)}
                disabled={busy}
              >
                <RotateCcw size={12} /> Restore
              </button>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <!-- What is in a backup -->
    <div class="card p-4">
      <div class="flex items-center gap-1.5">
        <ShieldCheck size={15} class="text-teal" />
        <h3 class="text-[13px] font-semibold text-ink">What is in a backup zip</h3>
      </div>
      <div class="mt-3 grid gap-2 text-xs sm:grid-cols-2">
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="font-medium text-ink">manifest.json</div>
          <div class="mt-0.5 text-[11px] leading-relaxed text-muted">App version, schema version, time, rows per module, attachment count, database checksum.</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="font-medium text-ink">persona.db</div>
          <div class="mt-0.5 text-[11px] leading-relaxed text-muted">A consistent snapshot of the database, made with SQLite VACUUM INTO.</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="font-medium text-ink">attachments/</div>
          <div class="mt-0.5 text-[11px] leading-relaxed text-muted">All stored attachment files, with their folders.</div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 px-3 py-2">
          <div class="font-medium text-ink">settings.json</div>
          <div class="mt-0.5 text-[11px] leading-relaxed text-muted">Your preferences. API keys, tokens and passwords never go in a backup.</div>
        </div>
      </div>
    </div>
  </div>
</div>

{#if pendingManifest && pendingPath}
  <ConfirmDialog
    title="Restore this backup?"
    message={restoreMessage(pendingManifest, pendingPath)}
    confirmLabel="Replace all data and restore"
    danger={true}
    busy={restoring}
    onconfirm={() => void confirmRestore()}
    onclose={() => {
      if (!restoring) {
        pendingPath = "";
        pendingManifest = null;
      }
    }}
  />
{/if}
