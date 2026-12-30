# Task Plan: `.review_backups` Restore Browser UI & Max-Size Retention Pruner (#218)

## Goal
Implement Issue #218: add `REVIEW_BACKUP_MAX_SIZE_MB` retention pruning, safe local/remote `.review_backups` browse & restore APIs (with conflict-mode-aware guidance and no mandatory `--resync`), immutable audit logging (`REVIEW_BACKUP_RESTORED`), and the Cockpit `Backups` UI tab.

## Tasks

- [x] Task 1: Add `ReviewBackupMaxSizeMB` config & `RemoteDirEntry.Size` parsing

  - **Scope**: `internal/config/config.go`, `internal/models/review.go`, `internal/core/client/fs_ops.go`, and tests
  - **Verification**: `go test -count=1 ./internal/config ./internal/core/client`

- [x] Task 2: Implement size-based backup pruners & wire into `ReviewService.PruneBackups()`

  - **Scope**: `internal/engine/review/backup_prune.go`, `internal/services/review_service.go`, and unit tests
  - **Verification**: `go test -count=1 ./internal/engine/review ./internal/services -run Prune`

- [x] Task 3: Add `review_backup.go` models, regenerate TS contracts, and add `REVIEW_BACKUP_RESTORED` audit action

  - **Scope**: `internal/models/review_backup.go`, `internal/audit/taxonomy.go`, `dashboard/frontend/src/types/models.gen.ts`
  - **Verification**: `make generate-ts && go test -count=1 ./internal/models ./internal/audit`

- [x] Task 4: Implement `backup_browse.go` engine helpers and `review_backups.go` service methods

  - **Scope**: `internal/engine/review/backup_browse.go`, `internal/services/review_backups.go`, and unit tests
  - **Verification**: `go test -count=1 ./internal/engine/review ./internal/services -run Backup`

- [x] Task 5: Add `GET /api/review/backups` and `POST /api/review/backups/restore` HTTP handlers & routes

  - **Scope**: `internal/server/handlers_review_backups.go`, route registration, and handler tests
  - **Verification**: `go test -count=1 ./internal/server -run Backup`

- [x] Task 6: Add Cockpit `Backups` tab (`ViewBackups.vue`), navigation link, and audit badge styling

  - **Scope**: `dashboard/frontend/src/views/ViewBackups.vue`, `HeaderNavigation.vue`, `App.vue`, `utils/auditBadge.ts`, frontend build
  - **Verification**: `cd dashboard/frontend && npm run build`

- [x] Task 7: Final verification (`./scripts/check.sh` and `go test -count=1 ./...`)

  - **Scope**: Full repo pre-flight validation
  - **Verification**: `./scripts/check.sh`

## Status Updates

- 2026-12-30: Initialized plan from `implementation_plan.md` on branch `feat/review-backups-restore-and-prune` (branched from `main`).
- 2026-12-30: All 7 tasks completed and verified (`./scripts/check.sh` 8/8 passed).
