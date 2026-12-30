package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/core/client"
	"github.com/slemmercs/rclone-bisync/internal/models"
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
