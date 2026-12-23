import * as FocusService from "../../../bindings/persona/focusservice";
import type {
  FocusSession,
  FocusSettings,
  SessionFilter,
  SessionInput,
  TodaySummary,
} from "../../../bindings/persona/internal/modules/focus/models";
import { onChanged } from "../api/events";
import { errorMessage } from "../format";
import { todayISO } from "../tasks";

class FocusState {
  active = $state<FocusSession | null>(null);
  today = $state<TodaySummary | null>(null);
  settings = $state<FocusSettings>({ plannedMin: 25, breakMin: 5 });
  loading = $state(false);
  ready = $state(false);
  error = $state("");
  /** Local 1-second tick so countdowns derive from session timestamps. */
  tick = $state(Date.now());

  private refreshSeq = 0;
  private refs = 0;
  private timer: ReturnType<typeof setInterval> | undefined;
  private offChanged: (() => void) | undefined;
  private reloadTimer: ReturnType<typeof setTimeout> | undefined;

  /** Attach shared event/timer listeners; returns a cleanup. Ref-counted across screens. */
  attach(): () => void {
    this.refs++;
    if (this.refs === 1) {
      this.tick = Date.now();
      this.timer = setInterval(() => {
        this.tick = Date.now();
      }, 1000);
      this.offChanged = onChanged((e) => {
        if (e.module === "focus") this.scheduleReload();
      });
    }
    void this.refresh();
    let released = false;
    return () => {
      if (released) return;
      released = true;
      this.refs = Math.max(0, this.refs - 1);
      if (this.refs === 0) {
        if (this.timer) clearInterval(this.timer);
        this.timer = undefined;
        if (this.reloadTimer) clearTimeout(this.reloadTimer);
        this.reloadTimer = undefined;
        this.offChanged?.();
        this.offChanged = undefined;
      }
    };
  }

  private scheduleReload() {
    if (this.reloadTimer) clearTimeout(this.reloadTimer);
    this.reloadTimer = setTimeout(() => {
      this.reloadTimer = undefined;
      void this.refresh();
    }, 120);
  }

  async refresh(): Promise<void> {
    const seq = ++this.refreshSeq;
    this.loading = true;
    try {
      const today = todayISO();
      const [active, summary, settings] = await Promise.all([
        FocusService.GetActiveFocusSession(),
        FocusService.TodayFocusSummary(today),
        FocusService.GetFocusSettings(),
      ]);
      if (seq !== this.refreshSeq) return;
      this.active = active ?? null;
      this.today = summary ?? null;
      if (settings) this.settings = settings;
      this.error = "";
      this.ready = true;
    } catch (e) {
      if (seq !== this.refreshSeq) return;
      this.error = errorMessage(e);
    } finally {
      if (seq === this.refreshSeq) this.loading = false;
    }
  }

  async start(input: SessionInput): Promise<FocusSession> {
    const sess = await FocusService.StartFocusSession(input);
    this.active = sess;
    this.tick = Date.now();
    void this.refresh();
    return sess;
  }

  async pause(id: number): Promise<FocusSession> {
    const sess = await FocusService.PauseFocusSession(id);
    if (this.active?.id === id) this.active = sess;
    this.tick = Date.now();
    void this.refresh();
    return sess;
  }

  async resume(id: number): Promise<FocusSession> {
    const sess = await FocusService.ResumeFocusSession(id);
    if (this.active?.id === id) this.active = sess;
    this.tick = Date.now();
    void this.refresh();
    return sess;
  }

  async complete(id: number): Promise<FocusSession> {
    const sess = await FocusService.CompleteFocusSession(id);
    if (this.active?.id === id) this.active = null;
    this.tick = Date.now();
    await this.refresh();
    return sess;
  }

  async cancel(id: number): Promise<FocusSession> {
    const sess = await FocusService.CancelFocusSession(id);
    if (this.active?.id === id) this.active = null;
    this.tick = Date.now();
    await this.refresh();
    return sess;
  }

  async saveSettings(next: FocusSettings): Promise<FocusSettings> {
    const saved = await FocusService.SaveFocusSettings(next);
    if (saved) this.settings = saved;
    return saved;
  }

  listSessions(filter: SessionFilter): Promise<FocusSession[] | null> {
    return FocusService.ListFocusSessions(filter);
  }
}

export const focus = new FocusState();
