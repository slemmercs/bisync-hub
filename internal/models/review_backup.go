package models

import "time"

// ReviewBackupItem represents a single backed-up file stored in local or remote .review_backups.
type ReviewBackupItem struct {
	SessionID string    `json:"session_id"`
	Side      string    `json:"side"` // "local" or "remote"
	RelPath   string    `json:"rel_path"`
	Size      int64     `json:"size"`
	ModTime   time.Time `json:"mod_time"`
}

// ReviewBackupListResponse is the response envelope for GET /api/review/backups.
type ReviewBackupListResponse struct {
	Items              []ReviewBackupItem `json:"items"`
	LocalTotalBytes    int64              `json:"local_total_bytes"`
	RemoteTotalBytes   int64              `json:"remote_total_bytes"`
	RetentionTTLHours  float64            `json:"retention_ttl_hours"`
	RetentionMaxSizeMB float64            `json:"retention_max_size_mb"`
	ConflictResolve    string             `json:"conflict_resolve"`
}

// RestoreBackupRequest specifies a backup entry to restore and how to place it.
type RestoreBackupRequest struct {
	SessionID         string `json:"session_id"`
	Side              string `json:"side"` // "local" or "remote"
	RelPath           string `json:"rel_path"`
	TargetPath        string `json:"target_path,omitempty"`
	MirrorToBothSides bool   `json:"mirror_to_both_sides,omitempty"`
	TouchModTime      bool   `json:"touch_mod_time,omitempty"`
	ConfirmationToken string `json:"confirmation_token,omitempty"`
}

// RestoreBackupResponse summarizes a completed backup restore operation or a confirmation challenge.
type RestoreBackupResponse struct {
	Status          string `json:"status,omitempty"`
	Message         string `json:"message,omitempty"`
	TicketID        string `json:"ticket_id,omitempty"`
	Token           string `json:"token,omitempty"`
	ExpiresAt       string `json:"expires_at,omitempty"`
	TTLSeconds      int    `json:"ttl_seconds,omitempty"`
	RestoredPath    string `json:"restored_path,omitempty"`
	Mirrored        bool   `json:"mirrored,omitempty"`
	Side            string `json:"side,omitempty"`
	SessionID       string `json:"session_id,omitempty"`
	ConflictResolve string `json:"conflict_resolve,omitempty"`
	TouchModTime    bool   `json:"touch_mod_time,omitempty"`
}
