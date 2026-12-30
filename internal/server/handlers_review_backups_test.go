package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/core/client"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/services"
)

func TestReviewBackupsHandlers_ListAndRestore(t *testing.T) {
	tmp := t.TempDir()
	localDir := filepath.Join(tmp, "local")
	backupsDir := filepath.Join(tmp, "review_backups")
	sessDir := filepath.Join(backupsDir, "sess-http-1")
	_ = os.MkdirAll(localDir, 0700)
	_ = os.MkdirAll(sessDir, 0700)
	_ = os.WriteFile(filepath.Join(sessDir, "doc.txt"), []byte("hello http"), 0600)

	cfg := &config.Config{
		BaseDir:               tmp,
		LocalPath:             localDir,
		ReviewBackupsDir:      backupsDir,
		ReviewBackupTTLHours:  24,
		ReviewBackupMaxSizeMB: 256,
	}
	rc := client.NewRcloneClient("http://127.0.0.1:1", "", "")
	srv := &Server{
		Mux:           http.NewServeMux(),
		Config:        cfg,
		ReviewService: services.NewReviewService(cfg, rc),
	}
	srv.Mux.HandleFunc("GET /api/review/backups", srv.handleReviewBackupsList)
	srv.Mux.HandleFunc("POST /api/review/backups/restore", srv.handleReviewBackupRestore)

	// GET list
	req := httptest.NewRequest(http.MethodGet, "/api/review/backups", nil)
	rec := httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/review/backups status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list models.ReviewBackupListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].RelPath != "doc.txt" || list.RetentionMaxSizeMB != 256 {
		t.Fatalf("unexpected list response: %+v", list)
	}

	// POST restore
	body, _ := json.Marshal(models.RestoreBackupRequest{
		SessionID:  "sess-http-1",
		Side:       "local",
		RelPath:    "doc.txt",
		TargetPath: "doc.restored.txt",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/review/backups/restore status=%d body=%s", rec.Code, rec.Body.String())
	}
	var restored models.RestoreBackupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &restored); err != nil {
		t.Fatalf("decode restore: %v", err)
	}
	if restored.RestoredPath != "doc.restored.txt" || restored.SessionID != "sess-http-1" {
		t.Fatalf("unexpected restore response: %+v", restored)
	}
	got, err := os.ReadFile(filepath.Join(localDir, "doc.restored.txt"))
	if err != nil || string(got) != "hello http" {
		t.Fatalf("unexpected restored file content: %q err=%v", string(got), err)
	}

	// POST invalid session_id -> 400
	badBody := []byte(`{"session_id":"../bad","side":"local","rel_path":"doc.txt"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(badBody))
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid session_id, got %d", rec.Code)
	}
}
