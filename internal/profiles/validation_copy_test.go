package profiles

import (
	"errors"
	"testing"
)

func TestCheckDestinationCollision(t *testing.T) {
	existing := []*Profile{
		{
			ID:         "p_bisync",
			Name:       "Bisync Photos",
			Remote:     "gdrive",
			RemotePath: "Photos/",
			EngineMode: EngineModeBisync,
		},
		{
			ID:         "p_archived",
			Name:       "Archived Copy",
			Remote:     "b2",
			RemotePath: "archive",
			EngineMode: EngineModeOneWayCopy,
			Archived:   true,
		},
	}

	// one_way_copy targeting same normalized destination as active bisync MUST collide.
	cand := &Profile{
		ID:         "p_copy",
		Name:       "Copy Photos",
		Remote:     "gdrive:",
		RemotePath: "/Photos",
		EngineMode: EngineModeOneWayCopy,
	}
	if err := CheckDestinationCollision(cand, existing); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision, got %v", err)
	}

	// Updating same profile ID must NOT collide with itself.
	self := *existing[0]
	self.EngineMode = EngineModeOneWayCopy
	if err := CheckDestinationCollision(&self, existing); err != nil {
		t.Fatalf("expected no self-collision, got %v", err)
	}

	// Archived profile must NOT block new one_way_copy target.
	reused := &Profile{
		ID:         "p_new",
		Name:       "New Copy",
		Remote:     "b2",
		RemotePath: "archive",
		EngineMode: EngineModeOneWayCopy,
	}
	if err := CheckDestinationCollision(reused, existing); err != nil {
		t.Fatalf("expected archived profile not to collide, got %v", err)
	}

	// Two bisync profiles are unaffected by Phase 1 copy collision guard.
	bisyncDup := &Profile{
		ID:         "p_bisync2",
		Name:       "Bisync 2",
		Remote:     "gdrive",
		RemotePath: "Photos",
		EngineMode: EngineModeBisync,
	}
	if err := CheckDestinationCollision(bisyncDup, existing); err != nil {
		t.Fatalf("expected bisync-to-bisync not to trigger copy guard, got %v", err)
	}
}
