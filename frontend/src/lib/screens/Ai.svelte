<script lang="ts">
  import { onMount } from "svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import ProviderFormModal from "../components/ProviderFormModal.svelte";
  import AiChatPanel from "../components/AiChatPanel.svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import type {
    AuditEntry,
    EmbeddingConfig,
    Memory,
    Model,
    ModelTestResult,
    Provider,
    RAGResult,
    TranscriptionConfig,
  } from "../../../bindings/persona/internal/ai/models";
  import { ai, type AiTab } from "../stores/ai.svelte";
  import { app } from "../stores/app.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Activity,
    Bot,
    Check,
    ChevronDown,
    ChevronRight,
    KeyRound,
    MessageSquarePlus,
    Plug,
    Plus,
    RefreshCw,
    Settings2,
    ShieldCheck,
    Sparkles,
    Star,
    Trash2,
    Undo2,
    Wrench,
    FlaskConical,
    Loader2,
    Brain,
    BookOpen,
    Search,
    Save,
    Database,
    Mic,
  } from "lucide-svelte";

  const tabs: { id: AiTab; label: string; icon: typeof Sparkles }[] = [
    { id: "chat", label: "Chat", icon: Sparkles },
    { id: "providers", label: "Providers", icon: KeyRound },
    { id: "activity", label: "Activity & tools", icon: Activity },
  ];

  // --- Provider tab state ---
  let formOpen = $state(false);
  let editing = $state<Provider | null>(null);
  let deleteTarget = $state<Provider | null>(null);
  let deleting = $state(false);
  let busyId = $state<number | null>(null);
  let msgByProvider = $state<Record<number, string>>({});
  let msgBad = $state<Record<number, boolean>>({});
  let modelsByProvider = $state<Record<number, Model[]>>({});
  let expanded = $state<number | null>(null);
  let presetBusy = $state(false);
  let testing = $state<Record<string, boolean>>({});
  let testResults = $state<Record<string, ModelTestResult>>({});
  let stepsDraft = $state(64);
  let stepsBusy = $state(false);
  let stepsError = $state("");

  // --- Memory & notes RAG state ---
  let memories = $state<Memory[]>([]);
  let memText = $state("");
  let memPinned = $state(false);
  let memBusy = $state(false);
  let memError = $state("");
  let ragCfg = $state<EmbeddingConfig | null>(null);
  let ragProviderId = $state(0);
  let ragModel = $state("");
  let ragBusy = $state(false);
  let ragIndexing = $state(false);
  let ragError = $state("");
  let ragQuery = $state("");
  let ragSearching = $state(false);
  let ragResult = $state<RAGResult | null>(null);
  let transCfg = $state<TranscriptionConfig | null>(null);
  let transProviderId = $state(0);
  let transModel = $state("");
  let transBusy = $state(false);
  let transError = $state("");

  onMount(() => {
    void loadMemoryAndRag();
  });

  async function loadMemoryAndRag() {
    try {
      memories = (await AIService.ListMemories()) ?? [];
    } catch {
      memories = [];
    }
    try {
      const cfg = await AIService.EmbeddingConfig();
      ragCfg = cfg;
      ragProviderId = cfg.providerId ?? 0;
      ragModel = cfg.model ?? "";
    } catch (e) {
      ragError = errorMessage(e);
    }
    try {
      const cfg = await AIService.GetTranscriptionConfig();
      transCfg = cfg;
      transProviderId = cfg.providerId ?? 0;
      transModel = cfg.model ?? "";
    } catch (e) {
      transError = errorMessage(e);
    }
  }

  async function addMemory() {
    const content = memText.trim();
    if (!content || memBusy) return;
    memBusy = true;
    memError = "";
    try {
      await AIService.SaveMemory({ id: 0, content, pinned: memPinned });
      memText = "";
      memPinned = false;
      toasts.success("Memory saved");
      await loadMemoryAndRag();
    } catch (e) {
      memError = errorMessage(e);
    } finally {
      memBusy = false;
    }
  }

  async function toggleMemoryPin(m: Memory) {
    try {
      await AIService.SaveMemory({ id: m.id, content: m.content, pinned: !m.pinned });
      await loadMemoryAndRag();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function deleteMemory(m: Memory) {
    try {
      await AIService.DeleteMemory(m.id);
      toasts.success("Memory removed");
      await loadMemoryAndRag();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function saveRagConfig() {
    if (ragBusy) return;
    if (!ragModel.trim()) {
      ragError = "Embedding model is required (for example text-embedding-3-small or nomic-embed-text).";
      return;
    }
    ragBusy = true;
    ragError = "";
    try {
      const cfg = await AIService.SetEmbeddingConfig(Number(ragProviderId) || 0, ragModel.trim());
      ragCfg = cfg;
      ragProviderId = cfg.providerId ?? 0;
      ragModel = cfg.model ?? ragModel.trim();
      toasts.success("Embedding settings saved");
    } catch (e) {
      ragError = errorMessage(e);
    } finally {
      ragBusy = false;
    }
  }

  async function saveTranscriptionConfig() {
    if (transBusy) return;
    if (!transModel.trim()) {
      transError = "Transcription model is required (for example whisper-1, gpt-4o-transcribe or a local whisper model).";
      return;
    }
    transBusy = true;
    transError = "";
    try {
      const cfg = await AIService.SetTranscriptionConfig(Number(transProviderId) || 0, transModel.trim());
      transCfg = cfg;
      transProviderId = cfg.providerId ?? 0;
      transModel = cfg.model ?? transModel.trim();
      toasts.success("Transcription settings saved");
    } catch (e) {
      transError = errorMessage(e);
    } finally {
      transBusy = false;
    }
  }

  async function indexNotes() {
    if (ragIndexing) return;
    ragIndexing = true;
    ragError = "";
    try {
      const res = await AIService.IndexNotes();
      toasts.success(`Indexed ${res.indexed} notes, skipped ${res.skipped} unchanged, removed ${res.removed} stale (${res.total} total)`);
      const cfg = await AIService.EmbeddingConfig();
      ragCfg = cfg;
    } catch (e) {
      ragError = errorMessage(e);
      toasts.error(ragError);
    } finally {
      ragIndexing = false;
    }
  }

  async function askNotes() {
    const q = ragQuery.trim();
    if (!q || ragSearching) return;
    ragSearching = true;
    ragError = "";
    try {
      ragResult = await AIService.SearchNotesRAG(q, 5);
    } catch (e) {
      ragError = errorMessage(e);
      ragResult = null;
    } finally {
      ragSearching = false;
    }
  }

  $effect(() => {
    stepsDraft = ai.maxSteps;
  });

  function testKey(providerId: number, modelId: string, mode: string): string {
    return `${providerId}:${modelId}:${mode}`;
  }

  async function testModel(p: Provider, m: Model, mode: "text" | "tool") {
    const k = testKey(p.id, m.modelId, mode);
    if (testing[k]) return;
    testing = { ...testing, [k]: true };
    try {
      const res = await AIService.TestModel(p.id, m.modelId, mode);
      testResults = { ...testResults, [k]: res };
    } catch (e) {
      testResults = {
        ...testResults,
        [k]: { ok: false, mode, model: m.modelId, latencyMs: 0, reply: "", toolName: "", toolArgs: "", detail: errorMessage(e) },
      };
    } finally {
      const next = { ...testing };
      delete next[k];
      testing = next;
    }
  }

  async function toggleModelTools(p: Provider, m: Model) {
    const next = !m.supportsTools;
    try {
      await AIService.SetModelEnabled(p.id, m.modelId, m.enabled, next);
      const list = modelsByProvider[p.id] ?? [];
      modelsByProvider = {
        ...modelsByProvider,
        [p.id]: list.map((x) => (x.modelId === m.modelId ? { ...x, supportsTools: next } : x)),
      };
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function setDefaultModel(p: Provider, modelId: string) {
    try {
      await AIService.UpdateProvider({
        id: p.id,
        name: p.name,
        baseUrl: p.baseUrl,
        apiKey: "",
        defaultModel: modelId,
        enabled: p.enabled,
        isKeyRoutePreset: p.isKeyRoutePreset,
        clearKey: false,
      });
      toasts.success(`Default model set to ${modelId}`);
      await ai.loadProviders();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function saveMaxSteps() {
    const n = Math.round(Number(stepsDraft));
    if (!Number.isFinite(n) || n < 1 || n > 200) {
      stepsError = "Use a whole number from 1 to 200.";
      return;
    }
    stepsError = "";
    stepsBusy = true;
    try {
      const ok = await ai.setMaxSteps(n);
      if (ok) stepsDraft = ai.maxSteps;
    } finally {
      stepsBusy = false;
    }
  }

  function openAdd() {
    editing = null;
    formOpen = true;
  }

  function openEdit(p: Provider) {
    editing = p;
    formOpen = true;
  }

  async function useKeyRoute() {
    if (presetBusy) return;
    presetBusy = true;
    try {
      const p = await AIService.KeyRoutePreset();
      toasts.success(`KeyRoute preset ready (${p.baseUrl})`);
      await ai.loadProviders();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      presetBusy = false;
    }
  }

  async function testProvider(p: Provider) {
    busyId = p.id;
    try {
      const msg = await AIService.TestConnection(p.id);
      msgByProvider = { ...msgByProvider, [p.id]: msg };
      msgBad = { ...msgBad, [p.id]: false };
    } catch (e) {
      msgByProvider = { ...msgByProvider, [p.id]: errorMessage(e) };
      msgBad = { ...msgBad, [p.id]: true };
    } finally {
      busyId = null;
    }
  }

  async function fetchModels(p: Provider) {
    busyId = p.id;
    try {
      const list = (await AIService.FetchModels(p.id)) ?? [];
      modelsByProvider = { ...modelsByProvider, [p.id]: list };
      expanded = p.id;
      msgByProvider = { ...msgByProvider, [p.id]: `Fetched ${list.length} models.` };
      msgBad = { ...msgBad, [p.id]: false };
      await ai.loadProviders();
    } catch (e) {
      msgByProvider = { ...msgByProvider, [p.id]: errorMessage(e) };
      msgBad = { ...msgBad, [p.id]: true };
    } finally {
      busyId = null;
    }
  }

  async function toggleModels(p: Provider) {
    if (expanded === p.id) {
      expanded = null;
      return;
    }
    try {
      const list = (await AIService.ListModels(p.id)) ?? [];
      modelsByProvider = { ...modelsByProvider, [p.id]: list };
      expanded = p.id;
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function toggleModel(p: Provider, m: Model, enabled: boolean) {
    try {
      await AIService.SetModelEnabled(p.id, m.modelId, enabled, m.supportsTools);
      const list = modelsByProvider[p.id] ?? [];
      modelsByProvider = {
        ...modelsByProvider,
        [p.id]: list.map((x) => (x.modelId === m.modelId ? { ...x, enabled } : x)),
      };
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDeleteProvider() {
    const target = deleteTarget;
    if (!target || deleting) return;
    deleting = true;
    try {
      await AIService.DeleteProvider(target.id);
      toasts.success("Provider deleted");
      deleteTarget = null;
      await ai.loadProviders();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleting = false;
    }
  }

  // --- Activity tab helpers ---
  function kindChip(kind: string): string {
    if (kind === "delete") return "chip-bad";
    if (kind === "write") return "chip-warn";
    return "chip-neutral";
  }

  function statusChip(a: AuditEntry): string {
    if (a.undoneAt) return "chip-warn";
    if (a.status === "ok") return "chip-ok";
    if (a.status === "rejected") return "chip-neutral";
    return "chip-bad";
  }

  function statusLabel(a: AuditEntry): string {
    if (a.undoneAt) return "undone";
    if (a.status === "ok") return "done";
    if (a.status === "rejected") return "rejected";
    return a.status || "error";
  }

  function shortJson(raw: string): string {
    if (!raw) return "—";
    const flat = raw.replace(/\s+/g, " ").trim();
    return flat.length > 140 ? flat.slice(0, 140) + "…" : flat;
  }

  function when(iso: string): string {
    if (!iso) return "—";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }

  const moduleGroups = $derived.by(() => {
    const map = new Map<string, typeof ai.tools>();
    for (const t of ai.tools) {
      const list = map.get(t.module) ?? [];
      list.push(t);
      map.set(t.module, list);
    }
    return Array.from(map.entries()).map(([module, tools]) => ({ module, tools }));
  });
</script>

<PageHeader eyebrow="Intelligence" title="AI Chat" subtitle="Ask Persona to do anything. Reads run at once, writes wait for your OK, and deletes always ask.">
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => app.navigate("automations")}>
      <Bot size={15} /> Automations
    </button>
    <button class="btn-secondary" onclick={() => (ai.tab = "providers")}>
      <KeyRound size={15} /> Providers
    </button>
    <button class="btn-accent" onclick={() => void ai.newChat()}>
      <MessageSquarePlus size={15} /> New chat
    </button>
  {/snippet}
</PageHeader>

<!-- Tabs -->
<div class="mb-4 flex w-fit items-center gap-1 rounded-[9px] border border-line bg-surface2/70 p-1">
  {#each tabs as t (t.id)}
    {@const Icon = t.icon}
    <button
      class="inline-flex min-h-9 items-center gap-1.5 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {ai.tab === t.id
        ? 'bg-surface text-ink shadow-sm'
        : 'text-muted hover:text-ink'}"
      onclick={() => (ai.tab = t.id)}
    >
      <Icon size={14} /> {t.label}
      {#if t.id === "providers" && ai.providers.length > 0}
        <span class="chip-neutral !px-1 !py-0 !text-[10px]">{ai.providers.length}</span>
      {/if}
    </button>
  {/each}
</div>

{#if ai.tab === "chat"}
  <div class="grid gap-4 lg:grid-cols-[240px_minmax(0,1fr)]">
    <!-- Sessions -->
    <aside class="ai-sessions card flex max-h-[640px] flex-col overflow-hidden">
      <div class="flex items-center justify-between border-b border-line px-3 py-2.5">
        <span class="eyebrow">Chats</span>
        <button class="btn-ghost !h-8 !w-8 !px-0" onclick={() => void ai.newChat()} title="New chat" aria-label="New chat">
          <Plus size={14} />
        </button>
      </div>
      <div class="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-1.5">
        {#if ai.sessions.length === 0}
          <p class="px-2 py-4 text-xs leading-relaxed text-muted">No chats yet. Send a message to start one.</p>
        {/if}
        {#each ai.sessions as s (s.id)}
          <div
            class="group flex items-center gap-1 rounded-lg px-2 py-2 transition {ai.activeId === s.id ? 'bg-accentsoft' : 'hover:bg-surface2'}"
          >
            <button class="min-w-0 flex-1 text-left" onclick={() => void ai.selectSession(s.id)}>
              <div class="truncate text-[12.5px] font-medium {ai.activeId === s.id ? 'text-accent' : 'text-ink'}">{s.title || "New chat"}</div>
              <div class="mt-0.5 text-[10.5px] text-muted">{s.messageCount} messages</div>
            </button>
            <button class="btn-ghost !h-8 !w-8 !px-0 opacity-100 transition min-[900px]:opacity-0 min-[900px]:group-hover:opacity-100" onclick={() => void ai.deleteSession(s.id)} title="Delete chat" aria-label="Delete chat">
              <Trash2 size={13} />
            </button>
          </div>
        {/each}
      </div>
    </aside>

    <!-- Conversation -->
    <div class="ai-conversation-card card flex min-w-0 flex-col p-4">
      {#if ai.activeSession}
        <div class="mb-2 flex items-start justify-between gap-3 border-b border-line pb-2.5">
          <div class="min-w-0">
            <h2 class="truncate text-[14px] font-semibold text-ink">{ai.activeSession.title || "New chat"}</h2>
            <p class="mt-0.5 text-[11px] text-muted">
              {ai.providerName(ai.activeSession.providerId)} · <span class="font-mono">{ai.activeSession.model || "default model"}</span>
            </p>
          </div>
          <span class="chip-accent shrink-0"><ShieldCheck size={11} /> approval guarded</span>
        </div>
      {/if}
      <AiChatPanel onopenproviders={() => (ai.tab = "providers")} />
    </div>
  </div>
{:else if ai.tab === "providers"}
  <div class="space-y-3">
    <div class="card flex flex-wrap items-center justify-between gap-3 p-4">
      <div>
        <div class="text-[13px] font-semibold text-ink">KeyRoute preset</div>
        <p class="mt-0.5 text-xs text-muted">
          One click adds the local KeyRoute gateway at <span class="font-mono">http://127.0.0.1:11435/v1</span> with model <span class="font-mono">auto</span>.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-primary" onclick={() => void useKeyRoute()} disabled={presetBusy}>
          <Sparkles size={14} /> {presetBusy ? "Adding…" : "Use KeyRoute preset"}
        </button>
        <button class="btn-accent" onclick={openAdd}>
          <Plus size={14} /> Add provider
        </button>
      </div>
    </div>

    {#if ai.providers.length === 0}
      <div class="card p-8 text-center">
        <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-accentsoft text-accent"><KeyRound size={20} /></div>
        <h3 class="mt-3 text-sm font-semibold text-ink">No providers yet</h3>
        <p class="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted">
          Add any OpenAI-compatible provider, or use the KeyRoute preset above. API keys stay in your OS keychain (with a local 0600 fallback file when the keychain is not available) and never enter the database or logs.
        </p>
      </div>
    {/if}

    {#each ai.providers as p (p.id)}
      <div class="card p-4">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="text-[14px] font-semibold text-ink">{p.name || "Provider"}</h3>
              {#if p.isKeyRoutePreset}<span class="chip-accent">KeyRoute preset</span>{/if}
              {#if p.enabled}<span class="chip-ok">Enabled</span>{:else}<span class="chip-neutral">Disabled</span>{/if}
              {#if p.hasKey}
                <span class="chip-teal inline-flex items-center gap-1"><KeyRound size={10} /> Key in keychain</span>
              {:else}
                <span class="chip-neutral">No key</span>
              {/if}
            </div>
            <div class="mt-1 truncate font-mono text-[11.5px] text-muted">{p.baseUrl}</div>
            <div class="mt-0.5 text-[11.5px] text-muted">Default model: <span class="font-mono text-ink2">{p.defaultModel || "—"}</span></div>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void testProvider(p)} disabled={busyId === p.id}>
              <ShieldCheck size={13} /> Test
            </button>
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void fetchModels(p)} disabled={busyId === p.id}>
              <RefreshCw size={13} class={busyId === p.id ? "animate-spin" : ""} /> Fetch models
            </button>
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => openEdit(p)}>
              <Settings2 size={13} /> Edit
            </button>
            <button class="btn-danger !h-8" onclick={() => (deleteTarget = p)}>
              <Trash2 size={13} /> Delete
            </button>
          </div>
        </div>

        {#if msgByProvider[p.id]}
          <div class="mt-2.5 rounded-lg border px-3 py-2 text-xs {msgBad[p.id] ? 'border-bad/25 bg-badsoft text-bad' : 'border-ok/25 bg-oksoft text-ok'}">
            {msgByProvider[p.id]}
          </div>
        {/if}

        <div class="mt-3 border-t border-line pt-2.5">
          <button class="btn-ghost !h-8 !px-1.5" onclick={() => void toggleModels(p)}>
            {#if expanded === p.id}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
            Models {#if modelsByProvider[p.id]}({(modelsByProvider[p.id] ?? []).length}){/if}
          </button>
          {#if expanded === p.id}
            {@const list = modelsByProvider[p.id] ?? []}
            {#if list.length === 0}
              <p class="mt-1.5 px-1.5 text-xs text-muted">No models cached yet. Click “Fetch models” to load the list from the provider.</p>
            {:else}
              <div class="mt-1.5 grid gap-2">
                {#each list as m (m.modelId)}
                  {@const kText = testKey(p.id, m.modelId, "text")}
                  {@const kTool = testKey(p.id, m.modelId, "tool")}
                  {@const textRes = testResults[kText]}
                  {@const toolRes = testResults[kTool]}
                  <div class="rounded-lg border border-line px-2.5 py-2 text-xs {m.enabled ? '' : 'opacity-65'}">
                    <div class="flex flex-wrap items-center gap-2">
                      <input type="checkbox" aria-label={`Enable model ${m.modelId}`} checked={m.enabled} onchange={(e) => void toggleModel(p, m, (e.currentTarget as HTMLInputElement).checked)} />
                      <span class="min-w-0 flex-1 truncate font-mono text-[11.5px] font-medium text-ink" title={m.modelId}>{m.modelId}</span>
                      {#if m.contextLimit > 0}<span class="shrink-0 text-[10px] text-muted">{Math.round(m.contextLimit / 1000)}k ctx</span>{/if}
                      <button
                        type="button"
                        class="inline-flex items-center gap-1 rounded-md border border-line px-1.5 py-0.5 text-[10.5px] font-medium transition {m.supportsTools ? 'bg-accentsoft text-accent' : 'text-muted hover:text-ink'}"
                        title="Does this model support tool calling?"
                        onclick={() => void toggleModelTools(p, m)}
                      >
                        <Wrench size={10} /> {m.supportsTools ? "Tools on" : "Tools off"}
                      </button>
                      {#if p.defaultModel === m.modelId}
                        <span class="chip-accent shrink-0"><Star size={10} /> Default</span>
                      {:else}
                        <button type="button" class="btn-ghost !h-7 !px-1.5 !text-[10.5px]" title="Use this model for new chats" onclick={() => void setDefaultModel(p, m.modelId)}>
                          <Star size={10} /> Set default
                        </button>
                      {/if}
                    </div>
                    <div class="mt-1.5 flex flex-wrap items-center gap-1.5 pl-6">
                      <button type="button" class="btn-secondary !h-7 !px-2 !text-[11px]" disabled={!!testing[kText]} onclick={() => void testModel(p, m, "text")}>
                        {#if testing[kText]}<Loader2 size={11} class="animate-spin" /> Testing…{:else}<FlaskConical size={11} /> Test answer{/if}
                      </button>
                      <button type="button" class="btn-secondary !h-7 !px-2 !text-[11px]" disabled={!!testing[kTool]} onclick={() => void testModel(p, m, "tool")}>
                        {#if testing[kTool]}<Loader2 size={11} class="animate-spin" /> Testing…{:else}<Wrench size={11} /> Test tool call{/if}
                      </button>
                    </div>
                    {#if textRes || toolRes}
                      <div class="mt-1.5 space-y-1 pl-6">
                        {#if textRes}
                          <div class="flex flex-wrap items-start gap-1.5 text-[11px] leading-relaxed">
                            <span class="{textRes.ok ? 'chip-ok' : 'chip-bad'} shrink-0">{textRes.ok ? "Text OK" : "Text failed"}{#if textRes.latencyMs > 0} · {textRes.latencyMs} ms{/if}</span>
                            <span class="min-w-0 flex-1 break-words text-ink2">{textRes.ok ? (textRes.reply || textRes.detail) : textRes.detail}</span>
                          </div>
                        {/if}
                        {#if toolRes}
                          <div class="flex flex-wrap items-start gap-1.5 text-[11px] leading-relaxed">
                            <span class="{toolRes.ok ? 'chip-ok' : 'chip-bad'} shrink-0">{toolRes.ok ? "Tools OK" : "Tools failed"}{#if toolRes.latencyMs > 0} · {toolRes.latencyMs} ms{/if}</span>
                            <span class="min-w-0 flex-1 break-words text-ink2">{toolRes.detail}{#if toolRes.ok && toolRes.reply} Reply: {toolRes.reply}{/if}</span>
                          </div>
                        {/if}
                      </div>
                    {/if}
                  </div>
                {/each}
              </div>
            {/if}
          {/if}
        </div>
      </div>
    {/each}

    <!-- Persistent AI memory -->
    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div>
          <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-ink"><Brain size={14} class="text-accent" /> AI memory</h3>
          <p class="mt-0.5 text-xs text-muted">Facts and preferences the assistant remembers across every chat. Pinned items appear first; AI can also manage memory through tools.</p>
        </div>
        <span class="chip-neutral">{memories.length} memories</span>
      </div>
      <div class="space-y-3 p-4">
        <form class="flex flex-wrap items-center gap-2" onsubmit={(e) => { e.preventDefault(); void addMemory(); }}>
          <input class="input !h-9 min-w-[200px] flex-1 text-xs" bind:value={memText} placeholder="Remember that I prefer concise answers with bullet points…" aria-label="New memory" />
          <label class="flex shrink-0 items-center gap-1.5 text-[11.5px] text-ink2"><input type="checkbox" bind:checked={memPinned} /> Pin</label>
          <button type="submit" class="btn-secondary !h-9 !px-3 !text-xs" disabled={memBusy || !memText.trim()}>
            {#if memBusy}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if} Save memory
          </button>
        </form>
        {#if memError}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{memError}</p>{/if}
        {#if memories.length === 0}
          <p class="rounded-lg border border-dashed border-line px-3 py-3 text-xs text-muted">No memories yet. Add preferences, working style or facts you want Persona to always know.</p>
        {:else}
          <div class="space-y-1.5">
            {#each memories as m (m.id)}
              <div class="flex items-start gap-2 rounded-lg border border-line bg-bg/40 px-3 py-2">
                <button class="shrink-0 transition hover:text-accent {m.pinned ? 'text-accent' : 'text-muted'}" aria-label={m.pinned ? "Unpin memory" : "Pin memory"} title={m.pinned ? "Pinned" : "Pin"} onclick={() => void toggleMemoryPin(m)}>
                  <Star size={13} />
                </button>
                <span class="min-w-0 flex-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{m.content}</span>
                <button class="shrink-0 text-muted transition hover:text-bad" aria-label="Delete memory" onclick={() => void deleteMemory(m)}><Trash2 size={13} /></button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    <!-- Notes RAG -->
    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div>
          <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-ink"><BookOpen size={14} class="text-rose" /> Notes RAG (embeddings)</h3>
          <p class="mt-0.5 text-xs text-muted">Index active notes with an OpenAI-compatible embeddings endpoint so AI chat and <span class="font-mono">notes_semantic_search</span> can find relevant notes semantically. Falls back to keyword search when unavailable.</p>
        </div>
        <span class="chip-{ragCfg?.configured ? 'ok' : 'neutral'}">{ragCfg?.configured ? `${ragCfg.indexedCount} indexed` : "Not configured"}</span>
      </div>
      <div class="space-y-3 p-4">
        <div class="grid gap-2 sm:grid-cols-[190px_minmax(0,1fr)_auto]">
          <select class="input !h-9 text-xs" bind:value={ragProviderId} aria-label="Embedding provider">
            <option value={0}>Default enabled provider</option>
            {#each ai.providers as p (p.id)}
              <option value={p.id}>{p.name} · {p.baseUrl}</option>
            {/each}
          </select>
          <input class="input !h-9 font-mono text-xs" bind:value={ragModel} placeholder="Embedding model (e.g. text-embedding-3-small / nomic-embed-text)" aria-label="Embedding model" />
          <button class="btn-secondary !h-9 !px-3 !text-xs" onclick={() => void saveRagConfig()} disabled={ragBusy}>
            {#if ragBusy}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if} Save
          </button>
        </div>
        {#if ragError}<p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{ragError}</p>{/if}
        <div class="flex flex-wrap items-center gap-2">
          <button class="btn-accent !h-8 !px-3 !text-xs" onclick={() => void indexNotes()} disabled={ragIndexing || !ragCfg?.configured} title={ragCfg?.configured ? "Embed active notes" : "Configure a provider and embedding model first"}>
            {#if ragIndexing}<Loader2 size={13} class="animate-spin" /> Indexing…{:else}<Database size={13} /> Index notes{/if}
          </button>
          {#if ragCfg?.configured}
            <span class="text-[11px] text-muted">Model: <span class="font-mono">{ragCfg.model}</span>{#if ragCfg.providerName} · {ragCfg.providerName}{/if}</span>
          {/if}
        </div>
        <form class="flex flex-wrap items-center gap-2 border-t border-line pt-3" onsubmit={(e) => { e.preventDefault(); void askNotes(); }}>
          <input class="input !h-9 min-w-[200px] flex-1 text-xs" bind:value={ragQuery} placeholder="Test search your notes (e.g. what did I decide about pricing?)" aria-label="Test notes RAG search" />
          <button type="submit" class="btn-secondary !h-9 !px-3 !text-xs" disabled={ragSearching || !ragQuery.trim()}>
            {#if ragSearching}<Loader2 size={13} class="animate-spin" />{:else}<Search size={13} />{/if} Search notes
          </button>
        </form>
        {#if ragResult}
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-2 text-[11px] text-muted">
              <span class="chip-{ragResult.mode === 'semantic' ? 'ok' : 'neutral'}">{ragResult.mode === "semantic" ? "Semantic" : "Keyword"}</span>
              {#if ragResult.warning}<span class="min-w-0 flex-1 text-warn">{ragResult.warning}</span>{/if}
            </div>
            {#if (ragResult.hits ?? []).length === 0}
              <p class="text-xs text-muted">No matching notes.</p>
            {:else}
              {#each ragResult.hits ?? [] as h (h.noteId)}
                <button class="block w-full rounded-lg border border-line bg-bg/40 px-3 py-2 text-left transition hover:border-linestrong" onclick={() => { ai.tab = "chat"; app.navigate("notes"); }} title="Open Notes screen">
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate text-[12.5px] font-medium text-ink">{h.title || "Untitled note"}</span>
                    {#if h.score > 0}<span class="shrink-0 text-[10.5px] tabular-nums text-muted">score {h.score.toFixed(2)}</span>{/if}
                  </div>
                  <div class="mt-0.5 line-clamp-2 text-[11.5px] text-muted">{h.excerpt}</div>
                </button>
              {/each}
            {/if}
          </div>
        {/if}
      </div>
    </div>

    <!-- Voice & transcription -->
    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div class="min-w-0">
          <h3 class="flex items-center gap-1.5 text-[13px] font-semibold text-ink"><Mic size={14} class="text-teal" /> Voice &amp; transcription</h3>
          <p class="mt-0.5 text-xs text-muted">
            Transcribe recorded voice from Quick Capture with an OpenAI-compatible <span class="font-mono">/audio/transcriptions</span> endpoint. API keys stay in your OS keychain. Android native speech recognition works without this configuration.
          </p>
        </div>
        <span class="chip-{transCfg?.configured ? 'ok' : 'neutral'} shrink-0">{transCfg?.configured ? "Configured" : "Not configured"}</span>
      </div>
      <div class="space-y-3 p-4">
        <div class="grid min-w-0 gap-2 sm:grid-cols-[190px_minmax(0,1fr)_auto]">
          <select class="input !h-9 min-w-0 text-xs" bind:value={transProviderId} aria-label="Transcription provider">
            <option value={0}>Default enabled provider</option>
            {#each ai.providers as p (p.id)}
              <option value={p.id}>{p.name} · {p.baseUrl}</option>
            {/each}
          </select>
          <input
            class="input !h-9 min-w-0 font-mono text-xs"
            bind:value={transModel}
            placeholder="Transcription model (e.g. whisper-1 / gpt-4o-transcribe / local whisper model)"
            aria-label="Transcription model"
          />
          <button class="btn-secondary !h-9 w-full !justify-center !px-3 !text-xs sm:w-auto" onclick={() => void saveTranscriptionConfig()} disabled={transBusy}>
            {#if transBusy}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if} Save
          </button>
        </div>
        {#if transError}<p class="break-words rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{transError}</p>{/if}
        <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-muted">
          {#if transCfg?.configured}
            <span class="chip-ok max-w-full break-all">Model: <span class="font-mono">{transCfg.model}</span>{#if transCfg.providerName} · {transCfg.providerName}{/if}</span>
          {:else if transCfg?.providerName}
            <span class="min-w-0 break-words">Provider: {transCfg.providerName}</span>
          {/if}
          <span class="min-w-0 break-words">Audio only, 25 MB max (webm, ogg, wav, m4a, mp4, mp3). Audio memos stay local; Quick Capture voice recordings are sent only to the provider configured here.</span>
        </div>
      </div>
    </div>
  </div>

{#if deleteTarget}
  <ConfirmDialog
    title="Delete provider?"
    message={`Remove “${deleteTarget.name}” and its saved API key? Chats that used this provider will need a different one.`}
    confirmLabel="Delete provider"
    busy={deleting}
    onconfirm={() => void confirmDeleteProvider()}
    onclose={() => (deleteTarget = null)}
  />
{/if}
{:else}
  <div class="space-y-4">
    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Audit log</h3>
          <p class="mt-0.5 text-xs text-muted">Every AI write, update and delete is recorded here. Undo applies the inverse change.</p>
        </div>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void ai.loadAudit()}>
          <RefreshCw size={13} /> Refresh
        </button>
      </div>
      {#if ai.audit.length === 0}
        <p class="px-4 py-8 text-center text-xs text-muted">No AI actions yet. Ask the assistant to change something to see it here.</p>
      {:else}
        <div class="divide-y divide-line">
          {#each ai.audit as a (a.id)}
            <div class="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="text-[12.5px] font-medium text-ink">{a.toolName}</span>
                  <span class={kindChip(a.kind)}>{a.kind}</span>
                  <span class={statusChip(a)}>{statusLabel(a)}</span>
                  <span class="chip-neutral">{a.module}</span>
                  {#if a.entityId > 0}<span class="text-[11px] text-muted">#{a.entityId}</span>{/if}
                  <span class="text-[11px] text-muted">{when(a.createdAt)}</span>
                </div>
                <div class="mt-1 truncate font-mono text-[11px] text-muted" title={a.argsJson}>{shortJson(a.argsJson)}</div>
                {#if a.error}
                  <div class="mt-1 text-[11px] text-bad">{a.error}</div>
                {/if}
                {#if a.undoneAt}
                  <div class="mt-1 text-[11px] text-warn">Undone {when(a.undoneAt)}</div>
                {/if}
              </div>
              <div class="shrink-0">
                {#if a.canUndo}
                  <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void ai.undoAudit(a.id)}>
                    <Undo2 size={13} /> Undo
                  </button>
                {:else if a.status === "ok" && !a.undoneAt}
                  <span class="text-[11px] text-muted">No undo</span>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Tool registry</h3>
          <p class="mt-0.5 text-xs text-muted">
            {ai.tools.length} tools from all modules, shared with MCP later. The step limit is a safety ceiling, not a target — raise it if a long task needs more steps.
          </p>
        </div>
        <span class="chip-neutral"><Plug size={11} /> shared registry</span>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-line bg-surface2/40 px-4 py-2.5">
        <div class="min-w-0">
          <div class="text-xs font-medium text-ink">Tool steps per message</div>
          <p class="mt-0.5 text-[11px] text-muted">Current limit: {ai.maxSteps}. Default 64, allowed range 1–200.</p>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <input
            type="number"
            min="1"
            max="200"
            step="1"
            class="input !h-8 !w-20 !py-1 text-center text-xs"
            aria-label="Maximum tool steps per message"
            bind:value={stepsDraft}
            onkeydown={(e) => {
              if (e.key === "Enter") void saveMaxSteps();
            }}
          />
          <button type="button" class="btn-secondary !h-8 !px-2.5 !text-xs" disabled={stepsBusy} onclick={() => void saveMaxSteps()}>
            {stepsBusy ? "Saving…" : "Save limit"}
          </button>
        </div>
        {#if stepsError}<p class="w-full text-[11px] text-bad">{stepsError}</p>{/if}
      </div>
      <div class="space-y-2 p-4">
        {#each moduleGroups as g (g.module)}
          <details class="rounded-lg border border-line">
            <summary class="flex cursor-pointer list-none items-center justify-between gap-2 px-3 py-2 text-xs font-medium text-ink">
              <span class="inline-flex items-center gap-1.5"><Wrench size={12} class="text-muted" /> {g.module}</span>
              <span class="text-[11px] text-muted">{g.tools.length} tools</span>
            </summary>
            <div class="flex flex-wrap gap-1.5 border-t border-line px-3 py-2.5">
              {#each g.tools as t (t.name)}
                <span class="inline-flex items-center gap-1 rounded-md border border-line bg-surface2/50 px-1.5 py-0.5 font-mono text-[10.5px] text-ink2" title={t.description}>
                  {#if t.kind === "read"}<Check size={10} class="text-ok" />{:else if t.kind === "delete"}<Trash2 size={10} class="text-bad" />{:else}<Settings2 size={10} class="text-warn" />{/if}
                  {t.name}
                </span>
              {/each}
            </div>
          </details>
        {/each}
      </div>
    </div>
  </div>
{/if}

{#if formOpen}
  <ProviderFormModal provider={editing} onclose={() => (formOpen = false)} onsaved={() => void ai.loadProviders()} />
{/if}
