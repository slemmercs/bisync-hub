# Implementation Plan: `engine_mode` Foundation & `one_way_copy` (Issue #135, Phase 1)

## Proposed Changes

Implement the narrow Phase 1 scope of [Issue #135](https://github.com/slemmercs/bisync-hub/issues/135) as recommended in the issue comments and [ADR-025](../architecture/adr/ADR-025-Multi-Mode-Profile-Sync-Engines.md): add an `engine_mode` field to profiles supporting `bisync` (default) and `one_way_copy` (`rclone copy`), while keeping the model and validation cleanly extensible for `one_way_sync` in a future phase.

### Affected Components & Packages

- `internal/profiles/`:
  - `model.go`: Define `EngineMode` (`bisync`, `one_way_copy`), `ValidEngineModes`, `IsValidEngineMode`, `ErrInvalidEngineMode`, `ErrUnsupportedEngineMode`, and add `EngineMode` field to `Profile` (`json:"engine_mode,omitempty"`). Default empty `EngineMode` to `bisync` in `Validate()`.
  - `store.go`: Normalize loaded profiles with empty `EngineMode` to `EngineModeBisync` during `loadLocked()`.
  - `builder.go`: Add `BuildCopyArgs` (excluding bisync-only flags such as `--conflict-resolve`, `--resync`, `--check-access`, `--max-delete`, `--compare`) and preserve excludes, `--filters-file`, `--dry-run`, `--create-empty-src-dirs`, provider options, and validated custom flags.
  - `service.go` / `validation.go`: Enforce destination collision checks across non-archived profiles and require explicit confirmation + auditing when switching `engine_mode` on an existing profile.
- `internal/core/client/jobs.go`:
  - Add `TriggerCopy(ctx, params, group)` calling `POST /sync/copy?_async=true&_group=...`.
- `internal/core/compiler/payload.go`:
  - Add `CompileCopyPayload(argsList, srcFs, dstFs, dryRunAttempt)` mapping `srcFs`, `dstFs`, `_filter`, and `_config` (including `DryRun: true`).
- `internal/config/config.go` & `internal/app/container_executor.go`:
  - Add `EngineMode string` to `config.Config`, propagate from `Profile.EngineMode`, and build copy args for `one_way_copy`.
- `internal/engine/runner/`:
  - `runner_run.go`: Branch `dispatchStage` to compile/dispatch `sync/copy` when `EngineMode == "one_way_copy"`.
  - `runner_audit.go` / `runner_success.go`: Include `engine_mode`, `origin`, and `deletes` (`0` for `one_way_copy`) in `SYNC_EXECUTED` / `SYNC_ABORTED` audit details.
- `internal/server/`:
  - `handlers_profiles_sync.go`: Bypass the `LastSync == nil` → `requires_resync` gate for `one_way_copy`.
  - `handlers_profiles.go`: Accept/return `engine_mode`, enforce mode-transition confirmation, and emit audit events on mode transitions.
- `internal/portability/`:
  - Add round-trip and legacy-bundle (missing `engine_mode` defaults to `bisync`) regression tests.
- `dashboard/frontend/`:
  - Update generated/exported TS types (`models.gen.ts`, `models.ts`).
  - `ProfileManagerModal.vue`: Add `Engine Mode` selector, explicit `one_way_copy` overwrite warning, hide/disable bisync-only controls for `one_way_copy`, and prompt for confirmation on mode transitions.
  - `FleetProfileCard.vue`: Display mode badge (`Bisync` / `Copy`).
  - Rebuild `dashboard/frontend/dist/`.

### Technical Strategy & Data Flow

1. **Safe Default & Backward Compatibility**: Empty or omitted `engine_mode` in `profiles.json` or imported `.bhub` archives always resolves to `bisync`, never to a one-way mode.
2. **Reuse Existing Orchestration**: `one_way_copy` profiles execute through the existing `Scheduler`, `pathguard.PathLockManager`, `LockMgr`, preflight checks, rate-limit backoff, `MonitorJob`, telemetry, webhooks, watchdog, FSM shared states (`IDLE → QUEUED → RUNNING → COMPLETED | ABORTED`), and `audit.db`.
3. **No SQLite Schema Migration**: `audit_logs.details` is already structured JSON; adding `engine_mode`, `origin`, and `deletes` is backwards-compatible.
4. **Deferred to Phase 2**: `one_way_sync` (`rclone sync`) with source sanity checks, bound first-run dry-run preview, `--max-delete` deletion review modal, and cloud-to-cloud (`remote:path` source) endpoints.

### Safety & Error Handling

- `one_way_copy` never passes `--delete*` flags and never deletes destination files.
- `one_way_sync` is explicitly rejected in `Validate()` until Phase 2 deletion guards are implemented so callers cannot persist an unguarded mirror profile.
- Prohibited custom flags and path traversal checks remain enforced identically across modes.
- Switching `bisync` ↔ `one_way_copy` requires explicit confirmation and records an audit event; switching `one_way_copy` → `bisync` resets `State.LastSync` so the next bisync run enforces the `--resync` baseline gate.

## Verification Plan

- Unit tests in `internal/profiles/`, `internal/core/compiler/`, `internal/core/client/`, `internal/engine/runner/`, `internal/server/`, and `internal/portability/` using mocked `httptest.NewServer` RC endpoints.
- Frontend tests + `npm run build` updating `dashboard/frontend/dist/`.
- Full `./scripts/check.sh` pre-flight check before final PR.
