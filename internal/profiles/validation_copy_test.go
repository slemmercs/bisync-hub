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

func TestCheckDestinationCollision_SubpathContainmentAndExcludes(t *testing.T) {
	rootProfile := &Profile{
		ID:         "p_root",
		Name:       "GDrive Root",
		Remote:     "gdrive",
		RemotePath: "",
		EngineMode: EngineModeBisync,
	}
	nested := &Profile{
		ID:         "p_photos",
		Name:       "GDrive Photos",
		Remote:     "gdrive",
		RemotePath: "Photos",
		EngineMode: EngineModeOneWayCopy,
	}

	// Nested subpath without parent exclude MUST fail.
	if err := CheckDestinationCollision(nested, []*Profile{rootProfile}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision for nested subpath without exclude, got %v", err)
	}

	// Adding Photos/** to parent profile excludes allows the nested profile.
	rootExcluded := *rootProfile
	rootExcluded.ExcludePatterns = []string{"Photos/**"}
	if err := CheckDestinationCollision(nested, []*Profile{&rootExcluded}); err != nil {
		t.Fatalf("expected nested subpath to be allowed when excluded in parent, got %v", err)
	}

	// Sibling prefix (Photos vs Photos2) must NOT falsely collide.
	photos2 := &Profile{
		ID:         "p_photos2",
		Name:       "GDrive Photos2",
		Remote:     "gdrive",
		RemotePath: "Photos2",
		EngineMode: EngineModeOneWayCopy,
	}
	if err := CheckDestinationCollision(photos2, []*Profile{nested}); err != nil {
		t.Fatalf("expected sibling prefix Photos2 not to collide with Photos, got %v", err)
	}

	// Adding root profile when nested exists MUST fail unless root excludes the nested subpath.
	if err := CheckDestinationCollision(rootProfile, []*Profile{nested}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision when root encompasses nested profile, got %v", err)
	}
	if err := CheckDestinationCollision(&rootExcluded, []*Profile{nested}); err != nil {
		t.Fatalf("expected root profile with exclude to be allowed, got %v", err)
	}

	// SEC-P1-01: Anchored exclude /a/Photos/** must NOT exempt nested gdrive:Photos.
	rootAnchoredOther := *rootProfile
	rootAnchoredOther.ExcludePatterns = []string{"/a/Photos/**"}
	if err := CheckDestinationCollision(nested, []*Profile{&rootAnchoredOther}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision when anchored exclude /a/Photos/** does not match gdrive:Photos, got %v", err)
	}

	// Root-anchored tmp/** must NOT exempt nested work/tmp/important.
	rootTmpAnchored := *rootProfile
	rootTmpAnchored.ExcludePatterns = []string{"tmp/**"}
	nestedWorkTmp := &Profile{
		ID:         "p_work_tmp",
		Name:       "Work Tmp",
		Remote:     "gdrive",
		RemotePath: "work/tmp/important",
		EngineMode: EngineModeOneWayCopy,
	}
	if err := CheckDestinationCollision(nestedWorkTmp, []*Profile{&rootTmpAnchored}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected ErrDestinationCollision when root-anchored tmp/** does not match work/tmp/important, got %v", err)
	}

	// Explicitly unanchored **/tmp/** matches work/tmp/important.
	rootTmpUnanchored := *rootProfile
	rootTmpUnanchored.ExcludePatterns = []string{"**/tmp/**"}
	if err := CheckDestinationCollision(nestedWorkTmp, []*Profile{&rootTmpUnanchored}); err != nil {
		t.Fatalf("expected unanchored **/tmp/** to allow work/tmp/important, got %v", err)
	}

	// SEC-P1-02: Bare wildcards (*, **) must NOT bypass subpath overlap guard.
	for _, wild := range []string{"*", "**", "/*/**", "/**/*"} {
		rootWild := *rootProfile
		rootWild.ExcludePatterns = []string{wild}
		if err := CheckDestinationCollision(nested, []*Profile{&rootWild}); !errors.Is(err, ErrDestinationCollision) {
			t.Fatalf("expected bare wildcard %q NOT to bypass collision check, got %v", wild, err)
		}
	}
}

func TestCheckDestinationCollision_LocalRoot(t *testing.T) {
	// SEC-P2-03: local:/ must not collapse to empty path and skip collision check.
	rootLocal := &Profile{
		ID:         "p_local_root",
		Name:       "Local Root",
		Remote:     "local",
		RemotePath: "/",
		EngineMode: EngineModeBisync,
	}
	subLocal := &Profile{
		ID:         "p_local_sub",
		Name:       "Local Sub",
		Remote:     "local",
		RemotePath: "/mnt/backup",
		EngineMode: EngineModeOneWayCopy,
	}
	if err := CheckDestinationCollision(subLocal, []*Profile{rootLocal}); !errors.Is(err, ErrDestinationCollision) {
		t.Fatalf("expected local:/ to collide with /mnt/backup, got %v", err)
	}
}
