<script lang="ts">
  import { Sun, Moon, Zap, Lock } from "lucide-svelte";
  import Logo from "./Logo.svelte";
  import { app } from "../stores/app.svelte";
  import { lock } from "../stores/lock.svelte";
  import { navGroups } from "../nav";

  let { onnavigate }: { onnavigate?: () => void } = $props();

  const mcpLabel = $derived(
    (app.status?.mcpServerUrl ?? "").replace(/^https?:\/\//, "") || "Not available",
  );

  function go(id: (typeof navGroups)[number]["items"][number]["id"]) {
    app.navigate(id);
    onnavigate?.();
  }
</script>

<div class="flex h-full min-h-0 flex-col">
  <div class="flex items-center gap-3 px-5 pb-4 pt-5">
    <Logo size={36} />
    <div class="min-w-0">
      <div class="text-[15px] font-semibold leading-tight tracking-[-0.01em]">Persona</div>
      <div class="text-[11px] font-medium tracking-[0.02em] text-muted">AI Personal Manager</div>
    </div>
  </div>

  <nav class="flex-1 space-y-5 overflow-y-auto overscroll-contain px-3 py-4" aria-label="Main navigation">
    {#each navGroups as group (group.section)}
      <div>
        <div class="px-3 pb-2 text-[10px] font-semibold uppercase tracking-[0.16em] text-muted/80">{group.section}</div>
        <div class="space-y-0.5">
          {#each group.items as item (item.id)}
            {@const Icon = item.icon}
            <button
              class="group relative flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-left text-[13px] font-medium transition
                {app.screen === item.id
                  ? 'bg-accentsoft text-accent'
                  : 'text-ink2 hover:bg-surface2 hover:text-ink'}"
              onclick={() => go(item.id)}
              aria-current={app.screen === item.id ? "page" : undefined}
            >
              {#if app.screen === item.id}
                <span class="absolute left-0 top-1/2 h-4 w-[3px] -translate-y-1/2 rounded-r-full bg-accent"></span>
              {/if}
              <Icon size={17} strokeWidth={2} class={app.screen === item.id ? "text-accent" : "text-muted group-hover:text-ink"} />
              <span class="flex-1">{item.label}</span>
              {#if !item.ready}
                <span class="text-[10px] font-medium tabular-nums text-muted/70">{item.milestone}</span>
              {/if}
            </button>
          {/each}
        </div>
      </div>
    {/each}
  </nav>

  <div class="space-y-3 border-t border-line p-3">
    <div class="rounded-xl border border-line bg-surface2/60 px-3 py-2.5">
      <div class="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">
        <Zap size={11} class={app.status?.serverRunning ? "text-ok" : "text-muted"} />
        Local server
      </div>
      {#if app.status && app.status.serverSupported === false}
        <div class="mt-1 text-[11px] text-ink2">Disabled on this platform</div>
        <div class="mt-1.5 flex items-center gap-1.5 text-[11px] text-muted">
          <span class="inline-block h-1.5 w-1.5 rounded-full bg-muted"></span>
          No loopback endpoint
        </div>
      {:else}
        <div class="mt-1 truncate font-mono text-[11px] text-ink2" title={app.status?.mcpServerUrl ?? ""}>{mcpLabel}</div>
        <div class="mt-1.5 flex items-center gap-1.5 text-[11px] text-muted">
          <span class="inline-block h-1.5 w-1.5 rounded-full {app.status?.serverRunning ? 'bg-ok' : 'bg-muted'}"></span>
          {#if app.status?.serverRunning}
            Listening on 127.0.0.1
          {:else if app.status}
            Not running
          {:else}
            Connecting…
          {/if}
        </div>
      {/if}
    </div>
    {#if lock.status?.enabled && !lock.status?.locked}
      <button class="btn-secondary w-full !justify-start" onclick={() => void lock.lock()} title="Lock Persona now (Ctrl+Shift+L)">
        <Lock size={16} class="text-muted" /> Lock app
      </button>
    {/if}
    <button class="btn-secondary w-full !justify-start" onclick={() => app.toggleTheme()}>
      {#if app.dark}
        <Sun size={16} class="text-muted" /> Light mode
      {:else}
        <Moon size={16} class="text-muted" /> Dark mode
      {/if}
    </button>
  </div>
</div>
