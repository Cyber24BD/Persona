import * as SyncService from "../../../bindings/persona/syncservice";
import type {
  GeneratedKey,
  PendingAttachment,
  ProviderConfigInput,
  Status,
  Summary,
} from "../../../bindings/persona/internal/backupsync/models";
import { onSync } from "../api/events";
import { errorMessage } from "../format";
import { toasts } from "../toast.svelte";

function emptySummary(): Summary {
  return {
    pushed: 0,
    pulled: 0,
    deleted: 0,
    conflicts: 0,
    blobsUploaded: 0,
    blobsDownloaded: 0,
    pendingAttachments: 0,
    skipped: 0,
    startedAt: "",
    finishedAt: "",
    retries: 0,
  };
}

export function syncSummaryText(s: Summary | null | undefined): string {
  if (!s) return "";
  const parts: string[] = [];
  if (s.pushed) parts.push(`${s.pushed} uploaded`);
  if (s.pulled) parts.push(`${s.pulled} downloaded`);
  if (s.deleted) parts.push(`${s.deleted} deleted`);
  if (s.conflicts) parts.push(`${s.conflicts} conflicts resolved`);
  if (s.blobsUploaded) parts.push(`${s.blobsUploaded} file${s.blobsUploaded === 1 ? "" : "s"} uploaded`);
  if (s.blobsDownloaded) parts.push(`${s.blobsDownloaded} file${s.blobsDownloaded === 1 ? "" : "s"} downloaded`);
  if (s.skipped) parts.push(`${s.skipped} skipped`);
  return parts.length ? parts.join(" · ") : "Everything is up to date";
}

class CloudSyncState {
  status = $state<Status | null>(null);
  pending = $state<PendingAttachment[]>([]);
  loading = $state(false);
  savingProvider = $state(false);
  generatingKey = $state(false);
  savingKey = $state(false);
  clearingKey = $state(false);
  testing = $state(false);
  syncingNow = $state(false);
  fetchingAttachments = $state(false);
  fetchingAttachmentId = $state<number | null>(null);
  error = $state("");
  generatedKey = $state<GeneratedKey | null>(null);

  // Provider form fields. Secret fields stay empty unless the user is typing
  // a new value; leaving them blank keeps the already stored secret.
  provider = $state<"supabase" | "firebase">("supabase");
  supabaseUrl = $state("");
  supabaseAnonKey = $state("");
  firebaseProjectId = $state("");
  firebaseBucket = $state("");
  firebaseApiKey = $state("");
  syncKeyInput = $state("");

  private initialized = false;

  applyStatus(st: Status) {
    this.status = st;
    if (!this.initialized) {
      this.initialized = true;
      this.provider = st.provider === "firebase" ? "firebase" : "supabase";
      this.supabaseUrl = st.supabaseUrl ?? "";
      this.firebaseProjectId = st.firebaseProjectId ?? "";
      this.firebaseBucket = st.firebaseBucket ?? "";
    }
  }

  syncNonSecretFields(st: Status) {
    this.supabaseUrl = st.supabaseUrl ?? "";
    this.firebaseProjectId = st.firebaseProjectId ?? "";
    this.firebaseBucket = st.firebaseBucket ?? "";
  }

  attachEvents(): () => void {
    return onSync((ev) => {
      if (ev.status) {
        this.applyStatus(ev.status);
      } else if (ev.action === "syncing" && this.status) {
        this.status = { ...this.status, syncing: true };
      }
      if (ev.action === "synced" || ev.action === "attachments") {
        void this.loadPending();
      }
      if (ev.action === "provider" || ev.action === "key" || ev.action === "options") {
        void this.loadPending();
      }
    });
  }

  async load() {
    this.loading = true;
    try {
      const [st, pending] = await Promise.all([
        SyncService.Status(),
        SyncService.PendingAttachments(),
      ]);
      this.applyStatus(st);
      this.pending = pending ?? [];
      this.error = "";
    } catch (e) {
      this.error = errorMessage(e);
    } finally {
      this.loading = false;
    }
  }

  async loadPending() {
    try {
      this.pending = (await SyncService.PendingAttachments()) ?? [];
    } catch {
      // Keep the previous list if the refresh fails.
    }
  }

  providerInput(): ProviderConfigInput {
    return {
      provider: this.provider,
      supabaseUrl: this.supabaseUrl.trim(),
      supabaseAnonKey: this.supabaseAnonKey.trim(),
      firebaseProjectId: this.firebaseProjectId.trim(),
      firebaseBucket: this.firebaseBucket.trim(),
      firebaseApiKey: this.firebaseApiKey.trim(),
    };
  }

