import * as MCPService from "../../../bindings/persona/mcpservice";
import type { CallLog, ClientServer, ClientTool, ServerStatus } from "../../../bindings/persona/internal/mcp/models";
import { onMcpSignal } from "../api/events";
import { errorMessage } from "../format";

export type McpTab = "server" | "client" | "calls";

class McpState {
  tab = $state<McpTab>("server");
  status = $state<ServerStatus | null>(null);
  servers = $state<ClientServer[]>([]);
  tools = $state<ClientTool[]>([]);
  calls = $state<CallLog[]>([]);
  error = $state("");

  async init() {
    await Promise.all([this.loadStatus(), this.loadServers(), this.loadTools(), this.loadCalls()]);
  }

  attachEvents(): () => void {
    const offs = [
      onMcpSignal("mcp:servers", () => {
        void this.loadStatus();
        void this.loadServers();
        void this.loadTools();
      }),
      onMcpSignal("mcp:calls", () => void this.loadCalls()),
    ];
    return () => offs.forEach((off) => off());
  }

  async loadStatus() {
    try {
      this.status = await MCPService.Status();
      this.error = "";
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadServers() {
    try {
      this.servers = (await MCPService.ListServers()) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadTools() {
    try {
      this.tools = (await MCPService.ListTools(0)) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }

  async loadCalls() {
    try {
      this.calls = (await MCPService.ListCallLog(100)) ?? [];
    } catch (e) {
      this.error = errorMessage(e);
    }
  }
}

export const mcp = new McpState();
