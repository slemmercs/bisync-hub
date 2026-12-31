# Task Plan: `engine_mode` Foundation & `one_way_copy` (Issue #135, Phase 1)

## Goal
Implement the narrow Phase 1 scope of Issue #135: add `engine_mode` (`bisync` default, `one_way_copy`) with safe migration, `sync/copy` execution, collision/transition guards, audit metadata, portability tests, and dashboard UI controls.

## Tasks

- [x] Task 1: Add `EngineMode` model, safe default normalization (`bisync`), `Profile.Validate()`, and unit tests
  - **Scope**: `internal/profiles/model.go`, `internal/profiles/store.go`, `internal/profiles/model_test.go`, `internal/profiles/store_test.go`
  - **Verification**: `go test -count=1 ./internal/profiles/... -run "TestEngineMode|TestProfile_EngineMode|TestStore_EngineMode"`

- [x] Task 2: Add `BuildCopyArgs`, `CompileCopyPayload`, and `TriggerCopy` RC client method with unit tests
  - **Scope**: `internal/profiles/builder.go`, `internal/core/compiler/payload.go`, `internal/core/client/jobs.go` + adjacent `*_test.go`
  - **Verification**: `go test -count=1 ./internal/profiles/... ./internal/core/compiler/... ./internal/core/client/...`

- [x] Task 3: Wire `EngineMode` through `config.Config`, `container_executor.go`, and `SyncRunner` (dispatch, FSM shared path, audit fields)
  - **Scope**: `internal/config/config.go`, `internal/app/container_executor.go`, `internal/engine/runner/runner_run.go`, `internal/engine/runner/runner_audit.go`, `internal/engine/runner/runner_success.go` + adjacent `*_test.go`
  - **Verification**: `go test -count=1 ./internal/engine/runner/... ./internal/app/...`

- [x] Task 4: Add destination collision check, mode-transition confirmation & auditing, and bypass `requires_resync` gate for `one_way_copy`
  - **Scope**: `internal/profiles/service.go`, `internal/profiles/validation.go`, `internal/server/handlers_profiles.go`, `internal/server/handlers_profiles_sync.go` + adjacent `*_test.go`
  - **Verification**: `go test -count=1 ./internal/profiles/... ./internal/server/...`

- [x] Task 5: Verify `.bhub` portability round-trip and legacy-bundle default-to-`bisync`
  - **Scope**: `internal/portability/` tests
  - **Verification**: `go test -count=1 ./internal/portability/...`

- [x] Task 6: Update TS contracts, `ProfileManagerModal.vue`, and `FleetProfileCard.vue`; rebuild `dashboard/frontend/dist/`
  - **Scope**: `dashboard/frontend/src/types/models.gen.ts`, `dashboard/frontend/src/types/models.ts`, `dashboard/frontend/src/components/ProfileManagerModal.vue`, `dashboard/frontend/src/components/fleet/FleetProfileCard.vue`, `dashboard/frontend/dist/`
  - **Verification**: `cd dashboard/frontend && npm test && npm run build`

- [x] Task 7: Run full `./scripts/check.sh` verification and finalize docs
  - **Scope**: Full repo verification, `docs/roadmap/task_plan.md`, `docs/architecture/adr/ADR-025-Multi-Mode-Profile-Sync-Engines.md`
  - **Verification**: `./scripts/check.sh`

## Status Updates

- 2026-12-31: Initialized plan from Issue #135 (narrow Phase 1 scope: `engine_mode` + `one_way_copy`).
- 2026-12-31: Completed Tasks 1–7, remediated audit findings (`8aec79b3`), formatted `runner_copy_test.go`, split `internal/profiles/engine_mode.go` & `service_queue.go` to satisfy LOC gate, and verified `./scripts/check.sh`.
