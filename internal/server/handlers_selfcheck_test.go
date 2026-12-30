package server

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/app"
	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

func TestHandleSelfCheck_GetAndExport(t *testing.T) {
	tmp := t.TempDir()
	secretWebhook := "https://hooks.slack.com/services/T00/B00/SECRET_TOKEN_XYZ"
	logFile := filepath.Join(tmp, "bisync.log")
	if err := os.WriteFile(logFile, []byte("2026-12-30 notify "+secretWebhook+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		BaseDir:    tmp,
		LogFile:    logFile,
		WebhookURL: secretWebhook,
	}
	container, err := app.NewContainer(cfg)
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	srv := NewServerWithContainer(container, embed.FS{})
	srv.Version = "v9.9.9-test"

	// 1. GET /api/selfcheck?offline=true
	req := httptest.NewRequest(http.MethodGet, "/api/selfcheck?offline=true", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/selfcheck expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
	}
	var report models.SelfCheckReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("failed to decode SelfCheckReport: %v", err)
	}
	if !report.SystemInfo.Offline {
		t.Error("expected SystemInfo.Offline=true")
	}
	if report.SystemInfo.Version != "v9.9.9-test" {
		t.Errorf("expected version v9.9.9-test, got %q", report.SystemInfo.Version)
	}
	if report.Summary.Total == 0 || len(report.Checks) == 0 {
		t.Error("expected at least one self-check item")
	}

	// 2. POST /api/selfcheck/export?offline=true requires CSRF header.
	noCSRFReq := httptest.NewRequest(http.MethodPost, "/api/selfcheck/export?offline=true", nil)
	noCSRFRec := httptest.NewRecorder()
	srv.ServeHTTP(noCSRFRec, noCSRFReq)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Dashboard-Request, got %d", noCSRFRec.Code)
	}

	expReq := httptest.NewRequest(http.MethodPost, "/api/selfcheck/export?offline=true", nil)
	expReq.Header.Set("X-Dashboard-Request", "1")
	expRec := httptest.NewRecorder()
	srv.ServeHTTP(expRec, expReq)

	if expRec.Code != http.StatusOK {
		t.Fatalf("POST /api/selfcheck/export expected 200, got %d: %s", expRec.Code, expRec.Body.String())
	}
	if ct := expRec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("expected Content-Type application/zip, got %q", ct)
	}
	if disp := expRec.Header().Get("Content-Disposition"); !strings.Contains(disp, ".zip") {
		t.Errorf("expected attachment zip Content-Disposition, got %q", disp)
	}

	zr, err := zip.NewReader(bytes.NewReader(expRec.Body.Bytes()), int64(expRec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid zip payload: %v", err)
	}
	foundReport := false
	for _, f := range zr.File {
		if f.Name == "selfcheck-report.json" {
			foundReport = true
		}
		if f.Name == "rclone.conf" {
			t.Fatal("bundle must never include rclone.conf")
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		if strings.Contains(buf.String(), secretWebhook) {
			t.Fatalf("secret webhook URL leaked inside %s", f.Name)
		}
	}
	if !foundReport {
		t.Error("expected selfcheck-report.json in diagnostic bundle")
	}

	// 3. Concurrent export while busy returns HTTP 429.
	srv.selfCheckBusy.Store(true)
	busyReq := httptest.NewRequest(http.MethodPost, "/api/selfcheck/export?offline=true", nil)
	busyReq.Header.Set("X-Dashboard-Request", "1")
	busyRec := httptest.NewRecorder()
	srv.ServeHTTP(busyRec, busyReq)
	srv.selfCheckBusy.Store(false)
	if busyRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when export already in progress, got %d", busyRec.Code)
	}
}
