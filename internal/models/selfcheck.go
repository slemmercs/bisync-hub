package models

// SelfCheckStatus classifies the outcome of an individual doctor self-check.
type SelfCheckStatus string

const (
	SelfCheckStatusPass SelfCheckStatus = "PASS"
	SelfCheckStatusWarn SelfCheckStatus = "WARN"
	SelfCheckStatusFail SelfCheckStatus = "FAIL"
)

// SelfCheckItem represents a single read-only diagnostic check result.
type SelfCheckItem struct {
	ID       string          `json:"id"`
	Category string          `json:"category"` // "rclone", "remotes", "canary", "database", "storage", "daemon", "docker"
	Name     string          `json:"name"`
	Status   SelfCheckStatus `json:"status"`
	Message  string          `json:"message"`
	Detail   string          `json:"detail,omitempty"`
	Hint     string          `json:"hint,omitempty"`
}

// SelfCheckSummary aggregates check counts across status levels.
type SelfCheckSummary struct {
	Pass  int `json:"pass"`
	Warn  int `json:"warn"`
	Fail  int `json:"fail"`
	Total int `json:"total"`
}

// SelfCheckSystemInfo captures non-secret host and container runtime metadata.
type SelfCheckSystemInfo struct {
	Version     string `json:"version"`
	GoVersion   string `json:"go_version"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	IsContainer bool   `json:"is_container"`
	IsHeadless  bool   `json:"is_headless"`
	EUID        int    `json:"euid"`
	PUID        string `json:"puid,omitempty"`
	PGID        string `json:"pgid,omitempty"`
	Offline     bool   `json:"offline"`
}

// SelfCheckReport is the structured output of `bisync-hub selfcheck` and `GET /api/selfcheck`.
type SelfCheckReport struct {
	Status     SelfCheckStatus     `json:"status"`
	Summary    SelfCheckSummary    `json:"summary"`
	Checks     []SelfCheckItem     `json:"checks"`
	SystemInfo SelfCheckSystemInfo `json:"system_info"`
	Timestamp  string              `json:"timestamp"`
}
