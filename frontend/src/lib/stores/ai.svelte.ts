import * as AIService from "../../../bindings/persona/aiservice";
import type { AuditEntry, ChatMessage, Model, Provider, Session, ToolMeta } from "../../../bindings/persona/internal/ai/models";
import {
  onAiApproval,
  onAiDelta,
  onAiDone,
  onAiSignal,
  onAiTool,
  type AiApprovalEvent,
  type AiToolEvent,
} from "../api/events";
import { errorMessage } from "../format";
import { toasts } from "../toast.svelte";

export type AiTab = "chat" | "providers" | "activity";

class AiState {
  tab = $state<AiTab>("chat");
  providers = $state<Provider[]>([]);
  sessions = $state<Session[]>([]);
  activeId = $state<number | null>(null);
  messages = $state<ChatMessage[]>([]);
  streaming = $state("");
  reasoning = $state("");
  running = $state(false);
  approvals = $state<AiApprovalEvent[]>([]);
  toolLog = $state<AiToolEvent[]>([]);
  audit = $state<AuditEntry[]>([]);
  tools = $state<ToolMeta[]>([]);
  chatModels = $state<Model[]>([]);
  maxSteps = $state(64);
  error = $state("");
  loading = $state(false);
  queuedPrompt = $state<string | null>(null);

  get activeSession(): Session | null {
    return this.sessions.find((s) => s.id === this.activeId) ?? null;
  }

  get activeApprovals(): AiApprovalEvent[] {
    return this.approvals.filter((a) => a.sessionId === this.activeId);
  }

  get enabledProviders(): Provider[] {
    return this.providers.filter((p) => p.enabled);
  }

  providerName(id: number): string {
    const p = this.providers.find((x) => x.id === id);
    return p ? p.name : "not found";
  }

  async init() {
    await Promise.all([this.loadProviders(), this.loadSessions(), this.loadAudit(), this.loadTools()]);
    try {
      this.maxSteps = await AIService.MaxSteps();
    } catch {
      this.maxSteps = 64;
    }
    if (this.activeId === null && this.sessions.length > 0) {
      await this.selectSession(this.sessions[0].id);
    }
  }

  attachEvents(): () => void {
    const offs = [
      onAiDelta((e) => {
        if (e.sessionId !== this.activeId) return;
        if (e.kind === "reasoning") this.reasoning += e.delta;
        else this.streaming += e.delta;
      }),
      onAiTool((e) => {
        if (e.sessionId !== this.activeId) return;
        const log = [...this.toolLog];
        const last = log[log.length - 1];
        // Tools run one after another: completion events update the running row
        // instead of stacking a duplicate.
        if (last && last.status === "running" && last.toolName === e.toolName) log[log.length - 1] = e;
        else log.push(e);
        this.toolLog = log.slice(-19);
      }),
      onAiApproval((e) => {
        this.approvals = [...this.approvals.filter((a) => a.callId !== e.callId), e];
      }),
      onAiDone((e) => {
        if (e.sessionId !== this.activeId) return;
        this.running = false;
        this.streaming = "";
        this.reasoning = "";
        this.toolLog = [];
        this.approvals = this.approvals.filter((a) => a.sessionId !== e.sessionId);
        if (e.error) {
          this.error = e.error;
          toasts.error(e.error);
        }
        void this.reloadMessages();
        void this.loadSessions();
        void this.loadAudit();
      }),
      onAiSignal("ai:providers", () => void this.loadProviders()),
      onAiSignal("ai:sessions", () => void this.loadSessions()),
      onAiSignal("ai:audit", () => void this.loadAudit()),
      onAiSignal("ai:tools", () => void this.loadTools()),
    ];
    return () => offs.forEach((off) => off());
  }

