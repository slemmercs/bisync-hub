package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/models"
)

func TestReviewService_ListAndRestoreLocalBackup(t *testing.T) {
	cfg, _ := createTestConfig(t)
	cfg.RemotePath = ""
	cfg.ReviewBackupTTLHours = 48
	cfg.ReviewBackupMaxSizeMB = 500

	sessDir := filepath.Join(cfg.ReviewBackupsDir, "sess-restore-1")
	if err := os.MkdirAll(filepath.Join(sessDir, "docs"), 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	backupFile := filepath.Join(sessDir, "docs", "note.txt")
	if err := os.WriteFile(backupFile, []byte("recovered content"), 0600); err != nil {
		t.Fatalf("write backup: %v", err)
	}
	oldTime := time.Now().Add(-12 * time.Hour).Truncate(time.Second)
	_ = os.Chtimes(backupFile, oldTime, oldTime)

	svc := NewReviewService(cfg, client.NewRcloneClient("http://127.0.0.1:1", "", ""))

	list, err := svc.ListBackups(context.Background(), "")
	if err != nil {
		t.Fatalf("ListBackups failed: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].RelPath != "docs/note.txt" {
		t.Fatalf("unexpected backup list: %+v", list)
	}
	if list.RetentionMaxSizeMB != 500 || list.ConflictResolve == "" {
		t.Fatalf("unexpected policy metadata: %+v", list)
	}

	resp, err := svc.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID:    "sess-restore-1",
		Side:         "local",
		RelPath:      "docs/note.txt",
		TargetPath:   "docs/note.restored.txt",
		TouchModTime: true,
	})
	if err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	if resp.RestoredPath != "docs/note.restored.txt" || !resp.TouchModTime {
		t.Fatalf("unexpected restore response: %+v", resp)
	}

	data, err := os.ReadFile(filepath.Join(cfg.LocalPath, "docs", "note.restored.txt"))
	if err != nil || string(data) != "recovered content" {
		t.Fatalf("unexpected restored file content: %q (err=%v)", string(data), err)
	}

	srcInfo, _ := os.Stat(backupFile)
	if !srcInfo.ModTime().Truncate(time.Second).Equal(oldTime) {
		t.Errorf("backup source mtime should not be mutated: got %v want %v", srcInfo.ModTime(), oldTime)
	}
}

func TestReviewService_RestoreBackup_RejectsTraversalAndCanary(t *testing.T) {
	cfg, _ := createTestConfig(t)
	cfg.RemotePath = ""
	svc := NewReviewService(cfg, client.NewRcloneClient("http://127.0.0.1:1", "", ""))

	cases := []models.RestoreBackupRequest{
		{SessionID: "../evil", Side: "local", RelPath: "a.txt"},
		{SessionID: "sess-1", Side: "local", RelPath: "RCLONE_TEST"},
		{SessionID: "sess-1", Side: "local", RelPath: "a.txt", TargetPath: "../escape.txt"},
	}

	for _, tc := range cases {
		_, err := svc.RestoreBackup(context.Background(), "", "USER", tc)
		if err == nil {
			t.Errorf("expected error for request %+v, got nil", tc)
		}
		if err != nil && !strings.Contains(err.Error(), "invalid") && !strings.Contains(err.Error(), "canary") {
			t.Errorf("unexpected error message for %+v: %v", tc, err)
		}
	}
}

func TestSanitizeBackupError_And_MirrorRestore(t *testing.T) {
	// SanitizeBackupError mappings
	cases := []struct {
		err  error
		want string
	}{
		{os.ErrNotExist, "backup file not found"},
		{os.ErrPermission, "backup access denied"},
		{context.DeadlineExceeded, "backup restore timed out"},
		{errors.New("custom error"), "custom error"},
	}
	for _, tc := range cases {
		if got := SanitizeBackupError(tc.err); got != tc.want {
			t.Errorf("SanitizeBackupError(%v) = %q; want %q", tc.err, got, tc.want)
		}
	}

	// Mock RC server for local->remote and remote->local mirror restores
	rcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer rcSrv.Close()

	cfg, _ := createTestConfig(t)
	cfg.RemotePath = "myremote:sync"

	sessDir := filepath.Join(cfg.ReviewBackupsDir, "sess-mirror-1")
	if err := os.MkdirAll(filepath.Join(sessDir, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "docs", "m.txt"), []byte("mirror me"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := NewReviewService(cfg, client.NewRcloneClient(rcSrv.URL, "", ""))

	// Local restore mirrored to remote
	respLocal, err := svc.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID:         "sess-mirror-1",
		Side:              "local",
		RelPath:           "docs/m.txt",
		MirrorToBothSides: true,
	})
	if err != nil || !respLocal.Mirrored {
		t.Fatalf("local mirror restore failed: resp=%+v err=%v", respLocal, err)
	}

	// Remote restore mirrored to local with TouchModTime
	respRemote, err := svc.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID:         "sess-mirror-1",
		Side:              "remote",
		RelPath:           "docs/m.txt",
		TouchModTime:      true,
		MirrorToBothSides: true,
	})
	if err != nil || !respRemote.Mirrored {
		t.Fatalf("remote mirror restore failed: resp=%+v err=%v", respRemote, err)
	}

	// Invalid side and missing local path
	if _, err := svc.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID: "sess-mirror-1", Side: "invalid", RelPath: "docs/m.txt",
	}); err == nil {
		t.Fatal("expected invalid side error")
	}

	cfgNoLocal := *cfg
	cfgNoLocal.LocalPath = ""
	svcNoLocal := NewReviewService(&cfgNoLocal, nil)
	if _, err := svcNoLocal.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID: "sess-mirror-1", Side: "local", RelPath: "docs/m.txt",
	}); err == nil {
		t.Fatal("expected error for missing local path")
	}
	svcNoRemote := NewReviewService(cfg, nil)
	if _, err := svcNoRemote.RestoreBackup(context.Background(), "", "USER", models.RestoreBackupRequest{
		SessionID: "sess-mirror-1", Side: "remote", RelPath: "docs/m.txt",
	}); err == nil {
		t.Fatal("expected error for missing remote client")
	}
}
