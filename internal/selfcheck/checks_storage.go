package selfcheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/slemmercs/rclone-bisync/internal/audit"
	"github.com/slemmercs/rclone-bisync/internal/core/preflight"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

func checkSQLiteDatabases(ctx context.Context, opts Options) []models.SelfCheckItem {
	var items []models.SelfCheckItem
	if opts.Config == nil {
		return items
	}
	auditPath := opts.Config.AuditDBPath
	if auditPath == "" && opts.Config.BaseDir != "" {
		auditPath = filepath.Join(opts.Config.BaseDir, "audit.db")
	}
	if auditPath != "" {
		items = append(items, checkSingleSQLiteDB(ctx, "sqlite_audit_db", "Audit Ledger DB (audit.db)", auditPath, false))
	}
	dbDir := opts.Config.BaseDir
	if opts.Config.AuditDBPath != "" {
		dbDir = filepath.Dir(opts.Config.AuditDBPath)
	}
	if dbDir != "" {
		items = append(items, checkSingleSQLiteDB(ctx, "sqlite_transfers_db", "Transfer Queue DB (transfers.db)", filepath.Join(dbDir, "transfers.db"), true))
	}
	return items
}

func checkSingleSQLiteDB(ctx context.Context, id, name, dbPath string, optional bool) models.SelfCheckItem {
	item := models.SelfCheckItem{ID: id, Category: "database", Name: name, Detail: dbPath}
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			if optional {
				item.Status, item.Message = models.SelfCheckStatusPass, "Not created yet (skipped; no async transfers recorded)"
				return item
			}
			item.Status, item.Message = models.SelfCheckStatusWarn, "Database file does not exist yet"
			item.Hint = "Will be initialized automatically on first dashboard or sync start."
			return item
		}
		item.Status, item.Message = models.SelfCheckStatusFail, fmt.Sprintf("Cannot access database file: %v", err)
		return item
	}

	unraidHint := ""
	if strings.HasPrefix(filepath.Clean(dbPath), "/mnt/user/") {
		unraidHint = "Unraid shfs (/mnt/user/) detected; mount config on /mnt/cache/appdata/ or an Exclusive Share to avoid SQLite WAL contention."
	}

	db, err := audit.OpenReadOnly(dbPath)
	if err != nil {
		item.Status, item.Message, item.Hint = models.SelfCheckStatusFail, "Failed to open SQLite database in read-only mode", err.Error()
		return item
	}
	defer db.Close()

	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		item.Status, item.Message, item.Hint = models.SelfCheckStatusFail, "Failed to query SQLite journal_mode", err.Error()
		return item
	}
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&integrity); err != nil {
		item.Status, item.Message, item.Hint = models.SelfCheckStatusFail, "Failed to run SQLite PRAGMA integrity_check", err.Error()
		return item
	}
	if !strings.EqualFold(strings.TrimSpace(integrity), "ok") {
		item.Status, item.Message = models.SelfCheckStatusFail, "SQLite integrity_check failed: "+integrity
		item.Hint = "Restore from an encrypted .bhub backup before running further syncs."
		return item
	}
	if !strings.EqualFold(strings.TrimSpace(journalMode), "wal") {
		item.Status, item.Message, item.Hint = models.SelfCheckStatusWarn, fmt.Sprintf("Integrity OK, but journal_mode is %q (expected WAL)", journalMode), unraidHint
		return item
	}
	if unraidHint != "" {
		item.Status, item.Message, item.Hint = models.SelfCheckStatusWarn, "Integrity OK (WAL), but path is on Unraid shfs (/mnt/user/)", unraidHint
		return item
	}
	item.Status, item.Message = models.SelfCheckStatusPass, "Integrity OK (WAL mode active)"
	return item
}

func checkLocalRootsAndDisk(opts Options, isContainer bool) []models.SelfCheckItem {
	var items []models.SelfCheckItem
	var roots []string
	if opts.Config != nil && len(opts.Config.AllowedLocalRoots) > 0 {
		roots = opts.Config.AllowedLocalRoots
	} else if isContainer {
		roots = []string{"/data"}
	}
	if len(roots) == 0 {
		items = append(items, models.SelfCheckItem{ID: "storage_allowed_roots", Category: "storage", Name: "ALLOWED_LOCAL_ROOTS", Status: models.SelfCheckStatusPass, Message: "Unset (bare-metal unrestricted mode; protected control-plane dirs still blocked)"})
	} else {
		for _, r := range roots {
			r = strings.TrimSpace(r)
			if r == "" {
				continue
			}
			item := models.SelfCheckItem{ID: "storage_root_" + sanitizeID(r), Category: "storage", Name: "Local Root: " + r, Detail: r}
			info, err := os.Stat(r)
			if err != nil {
				item.Status, item.Message = models.SelfCheckStatusFail, fmt.Sprintf("Directory missing or inaccessible: %v", err)
				item.Hint = "Verify the volume mount or ALLOWED_LOCAL_ROOTS configuration."
			} else if !info.IsDir() {
				item.Status, item.Message = models.SelfCheckStatusFail, "Configured path is not a directory"
			} else if !isDirReadable(r) || !isDirWritable(r) {
				item.Status, item.Message = models.SelfCheckStatusFail, "Directory is not readable and writable by current user"
				item.Hint = "Ensure host directory permissions match PUID:PGID."
			} else {
				item.Status, item.Message = models.SelfCheckStatusPass, "Directory exists and is read/write accessible"
			}
			items = append(items, item)
		}
	}
	if opts.Config != nil && opts.Config.MinFreeSpaceGB > 0 {
		target := opts.Config.LocalPath
		if target == "" && len(roots) > 0 {
			target = roots[0]
		}
		if target != "" {
			res := preflight.CheckFreeDiskSpace(target, opts.Config.MinFreeSpaceGB, opts.Statfs)
			status := models.SelfCheckStatusPass
			if !res.OK {
				status = models.SelfCheckStatusFail
			}
			items = append(items, models.SelfCheckItem{ID: "storage_disk_space", Category: "storage", Name: "Pre-flight Free Disk Space", Status: status, Message: res.Message, Detail: res.ResolvedDir})
		}
	}
	return items
}

