# ADR-023: Portable Configuration Bundles & Backup/Restore Export Format

**Status:** Accepted

**Date:** 2026-12-31

---

## Context

Users migrating Bisync Hub between hosts, upgrading homelab nodes, or maintaining off-machine backups of their configuration need a deterministic, integrity-checked archive format that captures profile definitions and essential configuration files without relying on ad-hoc tarball scripts or external database dumps.

---

## Decision

Bisync Hub implements a self-contained **Portable Configuration Bundle** subsystem (`internal/portability/` — `archive.go`, `backup.go`, `restore.go`):

### 1. Allowlisted Archive Format (`archive.go`)
- Archives are encoded as gzip-compressed tarballs (`.tar.gz`).
- Only files explicitly listed in `AllowedBackupFiles` are eligible for export or restore; arbitrary archive entries and path traversal names are rejected.
- Every included file is bounded by `MaxFileBytes` to prevent unbounded memory consumption or zip/tar bomb attacks.

### 2. Cryptographic Integrity Manifest
- Each archive includes a structured JSON `Manifest` recording:
  - `FormatVersion`: explicit schema version for forward/backward compatibility checks.
  - `CreatedAt`: archive creation timestamp.
  - `Files[]`: exact file `Name`, byte `Size`, and hex-encoded **SHA-256** digest.
- During restore (`restore.go`), archive entries are validated against `AllowedBackupFiles` and verified against their manifest checksums before writing to disk.

### 3. Safe Backup & Restore Lifecycle (`backup.go`, `restore.go`)
- Missing optional files are skipped cleanly during export, while an empty export (zero backupable files) returns an explicit error.
- Restores reject unexpected or oversized entries before mutating host configuration.

---

## Rationale

1. **Deterministic & Verifiable**: Embedded SHA-256 digests and `FormatVersion` metadata catch truncated downloads, bit rot, or tampered bundles before restore mutates live state.
2. **Allowlist-First Security**: Restricting both export and restore to `AllowedBackupFiles` prevents arbitrary file overwrite/extraction vulnerabilities.
3. **Zero External Dependencies**: Implemented purely with Go standard library `archive/tar`, `compress/gzip`, `crypto/sha256`, and `encoding/json`.

---

## Consequences

### Positive
- Simple, auditable migration and backup/restore workflow across Linux, macOS, and Docker hosts.
- Built-in protection against oversized payloads, unexpected files, and corrupt archives.

### Negative / Trade-offs
- Does not replace cloud provider credential backup outside the allowlisted configuration set or full filesystem backups of synced user data.

---

## Related Principles

- [Product Principle 8: Local First](../PRODUCT_PRINCIPLES.md#8-local-first)
- [Engineering Principle 1: Zero External Runtime Dependencies](../ENGINEERING_PRINCIPLES.md#1-zero-external-runtime-dependencies)
- [Engineering Principle 5: Atomic State Changes & Concurrency Control](../ENGINEERING_PRINCIPLES.md#5-atomic-state-changes--concurrency-control)

---

## Related ADRs

- [ADR-005: Local-First Single Binary Deployment Model](ADR-005-Local-First-Architecture.md)
- [ADR-016: Configuration Snapshots & One-Click Rollback](ADR-016-Configuration-Snapshots-And-One-Click-Rollback.md)
- [ADR-022: Self-Check Diagnostics & Redacted Support Bundle Architecture](ADR-022-Self-Check-Diagnostics-And-Redacted-Support-Bundle.md)

---

## Metadata

**Owner:** @maintainer

**Tags:** portability, backup, restore, tar-gz, sha256, manifest, configuration
