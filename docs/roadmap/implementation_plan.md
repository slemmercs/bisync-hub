# Implementation Plan: `.review_backups` Restore Browser UI & Max-Size Retention Pruner (#218)

## Proposed Changes

Implement Issue #218 on branch `feat/review-backups-restore-and-prune`:

1. **Max-Size Retention Pruner**: Add `REVIEW_BACKUP_MAX_SIZE_MB` (default `0` = disabled) so `ReviewService.PruneBackups()` prunes oldest local and remote `.review_backups/` sessions when total size exceeds the cap, complementing `REVIEW_BACKUP_TTL_HOURS`.
2. **Restore Browser API & Cockpit UI**: Safe browsing and explicit recovery of backed-up items from local `review_backups/` and remote `.review_backups/`, with immutable audit logging (`REVIEW_BACKUP_RESTORED`) and **conflict-mode-aware restore guidance** (no mandatory `--resync`).

### Affected Components & Packages

- `internal/config/config.go`: Add `ReviewBackupMaxSizeMB float64` (`REVIEW_BACKUP_MAX_SIZE_MB`, default `0`).
- `internal/models/review.go`: Add `Size int64` (`json:"size"`) to `RemoteDirEntry`.
- `internal/core/client/fs_ops.go`: Parse `Size` from rclone RC `/operations/list` JSON in `ListRemoteEntries`.
- `internal/engine/review/backup_prune.go`: Add `PruneBackupsBySize` and `PruneRemoteBackupsBySize` (oldest sessions first, canary/traversal safe, purge empty parent `.review_backups`).
- `internal/services/review_service.go`: Wire size-based pruners into `PruneBackups()` when `ReviewBackupMaxSizeMB > 0`.
- `internal/models/review_backup.go` (new): `ReviewBackupItem`, `ReviewBackupListResponse`, `RestoreBackupRequest`, `RestoreBackupResponse`.
- `internal/engine/review/backup_browse.go` (new): `ListLocalBackups`, `ListRemoteBackups`, `CopyLocalFileNoHardlink`.
- `internal/audit/taxonomy.go`: Add `ActionReviewBackupRestored Action = "REVIEW_BACKUP_RESTORED"`.
- `internal/services/review_backups.go` (new): `ListBackups` and `RestoreBackup` supporting sibling copy default, `mirror_to_both_sides`, and opt-in `touch_mod_time`.
- `internal/server/handlers_review_backups.go` (new): `GET /api/review/backups` and `POST /api/review/backups/restore`.
- `dashboard/frontend/src/types/models.gen.ts`: Regenerated via `make generate-ts` (no shadow types).
- `dashboard/frontend/src/views/ViewBackups.vue` (new), `HeaderNavigation.vue`, `App.vue`, `utils/auditBadge.ts`.

### Technical Strategy & Safety

- **No mandatory `--resync`**: `rclone bisync` keeps its `.lst` baseline valid after single-file restores.
- **Conflict-Mode-Agnostic Safety**: API returns effective `conflict_resolve` (`path1`, `path2`, `newer`, `older`, `larger`, `smaller`). UI defaults target path to a sibling copy (`<name>.restored-<timestamp>.<ext>`), offers `mirror_to_both_sides` when overwriting the original path, and keeps `touch_mod_time` opt-in (recommended for `newer`, warned against for `older`).
- **Hardlink Isolation**: When `touch_mod_time` is true, local restore copies bytes instead of `os.Link` so the backup inode timestamp is never mutated.
- **Confinement & Canary Protection**: Strict `IsValidSessionID`, `ResolveSafePath`, and `RCLONE_TEST` rejection on both browse/prune and restore.

## Verification Plan

- Targeted Go unit tests per task (`go test -count=1 ...`).
- `make generate-ts` contract generation and `cmd/check`.
- Frontend production build (`cd dashboard/frontend && npm run build`).
- Full pre-flight `./scripts/check.sh`.
