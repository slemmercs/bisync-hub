---
layout: default
title: "3. Customizable Safety Policies"
parent: Core Pillars
nav_order: 3
---

# Customizable Safety Policies & Circuit Breakers

<span class="badge-online">● Shipped & Active</span>

{: .note }
> **Core Safety Tenets**: Pre-execution canary protection (`RCLONE_TEST`), `os.OpenRoot` path confinement jails, and pre-mutation deletion quotas (`GLOBAL_MAX_DELETE`, per-profile `delete_threshold_pct`) are fully active in the core engine. Dynamic in-dashboard parameter configuration is tracked on the [Roadmap]({% link roadmap.md %}).

Automated tools must know when to stop. Running bidirectional synchronization when a network share is unmounted, when a cloud provider returns HTTP 429 rate limits, or when a disk is failing will corrupt sync state and trigger cascading deletions.

**Bisync Hub implements a two-stage defensive policy barrier: Pre-Execution and Pre-Mutation.**

---

## Defensive Gates

### 1. Pre-Execution Validation Gates
Before invoking any sync or check command, Bisync Hub checks environmental invariants:

- **Canary File Verification (`RCLONE_TEST`)**:
  - Requires a known marker file to exist on both local and remote mount roots.
  - If a network volume unmounts or cloud sync token expires, the canary file disappears. The engine detects this and aborts instantly, preventing the empty directory from being treated as a mass deletion.
- **Path Confinement (Filesystem Jail)**:
  - All local file manipulations enforce strict root containment using `filepath.Rel` checks and `os.OpenRoot` symlink confinement to block path traversal escapes outside designated sync roots. Set `ALLOWED_LOCAL_ROOTS` to restrict allowed local roots (Docker defaults to `/data`).
- **Advisory POSIX Locking (`flock`)**:
  - Prevents overlapping sync jobs from corrupting local metadata or triggering race conditions across systemd timers or manual CLI runs.

### 2. Pre-Mutation Circuit Breakers
During sync execution, incoming mutation requests pass through configurable circuit breakers:

```bash
# bisync.env global safety defaults
GLOBAL_MAX_DELETE=50               # Integer count or percentage (e.g. 10%)
GLOBAL_CANARY_VALIDATION=true      # Require RCLONE_TEST marker on both roots
RATE_LIMIT_BACKOFF_HOURS=1         # Backoff window on provider HTTP 429
RATE_LIMIT_RETRY_AFTER_BACKOFF=true
```

### 3. Automatic Backoff & Quarantine
- **Provider Throttling**: When Google Drive or Microsoft OneDrive signals rate limits (`429 Too Many Requests`), Bisync Hub immediately halts further calls and enforces exponential backoff with jitter.
- **Fail-Safe Abort**: Any violation of a safety policy halts execution cleanly and logs the event to the audit ledger.

{: .warning }
> **Zero Canary Bypass Policy**: Canary check routines are hardcoded to fail-closed. If canary status is ambiguous, sync execution is blocked.
