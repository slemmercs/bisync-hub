# ADR-024: Review Backup Snapshots, Retention Pruning & Safe Restore

**Status:** Accepted

**Date:** 2026-12-31

---

## Context

When operators approve destructive or conflict-resolving actions during Interactive Sync Review ([ADR-003](ADR-003-Human-In-The-Loop-Review.md), [ADR-008](ADR-008-WAL-Resilient-Interactive-Conflict-Review.md)), Bisync Hub creates safety backups under `.review_backups/<session_id>/` before overwriting or deleting files.

Without structured browse, restore, and retention mechanics, `.review_backups` directories grow unboundedly and operators must drop to a shell to inspect or recover individual files—risking manual mistakes, symlink escapes, or accidental overwrites of `RCLONE_TEST` canary files.

---

## Decision

Bisync Hub provides first-class **Review Backup Snapshots, Retention Pruning & Safe Restore** across the review engine (`internal/engine/review/backup.go`, `backup_browse.go`), service layer, dashboard UI, and MCP tools (`internal/mcp/tools_backups.go`):

### 1. Bounded Enumeration & Strict Path Validation (`backup_browse.go`)
- `ListLocalBackups` enumerates `.review_backups` sessions sorted newest-first, enforcing strict bounds (`maxBackupWalkDepth = 16`, `maxBackupWalkItems = 5000`).
- Invalid session names, symlinks (`os.ModeSymlink`), and unsafe relative paths are excluded via `IsUnsafeBackupRelPath`, which rejects:
  - Empty paths, backslashes (`\`), or NUL bytes.
  - Absolute paths or parent traversal segments (`..`, `/../`).
  - Any path referencing the `RCLONE_TEST` canary file.

### 2. Symlink-Safe Restore via `os.OpenRoot`
- Local backup copy/restore operations open both source backup roots and destination workspace roots through Go's **`os.OpenRoot`**, preventing symlink escapes outside either directory during restore.
- Errors returned to API/MCP callers pass through `services.SanitizeBackupError` to avoid leaking host filesystem internals.

### 3. MCP Integration with Two-Phase Confirmation (`tools_backups.go`)
- `bisync_list_review_backups` exposes read-only snapshot inspection.
- `bisync_restore_review_backup` is gated by a mandatory two-phase **`security.TicketManager`** confirmation ticket (`restore_review_backup`) because restoring overwrites local and/or remote storage.

### 4. Retention Pruning
- Old backup sessions are prunable according to retention policies while preserving canary invariants and safe session naming checks.

---

## Rationale

1. **Recoverability Without Shell Surgery**: Exposing browse and single-file restore in both the dashboard and MCP lowers the recovery cost of mistaken review decisions.
2. **Defense-in-Depth Filesystem Safety**: Combining `IsUnsafeBackupRelPath`, symlink skipping, `os.OpenRoot`, and canary exclusions blocks traversal and canary tampering during both listing and restore.
3. **Human-in-the-Loop Restore**: Requiring a confirmation ticket in MCP ensures AI agents cannot silently overwrite live files with older snapshots.

---

## Consequences

### Positive
- Operators can safely inspect and recover individual files from past review sessions via UI or MCP.
- Bounded directory walks prevent runaway latency on huge backup trees.
- Consistent `os.OpenRoot` confinement across backup creation and restore paths.

### Negative / Trade-offs
- Deep directory trees beyond `maxBackupWalkDepth = 16` or `maxBackupWalkItems = 5000` are truncated during listing.

---

## Related Principles

- [Product Principle 1: Safety Before Automation](../PRODUCT_PRINCIPLES.md#1-safety-before-automation)
- [Product Principle 4: Review Before Mutation](../PRODUCT_PRINCIPLES.md#4-review-before-mutation)
- [Security Principle 3: Path Confinement](../SECURITY_PRINCIPLES.md#3-path-confinement)
- [Security Principle 4: Canary Protection](../SECURITY_PRINCIPLES.md#4-canary-protection)

---

## Related ADRs

- [ADR-003: Human-In-The-Loop Review Before Mutation](ADR-003-Human-In-The-Loop-Review.md)
- [ADR-006: Multi-Layered Safety Circuit Breakers & Path Confinement](ADR-006-Multi-Layered-Safety-Circuit-Breakers.md)
- [ADR-008: Write-Ahead Log (WAL) Resilient Interactive Conflict Review](ADR-008-WAL-Resilient-Interactive-Conflict-Review.md)
- [ADR-012: Model Context Protocol (MCP) AI Agent Governance & Blast-Radius Circuit Breakers](ADR-012-MCP-Agent-Tooling-And-Blast-Radius-Governance.md)

---

## Metadata

**Owner:** @maintainer

**Tags:** review-backups, recovery, retention, pruning, openroot, canary, mcp
