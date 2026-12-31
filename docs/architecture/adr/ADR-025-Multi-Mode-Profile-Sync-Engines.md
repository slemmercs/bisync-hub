# ADR-025: Multi-Mode Profile Sync Engines (`bisync` | `one_way_sync` | `one_way_copy`) & Cloud-to-Cloud Semantics

**Status:** Proposed *(tracked in Issue [#135](https://github.com/slemmercs/bisync-hub/issues/135); prerequisite for on-change scheduling [#139](https://github.com/slemmercs/bisync-hub/issues/139))*

**Date:** 2026-12-31

---

## Context

Bisync Hub was designed around bidirectional sync (`rclone bisync`, see [ADR-001](ADR-001-Profiles-As-Primary-User-Object.md), [ADR-006](ADR-006-Multi-Layered-Safety-Circuit-Breakers.md), [ADR-014](ADR-014-Profile-Scheduler-Concurrency-Queue-And-Lifecycle-FSM.md)). Many workflows—local NAS to cold cloud archives (B2/S3) or Google Drive to OneDrive mirrors—are strictly **one-way**: destination changes must never flow back to the source. Without native one-way modes, operators use standalone cron scripts that bypass safety guards, review workflows, locks, and the audit ledger.

---

## Decision

Add an `engine_mode` field to profiles and reuse the existing scheduler, locks, review workflow, and audit ledger for every mode:

### 1. Engine Modes & Safe Defaults

| `engine_mode` | rclone Operation | Destination Semantics | Default |
| :--- | :--- | :--- | :--- |
| `bisync` | `rclone bisync` | Two-way sync with conflict review | Yes |
| `one_way_sync` | `rclone sync` | Mirror source → destination; deletes destination-only files subject to guards | No |
| `one_way_copy` | `rclone copy` | Additive only; never deletes destination files; overwrites differing destination files | No |

- Existing profiles migrate to `engine_mode: bisync`.
- Portability bundles ([ADR-023](ADR-023-Portable-Configuration-Bundles-And-Backup-Restore.md)) missing `engine_mode` always import as `bisync`, never as a one-way mode.
- UI warnings must disclose exact `one_way_sync` filter/exclusion behavior (`--delete-excluded`, verified against pinned `rclone`) and warn that `one_way_copy` overwrites manual destination edits when the source changes.

### 2. Mandatory Safety Guards for `one_way_sync` & Official rclone Flag Boundaries

Per official `rclone copy` and `rclone sync` docs:
- **Canary flags (`--check-access` / `--check-filename`) are `bisync`-only.** Neither `rclone copy` nor `rclone sync` accepts them. When `canary_validation` is enabled on one-way profiles, Bisync Hub enforces `RCLONE_TEST` as an application-level pre-flight check (`SyncRunner.dispatchStage` / `CanaryService.CheckCanaryInDir`).
- **`rclone sync` deletion caps are count/size, not percentages.** Use `--max-delete int` (file count, default `-1`) and/or `--max-delete-size SizeSuffix` (bytes); excluded files are kept unless `--delete-excluded` is set.
- **Overlapping paths** are rejected unless the nested subpath is excluded by the parent profile's exclude patterns (or `--exclude-if-present`).

1. **Source Sanity Check**: Source listing must succeed; file count and total size are compared against the last successful run. Empty or implausibly changed sources abort until the operator confirms (protects against unmounted paths, failed auth, or unready mounts).
2. **First-Run Preview**: First run—and any run after destination path changes or bundle import—requires a dry-run preview showing deletion count and total bytes. Approval is bound to that exact preview and rejected if it changes.
3. **Per-Run Deletion Cap & Review**: Enforce `--max-delete` (file count) / `--max-delete-size` (bytes) verified against pinned `rclone` rather than assuming bisync's percentage semantics or `TOO_MANY_DELETES`. Exceeding the cap routes into the existing Deletion Review Modal.

### 3. Mode Transitions & State Hygiene

- Transitions discarding or altering sync state (e.g., `bisync` → `one_way_copy` / `one_way_sync` discarding `.lst` files on a previously synced profile) require explicit confirmation and are recorded in profile version history ([ADR-016](ADR-016-Configuration-Snapshots-And-One-Click-Rollback.md)). Per [ADR-004](ADR-004-Immutable-Audit-Ledger.md), configuration edits are excluded from `audit_logs`, which strictly records file/sync mutations.
- Entering `one_way_sync` always arms the first-run preview guard.

### 4. Cloud-to-Cloud Data Path Transparency

- Either endpoint may be a local path or a remote path (`remote:path`).
- The UI discloses whether traffic streams through the host (cross-provider) or uses server-side copy (same remote when supported).

### 5. Locking, Overlap Prevention & FSM Boundaries

- Two profiles may not target the same destination path.
- Profiles and ad-hoc transfers (`internal/transfer/`) share `pathguard.PathLockManager` and bidirectional `LocalRoot` overlap validation.
- The scheduler FSM ([ADR-014](ADR-014-Profile-Scheduler-Concurrency-Queue-And-Lifecycle-FSM.md)) separates shared lifecycle states from bisync-only transitions so one-way modes skip bisync-specific steps.

### 6. Schema, Portability & Audit Ledger

- Bump the `profiles.json` schema version; carry `engine_mode` in portability bundles ([ADR-023](ADR-023-Portable-Configuration-Bundles-And-Backup-Restore.md)) and re-arm first-run preview on imported `one_way_sync` profiles.
- Record `engine_mode`, trigger source, deletion count, and result in `audit_logs` ([ADR-004](ADR-004-Immutable-Audit-Ledger.md)).

---

## Rationale

1. **Unified Governance**: One-way mirrors and copies inherit source sanity checks, preview approvals, advisory locking, and immutable auditing.
2. **Eliminate Wipe Failures**: Mandatory source sanity checks, bound dry-run previews, and deletion caps prevent `rclone sync` from wiping a destination when a source mount drops.
3. **Clean Prerequisite**: Defines `engine_mode` centrally so `#139` (on-change scheduling) does not duplicate engine semantics.

---

## Consequences

### Positive
- Bidirectional syncs, mirrors, and additive backups managed in one audited hub with safe defaults.

### Negative / Trade-offs
- Adds schema migration, transition state cleanup, and golden tests for empty/failed sources, deletion caps, and transitions.

---

## Open Questions

- Default source sanity check threshold and per-profile configurability.
- Exact pinned `rclone` deletion-cap error and `--delete-excluded` behavior.
- Whether `one_way_copy` should optionally prompt for a first-run preview (default: no, since it never deletes).

---

## Related ADRs

- [ADR-001](ADR-001-Profiles-As-Primary-User-Object.md) | [ADR-004](ADR-004-Immutable-Audit-Ledger.md) | [ADR-006](ADR-006-Multi-Layered-Safety-Circuit-Breakers.md) | [ADR-014](ADR-014-Profile-Scheduler-Concurrency-Queue-And-Lifecycle-FSM.md) | [ADR-018](ADR-018-Non-Blocking-Upload-Dock-And-Explorer-Out-Of-Band-IO.md) | [ADR-023](ADR-023-Portable-Configuration-Bundles-And-Backup-Restore.md)

---

## Metadata

**Owner:** @maintainer

**Tags:** engine-mode, one-way-sync, one-way-copy, cloud-to-cloud, safety, schema, fsm
