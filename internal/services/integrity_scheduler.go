package services

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/profiles"
)

// StartScheduler starts the periodic background integrity audit loop.
// Calling StartScheduler when already running is a no-op.
func (s *IntegrityService) StartScheduler(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	if s.schedRunning {
		s.mu.Unlock()
		return
	}
	interval := s.schedulerInterval
	if interval <= 0 {
		interval = 1 * time.Minute
	}
	schedCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.schedCancel = cancel
	s.schedDone = done
	s.schedRunning = true
	s.mu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-schedCtx.Done():
				return
			case now := <-ticker.C:
				s.RunDueScheduledChecks(schedCtx, now.UTC())
			}
		}
	}()
}

// StopScheduler stops the periodic background integrity audit loop and waits for it to exit.
func (s *IntegrityService) StopScheduler() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel := s.schedCancel
	done := s.schedDone
	s.schedCancel = nil
	s.schedDone = nil
	s.schedRunning = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

type dueIntegrityCandidate struct {
	profile   *profiles.Profile
	lastAudit time.Time
}

// RunDueScheduledChecks evaluates profiles configured with a periodic integrity audit cadence
// and dispatches at most one read-only check per invocation to prevent thundering herds.
// It skips disabled/archived/paused profiles, active integrity jobs, and profiles currently
// busy syncing. Returns the dispatched profile ID, or "" if none were dispatched.
func (s *IntegrityService) RunDueScheduledChecks(ctx context.Context, now time.Time) string {
	if s == nil || s.Profiles == nil || s.Client == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}

	s.mu.RLock()
	busyFn := s.syncBusyFn
	s.mu.RUnlock()

	var candidates []dueIntegrityCandidate
	for _, p := range s.Profiles.List(false) {
		if p == nil || !p.Enabled || p.Archived || p.State.Status == profiles.StatusPaused {
			continue
		}
		interval := profiles.ParseIntegritySchedule(p.Safety.IntegrityAuditSchedule)
		if interval <= 0 {
			continue
		}

		if s.isIntegrityRunning(p.ID) {
			continue
		}

		lastAudit := s.effectiveLastIntegrityAudit(p)
		if !lastAudit.IsZero() && now.Sub(lastAudit) < interval {
			continue
		}

		if busyFn != nil && busyFn(p.ID) {
			if s.Logger != nil {
				s.Logger.Info(fmt.Sprintf("[%s] Skipping scheduled integrity audit: sync or overlapping transfer active", p.ID))
			}
			continue
		}

		candidates = append(candidates, dueIntegrityCandidate{
			profile:   p,
			lastAudit: lastAudit,
		})
	}

	if len(candidates) == 0 {
		return ""
	}

	// Pick the most overdue profile first (zero time / never-run comes first, then oldest, then ID).
	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].lastAudit.Equal(candidates[j].lastAudit) {
			return candidates[i].lastAudit.Before(candidates[j].lastAudit)
		}
		return candidates[i].profile.ID < candidates[j].profile.ID
	})

	// Cap scheduled integrity dispatches to at most 1 profile per tick.
	target := candidates[0].profile
	s.mu.Lock()
	if s.schedLastAttempt == nil {
		s.schedLastAttempt = make(map[string]time.Time)
	}
	s.schedLastAttempt[target.ID] = now
	s.mu.Unlock()

	_, err := s.StartIntegrityCheck(ctx, models.IntegrityCheckRequest{
		ProfileID: target.ID,
		Download:  false,
		OneWay:    false,
	}, "SCHEDULER")
	if err != nil {
		if s.Logger != nil {
			s.Logger.Warn(fmt.Sprintf("[%s] Failed to start scheduled integrity audit: %v", target.ID, err))
		}
		return ""
	}
	return target.ID
}

func (s *IntegrityService) isIntegrityRunning(profileID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res, ok := s.results[profileID]
	return ok && res != nil && res.Status == "running"
}

func (s *IntegrityService) effectiveLastIntegrityAudit(p *profiles.Profile) time.Time {
	var last time.Time
	if p.State.LastIntegrityAudit != nil && !p.State.LastIntegrityAudit.IsZero() {
		last = p.State.LastIntegrityAudit.UTC()
	}
	s.mu.RLock()
	if t, ok := s.schedLastAttempt[p.ID]; ok && t.After(last) {
		last = t.UTC()
	}
	s.mu.RUnlock()
	return last
}

