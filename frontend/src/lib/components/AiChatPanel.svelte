<script lang="ts">
  import { tick } from "svelte";
  import { Bot, Check, Loader2, RotateCcw, Send, ShieldAlert, Square, User, Wrench, X } from "lucide-svelte";
  import { app } from "../stores/app.svelte";
  import { ai } from "../stores/ai.svelte";
  import type { AiApprovalEvent } from "../api/events";

  let {
    compact = false,
    onopenproviders,
  }: {
    compact?: boolean;
    onopenproviders?: () => void;
  } = $props();

  let draft = $state("");
  let scrollEl = $state<HTMLDivElement>();
  let inputEl = $state<HTMLTextAreaElement>();

  function screenContext(): string {
    const parts = [`The user is on the "${app.screen}" screen.`];
    if (app.screen === "projects" && app.projectId) parts.push(`Open project id: ${app.projectId}.`);
    if (app.screen === "habits" && app.habitId) parts.push(`Open habit id: ${app.habitId}.`);
    if (app.screen === "skills" && app.skillId) parts.push(`Open skill id: ${app.skillId}.`);
    return parts.join(" ");
  }

  async function sendText(text: string) {
    if (!text.trim() || ai.running) return;
    await ai.send(text, screenContext());
  }

  async function sendDraft(e?: Event) {
    e?.preventDefault();
    const text = draft.trim();
    if (!text || ai.running) return;
    draft = "";
    await sendText(text);
  }

  // Quick actions put a prompt in the queue. Complete prompts send at once;
  // prompts that end with a space fill the composer and focus it.
  $effect(() => {
    const q = ai.queuedPrompt;
    if (q && !ai.running) {
      ai.queuedPrompt = null;
      if (q.endsWith(" ")) {
        draft = q;
        void tick().then(() => inputEl?.focus());
      } else {
        void sendText(q);
      }
    }
  });

  // Keep the newest content in view.
  $effect(() => {
    void ai.messages.length;
    void ai.streaming;
    void ai.approvals.length;
    void ai.running;
    if (scrollEl) scrollEl.scrollTop = scrollEl.scrollHeight;
  });

  // Show stored messages plus the optimistic user message, but skip hidden
  // assistant tool-call rows and rejected/empty entries.
  const visible = $derived(
    ai.messages.filter((m) => {
      if (m.role === "tool") return true;
      if (m.role === "assistant") return m.content.trim().length > 0;
      return true;
    }),
  );

  function toolOk(resultJson: string): boolean {
    return resultJson.includes('"ok":true');
  }

  function pretty(value: unknown): string {
    if (value === null || value === undefined) return "";
    if (typeof value === "string") {
      try {
        return JSON.stringify(JSON.parse(value), null, 2);
      } catch {
        return value;
      }
    }
    try {
      return JSON.stringify(value, null, 2);
    } catch {
      return String(value);
    }
  }

  function shortArgs(a: AiApprovalEvent): string {
    const raw = pretty(a.args).replace(/\s+/g, " ").trim();
    return raw.length > 220 ? raw.slice(0, 220) + "…" : raw;
  }

  const hasProvider = $derived(ai.enabledProviders.length > 0);
</script>

