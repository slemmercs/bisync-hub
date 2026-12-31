package runner

import (
	"github.com/slemmercs/bisync-hub/internal/audit"
)

func (r *SyncRunner) recordAuditExecuted(runID string, jobID int, origin string, durationSec float64, filesSynced int, resync, force, dryRun bool) *audit.AuditRecord {
	if r.Audit == nil {
		return nil
	}
	profileID, _ := r.profileIdentity()
	actor := "SYSTEM"
	if origin == "dashboard" || origin == "cli" {
		actor = "USER"
	}
	mode := r.engineMode()
	details := map[string]any{
		"run_id":       runID,
		"job_id":       jobID,
		"origin":       origin,
		"engine_mode":  mode,
		"duration_sec": durationSec,
		"files_synced": filesSynced,
		"resync":       resync,
		"force":        force,
		"dry_run":      dryRun,
	}
	if mode == "one_way_copy" {
		details["deletes"] = 0
	}
	rec, _ := r.Audit.RecordEvent(profileID, audit.ActionSyncExecuted, actor, details)
	return rec
}
