package profiles

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/slemmercs/bisync-hub/internal/remoteauth"
)

var (
	ErrProfileNotFound          = errors.New("profile not found")
	ErrProfileAlreadyExists     = errors.New("profile already exists")
	ErrInvalidProfileID         = errors.New("invalid profile id: must contain only alphanumeric characters, underscores, and hyphens")
	ErrInvalidLocalPath         = errors.New("invalid local path: path cannot be empty")
	ErrInvalidRemote            = errors.New("invalid remote: remote cannot be empty")
	ErrInvalidName              = errors.New("invalid name: profile name cannot be empty")
	ErrVersionNotFound          = errors.New("profile version not found")
	ErrInvalidSchedule          = errors.New("invalid schedule: must be one of 'manual', '15m', '30m', '1h', '4h', 'daily'")
	ErrInvalidReviewMode        = errors.New("invalid review mode: must be one of 'disabled', 'deletions', 'conflicts', 'all'")
	ErrInvalidConflictMode      = errors.New("invalid conflict mode: must be one of 'path1', 'path2', 'newer', 'older', 'larger', 'smaller'")
	ErrInvalidCompareMode       = errors.New("invalid compare mode: must be one of 'size,modtime', 'size,modtime,checksum', 'checksum', 'modtime'")
	ErrInvalidNotificationPref  = errors.New("invalid notification preference: must be one of 'all', 'failures-only', 'review-required', 'disabled'")
	ErrInvalidIntegritySchedule = errors.New("invalid integrity audit schedule: must be one of 'disabled', 'daily', 'weekly', 'monthly'")
	ErrInvalidEngineMode        = errors.New("invalid engine_mode: must be one of 'bisync', 'one_way_copy'")
	ErrUnsupportedEngineMode    = errors.New("engine_mode 'one_way_sync' is not yet enabled (deferred to Phase 2 with mandatory deletion guards)")
	ErrInvalidMaxDelete         = errors.New("invalid max_delete: must be a non-negative integer or percentage between 0% and 100%")
	validIDRegex                = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

// EngineMode defines the rclone synchronization engine used by a profile.
type EngineMode string

const (
	EngineModeBisync     EngineMode = "bisync"
	EngineModeOneWayCopy EngineMode = "one_way_copy"
	// EngineModeOneWaySync is reserved for Phase 2 (Issue #135) with mandatory deletion guards.
	EngineModeOneWaySync EngineMode = "one_way_sync"
)

// ValidEngineModes enumerates engine modes currently enabled for profile persistence and execution.
var ValidEngineModes = []EngineMode{EngineModeBisync, EngineModeOneWayCopy}

// IsValidEngineMode reports whether m is an enabled engine mode.
func IsValidEngineMode(m EngineMode) bool {
	for _, v := range ValidEngineModes {
		if m == v {
			return true
		}
	}
	return false
}

// EffectiveEngineMode returns the profile's normalized engine mode, defaulting empty to bisync.
func (p *Profile) EffectiveEngineMode() EngineMode {
	if p == nil {
		return EngineModeBisync
	}
	m := EngineMode(strings.ToLower(strings.TrimSpace(string(p.EngineMode))))
	if m == "" {
		return EngineModeBisync
	}
	return m
}

// ValidSchedules enumerates all valid synchronization schedule intervals supported by Bisync Hub UI and Scheduler.
var ValidSchedules = []string{"manual", "15m", "30m", "1h", "4h", "daily"}

// ValidIntegritySchedules enumerates all valid periodic integrity audit cadences.
var ValidIntegritySchedules = []string{"disabled", "daily", "weekly", "monthly"}

// ValidConflictModes enumerates all valid conflict resolution strategies.
var ValidConflictModes = []string{"path1", "path2", "newer", "older", "larger", "smaller"}

// ValidCompareModes enumerates all valid comparison detection strategies.
var ValidCompareModes = []string{"size,modtime", "size,modtime,checksum", "checksum", "modtime"}

// ValidReviewModes enumerates all valid review mode strategies.
var ValidReviewModes = []ReviewMode{ReviewDisabled, ReviewDeletions, ReviewConflicts, ReviewAll}

// ValidNotificationPrefs enumerates all valid notification preferences.
var ValidNotificationPrefs = []NotificationPreference{NotifyAll, NotifyFailuresOnly, NotifyReviewRequired, NotifyDisabled}

// IsValidSchedule checks if the schedule is in the supported set.
func IsValidSchedule(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, v := range ValidSchedules {
		if s == v {
			return true
		}
	}
	return false
}

// IsValidReviewMode checks if the review mode is supported.
func IsValidReviewMode(m ReviewMode) bool {
	for _, v := range ValidReviewModes {
		if m == v {
			return true
		}
	}
	return false
}

// IsValidConflictMode checks if the conflict resolution mode is supported.
func IsValidConflictMode(c string) bool {
	c = strings.ToLower(strings.TrimSpace(c))
	for _, v := range ValidConflictModes {
		if c == v {
			return true
		}
	}
	return false
}

// IsValidCompareMode checks if the comparison mode is supported.
func IsValidCompareMode(m string) bool {
	m = strings.ToLower(strings.TrimSpace(m))
	for _, v := range ValidCompareModes {
		if m == v {
			return true
		}
	}
	return false
}

// IsValidNotificationPref checks if the notification preference is supported.
func IsValidNotificationPref(n NotificationPreference) bool {
	for _, v := range ValidNotificationPrefs {
		if n == v {
			return true
		}
	}
	return false
}

// IsValidIntegritySchedule checks if the integrity audit cadence is supported.
func IsValidIntegritySchedule(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, v := range ValidIntegritySchedules {
		if s == v {
			return true
		}
	}
	return false
}

// ParseIntegritySchedule converts an integrity audit cadence preset into a time.Duration.
// Returns 0 for "disabled" or empty values.
func ParseIntegritySchedule(s string) time.Duration {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "daily":
		return 24 * time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	case "monthly":
		return 30 * 24 * time.Hour
	default:
		return 0
	}
}

