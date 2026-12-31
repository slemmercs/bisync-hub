package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/services"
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

	// POST restore without confirmation_token -> confirmation_required, file NOT created yet
	restoreReq := models.RestoreBackupRequest{
		SessionID:  "sess-http-1",
		Side:       "local",
		RelPath:    "doc.txt",
		TargetPath: "doc.restored.txt",
	}
	body, _ := json.Marshal(restoreReq)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/review/backups/restore (phase 1) status=%d body=%s", rec.Code, rec.Body.String())
	}
	var challenge models.RestoreBackupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &challenge); err != nil {
		t.Fatalf("decode challenge: %v", err)
	}
	if challenge.Status != "confirmation_required" || challenge.TicketID == "" {
		t.Fatalf("expected confirmation_required with ticket_id, got: %+v", challenge)
	}
	if _, err := os.Stat(filepath.Join(localDir, "doc.restored.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected file not to be restored before confirmation")
	}

	// Parameter mismatch (different target_path) must be rejected with 400
	tampered := restoreReq
	tampered.TargetPath = "doc.tampered.txt"
	tampered.ConfirmationToken = challenge.TicketID
	tamperedBody, _ := json.Marshal(tampered)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(tamperedBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for tampered target_path, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Cross-profile replay must be rejected with 400
	confirmReq := restoreReq
	confirmReq.ConfirmationToken = challenge.TicketID
	confirmBody, _ := json.Marshal(confirmReq)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore?profile_id=other-profile", bytes.NewReader(confirmBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for cross-profile replay, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Valid phase 2 restore with issued confirmation_token -> 200
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(confirmBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/review/backups/restore (phase 2) status=%d body=%s", rec.Code, rec.Body.String())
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

	// Reusing consumed token -> 400
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(confirmBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Dashboard-Request", "1")
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for reused confirmation_token, got %d body=%s", rec.Code, rec.Body.String())
	}

	// POST invalid session_id -> 400
	badBody := []byte(`{"session_id":"../bad","side":"local","rel_path":"doc.txt"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(badBody))
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid session_id, got %d", rec.Code)
	}

	// POST unsafe rel_path -> 400 (must not mint ticket)
	badRelBody := []byte(`{"session_id":"sess-http-1","side":"local","rel_path":"../secret.txt"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(badRelBody))
	rec = httptest.NewRecorder()
	srv.Mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for unsafe rel_path, got %d", rec.Code)
	}

	// Nil ReviewService -> 503
	srvNil := &Server{Mux: http.NewServeMux()}
	rec = httptest.NewRecorder()
	srvNil.handleReviewBackupsList(rec, httptest.NewRequest(http.MethodGet, "/api/review/backups", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for nil ReviewService on list, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srvNil.handleReviewBackupRestore(rec, httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewReader(badBody)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503 for nil ReviewService on restore, got %d", rec.Code)
	}

	// Malformed JSON -> 400
	rec = httptest.NewRecorder()
	srv.handleReviewBackupRestore(rec, httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewBufferString(`{bad`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}

	// Invalid side -> 400
	rec = httptest.NewRecorder()
	srv.handleReviewBackupRestore(rec, httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewBufferString(`{"session_id":"sess-http-1","side":"cloud","rel_path":"doc.txt"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid side, got %d", rec.Code)
	}

	// Invalid target_path -> 400
	rec = httptest.NewRecorder()
	srv.handleReviewBackupRestore(rec, httptest.NewRequest(http.MethodPost, "/api/review/backups/restore", bytes.NewBufferString(`{"session_id":"sess-http-1","side":"local","rel_path":"doc.txt","target_path":"../bad.txt"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid target_path, got %d", rec.Code)
	}
}
