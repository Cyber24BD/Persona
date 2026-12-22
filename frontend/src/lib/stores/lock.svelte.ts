import * as SecurityService from "../../../bindings/persona/securityservice";
import type { LockStatus, UnlockResult } from "../../../bindings/persona/internal/app/models";
import { errorMessage } from "../format";

class LockStore {
  status = $state<LockStatus | null>(null);
  loading = $state(true);
  initialized = $state(false);
  error = $state("");

  async init() {
    this.loading = true;
    this.error = "";
    try {
      this.status = await SecurityService.Status();
    } catch (e) {
      this.error = errorMessage(e);
      this.status = { enabled: false, locked: false, autoLockMinutes: 5, failedAttempts: 0, retryAfter: 0 };
    } finally {
      this.loading = false;
      this.initialized = true;
    }
  }

  async unlock(pin: string): Promise<UnlockResult> {
    const res = await SecurityService.Unlock(pin);
    this.status = res.status;
    return res;
  }

  async lock() {
    if (!this.status?.enabled) return;
    this.status = await SecurityService.Lock();
  }

  async setTimeout(minutes: number) {
    this.status = await SecurityService.SetTimeout(minutes);
  }

  async setPin(currentPin: string, newPin: string) {
    this.status = await SecurityService.SetPin(currentPin, newPin);
  }

  async clearPin(currentPin: string) {
    this.status = await SecurityService.ClearPin(currentPin);
  }
}

export const lock = new LockStore();