// ProfileStatus represents operational status of a profile.
type ProfileStatus string

const (
	StatusHealthy                ProfileStatus = "healthy"
	StatusWarning                ProfileStatus = "warning"
	StatusAuthenticationRequired ProfileStatus = "authentication_required"
	StatusSyncFailed             ProfileStatus = "sync_failed"
	StatusPaused                 ProfileStatus = "paused"
	StatusError                  ProfileStatus = "error"
	StatusRunning                ProfileStatus = "running"
)

// ReviewMode defines when sync operations require human review.
type ReviewMode string

const (
	ReviewDisabled  ReviewMode = "disabled"
	ReviewDeletions ReviewMode = "deletions"
	ReviewConflicts ReviewMode = "conflicts"
	ReviewAll       ReviewMode = "all"
)

// NotificationPreference specifies notification filtering rules.
type NotificationPreference string

const (
	NotifyAll            NotificationPreference = "all"
	NotifyFailuresOnly   NotificationPreference = "failures-only"
	NotifyReviewRequired NotificationPreference = "review-required"
	NotifyDisabled       NotificationPreference = "disabled"
)

// SafetySettings defines thresholds that trigger safeguards.
type SafetySettings struct {
	DeleteThresholdPct     float64 `json:"delete_threshold_pct"`               // Deletion percentage limit (e.g. 10.0 = 10%) that triggers review or abort.
	FailureThreshold       int     `json:"failure_threshold"`                  // Consecutive failures (e.g. 3) before alerting or pausing scheduled runs.
	CanaryValidation       bool    `json:"canary_validation"`                  // Require RCLONE_TEST canary files on both sides before mutating data.
	DeepVerifyAfterSync    bool    `json:"deep_verify_after_sync,omitempty"`   // Run parity / cryptcheck verification after each successful sync.
	IntegrityAuditSchedule string  `json:"integrity_audit_schedule,omitempty"` // Optional periodic integrity audit cadence: disabled, daily, weekly, monthly.
}

