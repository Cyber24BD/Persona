import * as AnalysisService from "../../../bindings/persona/analysisservice";
import type { Analysis, Report, ReportSettings } from "../../../bindings/persona/internal/analysis/models";
import { onAnalysisSignal } from "../api/events";
import { errorMessage } from "../format";
import { toasts } from "../toast.svelte";

class AnalysisState {
  // Analysis screen
  preset = $state("30d");
  from = $state("");
  to = $state("");
  data = $state<Analysis | null>(null);
  loading = $state(false);
  error = $state("");

  // Updates screen
  reports = $state<Report[]>([]);
  schedule = $state<ReportSettings | null>(null);
  generating = $state<string | null>(null);
  exportPaths = $state<Record<number, string>>({});
  summaryErrors = $state<Record<number, string>>({});

  attachEvents(): () => void {
    return onAnalysisSignal("analysis:reports", () => {
      void this.loadReports();
    });
  }

  async loadAnalysis() {
    this.loading = true;
    try {
      this.data = await AnalysisService.GetAnalysis(this.preset, this.from, this.to);
      this.error = "";
    } catch (e) {
      this.error = errorMessage(e);
    } finally {
      this.loading = false;
    }
  }

  async setPreset(preset: string) {
    this.preset = preset;
    if (preset !== "custom") {
      this.from = "";
      this.to = "";
      await this.loadAnalysis();
    }
  }

  async loadReports() {
    try {
      this.reports = (await AnalysisService.ListReports(100)) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadSchedule() {
    try {
      this.schedule = await AnalysisService.GetSchedule();
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async saveSchedule(next: ReportSettings): Promise<boolean> {
    try {
      await AnalysisService.SetSchedule(next);
      this.schedule = next;
      toasts.success("Report schedule saved");
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    }
  }

  async generate(kind: "daily" | "weekly", useAI: boolean): Promise<Report | null> {
    if (this.generating) return null;
    this.generating = kind;
    try {
      const report = await AnalysisService.GenerateReport(kind, useAI);
      if (report.summaryError) {
        this.summaryErrors = { ...this.summaryErrors, [report.id]: report.summaryError };
        toasts.info("Report saved. AI summary failed: " + report.summaryError);
      } else {
        const next = { ...this.summaryErrors };
        delete next[report.id];
        this.summaryErrors = next;
        toasts.success(kind === "daily" ? "Daily report ready" : "Weekly report ready");
      }
      await this.loadReports();
      return report;
    } catch (e) {
      toasts.error(errorMessage(e));
      return null;
    } finally {
      this.generating = null;
    }
  }

  async exportReport(id: number) {
    try {
      const path = await AnalysisService.ExportReport(id);
      this.exportPaths = { ...this.exportPaths, [id]: path };
      toasts.success("Markdown saved to " + path);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }
}

export const analysis = new AnalysisState();
