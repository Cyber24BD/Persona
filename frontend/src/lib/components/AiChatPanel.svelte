<script lang="ts">
  import { tick } from "svelte";
  import {
    Bot,
    Brain,
    Check,
    ChevronDown,
    ChevronRight,
    CircleAlert,
    Copy,
    Loader2,
    Play,
    RotateCcw,
    Send,
    ShieldAlert,
    Square,
    User,
    Wrench,
  } from "lucide-svelte";
  import AiApprovalCard from "./AiApprovalCard.svelte";
  import MarkdownView from "./MarkdownView.svelte";
  import { app } from "../stores/app.svelte";
  import { ai } from "../stores/ai.svelte";
  import { clip, prettyJSON, resultSummary, toolResult, toolTitle } from "../aiFormat";

  let {
    compact = false,
    onopenproviders,
  }: {
    compact?: boolean;
    onopenproviders?: () => void;
  } = $props();

  type ActivityStatus = "running" | "ok" | "error" | "rejected";
  interface ActivityItem {
    key: string;
    toolName: string;
    status: ActivityStatus;
    args: string;
    result: string;
    message: string;
  }

  let draft = $state("");
  let scrollEl = $state<HTMLDivElement>();
  let inputEl = $state<HTMLTextAreaElement>();
  let toolPanelOpen = $state(false);
  let copiedId = $state<number | null>(null);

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

  function normalizeStatus(status: string): ActivityStatus {
    if (status === "running" || status === "ok" || status === "error" || status === "rejected") return status;
    if (status === "done" || status === "approved") return "ok";
    return "error";
  }

  async function copyAnswer(m: { id: number; content: string }) {
    try {
      await navigator.clipboard.writeText(m.content);
      copiedId = m.id;
      setTimeout(() => {
        if (copiedId === m.id) copiedId = null;
      }, 1600);
    } catch {
      // Clipboard can be blocked on some shells; nothing to recover here.
    }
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
    void ai.reasoning;
    void ai.approvals.length;
    void ai.running;
    if (scrollEl) scrollEl.scrollTop = scrollEl.scrollHeight;
  });

  // Grow the composer with its text, up to a comfortable ceiling.
  $effect(() => {
    const el = inputEl;
    void draft;
    if (!el) return;
    el.style.height = "auto";
    const next = Math.min(el.scrollHeight, 168);
    el.style.height = `${Math.max(next, 42)}px`;
  });

  // Show stored conversational messages only. Tool rows live in the activity
  // strip above the conversation, not in the chat itself.
  const visible = $derived(
    ai.messages.filter((m) => {
      if (m.role === "tool") return false;
      if (m.role === "assistant") return m.content.trim().length > 0;
      return true;
    }),
  );

  const lastUserIndex = $derived.by(() => {
    for (let i = ai.messages.length - 1; i >= 0; i--) {
      if (ai.messages[i].role === "user") return i;
    }
    return -1;
  });

  const storedTurnTools = $derived(ai.messages.slice(lastUserIndex + 1).filter((m) => m.role === "tool"));

  const activity = $derived.by<ActivityItem[]>(() => {
    if (ai.running && ai.toolLog.length > 0) {
      return ai.toolLog.map((e, i) => ({
        key: `live-${i}-${e.toolName}-${e.status}`,
        toolName: e.toolName || "tool",
        status: normalizeStatus(e.status),
        args: "",
        result: "",
        message: e.message || "",
      }));
    }
    return storedTurnTools.map((m) => {
      const rawResult = m.toolResultJson || m.content;
      const info = toolResult(rawResult);
      let status: ActivityStatus = "ok";
      if (m.approvalStatus === "rejected") status = "rejected";
      else if (!info.ok) status = "error";
      return {
        key: `m-${m.id}`,
        toolName: m.toolName || "tool",
        status,
        args: prettyJSON(m.toolArgsJson),
        result: rawResult ? prettyJSON(rawResult) : "",
        message: info.ok ? resultSummary(rawResult) : info.error || "Failed",
      };
    });
  });

  const activityCounts = $derived.by(() => {
    const counts = { running: 0, ok: 0, error: 0, rejected: 0 };
    for (const item of activity) counts[item.status]++;
    return counts;
  });

  const activitySummary = $derived(
    [
      activityCounts.running ? `${activityCounts.running} running` : "",
      activityCounts.ok ? `${activityCounts.ok} done` : "",
      activityCounts.error ? `${activityCounts.error} failed` : "",
      activityCounts.rejected ? `${activityCounts.rejected} rejected` : "",
    ]
      .filter(Boolean)
      .join(" · "),
  );

  const activityTitle = $derived(
    activity.length === 0
      ? ""
      : activity.length === 1
        ? toolTitle(activity[0].toolName)
        : `${activity.length} tool calls`,
  );

  const enabledChatModels = $derived(ai.chatModels.filter((m) => m.enabled));
  const hasProvider = $derived(ai.enabledProviders.length > 0);
</script>

