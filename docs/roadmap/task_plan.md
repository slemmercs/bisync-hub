# Task Plan: CLI Doctor Self-Check & Redacted Diagnostic Bundle (#220)

## Goal
Implement `bisync-hub selfcheck`, Docker/NAS-aware read-only health checks (`audit.db` + `transfers.db`), redacted diagnostic zip export with dynamic webhook/watchdog URL scrubbing, HTTP endpoints, and a Settings Diagnostics tab.

## Tasks

- [x] Task 1: Add self-check models and read-only check runner with Docker/NAS checks
  - **Scope**: `internal/models/selfcheck.go`, `internal/selfcheck/checks.go`, `internal/selfcheck/docker.go`, `internal/selfcheck/selfcheck_test.go`
  - **Verification**: `go test -count=1 ./internal/selfcheck && go vet ./internal/selfcheck`

- [ ] Task 2: Add redacted diagnostic bundle zip builder with dynamic webhook URL scrubbing
  - **Scope**: `internal/selfcheck/bundle.go`, `internal/selfcheck/bundle_test.go`
  - **Verification**: `go test -count=1 ./internal/selfcheck && go vet ./internal/selfcheck`

- [ ] Task 3: Wire `bisync-hub selfcheck` CLI subcommand
  - **Scope**: `cli_selfcheck.go`, `cli_selfcheck_test.go`, `main.go`
  - **Verification**: `go test -count=1 . -run TestSelfCheck && go vet .`

- [ ] Task 4: Add `GET /api/selfcheck` and `POST /api/selfcheck/export` endpoints + regenerate TS contracts
  - **Scope**: `internal/server/handlers_selfcheck.go`, `internal/server/handlers_selfcheck_test.go`, `internal/server/routes.go`, `dashboard/frontend/src/types/models.gen.ts`
  - **Verification**: `go test -count=1 ./internal/server -run TestHandleSelfCheck && make generate-ts`

- [ ] Task 5: Add Diagnostics tab in Global Settings UI
  - **Scope**: `dashboard/frontend/src/components/settings/SettingsDiagnosticsTab.vue`, `dashboard/frontend/src/components/settings/SettingsDiagnosticsTab.test.ts`, `dashboard/frontend/src/components/ModalGlobalSettings.vue`
  - **Verification**: `cd dashboard/frontend && npx vitest run src/components/settings/SettingsDiagnosticsTab.test.ts && npm run build`

- [ ] Task 6: Final pre-flight verification
  - **Scope**: Full repository check
  - **Verification**: `./scripts/check.sh`

## Status Updates

- 2026-12-30: Initialized plan from `implementation_plan.md` on branch `feat/cli-selfcheck-diagnostic-bundle`.
