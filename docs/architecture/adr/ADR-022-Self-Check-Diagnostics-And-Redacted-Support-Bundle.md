# ADR-022: Self-Check Diagnostics & Redacted Support Bundle Architecture

**Status:** Accepted

**Date:** 2026-12-31

---

## Context

Operators deploying Bisync Hub across bare-metal Linux workstations, macOS, and Docker containers frequently encounter environment-specific issues: missing or incompatible `rclone` binaries, unmounted volume paths, restrictive directory permissions, stale lock files, or misconfigured environment variables.

When troubleshooting remotely or opening GitHub issues, operators need actionable diagnostics *without* risking accidental exposure of cloud tokens, `rclone.conf`, `rc-secrets.env`, raw `bisync.env`, webhook URLs, or personal file metadata from SQLite databases.

---

## Decision

Bisync Hub provides a first-class, local-first **Self-Check Diagnostics & Redacted Support Bundle** subsystem (`internal/selfcheck/`), exposed via CLI, HTTP endpoints, and the dashboard `HelpDrawer` UI:

### 1. Environment & Storage Self-Check Probes (`checks.go`, `checks_storage.go`, `docker.go`)
- Validates runtime health, `rclone` availability, Docker mount/volume permissions, profile local root accessibility, and lock file writability.
- All local filesystem probes confine file reads with Go's **`os.OpenRoot`** to prevent symlink escape vulnerabilities.
- Reports structured `models.SelfCheckReport` diagnostics so CLI, HTTP API, and UI render identical findings.

### 2. Allowlisted Redacted Diagnostic Zip Bundle (`bundle.go`)
`BuildDiagnosticBundle` produces an in-memory `.zip` archive containing strictly allowlisted artifacts:
- `selfcheck-report.json`: redacted structured probe results.
- `config-sanitized.json`: allowlisted non-secret metadata only, recursively scrubbed via `security.RedactSecrets`.
- `logs/*.log`: bounded tails (`defaultMaxLogLines = 500`, `defaultMaxLogBytes = 512 KiB`) from `bisync.log`, `rclone-daemon.log`, and `bisync-hub.log`, read through `os.OpenRoot` and scrubbed with `logger.MaskLine`, token regexes, and configured webhook/watchdog URL redaction (`[REDACTED_URL]`).

### 3. Explicit Exclusion Guarantee
Diagnostic bundles **never** include:
- `rclone.conf`
- `rc-secrets.env`
- Raw `bisync.env`
- `audit.db`
- `transfers.db`

---

## Rationale

1. **Zero-Leak Supportability**: Strict allowlisting combined with recursive redaction and bounded log tails makes bundles safe to attach to public issue trackers.
2. **Symlink-Safe Inspection**: Reading log files and lock/storage targets through `os.OpenRoot` eliminates symlink traversal risks when inspecting user-configurable paths.
3. **Single Diagnostic Engine**: Sharing `internal/selfcheck` across CLI, HTTP endpoints, and the `HelpDrawer` UI prevents drift between terminal and browser troubleshooting.

---

## Consequences

### Positive
- Fast, self-service diagnosis of Docker volume, permission, and rclone setup issues.
- Reproducible, secret-free support bundles generated directly in memory with zero leftover temp files on disk.

### Negative / Trade-offs
- Deep forensic analysis of raw config syntax or historical SQLite audit rows still requires local operator inspection because sensitive files are excluded by design.

---

## Related Principles

- [Product Principle 3: Explainability Over Black Boxes](../PRODUCT_PRINCIPLES.md#3-explainability-over-black-boxes)
- [Security Principle 3: Path Confinement](../SECURITY_PRINCIPLES.md#3-path-confinement)
- [Security Principle 6: Defense In Depth](../SECURITY_PRINCIPLES.md#6-defense-in-depth)

---

## Related ADRs

- [ADR-005: Local-First Single Binary Deployment Model](ADR-005-Local-First-Architecture.md)
- [ADR-006: Multi-Layered Safety Circuit Breakers & Path Confinement](ADR-006-Multi-Layered-Safety-Circuit-Breakers.md)
- [ADR-015: Rclone RCD Supervision & Atomic Secret Lifecycle](ADR-015-Rclone-RCD-Supervision-And-Atomic-Secret-Lifecycle.md)

---

## Metadata

**Owner:** @maintainer

**Tags:** diagnostics, selfcheck, security, redaction, support-bundle, docker, openroot
