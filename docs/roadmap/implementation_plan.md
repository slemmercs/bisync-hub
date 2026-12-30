# Implementation Plan: CLI Doctor Self-Check (`bisync-hub selfcheck`) & Redacted Diagnostic Bundle (#220)

## Proposed Changes

Implement Issue #220 on branch `feat/cli-selfcheck-diagnostic-bundle` with full Docker/NAS awareness:

1. **Read-only Self-Check Engine (`internal/selfcheck/`)**: Reusable across CLI, HTTP API, and Settings UI with injectable dependencies for offline-safe and mocked unit testing.
2. **Docker/NAS Specifics**: Container detection, `PUID` vs `os.Geteuid()` handling (avoiding false-positive `PUID=0` warnings on bare `docker exec`), `/config/rclone` symlink/writability/BOM/CRLF checks, `DASHBOARD_API_KEY` exposure warning when `DASHBOARD_HOST=0.0.0.0`, and Unraid `/mnt/user/` shfs WAL warning.
3. **SQLite Integrity Checks**: Read-only `PRAGMA journal_mode` + `PRAGMA integrity_check` via `audit.OpenReadOnly` on both `audit.db` and `transfers.db` (skipping cleanly when `transfers.db` does not exist yet).
4. **Redacted Diagnostic Bundle (`.zip`)**: Packages `selfcheck-report.json`, `config-sanitized.json`, and bounded redacted log tails (`logs/bisync.log`, `logs/rclone-daemon.log`). Runs structured JSON through `security.RedactSecrets`, log lines through `logger.MaskLine`, and dynamically scrubs configured `WebhookURL`, `WebhookURLs`, and `WatchdogPingURL` literal strings with `[REDACTED_URL]`.
5. **CLI & API & UI**: `bisync-hub selfcheck [--env-file] [--json] [--export <path.zip>] [--offline] [--strict]`, `GET /api/selfcheck`, `POST /api/selfcheck/export`, and `SettingsDiagnosticsTab.vue` inside `ModalGlobalSettings.vue`.

### Affected Components & Packages

- `internal/models/selfcheck.go` (new): `SelfCheckStatus`, `SelfCheckItem`, `SelfCheckSummary`, `SelfCheckSystemInfo`, `SelfCheckReport`.
- `internal/selfcheck/checks.go` (new): Read-only check runner for `rclone`, remote OAuth probes (`preflight.ProbeRemoteHealth`), `RCLONE_TEST` canaries (`os.OpenRoot`), `audit.db` + `transfers.db` integrity, `ALLOWED_LOCAL_ROOTS` permissions + disk space (`preflight.CheckFreeDiskSpace`), and daemon/lock PID health (`lock.CheckPIDExists`).
- `internal/selfcheck/docker.go` (new): Container detection, `PUID`/`PGID` vs `os.Geteuid()` check, `rclone.conf` symlink/writability/BOM/CRLF inspection via `os.OpenRoot`, `DASHBOARD_API_KEY` warning, and Unraid `/mnt/user/` hint.
- `internal/selfcheck/bundle.go` (new): `BuildDiagnosticBundle` writing redacted zip bytes with atomic `.tmp.<pid>` + `os.Rename` helper for CLI export.
- `internal/selfcheck/selfcheck_test.go` (new): Unit tests covering all check statuses, offline mode, SQLite integrity, Docker `PUID` vs `geteuid`, and planted secrets + webhook URLs.
- `cli_selfcheck.go` (new) & `main.go`: Wire `selfcheck` subcommand.
- `internal/server/handlers_selfcheck.go` (new) & `internal/server/routes.go`: `GET /api/selfcheck` and `POST /api/selfcheck/export`.
- `dashboard/frontend/src/types/models.gen.ts`: Regenerated via `make generate-ts`.
- `dashboard/frontend/src/components/settings/SettingsDiagnosticsTab.vue` (new) & `ModalGlobalSettings.vue`: Diagnostics tab to run self-check and download redacted zip.

### Safety & Error Handling

- All file checks/reads use `os.OpenRoot` to avoid symlink escapes and satisfy CodeQL `go/path-injection`.
- Never bundles `rclone.conf`, `rc-secrets.env`, raw `bisync.env`, `audit.db`, or `transfers.db`.
- Strictly read-only: never creates or migrates SQLite DBs, never truncates lockfiles, never mutates `rclone.conf`.
- Non-zero exit code (`1`) on `FAIL` (or `WARN` when `--strict` is set).

## Verification Plan

- Targeted Go unit tests per task (`go test -count=1 ...`).
- `make generate-ts` contract generation and `cmd/check`.
- Frontend production build (`cd dashboard/frontend && npm run build`).
- Full pre-flight `./scripts/check.sh`.
