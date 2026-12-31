---
layout: default
title: Home
nav_order: 1
description: "Bisync Hub: Safe, self-hosted control plane, audit ledger, and MCP server for rclone bisync."
permalink: /
---

<div class="hero-box">
  <img src="{{ '/assets/images/logo.svg' | relative_url }}" alt="Bisync Hub Logo" class="hero-logo" />
  <div class="hero-badges">
    <span class="badge-online">Apache-2.0</span>
    <span class="badge-indigo">Go 1.26</span>
    <span class="badge-indigo">Single Go Binary + External rclone</span>
    <span class="badge-indigo">Linux / macOS / Docker</span>
  </div>
  <h1>Bisync Hub</h1>
  <p class="hero-tagline">Review. Decide. Sync. The safety and observability layer for <code>rclone bisync</code>.</p>

  <div class="hero-actions">
    <a href="https://github.com/slemmercs/bisync-hub/releases/latest" class="btn-hero btn-hero-primary">Download Static Binary</a>
    <a href="{{ '/quickstart.html' | relative_url }}" class="btn-hero btn-hero-secondary">Quickstart Guide</a>
    <a href="{{ '/quickstart.html#option-c-docker-bundled-rclone' | relative_url }}" class="btn-hero btn-hero-secondary">Run with Docker</a>
  </div>

  <div class="hero-install">
    <code>curl -Lo bisync-hub https://github.com/slemmercs/bisync-hub/releases/latest/download/bisync-hub-linux-amd64 &amp;&amp; chmod +x bisync-hub</code>
  </div>

  <details class="hero-details">
    <summary>Prefer the automated systemd installer?</summary>
    <p>Inspect <a href="https://github.com/slemmercs/bisync-hub/blob/main/deploy/install.sh"><code>deploy/install.sh</code></a> before running. Requires root/sudo privileges; pass <code>--install-rclone</code> if <code>rclone</code> is not already in <code>PATH</code>:</p>
    <pre><code>curl -sSL https://raw.githubusercontent.com/slemmercs/bisync-hub/main/deploy/install.sh | sudo bash</code></pre>
  </details>
</div>

<div class="screenshot-frame">
  <img src="{{ '/assets/images/screenshots/bisync-hub_sync-review-resolution.png' | relative_url }}" alt="Bisync Hub Interactive Sync Review and Conflict Resolution" />
  <div class="caption">
    <span class="title">Interactive Sync Review</span>
    <span>Inspect pending deletions and conflicts before changes touch your files</span>
  </div>
</div>

## Why Bisync Hub?

Raw `rclone bisync` is fast and supports 40+ storage providers, but running it unattended via cron leaves you exposed to silent lock failures, scary `--resync` prompts, and accidental mass deletions from unmounted drives or clock skew.

**Bisync Hub** wraps `rclone bisync` with explicit safety gates, human-in-the-loop review, an append-only SQLite audit ledger, and a built-in MCP server for AI agents.