  async loadProviders() {
    try {
      this.providers = (await AIService.ListProviders()) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadSessions() {
    try {
      this.sessions = (await AIService.ListSessions()) ?? [];
      if (this.activeId !== null && !this.sessions.some((s) => s.id === this.activeId)) {
        this.activeId = null;
        this.messages = [];
      }
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadAudit() {
    try {
      this.audit = (await AIService.ListAudit(200)) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadTools() {
    try {
      this.tools = (await AIService.ListTools()) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async selectSession(id: number) {
    if (this.activeId === id && this.messages.length > 0) return;
    this.activeId = id;
    this.streaming = "";
    this.reasoning = "";
    this.approvals = [];
    this.toolLog = [];
    this.error = "";
    this.running = false;
    await Promise.all([this.reloadMessages(), this.loadChatModels()]);
    void this.loadSessions();
  }

  async loadChatModels() {
    const sess = this.activeSession;
    if (!sess) {
      this.chatModels = [];
      return;
    }
    try {
      this.chatModels = (await AIService.ListModels(sess.providerId)) ?? [];
    } catch {
      this.chatModels = [];
    }
  }

  async setProvider(providerId: number) {
    const sess = this.activeSession;
    if (!sess || sess.providerId === providerId) return;
    const prov = this.providers.find((p) => p.id === providerId);
    if (!prov) return;
    let models: Model[] = [];
    try {
      models = (await AIService.ListModels(providerId)) ?? [];
    } catch {
      models = [];
    }
    const enabled = models.filter((m) => m.enabled);
    const model = prov.defaultModel || enabled[0]?.modelId || models[0]?.modelId || "";
    try {
      const updated = await AIService.UpdateSession({
        id: sess.id,
        title: sess.title,
        providerId,
        model,
        autoApprove: sess.autoApprove,
      });
      this.sessions = this.sessions.map((s) => (s.id === updated.id ? updated : s));
      this.chatModels = models;
      this.error = "";
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async setModel(model: string) {
    const sess = this.activeSession;
    if (!sess || !model || model === sess.model) return;
    try {
      const updated = await AIService.UpdateSession({
        id: sess.id,
        title: sess.title,
        providerId: sess.providerId,
        model,
        autoApprove: sess.autoApprove,
      });
      this.sessions = this.sessions.map((s) => (s.id === updated.id ? updated : s));
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async reloadMessages() {
    const id = this.activeId;
    if (id === null) return;
    try {
      const list = (await AIService.ListMessages(id)) ?? [];
      if (this.activeId === id) this.messages = list;
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async newChat(): Promise<Session | null> {
    const prov = this.enabledProviders[0];
    if (!prov) {
      this.error = "No AI provider is set up yet. Add one in AI â†’ Providers.";
      return null;
    }
    try {
      const sess = await AIService.CreateSession({ id: 0, title: "New chat", providerId: prov.id, model: prov.defaultModel, autoApprove: false });
      this.sessions = [sess, ...this.sessions.filter((s) => s.id !== sess.id)];
      this.activeId = sess.id;
      this.messages = [];
      this.streaming = "";
      this.reasoning = "";
      this.approvals = [];
      this.toolLog = [];
      this.error = "";
      this.tab = "chat";
      void this.loadChatModels();
      return sess;
    } catch (e) {
      this.error = errorMessage(e);
      toasts.error(this.error);
      return null;
    }
  }

  async deleteSession(id: number) {
    try {
      await AIService.DeleteSession(id);
      this.sessions = this.sessions.filter((s) => s.id !== id);
      if (this.activeId === id) {
        this.activeId = null;
        this.messages = [];
        this.approvals = [];
        this.toolLog = [];
        this.running = false;
        this.streaming = "";
        if (this.sessions.length > 0) await this.selectSession(this.sessions[0].id);
      }
      toasts.success("Chat deleted");
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async send(content: string, screenContext: string) {
    const text = content.trim();
    if (!text || this.running) return;
    if (this.activeId === null) {
      const sess = await this.newChat();
      if (!sess) return;
    }
    const id = this.activeId;
    if (id === null) return;
    this.error = "";
    this.running = true;
    this.streaming = "";
    this.reasoning = "";
    this.toolLog = [];
    const now = new Date().toISOString();
    this.messages = [
      ...this.messages,
      {
        id: -Date.now(),
        sessionId: id,
        role: "user",
        content: text,
        toolCallsJson: "",
        toolCallId: "",
        toolName: "",
        toolArgsJson: "",
        toolResultJson: "",
        approvalStatus: "none",
        status: "done",
        createdAt: now,
      },
    ];
    try {
      await AIService.SendMessage(id, text, screenContext);
      void this.loadSessions();
    } catch (e) {
      this.running = false;
      this.messages = this.messages.filter((m) => m.id > 0);
      this.error = errorMessage(e);
      toasts.error(this.error);
    }
  }

  async stop() {
    if (this.activeId === null) return;
    try {
      await AIService.StopChat(this.activeId);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async regenerate() {
    if (this.activeId === null || this.running) return;
    this.error = "";
    this.running = true;
    this.streaming = "";
    this.reasoning = "";
    this.toolLog = [];
    try {
      await AIService.RetryLast(this.activeId);
      await this.reloadMessages();
    } catch (e) {
      this.running = false;
      this.error = errorMessage(e);
      toasts.error(this.error);
    }
  }

  async continueLast(screenContext: string) {
    await this.send("Continue from where you stopped and finish the remaining steps.", screenContext);
  }

  async setMaxSteps(steps: number): Promise<boolean> {
    try {
      this.maxSteps = await AIService.SetMaxSteps(steps);
      toasts.success(`Tool step limit set to ${this.maxSteps}`);
      return true;
    } catch (e) {
      toasts.error(errorMessage(e));
      return false;
    }
  }

  async approve(callId: string, approve: boolean) {
    this.approvals = this.approvals.filter((a) => a.callId !== callId);
    try {
      await AIService.ApproveToolCall(callId, approve);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async setAutoApprove(auto: boolean) {
    const id = this.activeId;
    if (id === null) return;
    try {
      const sess = await AIService.SetSessionAutoApprove(id, auto);
      this.sessions = this.sessions.map((s) => (s.id === id ? sess : s));
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async undoAudit(id: number) {
    try {
      await AIService.UndoAudit(id);
      toasts.success("Action undone");
      await this.loadAudit();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }
}

export const ai = new AiState();
