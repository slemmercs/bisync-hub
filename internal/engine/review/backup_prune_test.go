package review

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

func TestPruneBackupsBySize_RemovesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	s1 := filepath.Join(dir, "sess-oldest")
	s2 := filepath.Join(dir, "sess-middle")
	s3 := filepath.Join(dir, "sess-newest")
	canary := filepath.Join(dir, "RCLONE_TEST")

	for _, s := range []string{s1, s2, s3, canary} {
		if err := os.MkdirAll(s, 0700); err != nil {
			t.Fatalf("mkdir %s: %v", s, err)
		}
		if err := os.WriteFile(filepath.Join(s, "data.bin"), bytes.Repeat([]byte("x"), 100), 0600); err != nil {
			t.Fatalf("write %s: %v", s, err)
		}
	}

	now := time.Now()
	_ = os.Chtimes(canary, now.Add(-10*time.Hour), now.Add(-10*time.Hour))
	_ = os.Chtimes(s1, now.Add(-3*time.Hour), now.Add(-3*time.Hour))
	_ = os.Chtimes(s2, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(s3, now.Add(-1*time.Hour), now.Add(-1*time.Hour))

	pruned, err := PruneBackupsBySize(dir, 150)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pruned != 2 {
		t.Fatalf("expected 2 pruned sessions, got %d", pruned)
	}
	if _, err := os.Stat(s1); !os.IsNotExist(err) {
		t.Errorf("expected oldest session removed")
	}
	if _, err := os.Stat(s2); !os.IsNotExist(err) {
		t.Errorf("expected middle session removed")
	}
	if _, err := os.Stat(s3); err != nil {
		t.Errorf("expected newest session retained: %v", err)
	}
	if _, err := os.Stat(canary); err != nil {
		t.Errorf("expected RCLONE_TEST directory untouched: %v", err)
	}
}

func TestPruneBackupsBySize_DisabledWhenZero(t *testing.T) {
	dir := t.TempDir()
	pruned, err := PruneBackupsBySize(dir, 0)
	if err != nil || pruned != 0 {
		t.Fatalf("expected (0, nil), got (%d, %v)", pruned, err)
	}
}

func TestPruneRemoteBackupsBySize_RemovesOldestAndPurgesParent(t *testing.T) {
	now := time.Now()
	var purged []string

	mock := &mockRemoteClient{
		listRemoteEntriesFunc: func(_ context.Context, _, path string) ([]models.RemoteDirEntry, error) {
			switch path {
			case ".review_backups":
				return []models.RemoteDirEntry{
					{Name: "sess-old", IsDir: true, ModTime: now.Add(-3 * time.Hour)},
					{Name: "sess-new", IsDir: true, ModTime: now.Add(-1 * time.Hour)},
				}, nil
			case ".review_backups/sess-old":
				return []models.RemoteDirEntry{
					{Name: "a.bin", Path: ".review_backups/sess-old/a.bin", IsDir: false, Size: 200},
				}, nil
			case ".review_backups/sess-new":
				return []models.RemoteDirEntry{
					{Name: "b.bin", Path: ".review_backups/sess-new/b.bin", IsDir: false, Size: 200},
				}, nil
			default:
				return nil, nil
			}
		},
		purgeDirFunc: func(_ context.Context, _, remote string) (bool, error) {
			purged = append(purged, remote)
			return true, nil
		},
	}

	pruned, err := PruneRemoteBackupsBySize(context.Background(), mock, "gdrive:", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pruned != 2 {
		t.Fatalf("expected 2 pruned sessions, got %d", pruned)
	}
	if len(purged) != 3 || purged[0] != ".review_backups/sess-old" || purged[1] != ".review_backups/sess-new" || purged[2] != ".review_backups" {
		t.Fatalf("unexpected purge order: %v", purged)
	}
}
