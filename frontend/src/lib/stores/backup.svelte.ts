import * as BackupService from "../../../bindings/persona/backupservice";
import type {
  BackupFile,
  Manifest,
  NotesExport,
  RestoreResult,
  Result,
  ScheduleSettings,
  Status,
} from "../../../bindings/persona/internal/backup/models";
import { errorMessage } from "../format";
import { toasts } from "../toast.svelte";

function defaultSchedule(): ScheduleSettings {
  return {
    folder: "",
    schedule: "off",
    time: "10:00",
    weekday: "sunday",
    retention: 10,
    lastBackupAt: "",
  };
}

class BackupState {
  status = $state<Status | null>(null);
  schedule = $state<ScheduleSettings>(defaultSchedule());
  backups = $state<BackupFile[]>([]);
  loading = $state(false);
  backingUp = $state(false);
  savingFolder = $state(false);
  savingSchedule = $state(false);
  exportingNotes = $state(false);
  error = $state("");
  lastResult = $state<Result | null>(null);
  notesExport = $state<NotesExport | null>(null);

  async load() {
    this.loading = true;
    try {
      const st = await BackupService.Status();
      this.status = st;
      this.schedule = { ...st.schedule };
      this.backups = st.backups ?? [];
      this.error = "";
    } catch (e) {
      this.error = errorMessage(e);
    } finally {
      this.loading = false;
    }
  }

  async pickFolder(): Promise<boolean> {
    try {
      const dir = await BackupService.PickFolder();
      if (!dir) return false;
      await this.load();
      toasts.success("Backup folder set");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    }
  }

  async saveFolder(dir: string): Promise<boolean> {
    this.savingFolder = true;
    try {
      await BackupService.SetFolder(dir);
      await this.load();
      toasts.success("Backup folder saved");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    } finally {
      this.savingFolder = false;
    }
  }

  async saveSchedule(): Promise<boolean> {
    this.savingSchedule = true;
    try {
      await BackupService.SetSchedule({
        ...this.schedule,
        time: (this.schedule.time || "10:00").slice(0, 5),
        retention: Number(this.schedule.retention) || 10,
      });
      await this.load();
      toasts.success("Backup schedule saved");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    } finally {
      this.savingSchedule = false;
    }
  }

  async backupNow(): Promise<Result | null> {
    if (this.backingUp) return null;
    this.backingUp = true;
    try {
      const res = await BackupService.BackupNow();
      this.lastResult = res;
      await this.load();
      toasts.success("Backup saved: " + res.fileName);
      return res;
    } catch (e) {
      toasts.error(errorMessage(e));
      return null;
    } finally {
      this.backingUp = false;
    }
  }

  async pickBackupFile(): Promise<string> {
    try {
      return (await BackupService.PickBackupFile()) ?? "";
    } catch (e) {
      toasts.error(errorMessage(e));
      return "";
    }
  }

  async validate(path: string): Promise<Manifest> {
    return await BackupService.ValidateBackup(path);
  }

  async restore(path: string): Promise<RestoreResult> {
    return await BackupService.RestoreBackup(path);
  }

  async exportNotes(): Promise<NotesExport | null> {
    if (this.exportingNotes) return null;
    this.exportingNotes = true;
    try {
      const res = await BackupService.ExportNotes();
      this.notesExport = res;
      toasts.success(`Exported ${res.count} note${res.count === 1 ? "" : "s"}`);
      return res;
    } catch (e) {
      toasts.error(errorMessage(e));
      return null;
    } finally {
      this.exportingNotes = false;
    }
  }
}

export const backup = new BackupState();