<div class="flex min-h-0 flex-col {compact ? '' : 'flex-1'}">
  <!-- Chat state bar: provider, model, auto-approve -->
  {#if ai.activeSession}
    <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
      <div class="flex min-w-0 flex-wrap items-center gap-1.5 text-[11px] text-muted">
        <select
          class="max-w-[150px] rounded-md border border-line bg-surface px-1.5 py-1 text-[11px] font-medium text-ink2 outline-none transition focus:border-ink/60"
          aria-label="Provider for this chat"
          value={ai.activeSession.providerId}
          disabled={ai.running}
          onchange={(e) => void ai.setProvider(Number((e.currentTarget as HTMLSelectElement).value))}
        >
          {#if !ai.enabledProviders.some((p) => p.id === ai.activeSession?.providerId)}
            <option value={ai.activeSession.providerId}>{ai.providerName(ai.activeSession.providerId)}</option>
          {/if}
          {#each ai.enabledProviders as p (p.id)}
            <option value={p.id}>{p.name || `Provider #${p.id}`}</option>
          {/each}
        </select>
        <select
          class="max-w-[190px] rounded-md border border-line bg-surface px-1.5 py-1 font-mono text-[11px] text-ink2 outline-none transition focus:border-ink/60"
          aria-label="Model for this chat"
          value={ai.activeSession.model}
          disabled={ai.running}
          onchange={(e) => void ai.setModel((e.currentTarget as HTMLSelectElement).value)}
        >
          {#if ai.activeSession.model && !enabledChatModels.some((m) => m.modelId === ai.activeSession?.model)}
            <option value={ai.activeSession.model}>{ai.activeSession.model}</option>
          {/if}
          {#each enabledChatModels as m (m.modelId)}
            <option value={m.modelId}>{m.modelId}</option>
          {/each}
          {#if enabledChatModels.length === 0 && !ai.activeSession.model}
            <option value="">No model selected</option>
          {/if}
        </select>
        {#if ai.running}
          <span class="inline-flex items-center gap-1 text-accent"><Loader2 size={11} class="animate-spin" /> Working…</span>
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

  <!-- Tool activity strip: tool calls live up here, collapsed by default -->
  {#if activity.length > 0}
    <div class="mb-2 overflow-hidden rounded-[10px] border border-line bg-surface2/60">
      <button
        type="button"
        class="flex w-full items-center gap-2 px-3 py-2 text-left transition hover:bg-surface2"
        aria-expanded={toolPanelOpen}
        onclick={() => (toolPanelOpen = !toolPanelOpen)}
      >
        {#if activityCounts.running > 0}
          <Loader2 size={13} class="shrink-0 animate-spin text-accent" />
        {:else if activityCounts.error > 0 || activityCounts.rejected > 0}
          <CircleAlert size={13} class="shrink-0 text-warn" />
        {:else}
          <Wrench size={13} class="shrink-0 text-muted" />
        {/if}
        <span class="shrink-0 text-[12px] font-medium text-ink2">{activityTitle}</span>
        <span class="min-w-0 flex-1 truncate text-[11px] text-muted">{activitySummary}</span>
        <span class="shrink-0 text-[11px] text-muted">{toolPanelOpen ? "Hide" : "Details"}</span>
        {#if toolPanelOpen}
          <ChevronDown size={13} class="shrink-0 text-muted" />
        {:else}
          <ChevronRight size={13} class="shrink-0 text-muted" />
        {/if}
      </button>
      {#if toolPanelOpen}
        <div class="max-h-52 divide-y divide-line overflow-y-auto border-t border-line bg-surface">
          {#each activity as item (item.key)}
            <details class="group/item">
              <summary class="flex cursor-pointer list-none items-center gap-2 px-3 py-1.5 transition hover:bg-surface2/60">
                {#if item.status === "running"}
                  <Loader2 size={12} class="shrink-0 animate-spin text-accent" />
                {:else if item.status === "ok"}
                  <Check size={12} class="shrink-0 text-ok" />
                {:else if item.status === "rejected"}
                  <CircleAlert size={12} class="shrink-0 text-muted" />
                {:else}
                  <CircleAlert size={12} class="shrink-0 text-bad" />
                {/if}
                <span class="shrink-0 text-[11.5px] font-medium text-ink">{toolTitle(item.toolName)}</span>
                <span class="shrink-0 font-mono text-[10px] text-muted">{item.toolName}</span>
                <span class="min-w-0 flex-1 truncate text-[11px] text-muted">{item.message}</span>
                {#if item.status === "ok"}
                  <span class="chip-ok shrink-0 !px-1 !py-0 !text-[10px]">done</span>
                {:else if item.status === "running"}
                  <span class="chip-accent shrink-0 !px-1 !py-0 !text-[10px]">running</span>
                {:else if item.status === "rejected"}
                  <span class="chip-neutral shrink-0 !px-1 !py-0 !text-[10px]">rejected</span>
                {:else}
                  <span class="chip-bad shrink-0 !px-1 !py-0 !text-[10px]">failed</span>
                {/if}
                <ChevronDown size={11} class="shrink-0 text-muted transition group-open/item:rotate-180" />
              </summary>
              <div class="space-y-2 px-3 pb-2.5 pl-8">
                {#if item.args}
                  <div>
                    <div class="mb-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Arguments</div>
                    <pre class="max-h-36 overflow-auto rounded-md border border-line bg-surface2/70 px-2 py-1.5 font-mono text-[10.5px] leading-relaxed text-ink2">{item.args}</pre>
                  </div>
                {/if}
                {#if item.result}
                  <div>
                    <div class="mb-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">Result</div>
                    <pre class="max-h-40 overflow-auto rounded-md border border-line bg-surface2/70 px-2 py-1.5 font-mono text-[10.5px] leading-relaxed text-ink2">{item.result}</pre>
                  </div>
                {:else if item.message}
                  <p class="text-[11px] text-muted">{clip(item.message, 240)}</p>
                {/if}
              </div>
            </details>
          {/each}
        </div>
      {/if}
    </div>
  {/if}

  <!-- Messages -->
  <div
    bind:this={scrollEl}
    class="ai-chat-messages {compact
      ? 'max-h-[46vh] min-h-[140px]'
      : 'min-h-[180px] flex-1 sm:min-h-[300px]'} space-y-3.5 overflow-y-auto rounded-lg border border-line bg-bg/40 p-3.5"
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
          <div class="max-w-[85%] whitespace-pre-wrap break-words rounded-xl rounded-tr-sm border border-accent/25 bg-accentsoft px-3.5 py-2.5 text-[13px] leading-relaxed text-ink">{m.content}</div>
          <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted"><User size={13} /></div>
        </div>
      {:else if m.role === "assistant"}
        <div class="flex gap-2">
          <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accentsoft text-accent"><Bot size={13} /></div>
          <div class="min-w-0 flex-1">
            <MarkdownView content={m.content} className="ai-markdown" />
            <div class="mt-1 flex flex-wrap items-center gap-2">
              {#if m.status === "stopped"}
                <span class="text-[10.5px] text-muted">Stopped</span>
              {/if}
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-md px-1 py-0.5 text-[10.5px] font-medium text-muted transition hover:bg-surface2 hover:text-ink"
                title="Copy answer"
                onclick={() => void copyAnswer(m)}
              >
                {#if copiedId === m.id}
                  <Check size={11} class="text-ok" /> Copied
                {:else}
                  <Copy size={11} /> Copy
                {/if}
              </button>
            </div>
            {#if m.status === "limit" && !ai.running}
              <button type="button" class="btn-secondary mt-1.5 !h-8 !px-2.5 !text-xs" onclick={() => void ai.continueLast(screenContext())}>
                <Play size={12} /> Continue
              </button>
            {/if}
          </div>
        </div>
      {/if}
    {/each}

    {#if ai.running}
      <div class="flex gap-2">
        <div class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accentsoft text-accent"><Bot size={13} /></div>
        <div class="min-w-0 flex-1">
          {#if ai.reasoning}
            <details class="mb-2 rounded-lg border border-line bg-surface2/50 px-2.5 py-1.5">
              <summary class="flex cursor-pointer list-none items-center gap-1.5 text-[11.5px] font-medium text-muted">
                <Brain size={12} /> Thinking
              </summary>
              <div class="mt-1.5 whitespace-pre-wrap break-words text-[11.5px] leading-relaxed text-muted">{ai.reasoning}</div>
            </details>
          {/if}
          {#if ai.streaming}
            <MarkdownView content={ai.streaming} className="ai-markdown" />
            <span class="ai-cursor" aria-hidden="true"></span>
          {:else}
            <span class="inline-flex items-center gap-1.5 text-xs text-muted"><Loader2 size={12} class="animate-spin" /> Thinking…</span>
          {/if}
        </div>
      </div>
    {/if}
  </div>

  <!-- Approval cards: structured, human-readable review -->
  {#if ai.activeApprovals.length > 0}
    <div class="mt-2 space-y-2">
      <div class="flex items-center gap-1.5 px-0.5 text-[11px] font-semibold uppercase tracking-[0.1em] text-warn">
        <ShieldAlert size={12} /> Waiting for your approval ({ai.activeApprovals.length})
      </div>
      {#each ai.activeApprovals as a (a.callId)}
        <AiApprovalCard approval={a} onapprove={(callId, ok) => void ai.approve(callId, ok)} />
      {/each}
    </div>
  {/if}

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
      class="input max-h-[168px] min-h-[42px] flex-1 resize-none py-2.5"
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
      <button type="submit" class="btn-accent !h-[42px] !px-3.5" disabled={!draft.trim() || !hasProvider} title="Send" aria-label="Send message">
        <Send size={15} />
      </button>
      {#if ai.messages.some((m) => m.role === "user")}
        <button type="button" class="btn-secondary !h-[42px] !px-3" onclick={() => void ai.regenerate()} title="Regenerate the last answer" aria-label="Regenerate the last answer">
          <RotateCcw size={14} />
        </button>
      {/if}
    {/if}
  </form>
</div>
