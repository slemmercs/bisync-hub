package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/slemmercs/bisync-hub/internal/audit"
	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/core/logger"
	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/profiles"
)

// IntegrityService coordinates deep parity and cryptcheck verification between local and remote storage.
type IntegrityService struct {
	Config            *config.Config
	Client            *client.RcloneClient
	Logger            *logger.Logger
	Profiles          *profiles.Service
	Audit             *AuditService
	mu                sync.RWMutex
	results           map[string]*models.IntegrityCheckResult
	starting          map[string]bool
	pollSleep         time.Duration
	notifier          *notifier.Dispatcher
	syncBusyFn        func(profileID string) bool
	schedulerInterval time.Duration
	schedLastAttempt  map[string]time.Time
	schedCancel       context.CancelFunc
	schedDone         chan struct{}
	schedRunning      bool
	stopped           bool
	pollCtx           context.Context
	pollCancel        context.CancelFunc
	pollWG            sync.WaitGroup
}

// Sentinel errors returned by StartIntegrityCheck for safe HTTP error mapping.
var (
	ErrIntegrityProfileNotFound = errors.New("integrity check profile not found")
	ErrIntegrityAlreadyStarting = errors.New("integrity check already starting")
	ErrIntegrityAlreadyRunning  = errors.New("integrity check already running")
	ErrIntegrityServiceStopped  = errors.New("integrity service stopped")
)

// NewIntegrityService constructs an IntegrityService instance.
func NewIntegrityService(
	cfg *config.Config,
	c *client.RcloneClient,
	log *logger.Logger,
	profs *profiles.Service,
	auditSvc *AuditService,
) *IntegrityService {
	return &IntegrityService{
		Config:            cfg,
		Client:            c,
		Logger:            log,
		Profiles:          profs,
		Audit:             auditSvc,
		results:           make(map[string]*models.IntegrityCheckResult),
		starting:          make(map[string]bool),
		pollSleep:         500 * time.Millisecond,
		schedulerInterval: 1 * time.Minute,
		schedLastAttempt:  make(map[string]time.Time),
	}
}

// SetConfig updates the service configuration in a thread-safe manner.
func (s *IntegrityService) SetConfig(cfg *config.Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Config = cfg
}

// SetPollSleep overrides the polling sleep interval (useful for fast unit tests).
func (s *IntegrityService) SetPollSleep(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pollSleep = d
}

// SetNotifier overrides the webhook notification dispatcher (useful for deterministic unit tests).
func (s *IntegrityService) SetNotifier(d *notifier.Dispatcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifier = d
}

// SetSyncBusyChecker registers a predicate used by the periodic integrity scheduler to skip
// profiles that are currently running a sync or holding an overlapping local path lock.
func (s *IntegrityService) SetSyncBusyChecker(fn func(profileID string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncBusyFn = fn
}

// SetSchedulerInterval overrides the periodic integrity scheduler tick interval (default 1m).
func (s *IntegrityService) SetSchedulerInterval(d time.Duration) {
	if d <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.schedulerInterval = d
}

// StartIntegrityCheck triggers an asynchronous operations/check job and returns initial tracking state.
func (s *IntegrityService) StartIntegrityCheck(ctx context.Context, req models.IntegrityCheckRequest, actor string) (*models.IntegrityCheckResult, error) {
	if s.Client == nil {
		return nil, fmt.Errorf("rclone client not configured")
	}
	if s.Profiles == nil {
		return nil, fmt.Errorf("profiles service not configured")
	}

	p, err := s.Profiles.Get(req.ProfileID)
	if err != nil || p == nil {
		return nil, fmt.Errorf("%w: %q", ErrIntegrityProfileNotFound, req.ProfileID)
	}

	if actor == "SYSTEM" && !p.Safety.DeepVerifyAfterSync {
		return nil, nil
	}

	isCrypt := false
	if p.Remote != "" {
		if cfg := s.Client.GetRemoteConfig(ctx, p.Remote); cfg != nil {
			if rtype, ok := cfg["type"].(string); ok && strings.EqualFold(rtype, "crypt") {
				isCrypt = true
			}
		}
	}

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil, ErrIntegrityServiceStopped
	}
	if s.starting == nil {
		s.starting = make(map[string]bool)
	}
	if !req.Force {
		if s.starting[p.ID] {
			s.mu.Unlock()
			return nil, fmt.Errorf("%w for profile %q", ErrIntegrityAlreadyStarting, p.ID)
		}
		if existing, ok := s.results[p.ID]; ok && existing != nil && existing.Status == "running" {
			s.mu.Unlock()
			return nil, fmt.Errorf("%w for profile %q (job #%d)", ErrIntegrityAlreadyRunning, p.ID, existing.JobID)
		}
	}
	s.starting[p.ID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.starting, p.ID)
		s.mu.Unlock()
	}()

	jobID, err := s.Client.TriggerCheck(ctx, p.LocalPath, p.FullRemoteTarget(), req.Download, req.OneWay)
	if err != nil {
		return nil, err
	}

	startTime := time.Now().UTC()
	result := &models.IntegrityCheckResult{
		Status:    "running",
		ProfileID: p.ID,
		JobID:     jobID,
		IsCrypt:   isCrypt,
		StartedAt: startTime.Format(time.RFC3339),
	}

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil, ErrIntegrityServiceStopped
	}
	if s.results == nil {
		s.results = make(map[string]*models.IntegrityCheckResult)
	}
	s.results[p.ID] = result
	pollCtx := s.pollCtx
	if pollCtx == nil {
		pollCtx, s.pollCancel = context.WithCancel(context.Background())
		s.pollCtx = pollCtx
	}
	s.pollWG.Add(1)
	s.mu.Unlock()

	if s.Logger != nil {
		s.Logger.Info(fmt.Sprintf("[%s] Triggered integrity check job #%d (crypt=%t)", p.ID, jobID, isCrypt))
	}

	// #nosec G118 - detached background polling job cancelled cleanly by StopScheduler
	go func() {
		defer s.pollWG.Done()
		s.pollJob(pollCtx, p.ID, jobID, actor, isCrypt, startTime)
	}()

	return result.Clone(), nil
}

// GetIntegrityStatus retrieves the latest verification status for a profile.
func (s *IntegrityService) GetIntegrityStatus(profileID string) (*models.IntegrityCheckResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	res, ok := s.results[profileID]
	if !ok {
		return nil, fmt.Errorf("no integrity check records found for profile %q", profileID)
	}
	return res.Clone(), nil
}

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