// ProfileFlags defines profile-level operational flag overrides.
// Pointer fields represent explicit overrides; nil indicates inheritance from GlobalDefaults.
type ProfileFlags struct {
	ConflictResolve  *string            `json:"conflict_resolve,omitempty"`  // Override conflict resolution: path1, path2, newer, older, larger, smaller.
	MaxDelete        *MaxDeleteValue    `json:"max_delete,omitempty"`        // Override global max deletion percentage (0–100%).
	CanaryValidation *bool              `json:"canary_validation,omitempty"` // Override global RCLONE_TEST canary check setting.
	CompareMode      *string            `json:"compare_mode,omitempty"`      // Override comparison mode: size,modtime, checksum, modtime, or combined.
	RemoveEmptyDirs  *bool              `json:"remove_empty_dirs,omitempty"` // Override whether empty directories are pruned after deletions.
	CreateEmptyDirs  *bool              `json:"create_empty_dirs,omitempty"` // Override whether empty directory trees are replicated.
	FiltersFilePath  string             `json:"filters_file_path,omitempty"` // Path to an rclone --filters-file applied to this profile.
	CustomFlags      string             `json:"custom_flags,omitempty"`      // Extra validated rclone bisync flags appended for this profile.
	ProviderOptions  ProviderOptionsMap `json:"provider_options,omitempty"`  // Backend-specific rclone flags scoped to this profile.
}

// ResolvedFlags represents effective execution settings after evaluating overrides and globals.
type ResolvedFlags struct {
	DryRun           bool              `json:"dry_run"`                     // Effective dry-run state (no mutations when true).
	Resync           bool              `json:"resync"`                      // Effective --resync flag for baseline rebuilds.
	Force            bool              `json:"force"`                       // Effective --force flag (bypasses safety stops for one run).
	ConflictResolve  string            `json:"conflict_resolve"`            // Effective conflict resolution strategy.
	MaxDelete        MaxDeleteValue    `json:"max_delete"`                  // Effective deletion percentage cap.
	CanaryValidation bool              `json:"canary_validation"`           // Effective canary validation requirement.
	CompareMode      string            `json:"compare_mode"`                // Effective divergence comparison mode.
	RemoveEmptyDirs  bool              `json:"remove_empty_dirs"`           // Effective empty directory pruning flag.
	CreateEmptyDirs  bool              `json:"create_empty_dirs"`           // Effective empty directory creation flag.
	ExcludePatterns  []string          `json:"exclude_patterns,omitempty"`  // Combined exclude glob patterns passed to rclone.
	FiltersFilePath  string            `json:"filters_file_path,omitempty"` // Active rclone filters file path, if configured.
	CustomFlags      string            `json:"custom_flags,omitempty"`      // Effective extra CLI flags appended to bisync.
	ProviderOptions  map[string]string `json:"provider_options,omitempty"`  // Effective backend-specific rclone options.
}

// ExecutionOverrides captures single-run execution toggles triggered via CLI or dashboard UI.
type ExecutionOverrides struct {
	DryRun *bool `json:"dry_run,omitempty"`
	Resync *bool `json:"resync,omitempty"`
	Force  *bool `json:"force,omitempty"`
}

// OperationalState captures dynamic runtime metrics and status.
type OperationalState struct {
	Status              ProfileStatus `json:"status"`
	LastSync            *time.Time    `json:"last_sync,omitempty"`
	NextSync            *time.Time    `json:"next_sync,omitempty"`
	LastIntegrityAudit  *time.Time    `json:"last_integrity_audit,omitempty"`
	ConsecutiveFailures int           `json:"consecutive_failures"`
	LastError           string        `json:"last_error,omitempty"`
	LastDurationSec     float64       `json:"last_duration_sec,omitempty"`
}

