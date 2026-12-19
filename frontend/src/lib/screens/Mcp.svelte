<script lang="ts">
  import PageHeader from "../components/PageHeader.svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import McpServerModal from "../components/McpServerModal.svelte";
  import * as MCPService from "../../../bindings/persona/mcpservice";
  import type { ClientServer, ClientTool } from "../../../bindings/persona/internal/mcp/models";
  import { app } from "../stores/app.svelte";
  import { mcp, type McpTab } from "../stores/mcp.svelte";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import {
    Check,
    ChevronDown,
    ChevronRight,
    Copy,
    Eye,
    EyeOff,
    Globe,
    Plug,
    Plus,
    RefreshCw,
    RotateCcw,
    Server,
    Settings2,
    ShieldCheck,
    Terminal,
    Trash2,
    Wrench,
    X,
  } from "lucide-svelte";

  const tabs: { id: McpTab; label: string; icon: typeof Plug }[] = [
    { id: "server", label: "Server", icon: Server },
    { id: "client", label: "Client", icon: Plug },
    { id: "calls", label: "Call log", icon: Wrench },
  ];

  let showToken = $state(false);
  let rotateOpen = $state(false);
  let rotating = $state(false);

  const serverAvailable = $derived(
    (app.status?.serverSupported ?? true) && (mcp.status?.available ?? true),
  );

  // --- Client tab state ---
  let formOpen = $state(false);
  let editing = $state<ClientServer | null>(null);
  let deleteTarget = $state<ClientServer | null>(null);
  let deleting = $state(false);
  let busyId = $state<number | null>(null);
  let expanded = $state<number | null>(null);
  let msgByServer = $state<Record<number, string>>({});
  let msgBad = $state<Record<number, boolean>>({});

  function openAdd() {
    editing = null;
    formOpen = true;
  }

  function openEdit(s: ClientServer) {
    editing = s;
    formOpen = true;
  }

  const settingsJson = $derived.by(() => {
    const st = mcp.status;
    if (!st || !st.available || !st.url || !st.token) return "";
    return JSON.stringify(
      {
        mcpServers: {
          persona: {
            type: "http",
            url: st.url,
            headers: { Authorization: `Bearer ${st.token}` },
          },
        },
      },
      null,
      2,
    );
  });

  const opencodeJson = $derived.by(() => {
    const st = mcp.status;
    if (!st || !st.available || !st.url || !st.token) return "";
    return JSON.stringify(
      {
        mcp: {
          persona: {
            type: "remote",
            url: st.url,
            headers: { Authorization: `Bearer ${st.token}` },
            enabled: true,
          },
        },
      },
      null,
      2,
    );
  });

  async function copy(text: string, label: string) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      toasts.success(`${label} copied`);
    } catch {
      toasts.error("Could not copy to the clipboard");
    }
  }

  async function toggleEnabled(e: Event) {
    const checked = (e.currentTarget as HTMLInputElement).checked;
    try {
      await MCPService.SetEnabled(checked);
      await mcp.loadStatus();
    } catch (err) {
      toasts.error(errorMessage(err));
      await mcp.loadStatus();
    }
  }

  async function toggleReadOnly(e: Event) {
    const checked = (e.currentTarget as HTMLInputElement).checked;
    try {
      await MCPService.SetReadOnly(checked);
      await mcp.loadStatus();
    } catch (err) {
      toasts.error(errorMessage(err));
      await mcp.loadStatus();
    }
  }

  async function confirmRotate() {
    if (rotating || !serverAvailable) return;
    rotating = true;
    try {
      await MCPService.RotateToken();
      toasts.success("Token rotated. Update your client config.");
      rotateOpen = false;
      await mcp.loadStatus();
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      rotating = false;
    }
  }

  async function toggleServerEnabled(s: ClientServer, enabled: boolean) {
    try {
      await MCPService.SetServerEnabled(s.id, enabled);
      await Promise.all([mcp.loadServers(), mcp.loadTools()]);
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function testServer(s: ClientServer) {
    busyId = s.id;
    try {
      const msg = await MCPService.TestServer(s.id);
      msgByServer = { ...msgByServer, [s.id]: msg };
      msgBad = { ...msgBad, [s.id]: false };
    } catch (e) {
      msgByServer = { ...msgByServer, [s.id]: errorMessage(e) };
      msgBad = { ...msgBad, [s.id]: true };
    } finally {
      busyId = null;
    }
  }

  async function discoverTools(s: ClientServer) {
    busyId = s.id;
    try {
      const list = (await MCPService.DiscoverTools(s.id)) ?? [];
      expanded = s.id;
      msgByServer = { ...msgByServer, [s.id]: `Found ${list.length} tools.` };
      msgBad = { ...msgBad, [s.id]: false };
      await Promise.all([mcp.loadServers(), mcp.loadTools()]);
    } catch (e) {
      msgByServer = { ...msgByServer, [s.id]: errorMessage(e) };
      msgBad = { ...msgBad, [s.id]: true };
    } finally {
      busyId = null;
    }
  }

  async function toggleTools(s: ClientServer) {
    if (expanded === s.id) {
      expanded = null;
      return;
    }
    expanded = s.id;
  }

  async function toggleTool(t: ClientTool, enabled: boolean) {
    try {
      await MCPService.SetToolEnabled(t.serverId, t.toolName, enabled);
      mcp.tools = mcp.tools.map((x) =>
        x.serverId === t.serverId && x.toolName === t.toolName ? { ...x, enabled } : x,
      );
      await mcp.loadServers();
    } catch (e) {
      toasts.error(errorMessage(e));
    }
  }

  async function confirmDeleteServer() {
    const target = deleteTarget;
    if (!target || deleting) return;
    deleting = true;
    try {
      await MCPService.DeleteServer(target.id);
      toasts.success("MCP server deleted");
      deleteTarget = null;
      await Promise.all([mcp.loadServers(), mcp.loadTools()]);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      deleting = false;
    }
  }

  function toolsFor(serverId: number): ClientTool[] {
    return mcp.tools.filter((t) => t.serverId === serverId);
  }

  function statusChip(status: string): string {
    if (status === "ok") return "chip-ok";
    if (status === "blocked") return "chip-warn";
    return "chip-bad";
  }

  function when(iso: string): string {
    if (!iso) return "—";
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }
</script>

<PageHeader
  eyebrow="Intelligence"
  title="MCP & Tools"
  subtitle="Connect Persona to outside AI tools from other apps, and let Persona use tools from outside MCP servers."
>
  {#snippet actions()}
    <button class="btn-secondary" onclick={() => void mcp.init()}>
      <RefreshCw size={15} /> Refresh
    </button>
    <button class="btn-accent" onclick={openAdd}>
      <Plus size={15} /> Add MCP server
    </button>
  {/snippet}
</PageHeader>

<!-- Tabs -->
<div class="mb-4 flex w-fit items-center gap-1 rounded-[9px] border border-line bg-surface2/70 p-1">
  {#each tabs as t (t.id)}
    {@const Icon = t.icon}
    <button
      class="inline-flex min-h-9 items-center gap-1.5 rounded-[7px] px-3 py-1.5 text-[12px] font-medium transition {mcp.tab === t.id
        ? 'bg-surface text-ink shadow-sm'
        : 'text-muted hover:text-ink'}"
      onclick={() => (mcp.tab = t.id)}
    >
      <Icon size={14} /> {t.label}
      {#if t.id === "client" && mcp.servers.length > 0}
        <span class="chip-neutral !px-1 !py-0 !text-[10px]">{mcp.servers.length}</span>
      {/if}
    </button>
  {/each}
</div>

{#if mcp.error}
  <div class="mb-3 rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{mcp.error}</div>
{/if}

{#if mcp.tab === "server"}
  {#if !serverAvailable}
    <div class="card p-6">
      <div class="flex items-start gap-3">
        <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted">
          <Server size={18} />
        </div>
        <div class="min-w-0">
          <h3 class="text-[14px] font-semibold text-ink">Local MCP server unavailable</h3>
          <p class="mt-1 text-xs leading-relaxed text-muted">
            Persona does not open a loopback HTTP endpoint on this platform, so other apps on the device cannot connect to it.
            You can still connect Persona to outside MCP servers from the Client tab and review calls in the Call log.
          </p>
        </div>
      </div>
    </div>
  {:else}
  <div class="space-y-4">
    <div class="card p-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-[14px] font-semibold text-ink">Local MCP server</h3>
            {#if mcp.status?.enabled}
              <span class="chip-ok">Enabled</span>
            {:else}
              <span class="chip-neutral">Disabled</span>
            {/if}
            {#if mcp.status?.readOnly}
              <span class="chip-warn"><ShieldCheck size={11} /> Read-only</span>
            {/if}
          </div>
          <p class="mt-1 text-xs leading-relaxed text-muted">
            Outside AI tools (Claude, Cursor, OpenCode and others) can control Persona through this local endpoint.
            It listens on 127.0.0.1 only and needs the bearer token.
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-4">
          <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
            <input type="checkbox" aria-label="Enable local MCP server" checked={mcp.status?.enabled ?? false} onchange={toggleEnabled} /> Server on
          </label>
          <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2" title="Blocks all write and delete tools.">
            <input type="checkbox" aria-label="Read-only mode" checked={mcp.status?.readOnly ?? false} onchange={toggleReadOnly} /> Read-only mode
          </label>
        </div>
      </div>

      <div class="mt-4 grid gap-3 sm:grid-cols-2">
        <div class="rounded-lg border border-line bg-bg/40 p-3">
          <div class="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Endpoint</div>
          <div class="mt-1 flex items-center gap-2">
            <code class="min-w-0 flex-1 truncate font-mono text-[12px] text-ink">{mcp.status?.url ?? "…"}</code>
            <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => void copy(mcp.status?.url ?? "", "URL")}>
              <Copy size={12} /> Copy
            </button>
          </div>
        </div>
        <div class="rounded-lg border border-line bg-bg/40 p-3">
          <div class="text-[10px] font-semibold uppercase tracking-[0.12em] text-muted">Bearer token</div>
          <div class="mt-1 flex items-center gap-2">
            <code class="min-w-0 flex-1 truncate font-mono text-[12px] text-ink"
              >{showToken ? (mcp.status?.token ?? "") : "•".repeat(24)}</code
            >
            <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => (showToken = !showToken)} title={showToken ? "Hide token" : "Show token"} aria-label={showToken ? "Hide token" : "Show token"}>
              {#if showToken}<EyeOff size={12} />{:else}<Eye size={12} />{/if}
            </button>
            <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => void copy(mcp.status?.token ?? "", "Token")}>
              <Copy size={12} /> Copy
            </button>
          </div>
          <p class="mt-1 text-[11px] text-muted">Stored in the OS keychain (with a local 0600 fallback file).</p>
        </div>
      </div>

      <div class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
        <div class="text-xs text-muted">
          <span class="font-medium text-ink2">{mcp.status?.tools ?? 0}</span> tools exposed from the shared registry
          {#if mcp.status?.readOnly} (read-only: write and delete tools are hidden){/if}.
        </div>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => (rotateOpen = true)}>
          <RotateCcw size={13} /> Rotate token
        </button>
      </div>
    </div>

    <div class="card overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div>
          <h3 class="text-[13px] font-semibold text-ink">Client config</h3>
          <p class="mt-0.5 text-xs text-muted">Copy a ready config with the URL and Authorization header. It includes the token.</p>
        </div>
      </div>
      <div class="space-y-4 p-4">
        <div>
          <div class="mb-1.5 flex items-center justify-between gap-2">
            <span class="text-xs font-medium text-ink">Claude Desktop / Cursor (<span class="font-mono">mcpServers</span>)</span>
            <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => void copy(settingsJson, "Config")}>
              <Copy size={12} /> Copy JSON
            </button>
          </div>
          <pre class="max-h-64 overflow-auto rounded-lg border border-line bg-bg/50 p-3 font-mono text-[11px] leading-relaxed text-ink2">{settingsJson}</pre>
        </div>
        <div>
          <div class="mb-1.5 flex items-center justify-between gap-2">
            <span class="text-xs font-medium text-ink">OpenCode (<span class="font-mono">opencode.json</span>)</span>
            <button class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => void copy(opencodeJson, "Config")}>
              <Copy size={12} /> Copy JSON
            </button>
          </div>
          <pre class="max-h-64 overflow-auto rounded-lg border border-line bg-bg/50 p-3 font-mono text-[11px] leading-relaxed text-ink2">{opencodeJson}</pre>
        </div>
      </div>
    </div>
  </div>
  {/if}
{:else if mcp.tab === "client"}
  <div class="space-y-3">
    <div class="card flex flex-wrap items-center justify-between gap-3 p-4">
      <div>
        <div class="text-[13px] font-semibold text-ink">Outside MCP servers</div>
        <p class="mt-0.5 text-xs text-muted">
          Enabled tools join AI chat as <span class="font-mono">mcp_&lt;server&gt;_&lt;tool&gt;</span>. Read tools run at once; changing tools ask for approval.
        </p>
      </div>
      <button class="btn-accent" onclick={openAdd}>
        <Plus size={14} /> Add server
      </button>
    </div>

    {#if mcp.servers.length === 0}
      <div class="card p-8 text-center">
        <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-full bg-violetsoft text-violet"><Plug size={20} /></div>
        <h3 class="mt-3 text-sm font-semibold text-ink">No MCP servers yet</h3>
        <p class="mx-auto mt-1 max-w-md text-xs leading-relaxed text-muted">
          Add an HTTP endpoint or a local stdio command. Then test the connection and discover its tools.
        </p>
      </div>
    {/if}

    {#each mcp.servers as s (s.id)}
      {@const serverTools = toolsFor(s.id)}
      <div class="card p-4">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="text-[14px] font-semibold text-ink">{s.name}</h3>
              <span class="chip-neutral">
                {#if s.transport === "stdio"}<Terminal size={10} /> stdio{:else}<Globe size={10} /> http{/if}
              </span>
              {#if s.enabled}<span class="chip-ok">Enabled</span>{:else}<span class="chip-neutral">Disabled</span>{/if}
              <span class="chip-accent">{s.enabledToolCount}/{s.toolCount} tools on</span>
            </div>
            <div class="mt-1 truncate font-mono text-[11.5px] text-muted">
              {#if s.transport === "stdio"}{s.command} {(s.args ?? []).join(" ")}{:else}{s.url}{/if}
            </div>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            <label class="mr-1 flex min-h-8 cursor-pointer items-center gap-1.5 text-[12px] text-ink2">
              <input type="checkbox" aria-label={`Enable ${s.name}`} checked={s.enabled} onchange={(e) => void toggleServerEnabled(s, (e.currentTarget as HTMLInputElement).checked)} />
              On
            </label>
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void testServer(s)} disabled={busyId === s.id}>
              <ShieldCheck size={13} /> Test
            </button>
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void discoverTools(s)} disabled={busyId === s.id}>
              <RefreshCw size={13} class={busyId === s.id ? "animate-spin" : ""} /> Discover tools
            </button>
            <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => openEdit(s)}>
              <Settings2 size={13} /> Edit
            </button>
            <button class="btn-danger !h-8" onclick={() => (deleteTarget = s)}>
              <Trash2 size={13} /> Delete
            </button>
          </div>
        </div>

        {#if msgByServer[s.id]}
          <div class="mt-2.5 rounded-lg border px-3 py-2 text-xs {msgBad[s.id] ? 'border-bad/25 bg-badsoft text-bad' : 'border-ok/25 bg-oksoft text-ok'}">
            {msgByServer[s.id]}
          </div>
        {/if}

        <div class="mt-3 border-t border-line pt-2.5">
          <button class="btn-ghost !h-8 !px-2" onclick={() => void toggleTools(s)}>
            {#if expanded === s.id}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
            Tools {#if serverTools.length > 0}({serverTools.length}){/if}
          </button>
          {#if expanded === s.id}
            {#if serverTools.length === 0}
              <p class="mt-1.5 px-1.5 text-xs text-muted">No tools yet. Click “Discover tools” to load them from this server.</p>
            {:else}
              <div class="mt-1.5 grid gap-1.5 lg:grid-cols-2">
                {#each serverTools as t (t.id)}
                  <label class="flex cursor-pointer items-start gap-2 rounded-lg border border-line px-2.5 py-2 text-xs hover:bg-surface2/60">
                    <input
                      type="checkbox"
                      class="mt-0.5"
                      aria-label={`Enable tool ${t.fullName}`}
                      checked={t.enabled}
                      onchange={(e) => void toggleTool(t, (e.currentTarget as HTMLInputElement).checked)}
                    />
                    <span class="min-w-0 flex-1">
                      <span class="flex flex-wrap items-center gap-1.5">
                        <span class="font-mono text-[11.5px] text-ink">{t.fullName}</span>
                        {#if t.readOnly}
                          <span class="chip-ok"><Check size={10} /> read</span>
                        {:else}
                          <span class="chip-warn"><Settings2 size={10} /> asks approval</span>
                        {/if}
                      </span>
                      {#if t.description}
                        <span class="mt-0.5 block text-[11px] leading-snug text-muted">{t.description}</span>
                      {/if}
                    </span>
                  </label>
                {/each}
              </div>
            {/if}
          {/if}
        </div>
      </div>
    {/each}
  </div>
{:else}
  <div class="card overflow-hidden">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
      <div>
        <h3 class="text-[13px] font-semibold text-ink">Call log</h3>
        <p class="mt-0.5 text-xs text-muted">
          Recent MCP calls from outside clients (<span class="font-mono">server</span>) and from AI chat to outside servers (<span class="font-mono">client</span>).
          Every tool call is also in the AI audit log.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => void mcp.loadCalls()}>
          <RefreshCw size={13} /> Refresh
        </button>
        {#if mcp.calls.length > 0}
          <button
            class="btn-secondary !h-8 !px-2.5 !text-xs"
            onclick={async () => {
              try {
                await MCPService.ClearCallLog();
                await mcp.loadCalls();
              } catch (e) {
                toasts.error(errorMessage(e));
              }
            }}
          >
            <X size={13} /> Clear
          </button>
        {/if}
      </div>
    </div>
    {#if mcp.calls.length === 0}
      <p class="px-4 py-8 text-center text-xs text-muted">No MCP calls yet.</p>
    {:else}
      <div class="divide-y divide-line">
        {#each mcp.calls as c (c.id)}
          <div class="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="font-mono text-[12.5px] font-medium text-ink">{c.toolName}</span>
                <span class={statusChip(c.status)}>{c.status}</span>
                <span class="chip-neutral">{c.source === "client" ? "client" : "server"}</span>
                {#if c.serverName}<span class="chip-neutral">{c.serverName}</span>{/if}
                <span class="text-[11px] text-muted">{c.durationMs} ms</span>
                <span class="text-[11px] text-muted">{when(c.createdAt)}</span>
              </div>
              {#if c.error}
                <div class="mt-1 text-[11px] text-bad">{c.error}</div>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
{/if}

{#if rotateOpen && serverAvailable}
  <ConfirmDialog
    title="Rotate the MCP token?"
    message="The old token stops working at once. Any AI client that uses Persona must get the new token in its config."
    confirmLabel="Rotate token"
    busy={rotating}
    onconfirm={() => void confirmRotate()}
    onclose={() => (rotateOpen = false)}
  />
{/if}

{#if deleteTarget}
  <ConfirmDialog
    title="Delete MCP server?"
    message={`Remove “${deleteTarget.name}” and its discovered tools? Tools from this server will leave AI chat.`}
    confirmLabel="Delete server"
    busy={deleting}
    onconfirm={() => void confirmDeleteServer()}
    onclose={() => (deleteTarget = null)}
  />
{/if}

{#if formOpen}
  <McpServerModal
    server={editing}
    onclose={() => (formOpen = false)}
    onsaved={() => {
      void mcp.loadServers();
      void mcp.loadTools();
      void mcp.loadStatus();
    }}
  />
{/if}
