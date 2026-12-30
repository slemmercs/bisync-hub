package review

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

func TestListLocalBackups_FiltersUnsafeAndSortsNewestFirst(t *testing.T) {
	dir := t.TempDir()
	s1 := filepath.Join(dir, "sess-old")
	s2 := filepath.Join(dir, "sess-new")
	_ = os.MkdirAll(filepath.Join(s1, "docs"), 0700)
	_ = os.MkdirAll(s2, 0700)

	fOld := filepath.Join(s1, "docs", "report.txt")
	fNew := filepath.Join(s2, "notes.txt")
	fCanary := filepath.Join(s2, "RCLONE_TEST")
	_ = os.WriteFile(fOld, []byte("old-data"), 0600)
	_ = os.WriteFile(fNew, []byte("new-data-123"), 0600)
	_ = os.WriteFile(fCanary, []byte("canary"), 0600)

	now := time.Now()
	_ = os.Chtimes(fOld, now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(fNew, now.Add(-10*time.Minute), now.Add(-10*time.Minute))

	items, total, err := ListLocalBackups(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items (canary excluded), got %d: %+v", len(items), items)
	}
	if items[0].SessionID != "sess-new" || items[0].RelPath != "notes.txt" || items[0].Side != "local" {
		t.Errorf("unexpected first item: %+v", items[0])
	}
	if items[1].SessionID != "sess-old" || items[1].RelPath != "docs/report.txt" {
		t.Errorf("unexpected second item: %+v", items[1])
	}
	if total != int64(len("old-data")+len("new-data-123")) {
		t.Errorf("unexpected total bytes: %d", total)
	}
}

func TestListRemoteBackups_RecursiveAndExcludesCanary(t *testing.T) {
	now := time.Now()
	mock := &mockRemoteClient{
		listRemoteEntriesFunc: func(_ context.Context, _, path string) ([]models.RemoteDirEntry, error) {
			switch path {
			case ".review_backups":
				return []models.RemoteDirEntry{
					{Name: "sess-r1", IsDir: true, ModTime: now},
				}, nil
			case ".review_backups/sess-r1":
				return []models.RemoteDirEntry{
					{Name: "sub", Path: ".review_backups/sess-r1/sub", IsDir: true},
					{Name: "RCLONE_TEST", Path: ".review_backups/sess-r1/RCLONE_TEST", IsDir: false, Size: 5},
				}, nil
			case ".review_backups/sess-r1/sub":
				return []models.RemoteDirEntry{
					{Name: "file.md", Path: ".review_backups/sess-r1/sub/file.md", IsDir: false, Size: 42, ModTime: now},
				}, nil
			default:
				return nil, nil
			}
		},
	}

	items, total, err := ListRemoteBackups(context.Background(), mock, "gdrive:")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].RelPath != "sub/file.md" || items[0].Size != 42 || items[0].Side != "remote" {
		t.Fatalf("unexpected remote items: %+v", items)
	}
	if total != 42 {
		t.Errorf("expected total 42, got %d", total)
	}
}

func TestCopyLocalFileNoHardlink_PreservesBackupTimestamp(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "backup.txt")
	dst := filepath.Join(dir, "sub", "restored.txt")
	if err := os.WriteFile(src, []byte("hello backup"), 0600); err != nil {
		t.Fatalf("write src: %v", err)
	}
	oldTime := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(src, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes src: %v", err)
	}

	if err := CopyLocalFileNoHardlink(src, dst, true); err != nil {
		t.Fatalf("copy failed: %v", err)
	}

	srcInfo, err := os.Stat(src)
	if err != nil {
		t.Fatalf("stat src: %v", err)
	}
	if !srcInfo.ModTime().Truncate(time.Second).Equal(oldTime) {
		t.Errorf("backup source mtime was mutated: got %v, want %v", srcInfo.ModTime(), oldTime)
	}

	dstInfo, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("stat dst: %v", err)
	}
	if time.Since(dstInfo.ModTime()) > 10*time.Second {
		t.Errorf("expected restored file mtime to be touched, got %v", dstInfo.ModTime())
	}
}
