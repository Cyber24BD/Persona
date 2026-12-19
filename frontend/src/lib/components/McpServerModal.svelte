<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as MCPService from "../../../bindings/persona/mcpservice";
  import type { ClientServer, ServerInput } from "../../../bindings/persona/internal/mcp/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    server = null,
    onclose,
    onsaved,
  }: {
    server?: ClientServer | null;
    onclose: () => void;
    onsaved?: () => void;
  } = $props();

  const initial = untrack(() => server);
  const isEdit = initial != null;

  function joinLines(list: string[] | null | undefined): string {
    return (list ?? []).join("\n");
  }

  function joinPairs(map: { [key: string]: string | undefined } | null | undefined, sep: string): string {
    const entries = Object.entries(map ?? {});
    return entries
      .filter((entry): entry is [string, string] => typeof entry[1] === "string")
      .map(([k, v]) => `${k}${sep}${v}`)
      .join("\n");
  }

  let name = $state(initial?.name ?? "");
  let transport = $state(initial?.transport ?? "http");
  let url = $state(initial?.url ?? "");
  let headersText = $state(joinPairs(initial?.headers, ": "));
  let command = $state(initial?.command ?? "");
  let argsText = $state(joinLines(initial?.args));
  let envText = $state(joinPairs(initial?.env, "="));
  let cwd = $state(initial?.cwd ?? "");
  let enabled = $state(initial?.enabled ?? true);
  let busy = $state(false);
  let error = $state("");

  function parseArgs(raw: string): string[] {
    return raw
      .split("\n")
      .map((x) => x.trim())
      .filter((x) => x.length > 0);
  }

  function parsePairs(raw: string, sep: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const line of raw.split("\n")) {
      const trimmed = line.trim();
      if (!trimmed) continue;
      const idx = trimmed.indexOf(sep);
      if (idx <= 0) continue;
      const k = trimmed.slice(0, idx).trim();
      const v = trimmed.slice(idx + sep.length).trim();
      if (k) out[k] = v;
    }
    return out;
  }

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Give the server a name.";
      return;
    }
    if (transport === "http" && !url.trim()) {
      error = "URL is required for an HTTP server.";
      return;
    }
    if (transport === "stdio" && !command.trim()) {
      error = "Command is required for a stdio server.";
      return;
    }
    busy = true;
    error = "";
    const payload: ServerInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      transport,
      command: command.trim(),
      args: parseArgs(argsText),
      env: parsePairs(envText, "="),
      cwd: cwd.trim(),
      url: url.trim(),
      headers: parsePairs(headersText, ":"),
      enabled,
    };
    try {
      if (isEdit) await MCPService.UpdateServer(payload);
      else await MCPService.CreateServer(payload);
      toasts.success(isEdit ? "MCP server saved" : "MCP server added");
      onsaved?.();
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit MCP server" : "Add MCP server"}
  subtitle="Persona can call tools from outside MCP servers. Read tools run at once; changing tools ask for your OK."
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="mcp-name">Name</label>
      <input id="mcp-name" class="input" bind:value={name} placeholder="Filesystem, GitHub, Notion…" autocomplete="off" />
      <p class="mt-1 text-[11px] text-muted">Tools appear in AI chat as <span class="font-mono">mcp_&lt;server&gt;_&lt;tool&gt;</span>.</p>
    </div>
    <div>
      <label class="label" for="mcp-transport">Transport</label>
      <select id="mcp-transport" class="input" bind:value={transport}>
        <option value="http">HTTP (remote URL)</option>
        <option value="stdio">stdio (local command)</option>
      </select>
    </div>

    {#if transport === "http"}
      <div>
        <label class="label" for="mcp-url">URL</label>
        <input id="mcp-url" class="input font-mono text-[12px]" bind:value={url} placeholder="https://example.com/mcp" autocomplete="off" />
      </div>
      <div>
        <label class="label" for="mcp-headers">Headers (optional)</label>
        <textarea id="mcp-headers" class="input min-h-[64px] font-mono text-[12px]" rows="3" bind:value={headersText} placeholder="Authorization: Bearer …"></textarea>
        <p class="mt-1 text-[11px] text-muted">One header per line: <span class="font-mono">Name: value</span>.</p>
      </div>
    {:else}
      <div>
        <label class="label" for="mcp-command">Command</label>
        <input id="mcp-command" class="input font-mono text-[12px]" bind:value={command} placeholder="npx" autocomplete="off" />
      </div>
      <div>
        <label class="label" for="mcp-args">Arguments</label>
        <textarea id="mcp-args" class="input min-h-[64px] font-mono text-[12px]" rows="3" bind:value={argsText} placeholder="-y&#10;@modelcontextprotocol/server-filesystem&#10;C:\Users\me\Documents"></textarea>
        <p class="mt-1 text-[11px] text-muted">One argument per line.</p>
      </div>
      <div>
        <label class="label" for="mcp-cwd">Working folder (optional)</label>
        <input id="mcp-cwd" class="input font-mono text-[12px]" bind:value={cwd} placeholder="C:\Users\me\project" autocomplete="off" />
      </div>
      <div>
        <label class="label" for="mcp-env">Environment (optional)</label>
        <textarea id="mcp-env" class="input min-h-[64px] font-mono text-[12px]" rows="3" bind:value={envText} placeholder="API_KEY=…"></textarea>
        <p class="mt-1 text-[11px] text-muted">One entry per line: <span class="font-mono">NAME=value</span>.</p>
      </div>
    {/if}

    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" aria-label="Enabled" bind:checked={enabled} /> Enabled
    </label>
    {#if error}
      <p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</p>
    {/if}
    <div class="flex items-center justify-end gap-2 border-t border-line pt-3">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="submit" class="btn-accent" disabled={busy}>{busy ? "Saving…" : isEdit ? "Save server" : "Add server"}</button>
    </div>
  </form>
</Modal>
