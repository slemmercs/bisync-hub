package profiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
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

func TestStore_CloneRollbackAndConcurrentDestinationCollision(t *testing.T) {
	tmp := t.TempDir()
	store, err := NewStore(filepath.Join(tmp, "profiles.json"), filepath.Join(tmp, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(store, nil, nil)
	ctx := context.Background()

	// Concurrent create for same one_way_copy destination must allow exactly one.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, id := range []string{"race_a", "race_b"} {
		wg.Add(1)
		go func(profID string) {
			defer wg.Done()
			errs <- store.Create(&Profile{
				ID:         profID,
				Name:       profID,
				Remote:     "b2",
				RemotePath: "photos",
				LocalPath:  filepath.Join(tmp, profID),
				EngineMode: EngineModeOneWayCopy,
				Enabled:    true,
			}, "race create")
		}(id)
	}
	wg.Wait()
	close(errs)
	var okCount, collCount int
	for err := range errs {
		if err == nil {
			okCount++
		} else if errors.Is(err, ErrDestinationCollision) {
			collCount++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount != 1 || collCount != 1 {
		t.Fatalf("expected 1 success and 1 collision, got ok=%d collision=%d", okCount, collCount)
	}

	winnerID := "race_a"
	if _, err := store.Get("race_a"); err != nil {
		winnerID = "race_b"
	}

	// Clone must reject collision with source's active one_way_copy destination.
	if _, err := svc.Clone(ctx, winnerID, "race_clone", "Clone"); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision on Clone, got %v", err)
	}

	// Move winner to a different destination, create another copy on "photos", then rollback must fail.
	moved, err := store.Get(winnerID)
	if err != nil {
		t.Fatal(err)
	}
	moved.RemotePath = "archive"
	if err := store.Update(moved, "move target"); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(&Profile{
		ID:         "blocker",
		Name:       "Blocker",
		Remote:     "b2",
		RemotePath: "photos",
		LocalPath:  filepath.Join(tmp, "blocker"),
		EngineMode: EngineModeOneWayCopy,
		Enabled:    true,
	}, "create blocker"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rollback(winnerID, 1); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision on Rollback, got %v", err)
	}
}

func TestNormalizeDestinationKey_NonExistentLeafUnderSymlink(t *testing.T) {
	tmp := t.TempDir()
	realDir := filepath.Join(tmp, "real-mnt", "backup")
	if err := os.MkdirAll(realDir, 0750); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(tmp, "symlink-mnt")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	realTarget := &Profile{
		ID:         "p_real",
		Name:       "Real Archive",
		Remote:     "local",
		RemotePath: filepath.Join(realDir, "2027-archive"),
		EngineMode: EngineModeOneWayCopy,
	}
	symlinkTarget := &Profile{
		ID:         "p_symlink",
		Name:       "Symlink Archive",
		Remote:     "local",
		RemotePath: filepath.Join(linkDir, "2027-archive"),
		EngineMode: EngineModeOneWayCopy,
	}

	if realKey, symKey := NormalizeDestinationKey(realTarget), NormalizeDestinationKey(symlinkTarget); realKey != symKey {
		t.Fatalf("expected identical canonical keys for non-existent leaf under symlink, got real=%q symlink=%q", realKey, symKey)
	}
	if err := CheckDestinationCollision(symlinkTarget, []*Profile{realTarget}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision for non-existent leaf under symlink, got %v", err)
	}
}
