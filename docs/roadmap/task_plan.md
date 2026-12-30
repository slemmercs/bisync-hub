# Task Plan: Headless / Docker OAuth & Sync Runtime Fixes

## Goal
Make the Docker/headless deployment of `bisync-hub` fully functional for OAuth remote creation, OAuth re-authentication, Dashboard-triggered sync actions, and clean `rclone rcd` restarts.

## Tasks

- [x] Task 1 (Phase 1): Shared Headless Detection & `is_headless` API Exposure
  - **Scope**: `internal/models/api_diagnostics.go`, `internal/server/handlers_diagnostics.go`, `internal/server/handlers_diagnostics_test.go`, `dashboard/frontend/src/types/models.gen.ts`
  - **Verification**: `go test -count=1 ./internal/server ./internal/models -run "Test.*Diagnostics" && ./scripts/check.sh contracts -v`

- [x] Task 2 (Phase 2A): Backend Non-Blocking / Multi-Step OAuth `CreateRemote`
  - **Scope**: `internal/core/client/remotes.go`, `internal/models/provider.go`, `internal/services/remote_wizard_create.go`, tests
  - **Verification**: `go test -count=1 ./internal/core/client ./internal/services -run "TestCreateRemote|TestRemoteWizard"`

- [x] Task 3 (Phase 2B): Backend Headless `ReconnectRemote` & `POST /api/remotes/{name}/token`
  - **Scope**: `internal/remoteauth/reconnect.go`, `internal/server/handlers_remotes_mgmt.go`, `internal/server/server.go`, tests
  - **Verification**: `go test -count=1 ./internal/remoteauth ./internal/server -run "TestReconnect|TestRemote"`

- [x] Task 4 (Phase 2C): Frontend Headless Token-Paste UI & Multi-Step Handling
  - **Scope**: `dashboard/frontend/src/stores/remotes.ts`, `dashboard/frontend/src/components/ModalRemoteWizard.vue`, `dashboard/frontend/src/components/ModalRemoteReconnect.vue`, Vitest tests, rebuilt `dist/`
  - **Verification**: `cd dashboard/frontend && npm run test && npm run build`

- [x] Task 5 (Phase 3): Headless Sync Runner with Process-Group Cleanup (`Setpgid: true`)
  - **Scope**: `internal/services/sync_actions.go`, `internal/services/sync_service.go`, `internal/services/sync_actions_test.go`
  - **Verification**: `go test -count=1 -race ./internal/services -run TestSyncActions`

- [x] Task 6 (Phase 4): Supervised `rclone rcd` Loop & Docs (`deploy/docker/`)
  - **Scope**: `deploy/docker/entrypoint.sh`, `deploy/docker/README.md`
  - **Verification**: `bash -n deploy/docker/entrypoint.sh && ./scripts/check.sh all -v -race`

## Status Updates

- 2026-12-30: Created branch `fix/headless-docker-oauth-and-sync` and initialized plan with all 3 safeguards.
- 2026-12-30: Completed Task 1 (Phase 1): exposed `is_headless` via `DiagnosticSystemInfo` and regenerated `models.gen.ts`.
- 2026-12-30: Completed Task 2 (Phase 2A): added `CreateRemoteWithResponse`, `nonInteractive` default for headless/token creates, OAuth token JSON validation, and multi-step `config_state` handling.
- 2026-12-30: Completed Task 3 (Phase 2B): added headless `ReconnectRemote` (`headless_required` + `authorize_command`), `SubmitToken`, and `POST /api/remotes/{name}/token`.
- 2026-12-30: Completed Task 4 (Phase 2C): added frontend headless token-paste UI, multi-step `config_step_required` handling, `185s` reconnect timeout, Vitest coverage, and rebuilt `dashboard/frontend/dist/`.
- 2026-12-30: Completed Task 5 (Phase 3): added direct headless sync fallback (`Setpgid: true` + `-pid` `SIGTERM` group kill) when headless or `systemd-run` is absent, with `-race` tests.
- 2026-12-30: Completed Task 6 (Phase 4): added supervised `rclone rcd` restart loop with `SHUTTING_DOWN` guard in `deploy/docker/entrypoint.sh`, documented headless OAuth token-paste in `deploy/docker/README.md`, and trimmed `internal/core/client/remotes.go` under 400 LOC.