<div class="feature-grid">
  <a class="feature-card" href="{{ '/usps/01-interactive-sync-review.html' | relative_url }}">
    <h3>Interactive Sync Review</h3>
    <p>Dry-run diff previews and deletion circuit breakers pause risky runs until approved or resolved with staged <code>.review_backups/</code> rollback.</p>
    <span class="card-link">Deep dive →</span>
  </a>
  <a class="feature-card" href="{{ '/usps/02-heuristic-conflict-engine.html' | relative_url }}">
    <h3>Heuristic Conflict Engine</h3>
    <p>Multi-analyzer scoring across size divergence, binary signatures, clock skew, and edit velocity replaces blind last-modified-wins overwrites.</p>
    <span class="card-link">Deep dive →</span>
  </a>
  <a class="feature-card" href="{{ '/usps/03-safety-policies.html' | relative_url }}">
    <h3>Safety Policies &amp; Circuit Breakers</h3>
    <p>Pre-execution <code>RCLONE_TEST</code> canary checks, <code>os.OpenRoot</code> path confinement jails, POSIX <code>flock</code> locking, and deletion quotas.</p>
    <span class="card-link">Deep dive →</span>
  </a>
  <a class="feature-card" href="{{ '/usps/04-audit-ledger.html' | relative_url }}">
    <h3>Append-Only Audit Ledger</h3>
    <p>Embedded SQLite <code>audit_logs</code> table guarded by <code>BEFORE UPDATE</code>/<code>DELETE</code> triggers, SHA-256 hash chaining, and CSV/JSONL exports.</p>
    <span class="card-link">Deep dive →</span>
  </a>
  <a class="feature-card" href="{{ '/usps/05-single-binary.html' | relative_url }}">
    <h3>Single Binary + Embedded UI</h3>
    <p>Static Go binary with Vue 3 + PrimeVue 4 cockpit compiled in via <code>//go:embed</code>. Zero Node.js or Python runtime required on target hosts.</p>
    <span class="card-link">Deep dive →</span>
  </a>
  <a class="feature-card" href="{{ '/usps/06-mcp-agent-server.html' | relative_url }}">
    <h3>Native MCP Server (30 Tools)</h3>
    <p>Built-in Model Context Protocol server over <code>stdio</code> and embedded <code>SSE</code> with single-use confirmation tickets and <code>MCP_READ_ONLY</code> mode.</p>
    <span class="card-link">Deep dive →</span>
  </a>
</div>

---

## How It Works in Practice

All snippets below are extracted directly from `main.go`, `bisync.env`, `internal/profiles/model.go`, and `internal/core/security/ticket.go`.

### 1. CLI &amp; Verification Commands

```bash
# Start the embedded web cockpit (:8080) and MCP SSE endpoint (:8081)
./bisync-hub dashboard --host 127.0.0.1 --port 8080 --env-file ~/rclone-bisync/bisync.env

# Simulate a sync without modifying local or remote files
./bisync-hub sync --dry-run --origin cli --env-file ~/rclone-bisync/bisync.env

# Verify the SQLite audit ledger hash chain in read-only mode
./bisync-hub audit verify --env-file ~/rclone-bisync/bisync.env
```

### 2. Operational Policy (`bisync.env`)

```env
# Default bootstrap & CLI fallback paths (profiles.json configures multi-profile paths)
LOCAL_PATH=~/gdrive
REMOTE_PATH=gdrive:

# Optional allowlist for ad-hoc transfers & Explorer (set automatically to /data in Docker).
# Leave commented out on bare metal so ~/gdrive is not blocked.
# ALLOWED_LOCAL_ROOTS=/data

# Global Fleet Defaults (baseline for new profiles)
GLOBAL_MAX_DELETE=50                      # Integer count or percentage (e.g. 10%)
GLOBAL_CANARY_VALIDATION=true             # Require RCLONE_TEST marker on both roots
GLOBAL_CONFLICT_RESOLVE=newer             # path1 | path2 | newer | older | larger | smaller
GLOBAL_COMPARE_MODE=size,modtime          # size,modtime | size,modtime,checksum | checksum | modtime
REVIEW_BACKUP_TTL_HOURS=48.0              # Retention for .review_backups/

# Embedded MCP Server
MCP_ENABLED=true
MCP_READ_ONLY=false
MCP_HOST=127.0.0.1
MCP_PORT=8081
```

Per-profile safety thresholds (`Profile.safety`) map to `delete_threshold_pct`, `failure_threshold`, `canary_validation`, and `deep_verify_after_sync`.

### 3. MCP Confirmation Ticket Payload

Destructive MCP calls require a two-step confirmation ticket issued by `TicketManager` (16-byte `crypto/rand` hex ID, 5-minute default TTL, exact `action` / `target` / `params` match, atomically consumed on execution):

