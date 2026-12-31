package profiles

import (
	"context"
	"time"
)

func (s *Scheduler) runJob(item *QueueItem) {
	defer s.wg.Done()
	if item.cancel != nil {
		defer item.cancel()
	}

	jobCtx := item.ctx
	if jobCtx == nil {
		jobCtx = context.Background()
	}

	err := s.executeJob(jobCtx, item)

	s.mu.Lock()
	delete(s.activeJobs, item.ProfileID)
	if w, ok := s.workers[item.ProfileID]; ok {
		w.isSyncing.Store(false)
	}
	s.signalDispatcherLocked()
	s.mu.Unlock()

	if item.ErrCh != nil {
		item.ErrCh <- err
	}
}

func (s *Scheduler) executeJob(ctx context.Context, item *QueueItem) error {
	prof, err := s.store.Get(item.ProfileID)
	if err != nil || !prof.Enabled || prof.Archived {
		return ErrProfileNotActive
	}

	_ = s.store.UpdateStateFunc(item.ProfileID, func(cur *OperationalState) {
		cur.Status = StatusRunning
	})
	s.emitStateChange(item.ProfileID, string(StatusRunning))

	var releasePathLock func()
	if s.pathLocks != nil && prof.LocalPath != "" {
		rel, lockErr := s.pathLocks.Acquire(ctx, prof.LocalPath)
		if lockErr != nil {
			now := time.Now().UTC()
			var nextStatus ProfileStatus
			_ = s.store.UpdateStateFunc(item.ProfileID, func(cur *OperationalState) {
				cur.ConsecutiveFailures++
				cur.LastError = lockErr.Error()
				cur.LastSync = &now
				if prof.Safety.FailureThreshold > 0 && cur.ConsecutiveFailures >= prof.Safety.FailureThreshold {
					cur.Status = StatusPaused
				} else {
					cur.Status = StatusSyncFailed
				}
				nextStatus = cur.Status
			})
			s.emitStateChange(item.ProfileID, string(nextStatus))
			return lockErr
		}
		releasePathLock = rel
		defer releasePathLock()
	}

	startTime := time.Now().UTC()
	var execErr error
	if s.executor != nil {
		execErr = s.executor(ctx, prof, item.Opts)
	}
	duration := time.Since(startTime).Seconds()
	now := time.Now().UTC()

	// Re-fetch profile to avoid using stale schedule or safety threshold settings
	if freshProf, getErr := s.store.Get(item.ProfileID); getErr == nil && freshProf != nil {
		prof = freshProf
	}

	interval := ParseSchedule(prof.Schedule)
	var nextStatus ProfileStatus
	_ = s.store.UpdateStateFunc(item.ProfileID, func(cur *OperationalState) {
		cur.LastSync = &now
		cur.LastDurationSec = duration
		if interval > 0 {
			next := now.Add(interval)
			cur.NextSync = &next
		}
		if execErr != nil {
			cur.ConsecutiveFailures++
			cur.LastError = execErr.Error()
			if prof.Safety.FailureThreshold > 0 && cur.ConsecutiveFailures >= prof.Safety.FailureThreshold {
				cur.Status = StatusPaused
			} else {
				cur.Status = StatusSyncFailed
			}
		} else {
			cur.ConsecutiveFailures = 0
			cur.LastError = ""
			cur.Status = StatusHealthy
		}
		nextStatus = cur.Status
	})
	s.emitStateChange(item.ProfileID, string(nextStatus))
	return execErr
}

func (s *Scheduler) emitStateChange(profileID, status string) {
	s.mu.RLock()
	fn := s.onStateChange
	s.mu.RUnlock()
	if fn != nil {
		fn(profileID, status)
	}
}