func (s *IntegrityService) recordLastIntegrityAudit(profileID string, completedAt time.Time) {
	completedAt = completedAt.UTC()
	s.mu.Lock()
	if s.schedLastAttempt == nil {
		s.schedLastAttempt = make(map[string]time.Time)
	}
	s.schedLastAttempt[profileID] = completedAt
	s.mu.Unlock()

	if s.Profiles == nil {
		return
	}
	p, err := s.Profiles.Get(profileID)
	if err != nil || p == nil {
		return
	}
	state := p.State
	ts := completedAt
	state.LastIntegrityAudit = &ts
	if err := s.Profiles.UpdateState(profileID, state); err != nil && s.Logger != nil {
		s.Logger.Warn(fmt.Sprintf("[%s] Failed to persist last_integrity_audit state: %v", profileID, err))
	}
}

func (s *IntegrityService) resolveNotifier() *notifier.Dispatcher {
	s.mu.RLock()
	injected := s.notifier
	cfg := s.Config
	s.mu.RUnlock()

	if injected != nil {
		return injected
	}
	if cfg == nil {
		return nil
	}
	d := notifier.NewDispatcher(
		cfg.NotificationAppName,
		cfg.WebhookURL,
		cfg.WebhookTimeoutSec,
		cfg.Features["smart_notifications"],
		cfg.ErrorNotificationRepeatHours,
		"",
	)
	d.SetWebhookConfig(notifier.WebhookConfig{
		Mode:          cfg.WebhookMode,
		URL:           cfg.WebhookURL,
		TimeoutSec:    cfg.WebhookTimeoutSec,
		AppriseURLs:   cfg.WebhookURLs,
		AppriseTag:    cfg.WebhookTag,
		AppriseFormat: cfg.WebhookFormat,
		Headers:       cfg.WebhookHeaders,
		Template:      cfg.WebhookTemplate,
	})
	d.EnabledWebhookAlerts = cfg.Features["webhook_alerts"]
	return d
}

func (s *IntegrityService) notifyIntegrityAlert(
	profileID string,
	jobID int,
	checks, differences, errCount, missingOnSrc, missingOnDst int,
	jobErr string,
) {
	profName := profileID
	if s.Profiles != nil {
		if p, err := s.Profiles.Get(profileID); err == nil && p != nil {
			if p.NotificationPref == profiles.NotifyDisabled {
				return
			}
			if p.Name != "" {
				profName = p.Name
			}
		}
	}

	disp := s.resolveNotifier()
	if disp == nil || !disp.HasWebhook() {
		return
	}

	eventName := "integrity_drift_detected"
	severity := "warning"
	title := fmt.Sprintf("Integrity Drift Detected - %s", profName)
	msg := fmt.Sprintf(
		"Integrity check #%d found %d difference(s), %d error(s) across %d check(s) (src missing: %d, dst missing: %d).",
		jobID, differences, errCount, checks, missingOnSrc, missingOnDst,
	)
	if jobErr != "" || (differences == 0 && errCount > 0) {
		eventName = "integrity_check_failed"
		severity = "failure"
		title = fmt.Sprintf("Integrity Check Failed - %s", profName)
		if jobErr != "" {
			msg = fmt.Sprintf("Integrity check #%d failed: %s", jobID, jobErr)
		}
	}

	evt := notifier.WebhookEvent{
		Event:       eventName,
		Severity:    severity,
		Title:       title,
		Message:     msg,
		ProfileID:   profileID,
		ProfileName: profName,
		RunID:       fmt.Sprintf("integrity-%d", jobID),
		Stats:       fmt.Sprintf("checks=%d diffs=%d errors=%d", checks, differences, errCount),
	}

	loggerRef := s.Logger
	go func() {
		if err := disp.SendWebhookEvent(context.Background(), evt); err != nil && loggerRef != nil {
			loggerRef.Warn(fmt.Sprintf("[%s] %v", profileID, err))
		}
	}()
}
