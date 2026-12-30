package review

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

type cyclicMockRemoteClient struct{}

func (c *cyclicMockRemoteClient) ListRemoteEntries(_ context.Context, _, path string) ([]models.RemoteDirEntry, error) {
	if path == ".review_backups" {
		return []models.RemoteDirEntry{{Name: "rev-cycle", Path: ".review_backups/rev-cycle", IsDir: true}}, nil
	}
	return []models.RemoteDirEntry{
		{Name: "loop", Path: path + "/loop", IsDir: true},
		{Name: "file.txt", Path: path + "/file.txt", IsDir: false, Size: 5},
	}, nil
}

func (c *cyclicMockRemoteClient) PurgeDir(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func (c *cyclicMockRemoteClient) CopyFile(_ context.Context, _, _, _, _ string) (bool, error) {
	return false, nil
}

func (c *cyclicMockRemoteClient) DeleteFile(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func (c *cyclicMockRemoteClient) Mkdir(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func TestIsUnsafeBackupRelPath_RejectsBackslashAndNul(t *testing.T) {
	for _, bad := range []string{`..\secret`, `a\b\c`, "file\x00.txt", "../escape", "/abs", "RCLONE_TEST"} {
		if !isUnsafeBackupRelPath(bad) {
			t.Errorf("expected %q to be rejected as unsafe", bad)
		}
	}
}

func TestPruneExpiredBackups_SkipsNonSessionAndCanary(t *testing.T) {
	dir := t.TempDir()
	oldTime := time.Now().Add(-72 * time.Hour)

	expiredSess := filepath.Join(dir, "rev-old-01")
	canaryDir := filepath.Join(dir, "RCLONE_TEST")
	weirdDir := filepath.Join(dir, "not a session!")
	for _, d := range []string{expiredSess, canaryDir, weirdDir} {
		if err := os.MkdirAll(d, 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(d, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}

	pruned, err := PruneExpiredBackups(dir, 24*time.Hour)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if pruned != 1 {
		t.Fatalf("expected 1 pruned session, got %d", pruned)
	}
	if _, err := os.Stat(canaryDir); err != nil {
		t.Fatalf("canary dir should not be pruned: %v", err)
	}
	if _, err := os.Stat(weirdDir); err != nil {
		t.Fatalf("invalid session dir should not be pruned: %v", err)
	}
}

func TestListRemoteBackups_BoundsDepthOnCycle(t *testing.T) {
	items, _, err := ListRemoteBackups(context.Background(), &cyclicMockRemoteClient{}, "remote:")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) == 0 || len(items) > maxBackupWalkDepth+2 {
		t.Fatalf("expected bounded walk results, got %d items", len(items))
	}
}

func TestCopyLocalFileNoHardlink_ConcurrentSafe(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")
	if err := os.WriteFile(src, []byte("concurrent-safe-payload"), 0600); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := CopyLocalFileNoHardlink(src, dst, true); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent copy failed: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "concurrent-safe-payload" {
		t.Fatalf("unexpected dst content=%q err=%v", string(got), err)
	}
}

type crossSessionMockRemoteClient struct{}

func (c *crossSessionMockRemoteClient) ListRemoteEntries(_ context.Context, _, path string) ([]models.RemoteDirEntry, error) {
	if path == ".review_backups" {
		return []models.RemoteDirEntry{{Name: "rev-a", Path: ".review_backups/rev-a", IsDir: true}}, nil
	}
	if path == ".review_backups/rev-a" {
		return []models.RemoteDirEntry{
			{Name: "escape", Path: ".review_backups/other-session", IsDir: true},
			{Name: "ok.txt", Path: ".review_backups/rev-a/ok.txt", IsDir: false, Size: 7},
		}, nil
	}
	return []models.RemoteDirEntry{
		{Name: "secret.txt", Path: path + "/secret.txt", IsDir: false, Size: 999},
	}, nil
}

func (c *crossSessionMockRemoteClient) PurgeDir(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (c *crossSessionMockRemoteClient) CopyFile(_ context.Context, _, _, _, _ string) (bool, error) {
	return false, nil
}
func (c *crossSessionMockRemoteClient) DeleteFile(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (c *crossSessionMockRemoteClient) Mkdir(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func TestListRemoteBackups_IgnoresCrossSessionPath(t *testing.T) {
	items, total, err := ListRemoteBackups(context.Background(), &crossSessionMockRemoteClient{}, "remote:")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].RelPath != "ok.txt" || total != 7 {
		t.Fatalf("expected only ok.txt (7B), got items=%+v total=%d", items, total)
	}
}

func TestCopyLocalFileNoHardlink_DirErrorDoesNotLeakPath(t *testing.T) {
	dir := t.TempDir()
	err := CopyLocalFileNoHardlink(dir, filepath.Join(dir, "out"), false)
	if err == nil {
		t.Fatalf("expected error for directory source")
	}
	if err.Error() != "source path is a directory" {
		t.Fatalf("expected sanitized error without host path, got: %q", err.Error())
	}
}