<div class="flex min-h-0 flex-col {compact ? '' : 'flex-1'}">
  <!-- Chat state bar -->
  {#if ai.activeSession}
    <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 text-[11px] text-muted">
        <select
          class="rounded-md border border-line bg-surface px-1.5 py-0.5 font-mono text-[11px] text-ink2 outline-none focus:border-ink/60"
          aria-label="Model for this chat"
          value={ai.activeSession.model}
          onchange={(e) => void ai.setModel((e.currentTarget as HTMLSelectElement).value)}
        >
          {#if ai.activeSession.model && !ai.chatModels.some((m) => m.modelId === ai.activeSession?.model)}
            <option value={ai.activeSession.model}>{ai.activeSession.model}</option>
          {/if}
          {#each ai.chatModels.filter((m) => m.enabled) as m (m.modelId)}
            <option value={m.modelId}>{m.modelId}</option>
          {/each}
        </select>
        {#if ai.running}
          <span class="inline-flex items-center gap-1 text-accent"><Loader2 size={11} class="animate-spin" /> Working…</span>
        {/if}
        {#if ai.toolLog.length > 0}
          <span class="inline-flex items-center gap-1"><Wrench size={11} /> {ai.toolLog[ai.toolLog.length - 1]?.toolName}</span>
        {/if}
      </div>
      <label class="flex min-h-8 cursor-pointer items-center gap-1.5 text-[11px] text-muted" title="Writes and updates run without asking. Delete actions always ask.">
        <input
          type="checkbox"
          aria-label="Auto-approve writes"
          checked={ai.activeSession.autoApprove}
          onchange={(e) => void ai.setAutoApprove((e.currentTarget as HTMLInputElement).checked)}
        />
        Auto-approve writes
        <span class="chip-neutral !px-1 !py-0 !text-[10px]">deletes still ask</span>
      </label>
    </div>
  {/if}

  <!-- Messages -->
  <div
    bind:this={scrollEl}
    class="{compact
      ? 'max-h-[46vh] min-h-[140px]'
      : 'min-h-[300px] flex-1'} space-y-3 overflow-y-auto rounded-lg border border-line bg-bg/40 p-3.5"
  >
    {#if visible.length === 0 && !ai.running}
      <div class="flex h-full min-h-[140px] flex-col items-center justify-center gap-2 px-4 text-center">
        <div class="flex h-10 w-10 items-center justify-center rounded-full bg-accentsoft text-accent">
          <Bot size={20} />
        </div>
        <div class="text-sm font-medium text-ink">Ask Persona to do the work.</div>
        <p class="max-w-sm text-xs leading-relaxed text-muted">
          Try “What should I focus on today?”, “Add a task to call Sam tomorrow” or “How much did I invoice this month?”.
          Reads run at once. Writes wait for your OK. Deletes always ask.
        </p>
      </div>
    {/if}

    {#each visible as m (m.id)}
      {#if m.role === "user"}
        <div class="flex justify-end gap-2">
          <div class="max-w-[88%] whitespace-pre-wrap rounded-xl rounded-tr-sm border border-accent/25 bg-accentsoft px-3.5 py-2.5 text-[13px] leading-relaxed text-ink">{m.content}</div>
          <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted"><User size={13} /></div>
        </div>
      {:else if m.role === "assistant"}
        <div class="flex gap-2">
          <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accentsoft text-accent"><Bot size={13} /></div>
          <div class="min-w-0 flex-1 whitespace-pre-wrap text-[13px] leading-relaxed text-ink">
            {m.content}
            {#if m.status === "stopped"}<span class="ml-1 text-[11px] text-muted">(stopped)</span>{/if}
          </div>
        </div>
      {:else if m.role === "tool"}
        <div class="flex flex-wrap items-center gap-1.5 pl-8 text-[11px] text-muted">
          <Wrench size={11} />
          <span class="font-mono">{m.toolName || "tool"}</span>
          {#if m.approvalStatus === "rejected"}
            <span class="chip-bad">rejected</span>
          {:else if m.approvalStatus === "approved"}
            <span class="chip-ok">approved</span>
          {/if}
          {#if toolOk(m.toolResultJson || m.content)}
            <span class="chip-ok">done</span>
          {:else}
            <span class="chip-bad">failed</span>
          {/if}
        </div>
      {/if}
    {/each}

    {#if ai.running}
      <div class="flex gap-2">
        <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accentsoft text-accent"><Bot size={13} /></div>
        <div class="min-w-0 flex-1 whitespace-pre-wrap text-[13px] leading-relaxed text-ink">
          {#if ai.streaming}
            {ai.streaming}
          {:else}
            <span class="inline-flex items-center gap-1.5 text-xs text-muted"><Loader2 size={12} class="animate-spin" /> Thinking…</span>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  <!-- Approval cards -->
  {#each ai.activeApprovals as a (a.callId)}
    <div class="mt-2 rounded-lg border {a.kind === 'delete' ? 'border-bad/35 bg-badsoft/50' : 'border-warn/35 bg-warnsoft/50'} p-3">
      <div class="flex items-start gap-2">
        <ShieldAlert size={15} class={a.kind === "delete" ? "mt-0.5 shrink-0 text-bad" : "mt-0.5 shrink-0 text-warn"} />
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="text-[13px] font-semibold text-ink">
              {a.kind === "delete" ? "Approve delete?" : a.kind === "write" ? "Approve change?" : "Run tool?"}
            </span>
            <span class="chip-neutral font-mono">{a.toolName}</span>
            <span class={a.kind === "delete" ? "chip-bad" : "chip-warn"}>{a.kind}</span>
            <span class="text-[11px] text-muted">{a.module}</span>
          </div>
          <p class="mt-1 text-xs leading-relaxed text-ink2">{a.summary}</p>
          {#if a.kind === "delete"}
            <p class="mt-1 text-[11px] font-medium text-bad">Delete actions always ask for approval, even with auto-approve on.</p>
          {/if}
          {#if shortArgs(a)}
            <pre class="mt-1.5 max-h-24 overflow-auto rounded border border-line bg-surface px-2 py-1.5 font-mono text-[11px] text-ink2">{shortArgs(a)}</pre>
          {/if}
          <div class="mt-2 flex items-center gap-2">
            <button class={a.kind === "delete" ? "btn !h-8 border border-bad/30 bg-surface !px-3 !text-xs !text-bad hover:border-bad/60" : "btn-accent !h-8 !px-3 !text-xs"} onclick={() => void ai.approve(a.callId, true)}>
              <Check size={13} /> {a.kind === "delete" ? "Delete" : "Approve"}
            </button>
            <button class="btn-secondary !h-8 !px-3 !text-xs" onclick={() => void ai.approve(a.callId, false)}>
              <X size={13} /> Reject
            </button>
          </div>
        </div>
      </div>
    </div>
  {/each}

  {#if ai.error}
    <div class="mt-2 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{ai.error}</div>
  {/if}

  {#if !hasProvider}
    <div class="mt-2 rounded-lg border border-warn/30 bg-warnsoft px-3 py-2.5 text-xs text-ink2">
      No AI provider is set up yet.
      {#if onopenproviders}
        <button class="ml-1 inline-flex min-h-8 items-center px-1 font-semibold text-accent underline" onclick={onopenproviders}>Add a provider</button>
      {:else}
        Go to the Providers tab and add one, or use the KeyRoute preset.
      {/if}
    </div>
  {/if}

  <!-- Composer -->
  <form class="mt-2.5 flex items-end gap-2" onsubmit={sendDraft}>
    <textarea
      bind:this={inputEl}
      class="input min-h-[42px] max-h-32 flex-1 resize-none py-2.5"
      rows="1"
      aria-label="Message Persona"
      bind:value={draft}
      placeholder={hasProvider ? "Ask Persona… (Enter to send, Shift+Enter for a new line)" : "Set up a provider to start chatting"}
      disabled={ai.running}
      onkeydown={(e) => {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          void sendDraft();
        }
      }}
    ></textarea>
    {#if ai.running}
      <button type="button" class="btn-secondary !h-[42px] !px-3" onclick={() => void ai.stop()} title="Stop">
        <Square size={14} /> Stop
      </button>
    {:else}
      <button type="submit" class="btn-accent !h-[42px] !px-3.5" disabled={!draft.trim() || !hasProvider} title="Send">
        <Send size={15} />
      </button>
      {#if ai.messages.some((m) => m.role === "user")}
        <button type="button" class="btn-secondary !h-[42px] !px-3" onclick={() => void ai.regenerate()} title="Regenerate the last answer">
          <RotateCcw size={14} />
        </button>
      {/if}
    {/if}
  </form>
</div>
