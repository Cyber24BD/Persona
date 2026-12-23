import { Events } from "@wailsio/runtime";

export interface ChangedEvent {
  module: string;
  action: string;
  ids: number[] | null;
}

export interface ReminderEvent {
  module: string;
  entityId: number;
  title: string;
  message: string;
  dueDate: string;
  dueTime: string;
}

// onChanged subscribes to backend data change events. It is safe outside the
// Wails runtime (for example in a plain browser preview).
export function onChanged(cb: (e: ChangedEvent) => void): () => void {
  try {
    return Events.On("persona:changed", (ev) => {
      const data = ev?.data as ChangedEvent | null | undefined;
      if (data && typeof data.module === "string") cb(data);
    });
  } catch {
    return () => {};
  }
}

export function onReminder(cb: (e: ReminderEvent) => void): () => void {
  try {
    return Events.On("reminder:fired", (ev) => {
      const data = ev?.data as ReminderEvent | null | undefined;
      if (data && typeof data.title === "string") cb(data);
    });
  } catch {
    return () => {};
  }
}

// --- AI events ---

export interface AiDeltaEvent {
  sessionId: number;
  delta: string;
  kind: string;
}

export interface AiDoneEvent {
  sessionId: number;
  stopped: boolean;
  error: string;
}

export interface AiToolEvent {
  sessionId: number;
  toolName: string;
  status: string;
  message: string;
}

export interface AiApprovalEvent {
  callId: string;
  sessionId: number;
  toolName: string;
  module: string;
  kind: string;
  summary: string;
  args: unknown;
  before: unknown;
}

function onAiEvent<T>(name: string, cb: (data: T) => void): () => void {
  try {
    return Events.On(name, (ev) => {
      const data = ev?.data as T | null | undefined;
      if (data !== null && data !== undefined) cb(data);
    });
  } catch {
    return () => {};
  }
}

export function onAiDelta(cb: (e: AiDeltaEvent) => void): () => void {
  return onAiEvent<AiDeltaEvent>("ai:delta", (e) => {
    if (e && typeof e.delta === "string") cb(e);
  });
}

export function onAiDone(cb: (e: AiDoneEvent) => void): () => void {
  return onAiEvent<AiDoneEvent>("ai:done", (e) => {
    if (e && typeof e.sessionId === "number") cb(e);
  });
}

export function onAiTool(cb: (e: AiToolEvent) => void): () => void {
  return onAiEvent<AiToolEvent>("ai:tool", (e) => {
    if (e && typeof e.toolName === "string") cb(e);
  });
}

export function onAiApproval(cb: (e: AiApprovalEvent) => void): () => void {
  return onAiEvent<AiApprovalEvent>("ai:approval", (e) => {
    if (e && typeof e.callId === "string") cb(e);
  });
}

// onAiSignal fires when providers, sessions, tools or the audit log change.
export function onAiSignal(name: "ai:providers" | "ai:sessions" | "ai:audit" | "ai:tools", cb: () => void): () => void {
  return onAiEvent<unknown>(name, () => cb());
}

// onMcpSignal fires when MCP servers or the call log change.
export function onMcpSignal(name: "mcp:servers" | "mcp:calls", cb: () => void): () => void {
  return onAiEvent<unknown>(name, () => cb());
}

// --- Desktop shell events ---

export interface UpdateAvailableEvent {
  updateAvailable: boolean;
  currentVersion: string;
  latestVersion: string;
  releaseUrl: string;
  downloadUrl: string;
  assetName: string;
  notes: string;
}

// onAppQuickCapture fires when the system tray or global hotkey asks for the
// Quick Capture bar (desktop only).
export function onAppQuickCapture(cb: () => void): () => void {
  return onAiEvent<unknown>("app:quick-capture", () => cb());
}

// --- Android share sheet & home-screen widgets ---

export interface AndroidWidgetActionEvent {
  action: string;
}