  async saveProvider(): Promise<boolean> {
    if (this.savingProvider) return false;
    this.savingProvider = true;
    try {
      const st = await SyncService.SaveProvider(this.providerInput());
      this.applyStatus(st);
      this.syncNonSecretFields(st);
      this.supabaseAnonKey = "";
      this.firebaseApiKey = "";
      this.error = "";
      toasts.success("Cloud Sync provider saved");
      return true;
    } catch (e) {
      const msg = errorMessage(e);
      this.error = msg;
      toasts.error(msg);
      return false;
    } finally {
      this.savingProvider = false;
    }
  }

  async generateSyncKey(): Promise<boolean> {
    if (this.generatingKey) return false;
    this.generatingKey = true;
    try {
      const res = await SyncService.GenerateSyncKey();
      this.generatedKey = res;
      this.applyStatus(res.status);
      this.error = "";
      toasts.success("Sync Key created — copy it now");
      return true;
    } catch (e) {
      const msg = errorMessage(e);
      this.error = msg;
      toasts.error(msg);
      return false;
    } finally {
      this.generatingKey = false;
    }
  }

  async setSyncKey(): Promise<boolean> {
    if (this.savingKey) return false;
    const raw = this.syncKeyInput.trim();
    if (!raw) {
      toasts.error("Paste a Sync Key from your other device first");
      return false;
    }
    this.savingKey = true;
    try {
      const st = await SyncService.SetSyncKey(raw);
      this.applyStatus(st);
      this.syncKeyInput = "";
      this.generatedKey = null;
      this.error = "";
      toasts.success("Sync Key saved");
      return true;
    } catch (e) {
      const msg = errorMessage(e);
      this.error = msg;
      toasts.error(msg);
      return false;
    } finally {
      this.savingKey = false;
    }
  }

  async clearSyncKey(): Promise<boolean> {
    if (this.clearingKey) return false;
    this.clearingKey = true;
    try {
      const st = await SyncService.ClearSyncKey();
      this.applyStatus(st);
      this.generatedKey = null;
      this.error = "";
      toasts.success("Sync Key removed");
      return true;
    } catch (e) {
      const msg = errorMessage(e);
      this.error = msg;
      toasts.error(msg);
      return false;
    } finally {
      this.clearingKey = false;
    }
  }

  dismissGeneratedKey() {
    this.generatedKey = null;
  }

  async setEnabled(enabled: boolean) {
    try {
      const st = await SyncService.SetEnabled(enabled);
      this.applyStatus(st);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async setAutoSync(auto: boolean) {
    try {
      const st = await SyncService.SetAutoSync(auto);
      this.applyStatus(st);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async testConnection(): Promise<boolean> {
    if (this.testing) return false;
    this.testing = true;
    try {
      await SyncService.TestConnection();
      toasts.success("Connection works");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    } finally {
      this.testing = false;
    }
  }

  async syncNow(): Promise<Summary | null> {
    if (this.syncingNow) return null;
    this.syncingNow = true;
    try {
      const sum = await SyncService.SyncNow();
      await this.load();
      toasts.success("Cloud Sync complete — " + syncSummaryText(sum));
      return sum;
    } catch (e) {
      const msg = errorMessage(e);
      toasts.error(msg);
      await this.load();
      return null;
    } finally {
      this.syncingNow = false;
    }
  }

  async fetchAllAttachments(): Promise<boolean> {
    if (this.fetchingAttachments) return false;
    this.fetchingAttachments = true;
    try {
      const sum = await SyncService.FetchPendingAttachments();
      await this.load();
      const n = sum.blobsDownloaded;
      toasts.success(`Downloaded ${n} attachment file${n === 1 ? "" : "s"}`);
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      await this.load();
      return false;
    } finally {
      this.fetchingAttachments = false;
    }
  }

  async fetchAttachment(id: number): Promise<boolean> {
    if (this.fetchingAttachmentId != null || id <= 0) return false;
    this.fetchingAttachmentId = id;
    try {
      await SyncService.FetchAttachment(id);
      await this.load();
      toasts.success("Attachment downloaded");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      await this.load();
      return false;
    } finally {
      this.fetchingAttachmentId = null;
    }
  }
}

export const cloudSync = new CloudSyncState();
export { emptySummary };
