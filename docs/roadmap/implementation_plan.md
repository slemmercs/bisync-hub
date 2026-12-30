# Implementation Plan: Headless / Docker OAuth & Sync Runtime Fixes

## Proposed Changes

Resolve the P0-P2 headless/Docker blockers in `v1.8.1` so `bisync-hub` works cleanly in containers without `xdg-open`, a local browser on `127.0.0.1:53682`, or `systemd-run --user`.

Three concrete safeguards are built into this plan:

1. **Multi-step OAuth providers (OneDrive / SharePoint / Drive)**: Inspect Rclone's `config/create` response JSON for a non-empty follow-up `State` when creating with a pasted token and `nonInteractive: true`, and surface it cleanly instead of assuming completion.
2. **Subprocess process-group cleanup (`internal/services/sync_actions.go`)**: Spawn `bisync-hub sync` without `systemd-run` using `SysProcAttr{Setpgid: true}` and signal `-pid` (`syscall.SIGTERM`) on `stop_sync` so child `rclone bisync` processes never orphan.
3. **Clean shutdown trap (`deploy/docker/entrypoint.sh`)**: Guard the `rclone rcd` restart loop with `SHUTTING_DOWN` and terminate both `HUB_PID` and `RCD_PID` in the `SIGTERM`/`SIGINT` trap.

### Affected Components & Packages

- **Phase 1 — Shared Headless Detection & API Exposure**:
  - `internal/core/notifier/headless.go`: Shared `IsHeadless()`.
  - `internal/models/api_diagnostics.go`: Add `IsHeadless bool` (`json:"is_headless"`).
  - `internal/server/handlers_diagnostics.go`: Populate `IsHeadless: notifier.IsHeadless()`.
  - `dashboard/frontend/src/types/models.gen.ts`: Regenerate via `cmd/gendocs`.
- **Phase 2 — Non-Blocking / Headless Remote Creation & OAuth Reconnect**:
  - `internal/core/client/remotes.go`, `internal/models/provider.go`, `internal/services/remote_wizard_create.go`: Return `config/create` `State`, support `nonInteractive: true` + pasted `token`.
  - `internal/remoteauth/reconnect.go`, `internal/server/handlers_remotes_mgmt.go`, `internal/server/server.go`: Return `headless_required` with `rclone authorize` command when headless; add `POST /api/remotes/{name}/token`.
  - `dashboard/frontend/src/stores/remotes.ts`, `ModalRemoteWizard.vue`, `ModalRemoteReconnect.vue`: Headless token-paste mode + multi-step `config_state` display + longer desktop timeout.
- **Phase 3 — Headless Sync Execution**:
  - `internal/services/sync_actions.go`, `internal/services/sync_service.go`: Direct subprocess runner with `Setpgid: true` and `-pid` group kill fallback when `systemd-run` is absent.
- **Phase 4 — Container Polish**:
  - `deploy/docker/entrypoint.sh`: Supervised `rclone rcd` loop with `SHUTTING_DOWN` guard and clean `TERM`/`INT` trap.
  - `deploy/docker/README.md`: Document headless OAuth token-paste and `ssh -L 53682:127.0.0.1:53682`.

### Safety & Error Handling

- Redact pasted OAuth tokens from logs, errors, and audit records (`security.RedactSecrets`).
- Validate remote names (`ValidateRemoteName`) and JSON token shape before `config/update`.
- Process-group termination (`-pid`) targets only tracked child PGIDs spawned by `SyncService`.

## Verification Plan

- Targeted `go test -count=1` per task.
- `./scripts/check.sh contracts -v` after Go model changes.
- `cd dashboard/frontend && npm run test && npm run build` for frontend changes.
- `./scripts/check.sh all -v -race` before final hand-off.
