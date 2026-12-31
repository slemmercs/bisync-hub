---
layout: default
title: Core Pillars
nav_order: 3
has_children: true
permalink: /usps
---

# Core Architectural Pillars

Bisync Hub is engineered from first principles to make bidirectional cloud synchronization **inspectable before mutation**, **fail-safe under uncertainty**, and **verifiable after the fact**.

```mermaid
flowchart TB
  C["Pre-Flight Canaries"] --> D["Dry-Run Diff"] --> H["Heuristic Scorer"]
  H --> A["Auto-Commit / Backup"]
  H --> R["Review Modal / Quarantine"]
  A --> G["Lock / Jail Guard"]
  R --> G
  G --> L["Audit Ledger (SQLite)"]
```

## The Six Pillars

1. **[Interactive Sync Review & Deletion Diff Visualizer]({% link usps/01-interactive-sync-review.md %})** — Inspect proposed additions, modifications, and deletions before disk mutations occur.
2. **[Multi-Analyzer Heuristic Conflict Engine]({% link usps/02-heuristic-conflict-engine.md %})** — Score dual-side edits across four signals instead of blindly trusting timestamps.
3. **[Customizable Safety Policies & Circuit Breakers]({% link usps/03-safety-policies.md %})** — Enforce canary checks, deletion limits, and rate-limit backoff.
4. **[Cryptographic Immutable Audit Ledger]({% link usps/04-audit-ledger.md %})** — Record sync actions and decisions in a hash-chained, append-only SQLite ledger.
5. **[Single Binary + Embedded UI]({% link usps/05-single-binary.md %})** — Run a single Go binary with an embedded Vue 3 cockpit and external `rclone` (bundled in Docker).
6. **[Native Model Context Protocol (MCP) Server]({% link usps/06-mcp-agent-server.md %})** — Connect AI agents (`stdio` / `SSE`) with 30 tools, read-only mode, and single-use confirmation tickets.

