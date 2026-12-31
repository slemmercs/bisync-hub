# ADR-012: Model Context Protocol (MCP) AI Agent Governance & Blast-Radius Circuit Breakers

**Status:** Accepted

**Date:** 2026-11-23

---

## Context

Modern AI coding and DevOps agents (such as Cline, Claude Desktop, Cursor, and automated assistants) increasingly operate directly on backend infrastructure, orchestrating storage profiles, triggering synchronization passes, and managing files across local and cloud environments.

Providing AI agents with raw shell access or unconstrained API keys poses severe operational risks:
1. **Catastrophic Data Deletion**: An agent misinterpreting a prompt could delete entire cloud buckets or local directories without confirmation.
2. **Synchronization Loops & Lock Collisions**: Spawning parallel or uncoordinated bisync runs can corrupt lock state or trigger emergency aborts.
3. **Path Traversal & Host Compromise**: An unconstrained tool could access or overwrite arbitrary files outside the synchronization root (e.g., `/etc/`, `~/.ssh/`).
4. **Secret Leakage**: Configuration payloads, access tokens, and cloud credentials could be returned unredacted in agent context buffers.

Bisync Hub requires a standardized, sandboxed, and governance-driven interface that enables AI agents to inspect, manage, and execute synchronization workflows safely.

---

## Decision

Bisync Hub adopts the **Model Context Protocol (MCP)** specification via a dedicated subsystem (`internal/mcp/`) that exposes controlled tools and resources over standard I/O (stdio) and Server-Sent Events (SSE) transports.

All MCP interactions are governed by the following architectural safeguards:

### 1. Dual Transport Architecture (`internal/mcp/server.go`)
- **CLI Stdio Mode**: Run via `bisync-hub mcp` for direct invocation by local agent runners (e.g., Claude Desktop, Cline).
- **HTTP SSE Mode**: Dedicated SSE listener started via `ServeSSE(ctx, host, port)` (serving `/sse`) wrapped with `wrapSSESecurity` (`internal/mcp/sse_security.go`) for Host/Origin DNS rebinding protection.

### 2. Tiered Tooling & Blast-Radius Circuit Breakers (`internal/mcp/confirmation.go`)
Bisync Hub exposes **30 native MCP tools** partitioned into three operational guard tiers (see generated catalog in `site/technical-reference.md`):
- **Tier 1: Read-Only Inspection Tools (Zero Confirmation)**:
  - Status, history, logs, profiles, remotes, providers, explorer browsing/preview, flag compilation/validation, conflict inspection, and review backup listing (`bisync_list_review_backups`).
  - These return sanitized, redacting-safe telemetry and file previews without modifying state.
- **Tier 2: Scoped Mutating / Jail-Confined Operations**:
  - Profile/remote creation and updates, directory creation (`bisync_mkdir`), hasher cache maintenance, and jail-confined copy/move operations.
- **Tier 3: Destructive / High-Impact Operations (Mandatory Confirmation Ticket)**:
  - `bisync_delete_item`, `bisync_purge_dir`, `bisync_delete_remote`, `bisync_delete_profile`, `bisync_rollback_profile`, `bisync_restore_review_backup`, `bisync_resolve_review` (`execute=true`), `bisync_dedupe_by_hash` (`mode != 'list'`), and `bisync_trigger_sync` (`dry_run=false` or `resync=true`).
  - High-impact operations enforce a **two-phase confirmation ticket exchange** via `security.TicketManager`:
    1. First invocation without a token performs a blast-radius calculation, dry-run simulation, and returns an ephemeral cryptographic `confirmation_token` (5-minute TTL) describing exact impacted paths and counts.
    2. Execution is rejected unless the client re-invokes the tool supplying the valid `confirmation_token`.

### 3. Local Filesystem Jail Containment & Prompt-Injection Defenses
- Any MCP file exploration or write operation targeting `local` storage resolves relative to the active profile's root path or an enforced jail root.
- Strict path confinement (`filepath.Rel` / `..` prefix rejection and `os.OpenRoot` for symlink-sensitive local paths) blocks path traversal attempts.
- Untrusted file/remote output returned to agents passes through indirect prompt injection framing (`internal/mcp/ipi.go`).

### 4. Canary & Infrastructure Protection
- MCP file operations (`delete_item`, `purge_dir`, `move_item`) strictly refuse actions targeting canary files (`RCLONE_TEST`) or system root directories.
- Remote deletion safeguards (`bisync_delete_remote`) prevent deleting remotes linked to active sync profiles unless explicitly overridden.

### 5. Autonomous Secret Redaction
- All outputs returned to AI agents pass through recursive secret sanitization (`security.RedactSecrets`), masking passwords, tokens, client secrets, and webhooks.

---

## Rationale

1. **Industry Alignment**: MCP is an open, widely adopted standard for agent-to-environment communication, removing the need for proprietary plugin schemas.
2. **Deterministic Safety (Human-in-the-Loop & Circuit Breaker)**: The confirmation token pattern forces agents to pause, examine the blast radius, and present the action to the human user (or deliberate before executing), preventing accidental mass deletions.
3. **Defense-in-Depth**: Jail checks and canary guards in the MCP layer provide safety guarantees even if underlying API services or user prompts lack bounds.

---

## Consequences

### Positive
- AI agents can autonomously diagnose sync failures, explore file states, preview conflicts, and compile CLI flags with complete safety.
- Two-phase confirmation tokens prevent runaway deletion loops or unintended resync triggers.
- Secret sanitization guarantees credentials are never ingested into remote LLM training sets or context logs.
- Consistent developer experience across both terminal agents (stdio) and web dashboard agents (SSE).

### Negative / Trade-offs
- Multi-step confirmation requires agents to handle two-phase conversational turns for destructive operations.
- Token state must be maintained in memory with TTL expiry, requiring agent retries if expired.

---

## Compliance & Verification

- MCP handlers must be comprehensively unit tested in `internal/mcp/*_test.go` with mock confirmations, invalid tokens, and boundary violations.
- Secret redaction on MCP outputs is verified by test suites ensuring no tokens or credentials leak in tool payloads.
- Local filesystem traversal and canary protections are tested against malicious input payloads.