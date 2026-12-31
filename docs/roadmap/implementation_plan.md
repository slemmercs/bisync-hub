# Implementation Plan: Scheduled Periodic Integrity Audit & Webhook Drift Alerts (#223)

## Proposed Changes

Extend `IntegrityService` (`internal/services/integrity_service.go`), profile safety model (`internal/profiles/model.go`), webhook notifier integration (`internal/core/notifier`), and dashboard UI (`ProfileSafetySection.vue` and `ModalIntegrityVerify.vue`) to support optional per-profile periodic read-only integrity checks with lock-skip protection, thundering-herd capping, and webhook alerts on drift or failure.

### Affected Components & Packages

- **`internal/profiles/model.go`**:
  - Add `IntegrityAuditSchedule string` (`json:"integrity_audit_schedule,omitempty"`) to `SafetySettings`.
  - Add `LastIntegrityAudit *time.Time` (`json:"last_integrity_audit,omitempty"`) to `OperationalState`.
  - Add `ValidIntegritySchedules = []string{"disabled", "daily", "weekly", "monthly"}`, `ErrInvalidIntegritySchedule`, `IsValidIntegritySchedule(string) bool`, and `ParseIntegritySchedule(string) time.Duration` (`disabled`/empty -> `0`, `daily` -> `24h`, `weekly` -> `7*24h`, `monthly` -> `30*24h`).
  - Update `Profile.Validate()` to normalize and default empty `IntegrityAuditSchedule` to `"disabled"` and reject unsupported values.

- **`internal/services/integrity_service.go`**:
  - Keep `actor == "SYSTEM"` guard respecting `DeepVerifyAfterSync`; scheduled runs use `actor == "SCHEDULER"` (independent of `DeepVerifyAfterSync`).
  - Add optional hooks:
    - `SetSyncBusyChecker(fn func(profileID string) bool)` for lock-skip checks.
    - `SetNotifier(d *notifier.Dispatcher)` for deterministic test injection; when nil, build a dispatcher dynamically from `s.Config` so hot-reloaded webhook settings take effect immediately.
  - Persist `State.LastIntegrityAudit` whenever **any** integrity check completes (manual, `SYSTEM`/post-sync, or `SCHEDULER`).
  - On `handleJobFinished(...)`, when `differences > 0 || errCount > 0 || jobErr != ""`:
    - Emit a webhook event via `notifier.Dispatcher.SendWebhookEvent(...)` asynchronously unless webhooks are disabled globally or `NotificationPref == profiles.NotifyDisabled`.
    - Drift (`differences > 0`): `Event: "integrity_drift_detected"`, `Severity: "warning"`.
    - Failure (`jobErr != "" || errCount > 0`): `Event: "integrity_check_failed"`, `Severity: "failure"`.
  - On `pollJob` timeout: record `audit.ActionIntegrityDriftDetected`, persist `LastIntegrityAudit`, and dispatch the failure webhook alert.

- **`internal/services/integrity_scheduler.go`** *(new)*:
  - Add `StartScheduler(ctx context.Context)` (idempotent), `StopScheduler()`, `SetSchedulerInterval(d time.Duration)` (default `1 * time.Minute`), and `RunDueScheduledChecks(ctx context.Context, now time.Time)`.
  - Safeguards:
    - Cap scheduled integrity dispatches to **at most 1 profile per tick** (deferring remaining due profiles to subsequent ticks).
    - Skip any profile that already has an active integrity job (`status == "running"`).
    - Skip any profile where `isSyncBusy(profileID)` returns `true`.
    - Respect `Enabled`, `!Archived`, and `Status != StatusPaused`.
    - Run read-only (`Download: false`, `OneWay: false`) with `actor: "SCHEDULER"`.

- **`internal/app/container.go` & `internal/app/container_services.go`**:
  - Wire `c.IntegrityService.SetSyncBusyChecker(...)` to check `c.ProfileScheduler.IsProfileRunning(profileID)` and a non-blocking `c.PathLocks.TryAcquire(p.LocalPath)` check (immediately released).
  - Start/stop `c.IntegrityService` scheduler in `Container.Start(ctx)` and `Container.Close()`.

- **`dashboard/frontend/`**:
  - Regenerate TypeScript types via `make generate-ts` (`src/types/models.gen.ts`) and update `src/types/models.ts`.
  - `src/components/profiles/ProfileSafetySection.vue`: add a **Scheduled Integrity Audit** cadence `<select>` (`disabled`, `daily`, `weekly`, `monthly`).
  - `src/components/ModalIntegrityVerify.vue`: expose the cadence selector (persisted via `profilesStore.updateProfile`), last-check timestamp, and error banner when `status === 'failed'`.
  - Rebuild `dashboard/frontend/dist/` via `npm run build`.

### Verification Plan

- Unit tests in `internal/profiles/model_test.go` for cadence validation, defaults, and `ParseIntegritySchedule`.
- Unit tests in `internal/services/integrity_service_test.go` for scheduling, 1-per-tick cap, active-job skip, lock-skip, `LastIntegrityAudit` updates on manual/post-sync/scheduled runs, timeout audit+alert, and drift/failure webhook dispatch (including suppression when disabled).
- Lifecycle test in `internal/app/container_test.go` verifying container `Start`/`Close`.
- Full verification: `go test -race -count=1 ./...`, `npm run build`, and `./scripts/check.sh`.