// Profile represents a managed synchronization workload.
type Profile struct {
	ID               string                 `json:"id"`                         // Stable unique profile identifier.
	Name             string                 `json:"name"`                       // Human-readable display name shown in the dashboard.
	Description      string                 `json:"description,omitempty"`      // Optional operator notes describing this sync pair.
	Enabled          bool                   `json:"enabled"`                    // Whether scheduled execution is active for this profile.
	Archived         bool                   `json:"archived"`                   // Soft-archived profiles are hidden from active fleet views.
	Remote           string                 `json:"remote"`                     // Configured rclone remote name (e.g. gdrive) or local.
	RemotePath       string                 `json:"remote_path,omitempty"`      // Optional subdirectory or bucket path inside the remote.
	LocalPath        string                 `json:"local_path"`                 // Local filesystem root directory for this replica.
	EngineMode       EngineMode             `json:"engine_mode,omitempty"`      // Sync engine mode: bisync (default) or one_way_copy.
	Schedule         string                 `json:"schedule"`                   // Sync interval preset (e.g. 15m, 1h, daily, manual).
	ReviewMode       ReviewMode             `json:"review_mode"`                // Interactive review gate: disabled, deletions, conflicts, or all.
	NotificationPref NotificationPreference `json:"notification_pref"`          // Alert preference: all, failures-only, review-required, disabled.
	Safety           SafetySettings         `json:"safety"`                     // Per-profile canary, deletion, and failure thresholds.
	Flags            ProfileFlags           `json:"flags"`                      // Optional overrides inheriting from GlobalDefaults when nil.
	ExcludePatterns  []string               `json:"exclude_patterns,omitempty"` // Glob patterns excluded from synchronization.
	Tags             []string               `json:"tags,omitempty"`             // Optional labels for filtering and grouping profiles.
	Version          int                    `json:"version"`                    // Monotonic version counter incremented on each save for rollback.
	CreatedAt        time.Time              `json:"created_at"`                 // Timestamp when the profile was first created.
	UpdatedAt        time.Time              `json:"updated_at"`                 // Timestamp of the most recent configuration update.
	State            OperationalState       `json:"state"`                      // Read-only runtime status, next sync time, and failure count.
}

