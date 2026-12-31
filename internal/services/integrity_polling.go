package services

import (
	"context"
	"fmt"
	"time"

	"github.com/slemmercs/bisync-hub/internal/audit"
	"github.com/slemmercs/bisync-hub/internal/models"
)

func (s *IntegrityService) pollJob(ctx context.Context, profileID string, jobID int, actor string, isCrypt bool, startTime time.Time) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := 10 * time.Minute
	deadline := time.Now().Add(timeout)

	s.mu.RLock()
	sleepDur := s.pollSleep
	s.mu.RUnlock()
	if sleepDur <= 0 {
		sleepDur = 500 * time.Millisecond
	}

	for time.Now().Before(deadline) {
		timer := time.NewTimer(sleepDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		status, err := s.Client.GetJobStatus(ctx, jobID)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}

		finished, _ := status["finished"].(bool)
		if !finished {
			continue
		}

		s.handleJobFinished(profileID, jobID, actor, isCrypt, startTime, status)
		return
	}

	// Job timed out
	completedAt := time.Now().UTC()
	const timeoutMsg = "verification job timed out"
	var seqID int64
	if s.Audit != nil {
		if actor == "" {
			actor = "SYSTEM"
		}
		details := map[string]any{
			"job_id":       jobID,
			"is_crypt":     isCrypt,
			"duration_sec": time.Since(startTime).Seconds(),
			"error":        timeoutMsg,
		}
		if rec, err := s.Audit.RecordEvent(profileID, audit.ActionIntegrityDriftDetected, actor, details); err == nil && rec != nil {
			seqID = rec.SeqID
		}
	}

	s.mu.Lock()
	if res, ok := s.results[profileID]; ok && res.JobID == jobID {
		resCopy := res.Clone()
		resCopy.Status = "failed"
		resCopy.Error = timeoutMsg
		resCopy.DurationSec = time.Since(startTime).Seconds()
		resCopy.CompletedAt = completedAt.Format(time.RFC3339)
		resCopy.AuditSeqID = seqID
		s.results[profileID] = resCopy
	}
	s.mu.Unlock()

	s.recordLastIntegrityAudit(profileID, completedAt)
	s.notifyIntegrityAlert(profileID, jobID, 0, 0, 0, 0, 0, timeoutMsg)
}

func (s *IntegrityService) handleJobFinished(
	profileID string,
	jobID int,
	actor string,
	isCrypt bool,
	startTime time.Time,
	status map[string]interface{},
) {
	duration := time.Since(startTime).Seconds()
	completedTime := time.Now().UTC()
	completedAt := completedTime.Format(time.RFC3339)
	jobErr, _ := status["error"].(string)

	output, _ := status["output"].(map[string]interface{})
	checks := getInt(output, "checks")
	differences := getInt(output, "differences")
	errCount := getInt(output, "errors")
	missingOnSrc := getInt(output, "missingOnOne")
	missingOnDst := getInt(output, "missingOn2")

	var diffFiles []string
	if rawDiffs, ok := output["diffFiles"].([]interface{}); ok {
		for _, d := range rawDiffs {
			if str, ok := d.(string); ok && str != "" {
				diffFiles = append(diffFiles, str)
			}
		}
	}

	resStatus := "completed"
	if jobErr != "" {
		resStatus = "failed"
	}
	hasIssue := differences > 0 || errCount > 0 || jobErr != ""

	var seqID int64
	if s.Audit != nil {
		action := audit.ActionIntegrityVerified
		if hasIssue {
			action = audit.ActionIntegrityDriftDetected
		}
		if actor == "" {
			actor = "SYSTEM"
		}
		details := map[string]any{
			"job_id":         jobID,
			"is_crypt":       isCrypt,
			"checks":         checks,
			"differences":    differences,
			"errors":         errCount,
			"missing_on_src": missingOnSrc,
			"missing_on_dst": missingOnDst,
			"duration_sec":   duration,
		}
		if jobErr != "" {
			details["error"] = jobErr
		}
		if rec, err := s.Audit.RecordEvent(profileID, action, actor, details); err == nil && rec != nil {
			seqID = rec.SeqID
		}
	}

	s.mu.Lock()
	res := &models.IntegrityCheckResult{
		Status:       resStatus,
		ProfileID:    profileID,
		JobID:        jobID,
		IsCrypt:      isCrypt,
		Checks:       checks,
		Differences:  differences,
		Errors:       errCount,
		MissingOnSrc: missingOnSrc,
		MissingOnDst: missingOnDst,
		DiffFiles:    diffFiles,
		DurationSec:  duration,
		StartedAt:    startTime.Format(time.RFC3339),
		CompletedAt:  completedAt,
		AuditSeqID:   seqID,
		Error:        jobErr,
	}
	s.results[profileID] = res
	s.mu.Unlock()

	s.recordLastIntegrityAudit(profileID, completedTime)

	if hasIssue {
		s.notifyIntegrityAlert(profileID, jobID, checks, differences, errCount, missingOnSrc, missingOnDst, jobErr)
	}

	if s.Logger != nil {
		s.Logger.Info(fmt.Sprintf(
			"[%s] Integrity check completed in %.1fs: %d checks, %d diffs, %d errors",
			profileID, duration, checks, differences, errCount,
		))
	}
}

func getInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	val, ok := m[key]
	if !ok {
		return 0
	}
	switch v := val.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}