func checkCanaries(opts Options) []models.SelfCheckItem {
	var items []models.SelfCheckItem
	enabled := 0
	for _, p := range opts.Profiles {
		if p == nil || !p.Enabled {
			continue
		}
		enabled++
		item := models.SelfCheckItem{ID: "canary_" + sanitizeID(p.ID), Category: "canary", Name: "Canary: " + p.Name, Detail: p.LocalPath}
		if strings.TrimSpace(p.LocalPath) == "" {
			item.Status, item.Message = models.SelfCheckStatusWarn, "Profile has empty local_path"
			items = append(items, item)
			continue
		}
		root, err := os.OpenRoot(p.LocalPath)
		if err != nil {
			item.Status, item.Message, item.Hint = models.SelfCheckStatusFail, "Cannot open profile local_path for canary check", err.Error()
			items = append(items, item)
			continue
		}
		_, statErr := root.Stat("RCLONE_TEST")
		_ = root.Close()
		if statErr != nil {
			item.Status, item.Message = models.SelfCheckStatusFail, "Local RCLONE_TEST canary is missing"
			item.Hint = "Seed RCLONE_TEST via `bisync-hub canary` or the dashboard before syncing."
		} else {
			item.Status, item.Message = models.SelfCheckStatusPass, "Local RCLONE_TEST canary present"
		}
		items = append(items, item)
	}
	if enabled == 0 {
		items = append(items, models.SelfCheckItem{ID: "canary_profiles", Category: "canary", Name: "RCLONE_TEST Canaries", Status: models.SelfCheckStatusPass, Message: "No enabled profiles to check"})
	}
	return items
}

func checkDaemonAndLock(ctx context.Context, opts Options) []models.SelfCheckItem {
	var items []models.SelfCheckItem
	if opts.Offline {
		items = append(items, models.SelfCheckItem{ID: "daemon_rc", Category: "daemon", Name: "Rclone RC Daemon", Status: models.SelfCheckStatusWarn, Message: "Skipped (--offline mode enabled)"})
	} else if opts.DaemonPing != nil {
		if err := opts.DaemonPing(ctx); err != nil {
			items = append(items, models.SelfCheckItem{ID: "daemon_rc", Category: "daemon", Name: "Rclone RC Daemon", Status: models.SelfCheckStatusWarn, Message: "RC daemon unreachable", Hint: "Verify rclone rcd is running and RC_HOST/RC_PORT/RC_PASS match."})
		} else {
			items = append(items, models.SelfCheckItem{ID: "daemon_rc", Category: "daemon", Name: "Rclone RC Daemon", Status: models.SelfCheckStatusPass, Message: "RC daemon is reachable"})
		}
	}
	if opts.Config != nil && opts.Config.LockFile != "" {
		item := models.SelfCheckItem{ID: "daemon_lockfile", Category: "daemon", Name: "Sync Lockfile Health", Detail: opts.Config.LockFile}
		root, err := os.OpenRoot(filepath.Dir(opts.Config.LockFile))
		if err != nil {
			item.Status, item.Message = models.SelfCheckStatusPass, "No lockfile directory present yet"
			return append(items, item)
		}
		data, readErr := root.ReadFile(filepath.Base(opts.Config.LockFile))
		_ = root.Close()
		if readErr != nil {
			if os.IsNotExist(readErr) {
				item.Status, item.Message = models.SelfCheckStatusPass, "No active lockfile present"
			} else {
				item.Status, item.Message = models.SelfCheckStatusWarn, fmt.Sprintf("Cannot read lockfile: %v", readErr)
			}
		} else {
			pidStr := strings.TrimSpace(string(data))
			pid, convErr := strconv.Atoi(pidStr)
			if pidStr == "" || convErr != nil || pid <= 0 {
				item.Status, item.Message = models.SelfCheckStatusPass, "Lockfile present (idle / no active PID)"
			} else if opts.checkPID(pid) {
				item.Status, item.Message = models.SelfCheckStatusPass, fmt.Sprintf("Active sync lock held by PID %d", pid)
			} else {
				item.Status, item.Message = models.SelfCheckStatusWarn, fmt.Sprintf("Stale lockfile references inactive PID %d", pid)
				item.Hint = "Safe to verify no sync is running; next sync will reclaim the flock lock automatically."
			}
		}
		items = append(items, item)
	}
	return items
}