/** Fires when another Android app shares text/URLs into Persona. */
export function onAndroidShareReceived(cb: () => void): () => void {
  return onAiEvent<unknown>("android:ShareReceived", () => cb());
}

/** Fires when a home-screen widget opens Quick Capture or a screen. */
export function onAndroidWidgetAction(cb: (e: AndroidWidgetActionEvent) => void): () => void {
  return onAiEvent<AndroidWidgetActionEvent>("android:WidgetAction", (e) => {
    if (e && typeof e.action === "string") cb(e);
  });
}

export type AndroidVoiceStatus = "result" | "partial" | "error" | "end";

export interface AndroidVoiceResultEvent {
  status: AndroidVoiceStatus;
  transcript: string;
  error: string;
}

/** Fires for Android native speech recognition results, partials, errors and end. */
export function onAndroidVoiceResult(cb: (e: AndroidVoiceResultEvent) => void): () => void {
  return onAiEvent<AndroidVoiceResultEvent>("android:VoiceResult", (raw) => {
    if (!raw || typeof raw !== "object") return;
    const status = (raw as { status?: unknown }).status;
    if (status !== "result" && status !== "partial" && status !== "error" && status !== "end") return;
    const transcript = typeof (raw as { transcript?: unknown }).transcript === "string" ? (raw as { transcript: string }).transcript : "";
    const error = typeof (raw as { error?: unknown }).error === "string" ? (raw as { error: string }).error : "";
    cb({ status, transcript, error });
  });
}

// onUpdateAvailable fires when the startup update check finds a newer release.
export function onUpdateAvailable(cb: (info: UpdateAvailableEvent) => void): () => void {
  return onAiEvent<UpdateAvailableEvent>("app:update-available", (info) => {
    if (info && typeof info.latestVersion === "string") cb(info);
  });
}

// onAnalysisSignal fires when reports or the report schedule change.
export function onAnalysisSignal(name: "analysis:reports", cb: () => void): () => void {
  return onAiEvent<unknown>(name, () => cb());
}

// --- AI automations ---

export interface AutomationRunEventRun {
  id: number;
  automationId: number;
  automationName: string;
  trigger: string;
  status: string;
  outputMd: string;
  error: string;
  toolCalls: number;
  runDate: string;
  startedAt: string;
  finishedAt: string;
  acknowledged: boolean;
}

export interface AutomationResultEvent {
  run: AutomationRunEventRun;
  automationId: number;
  automationName: string;
  deliverNotification: boolean;
  deliverToday: boolean;
  deliverJournal: boolean;
  acknowledged: boolean;
}

export interface AutomationChangedEvent {
  action: string;
  id?: number;
  runId?: number;
  status?: string;
}

// onAutomationChanged fires after automation CRUD, manual runs and acknowledges.
export function onAutomationChanged(cb: (e: AutomationChangedEvent) => void): () => void {
  return onAiEvent<AutomationChangedEvent>("automation:changed", (e) => {
    if (e && typeof e.action === "string") cb(e);
  });
}

// onAutomationResult fires when any scheduled or manual automation run finishes
// (ok or error), emitted by the AI service through the app event emitter.
export function onAutomationResult(cb: (e: AutomationResultEvent) => void): () => void {
  return onAiEvent<AutomationResultEvent>("automation:result", (e) => {
    if (e && e.run && typeof e.run.id === "number") cb(e);
  });
}

// --- Cloud Sync events ---

export interface SyncEvent {
  action: string;
  status?: import("../../../bindings/persona/internal/backupsync/models").Status;
  summary?: import("../../../bindings/persona/internal/backupsync/models").Summary;
}

// onSync subscribes to Cloud Sync status, sync and attachment events. It is
// safe outside the Wails runtime (for example in a plain browser preview).
export function onSync(cb: (e: SyncEvent) => void): () => void {
  try {
    return Events.On("sync:changed", (ev) => {
      const data = ev?.data as SyncEvent | null | undefined;
      if (data && typeof data.action === "string") cb(data);
    });
  } catch {
    return () => {};
  }
}
