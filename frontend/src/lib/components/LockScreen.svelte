<script lang="ts">
  import { onMount } from "svelte";
  import { Lock, Delete, ShieldCheck, Loader2 } from "lucide-svelte";
  import Logo from "./Logo.svelte";
  import { lock } from "../stores/lock.svelte";
  import { app } from "../stores/app.svelte";
  import { errorMessage } from "../format";

  let pin = $state("");
  let busy = $state(false);
  let error = $state("");
  let retryLeft = $state(0);
  let inputEl = $state<HTMLInputElement | undefined>();
  let retryTimer: ReturnType<typeof setInterval> | undefined;

  const profileName = $derived((app.status?.settings?.["profile_name"] ?? "").trim());
  const greeting = $derived(profileName ? `Welcome back, ${profileName}` : "Welcome back");

  onMount(() => {
    retryLeft = lock.status?.retryAfter ?? 0;
    if (retryLeft > 0) startCountdown(retryLeft);
    setTimeout(() => inputEl?.focus(), 60);
    return () => {
      if (retryTimer) clearInterval(retryTimer);
    };
  });

  function startCountdown(seconds: number) {
    if (retryTimer) clearInterval(retryTimer);
    retryLeft = Math.max(0, Math.ceil(seconds));
    retryTimer = setInterval(() => {
      retryLeft = Math.max(0, retryLeft - 1);
      if (retryLeft <= 0 && retryTimer) {
        clearInterval(retryTimer);
        retryTimer = undefined;
      }
    }, 1000);
  }

  function setPin(value: string) {
    pin = value.replace(/\D/g, "").slice(0, 12);
    if (error && retryLeft <= 0) error = "";
  }

  function press(digit: string) {
    if (busy || retryLeft > 0) return;
    setPin(pin + digit);
    inputEl?.focus();
  }

  function backspace() {
    if (busy || retryLeft > 0) return;
    setPin(pin.slice(0, -1));
    inputEl?.focus();
  }

  async function submit() {
    if (busy || retryLeft > 0) return;
    if (pin.length < 4) {
      error = "Enter your PIN to unlock.";
      return;
    }
    busy = true;
    error = "";
    try {
      const res = await lock.unlock(pin);
      if (res.ok) {
        pin = "";
        error = "";
        return;
      }
      pin = "";
      error = res.message || "Incorrect PIN.";
      if (res.retryAfter > 0) startCountdown(res.retryAfter);
      inputEl?.focus();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      busy = false;
    }
  }
</script>

<div class="relative flex min-h-dvh w-full items-center justify-center overflow-hidden bg-bg p-4">
  <div
    class="pointer-events-none absolute -left-24 -top-24 h-72 w-72 rounded-full bg-accentsoft blur-3xl"
    aria-hidden="true"
  ></div>
  <div
    class="pointer-events-none absolute -bottom-24 -right-24 h-72 w-72 rounded-full bg-tealsoft blur-3xl"
    aria-hidden="true"
  ></div>

  <div class="relative w-full max-w-[400px]">
    <div class="overflow-hidden rounded-[20px] border border-line bg-surface shadow-pop">
      <div class="h-1 w-full bg-gradient-to-r from-accent via-violet to-teal"></div>
      <div class="p-6 text-center sm:p-8">
        <div class="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-accent to-violet text-white shadow-md">
          <Lock size={25} />
        </div>
        <div class="mt-3 flex items-center justify-center gap-2 text-[11px] font-semibold uppercase tracking-[0.16em] text-muted">
          <Logo size={16} /> Persona
        </div>
        <h1 class="mt-2 text-[20px] font-semibold tracking-[-0.02em] text-ink">Persona is locked</h1>
        <p class="mt-1 text-[13px] text-muted">{greeting}</p>

        <form
          class="mt-6"
          onsubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <label class="sr-only" for="app-lock-pin">PIN</label>
          <input
            id="app-lock-pin"
            bind:this={inputEl}
            value={pin}
            oninput={(e) => setPin((e.currentTarget as HTMLInputElement).value)}
            type="password"
            inputmode="numeric"
            autocomplete="off"
            maxlength="12"
            class="input h-12 text-center font-mono text-[20px] tracking-[0.35em] {error ? '!border-bad/60 !ring-bad/10' : ''}"
            placeholder="••••"
            aria-label="PIN"
            aria-invalid={!!error}
            disabled={busy || retryLeft > 0}
          />

          {#if error}
            <div class="mt-2.5 rounded-[9px] border border-bad/30 bg-badsoft px-3 py-2 text-[12px] leading-snug text-bad" role="alert">
              {error}
              {#if retryLeft > 0}<span class="font-semibold"> ({retryLeft}s)</span>{/if}
            </div>
          {/if}

          <div class="mt-4 grid grid-cols-3 gap-2 sm:hidden" aria-label="PIN keypad">
            {#each ["1", "2", "3", "4", "5", "6", "7", "8", "9"] as digit (digit)}
              <button
                type="button"
                class="h-12 rounded-[10px] border border-line bg-surface2/60 text-[17px] font-semibold text-ink transition active:scale-95 disabled:opacity-40"
                disabled={busy || retryLeft > 0}
                onclick={() => press(digit)}
              >
                {digit}
              </button>
            {/each}
            <button
              type="button"
              class="flex h-12 items-center justify-center rounded-[10px] border border-line bg-surface text-[11px] font-medium text-muted transition active:scale-95 disabled:opacity-40"
              disabled={busy || retryLeft > 0}
              onclick={() => setPin("")}
              aria-label="Clear PIN"
            >
              Clear
            </button>
            <button
              type="button"
              class="h-12 rounded-[10px] border border-line bg-surface2/60 text-[17px] font-semibold text-ink transition active:scale-95 disabled:opacity-40"
              disabled={busy || retryLeft > 0}
              onclick={() => press("0")}
            >
              0
            </button>
            <button
              type="button"
              class="flex h-12 items-center justify-center rounded-[10px] border border-line bg-surface text-muted transition active:scale-95 disabled:opacity-40"
              disabled={busy || retryLeft > 0}
              onclick={backspace}
              aria-label="Backspace"
            >
              <Delete size={18} />
            </button>
          </div>

          <button type="submit" class="btn-accent mt-4 w-full !h-11 !text-[14px]" disabled={busy || retryLeft > 0 || pin.length < 4}>
            {#if busy}<Loader2 size={16} class="animate-spin" />{:else}<ShieldCheck size={16} />{/if}
            {busy ? "Checking…" : retryLeft > 0 ? `Try again in ${retryLeft}s` : "Unlock Persona"}
          </button>
        </form>

        <p class="mt-4 text-[11px] leading-relaxed text-muted">
          PIN is checked on-device and stored only as a salted hash in your secure storage. It never enters the database, backups or Cloud Sync.
        </p>
      </div>
    </div>
    <p class="mt-3 text-center text-[11px] text-muted">PIN stays on this device · Auto-lock runs after inactivity when enabled</p>
  </div>
</div>
