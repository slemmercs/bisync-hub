# Implementation Plan: Security Audit Hardening (`GHSA-9x3w-vw22-69q4`)

## Proposed Changes

Remediate all actionable hardening items tracked in private draft advisory `GHSA-9x3w-vw22-69q4` on branch `fix/security-audit-hardening` without introducing repository-side vulnerability writeups.

### Affected Components & Packages

- `internal/services/` (`remote_wizard_create.go`, `crypt_service.go`, `hasher_service.go`, `explorer_purge.go`, `canary_service.go`, `dedupe_service.go`, `upload_dock.go`, `explorer_jail.go`)
- `internal/core/client/fs_ops.go`
- `internal/core/compiler/payload.go`, `internal/profiles/builder.go`
- `internal/core/notifier/webhook.go`, `internal/core/notifier/notifier.go`
- `internal/config/env_writer.go`, `deploy/install.sh`, `deploy/systemd/rclone-daemon.service`
- `internal/server/` (`handlers_dedupe.go`, `handlers_operations.go`, `handlers_profiles.go`, `handlers_profiles_sync.go`, `routes.go`, `server.go`)
- `internal/mcp/` (`tools_dedupe.go`, `tools_explorer_ops.go`, `tools_explorer_delete.go`, `tools_read_explorer.go`)
- `.github/workflows/quality-checks.yml`, `.github/workflows/nightly-quality.yml`, `cmd/check/checks.go`

### Technical Strategy & Data Flow

1. **Remote & Virtual Overlay Target Validation (`SEC-01`)**:
   - Add a shared helper in `internal/services/` (`validateRemoteTargetPathPolicy`) using `pathguard.ProtectedDirsFromConfig` and `cfg.AllowedLocalRoots`.
   - Reject `type: "local"` in `RemoteWizardService.validateCreateRequest`.
   - Validate target `remote` parameters for `alias`, `crypt`, and `hasher` (including resolving chained remote configs via `GetRemoteConfig` with cycle protection) against `pathguard.ValidateLocalPathPolicy` and disallow inline `:local:` connection strings.
2. **Dedupe Input & Confirmation Hardening (`SEC-02`)**:
   - Harden `RcloneClient.Dedupe` (`--` separator before target, reject leading `-` or `:`, allowlist `mode`).
   - Enforce `IsLocalRemote` + `ResolveLocalJailPath` + `ValidateLocalPathPolicy` in HTTP and MCP dedupe handlers, and require confirmation tickets + policy checks on `POST /api/remotes/dedupe/batch`.
3. **Unified Explorer / Operations Confinement (`SEC-03`)**:
   - Replace ad-hoc `== "local"` checks in `ExplorerService.PurgeDir` and `CanaryService` with `IsLocalRemote` + `ResolveLocalJailPath` and `remoteauth.ValidateRemoteName`.
   - Enforce `pathguard.ValidateLocalPathPolicy` directly inside `ExplorerService` and add confirmation-ticket gating to `POST /api/operations/purge`.
4. **Payload, Secret & Notifier Hardening (`SEC-04`, `SEC-05`, `SEC-06`)**:
   - Constrain `FiltersFilePath` / `--filters-file` via `pathguard.NormalizePath` and `ValidateLocalPathPolicy`.
   - Pass RC credentials via env / stdin in `rclone-daemon.service` and enforce `0600` on `bisync.env` in `deploy/install.sh` and `config.UpdateEnvKeys`.
   - Ensure `Dispatcher.SetWebhookConfig` uses `newSafeOutboundHTTPClient` and `SendWebhook` sanitizes network errors.
5. **CI, HTTP Headers & Queue Bounds (`SEC-07`, `SEC-08`, `SEC-09`)**:
   - Install pinned `gosec` and add SHA-256 verification for `rclone` downloads in CI; fail closed when `CI=true`.
   - Add baseline security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, SPA `Content-Security-Policy`) in `internal/server/`.
   - Cap pending items and field lengths in `UploadDock`.

### Safety & Error Handling

- Zero regressions to existing remote/profile workflows or single-binary offline SPA invariants.
- All changes verified with targeted `go test -count=1` runs per task and `./scripts/check.sh` before PR.

## Verification Plan

- Add unit/regression tests adjacent to each modified package.
- Run full `go test -count=1 ./...` and `./scripts/check.sh` at completion.
