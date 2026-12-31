# Task Plan: Security Audit Hardening (`GHSA-9x3w-vw22-69q4`)

## Goal
Remediate all actionable hardening items tracked in `GHSA-9x3w-vw22-69q4` on branch `fix/security-audit-hardening` with regression tests.

## Tasks

- [x] Task 1: Validate `local`, `alias`, `crypt`, and `hasher` remote targets (`SEC-01`)
  - **Scope**: `internal/services/remote_wizard_create.go`, `internal/services/crypt_service.go`, `internal/services/hasher_service.go`, `internal/services/remote_target_policy.go`, `internal/services/remote_target_policy_test.go`
  - **Verification**: `go test -count=1 ./internal/services -run "TestCreateRemote|TestWrapRemoteInCrypt|TestWrapRemoteInHasher"`

- [x] Task 2: Harden `Dedupe` arguments, path confinement, and batch confirmation (`SEC-02`)
  - **Scope**: `internal/core/client/fs_ops.go`, `internal/core/client/dedupe_security_test.go`, `internal/models/api_dedupe.go`, `internal/server/handlers_dedupe.go`, `internal/server/handlers_dedupe_test.go`, `internal/mcp/tools_dedupe.go`, `dashboard/frontend/src/stores/dedupe.ts`
  - **Verification**: `go test -count=1 ./internal/core/client ./internal/services ./internal/server ./internal/mcp -run Dedupe`

- [x] Task 3: Unify `IsLocalRemote`, policy checks, and purge confirmation (`SEC-03`)
  - **Scope**: `internal/services/explorer_jail.go`, `internal/services/explorer_purge.go`, `internal/services/explorer_service.go`, `internal/services/explorer_ops.go`, `internal/services/explorer_mkdir.go`, `internal/services/canary_service.go`, `internal/models/operations.go`, `internal/server/handlers_operations.go`, `internal/server/handlers_operations_test.go`
  - **Verification**: `go test -count=1 ./internal/services ./internal/server ./internal/mcp -run "Explorer|Purge|Canary|Operations"`

- [x] Task 4: Constrain `--filters-file` / `FiltersFilePath` (`SEC-04`)
  - **Scope**: `internal/core/compiler/payload.go`, `internal/core/compiler/filters_security_test.go`, `internal/profiles/builder.go`, `internal/server/handlers_profiles_sync.go`
  - **Verification**: `go test -count=1 ./internal/core/compiler ./internal/profiles ./internal/server -run "Filter|Compile"`

- [x] Task 5: Harden bare-metal secrets (`rclone-daemon.service`, `bisync.env`) and `Dispatcher.SendWebhook` (`SEC-05`, `SEC-06`)
  - **Scope**: `deploy/systemd/rclone-daemon.service`, `deploy/install.sh`, `internal/config/env_writer.go`, `internal/config/env_writer_test.go`, `internal/core/notifier/webhook.go`, `internal/core/notifier/notifier.go`, `internal/core/notifier/ssrf_test.go`
  - **Verification**: `go test -count=1 ./internal/config ./internal/core/notifier && bash tests/unit/install_script_test.sh`

- [x] Task 6: Harden CI tooling, SPA security headers, and `UploadDock` bounds (`SEC-07`, `SEC-08`, `SEC-09`)
  - **Scope**: `.github/workflows/quality-checks.yml`, `.github/workflows/nightly-quality.yml`, `cmd/check/checks.go`, `internal/server/server.go`, `internal/server/routes.go`, `internal/server/security_headers_test.go`, `internal/services/upload_dock.go`, `internal/services/upload_dock_test.go`, `dashboard/frontend/src/types/models.gen.ts`
  - **Verification**: `go test -count=1 ./internal/server ./internal/services ./cmd/check`

## Status Updates

- 2026-12-31: Initialized branch `fix/security-audit-hardening` and plan from draft advisory `GHSA-9x3w-vw22-69q4`.
- 2026-12-31: Completed Task 1 (`SEC-01`) — disallowed `local` remote creation and added recursive path-policy validation for `alias`, `crypt`, `hasher`, and virtual remote targets.
- 2026-12-31: Completed Task 2 (`SEC-02`) — hardened `RcloneClient.Dedupe` with `--`, flag/control/traversal checks, enforced local jail & remote-name validation across HTTP and MCP dedupe handlers, and added confirmation-ticket gating to `POST /api/remotes/dedupe/batch`.
- 2026-12-31: Completed Task 3 (`SEC-03`) — unified `IsLocalRemote` + `ResolveLocalJailPath` + `remoteauth.ValidateRemoteName` in `PurgeDir`/`GetPublicLink`/`CanaryService`, moved `ValidateLocalPolicy` into `ExplorerService`, and gated `POST /api/operations/purge` behind confirmation tickets.
- 2026-12-31: Completed Task 4 (`SEC-04`) — added `compiler.ValidateFiltersFilePath` enforcing control-char/hyphen/traversal/symlink/protected-dir (`/etc`, `~/.ssh`, `~/.config/rclone`) checks across `CompileBisyncPayload`, `CompileCopyPayload`, `profiles/builder.go`, and `validateProfilePathsAndFlags`.
- 2026-12-31: Completed Task 5 (`SEC-05`, `SEC-06`) — switched `rclone-daemon.service` `ExecStartPost`/`ExecStop` curl auth to stdin `-K -`, tightened `bisync.env` to `0600` in `deploy/install.sh` and `env_writer.go`, made `SetWebhookConfig` use `newSafeOutboundHTTPClient`, and sanitized `SendWebhook` network errors.
- 2026-12-31: Completed Task 6 (`SEC-07`, `SEC-08`, `SEC-09`) — pinned CI analysis tools including `gosec@v2.30.0`, added SHA-256 verification for `rclone` downloads in `nightly-quality.yml`, made `cmd/check` fail closed when `CI=true`, added baseline security headers and self-hosted SPA CSP in `internal/server/`, bounded `UploadDock.Enqueue` pending items/lengths/statuses, and regenerated `models.gen.ts`.
