---
layout: default
title: "6. Model Context Protocol (MCP) Server"
parent: Core Pillars
nav_order: 6
---

# Native Model Context Protocol (MCP) Server

Bisync Hub exposes a built-in [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server directly from the `bisync-hub` binary—no Python wrappers, Node bridges, or log scrapers required.

---

## Core Capabilities

* **Dual Transport (`stdio` & Embedded `SSE`):** Local agents (Cline, Claude Desktop, Cursor) can spawn `bisync-hub mcp` over `stdio`, while remote or multi-agent setups can connect to the embedded `SSE` endpoint served alongside the dashboard daemon.
* **Exact-Match Confirmation Tickets (30 Tools Total):** Destructive or state-altering calls (`bisync_trigger_sync` with `resync`/`force`, `bisync_resolve_review` with `execute=true`, `bisync_delete_profile`, `bisync_purge_dir`, or mutating `bisync_dedupe_by_hash` modes) require a two-step confirmation flow. `TicketManager` (`internal/core/security/ticket.go`) issues a random 16-byte `crypto/rand` hex ID bound to the exact `action`, `target`, and `params` map with a 5-minute default TTL—changing arguments invalidates the ticket, and valid tickets are atomically consumed on use.
* **Read-Only Mode & Guardrails:** Running with read-only mode enabled (`MCP_READ_ONLY=true` / `--read-only`) blocks mutating tools, while path confinement jails and recursive secret redaction remain active on every call.
* **Context-Window Discipline:** `bisync_get_status` returns a compact summary by default, `bisync_get_logs` supports level filtering, and `bisync_explore_path` paginates results so agents don't burn context on noisy output.

---

## Two-Step Confirmation Ticket Flow

```mermaid
sequenceDiagram
  participant Agent as AI Agent (MCP Client)
  participant Server as bisync-hub mcp
  participant TM as TicketManager (5m TTL)
  Agent->>Server: Call destructive tool (no token)
  Server->>TM: CreateTicket(action, target, params)
  TM-->>Server: 16-byte hex Ticket ID
  Server-->>Agent: confirmation_required + ticket id
  Note over Agent: Operator / policy approves exact args
  Agent->>Server: Retry with confirmation_token
  Server->>TM: ConsumeTicket(id, action, target, params)
  TM-->>Server: Valid (atomically deleted)
  Server-->>Agent: Operation result + audit log entry
```

---

## Agent Configuration Examples

### Cline (`~/.cline/data/settings/cline_mcp_settings.json`)
```json
{
  "mcpServers": {
    "bisync-hub": {
      "command": "/usr/local/bin/bisync-hub",
      "args": ["mcp"],
      "disabled": false,
      "autoApprove": [
        "bisync_get_status",
        "bisync_get_logs",
        "bisync_list_providers",
        "bisync_list_profiles",
        "bisync_list_remotes",
        "bisync_get_sync_history",
        "bisync_inspect_conflict_session",
        "bisync_explore_path",
        "bisync_preview_file",
        "bisync_validate_flags"
      ]
    }
  }
}
```

### Claude Desktop (`claude_desktop_config.json`)
```json
{
  "mcpServers": {
    "bisync-hub": {
      "command": "/usr/local/bin/bisync-hub",
      "args": ["mcp"]
    }
  }
}
```
