package profiles

import "strings"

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