```json
{
  "id": "a3f9c1d2e4b567890123456789abcdef",
  "action": "delete_profile",
  "target": "prof_backup",
  "params": {
    "profile_id": "prof_backup"
  },
  "created_at": "2026-12-31T14:00:00Z",
  "expires_at": "2026-12-31T14:05:00Z"
}
```

---

## Prerequisites &amp; Scope Boundaries

<div class="scope-grid">
  <div class="scope-card">
    <h3>Prerequisites &amp; Built For</h3>
    <ul>
      <li><strong>External <code>rclone</code> binary:</strong> Bare-metal installs require <code>rclone</code> in <code>PATH</code> (<code>rclone rcd</code>) with configured remotes. The Docker image bundles SHA-256 verified <code>rclone v1.76.1</code>.</li>
      <li><strong>Single-node orchestration:</strong> Embedded SQLite (<code>WAL</code> mode) and POSIX <code>flock</code> advisory locking for Linux/macOS hosts and homelab servers.</li>
      <li><strong>Human-in-the-loop safety:</strong> Explicit review and rollback before bulk deletions or <code>--resync</code> baselines execute.</li>
    </ul>
  </div>
  <div class="scope-card scope-card-muted">
    <h3>Out of Scope (What It Is Not)</h3>
    <ul>
      <li><strong>Not a replacement for Rclone:</strong> It wraps and coordinates <code>rclone bisync</code> and <code>rclone rcd</code>.</li>
      <li><strong>Not a multi-node cluster:</strong> State and advisory locks are scoped to a single host filesystem.</li>
      <li><strong>Not a hosted SaaS platform:</strong> No telemetry phone-home, cloud relay, or external database required.</li>
    </ul>
  </div>
</div>

---

## Embedded Cockpit Tour

<div class="screenshot-frame">
  <img src="{{ '/assets/images/screenshots/bisync-hub_fleet-overview.png' | relative_url }}" alt="Bisync Hub Multi-Profile Fleet Overview" />
  <div class="caption">
    <span class="title">Fleet Overview</span>
    <span>Multi-profile orchestration, real-time status counters &amp; quick actions</span>
  </div>
</div>

<div class="screenshot-grid">
  <div class="screenshot-frame">
    <img src="{{ '/assets/images/screenshots/bisync-hub_storage-remotes.png' | relative_url }}" alt="Storage Remotes Overview" />
    <div class="caption">
      <span class="title">Storage Remotes</span>
      <span>Remote connectivity &amp; health overview</span>
    </div>
  </div>
  <div class="screenshot-frame">
    <img src="{{ '/assets/images/screenshots/bisync-hub_file-explorer.png' | relative_url }}" alt="Dual-Pane Remote File Explorer" />
    <div class="caption">
      <span class="title">Dual-Pane Explorer</span>
      <span>Side-by-side replica inspection</span>
    </div>
  </div>
</div>

<p style="text-align: center; margin-top: 1rem;">
  <a href="{{ '/gallery.html' | relative_url }}" class="btn btn-primary">Browse Full UI Screenshot Gallery →</a>
</p>

---

## Documentation Index

- **[Quickstart Guide]({% link quickstart.md %})**: Binary, Docker, and systemd setup with verified `bisync.env` defaults.
- **[Architecture &amp; Safety]({% link architecture.md %})**: `os.OpenRoot` path confinement, POSIX `flock`, FSM states, and confirmation tickets.
- **[Technical Reference]({% link technical-reference.md %})**: Source-generated settings, API models, and MCP tool reference.
- **[Feature Comparison Matrix]({% link comparison.md %})**: How Bisync Hub compares against cron scripts, GUI clients, and raw CLI.
- **[UI Gallery]({% link gallery.md %})**: Full walkthrough of cockpit views, conflict review modals, and OAuth setup.
- **[Project Roadmap]({% link roadmap.md %})**: Shipped capabilities and planned work.