// ProfileVersion stores an immutable snapshot of a profile's configuration for rollback.
type ProfileVersion struct {
	Version   int       `json:"version"`
	ProfileID string    `json:"profile_id"`
	Action    string    `json:"action,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Reason    string    `json:"reason"`
	Snapshot  Profile   `json:"snapshot"`
}

// FullRemoteTarget returns the composite remote string (e.g. "gdrive:subfolder", "/var/backup", or "gdrive:").
// When remote is "local" or empty, it returns the raw filesystem path in RemotePath.
func (p *Profile) FullRemoteTarget() string {
	r := strings.TrimSuffix(strings.TrimSpace(p.Remote), ":")
	if r == "" || strings.EqualFold(r, "local") {
		return p.RemotePath
	}
	sub := strings.TrimPrefix(p.RemotePath, "/")
	if sub == "" {
		return r + ":"
	}
	return fmt.Sprintf("%s:%s", r, sub)
}

// GenerateProfileID creates a collision-resistant unique profile identifier prefixed with "prof_".
func GenerateProfileID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("prof_%x", time.Now().UnixNano())
	}
	return fmt.Sprintf("prof_%x", b)
}

// LockFilePath returns the dedicated lock file path for this profile.
func (p *Profile) LockFilePath() string {
	return fmt.Sprintf("/tmp/rclone-bisync-%s.lock", p.ID)
}

// Validate checks essential profile invariants.
func (p *Profile) Validate() error {
	p.ID = strings.TrimSpace(p.ID)
	if p.ID == "" || !validIDRegex.MatchString(p.ID) {
		return ErrInvalidProfileID
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return ErrInvalidName
	}
	p.Remote = strings.TrimSpace(p.Remote)
	p.Remote = strings.TrimRight(p.Remote, ":")
	if p.Remote == "" {
		return ErrInvalidRemote
	}
	if !strings.EqualFold(p.Remote, "local") {
		if err := remoteauth.ValidateRemoteName(p.Remote); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRemote, err)
		}
	}
	p.LocalPath = strings.TrimSpace(p.LocalPath)
	if p.LocalPath == "" {
		return ErrInvalidLocalPath
	}
	p.EngineMode = EngineMode(strings.ToLower(strings.TrimSpace(string(p.EngineMode))))
	if p.EngineMode == "" {
		p.EngineMode = EngineModeBisync
	}
	if p.EngineMode == EngineModeOneWaySync {
		return ErrUnsupportedEngineMode
	}
	if !IsValidEngineMode(p.EngineMode) {
		return fmt.Errorf("%w: %q", ErrInvalidEngineMode, p.EngineMode)
	}
	p.Schedule = strings.ToLower(strings.TrimSpace(p.Schedule))
	if p.Schedule == "" {
		p.Schedule = "manual"
	}
	if !IsValidSchedule(p.Schedule) {
		return fmt.Errorf("%w: %q", ErrInvalidSchedule, p.Schedule)
	}
	if p.ReviewMode == "" {
		p.ReviewMode = ReviewDisabled
	}
	if !IsValidReviewMode(p.ReviewMode) {
		return fmt.Errorf("%w: %q", ErrInvalidReviewMode, p.ReviewMode)
	}
	if p.NotificationPref == "" {
		p.NotificationPref = NotifyFailuresOnly
	}
	if !IsValidNotificationPref(p.NotificationPref) {
		return fmt.Errorf("%w: %q", ErrInvalidNotificationPref, p.NotificationPref)
	}

	if p.Flags.ConflictResolve != nil {
		cr := strings.ToLower(strings.TrimSpace(*p.Flags.ConflictResolve))
		if cr != "" {
			if !IsValidConflictMode(cr) {
				return fmt.Errorf("%w: %q", ErrInvalidConflictMode, *p.Flags.ConflictResolve)
			}
			p.Flags.ConflictResolve = &cr
		} else {
			p.Flags.ConflictResolve = nil
		}
	}

	if p.Flags.CompareMode != nil {
		cm := strings.ToLower(strings.TrimSpace(*p.Flags.CompareMode))
		if cm != "" {
			if !IsValidCompareMode(cm) {
				return fmt.Errorf("%w: %q", ErrInvalidCompareMode, *p.Flags.CompareMode)
			}
			p.Flags.CompareMode = &cm
		} else {
			p.Flags.CompareMode = nil
		}
	}

	if p.Flags.MaxDelete != nil {
		if strings.TrimSpace(string(*p.Flags.MaxDelete)) == "" {
			p.Flags.MaxDelete = nil
		} else if err := p.Flags.MaxDelete.Validate(); err != nil {
			return err
		}
	}

	if strings.TrimSpace(p.Flags.CustomFlags) != "" {
		if _, err := ValidateCustomFlags(p.Flags.CustomFlags); err != nil {
			return err
		}
		if _, err := ParseProcessGlobalFlags(p.Flags.CustomFlags); err != nil {
			return err
		}
	}

	if p.Safety.FailureThreshold <= 0 {
		p.Safety.FailureThreshold = 3
	}
	if p.Safety.DeleteThresholdPct <= 0 {
		p.Safety.DeleteThresholdPct = 10.0
	}
	p.Safety.IntegrityAuditSchedule = strings.ToLower(strings.TrimSpace(p.Safety.IntegrityAuditSchedule))
	if p.Safety.IntegrityAuditSchedule == "" {
		p.Safety.IntegrityAuditSchedule = "disabled"
	}
	if !IsValidIntegritySchedule(p.Safety.IntegrityAuditSchedule) {
		return fmt.Errorf("%w: %q", ErrInvalidIntegritySchedule, p.Safety.IntegrityAuditSchedule)
	}
	return nil
}
