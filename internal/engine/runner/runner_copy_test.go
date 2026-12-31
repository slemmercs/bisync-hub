package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/slemmercs/bisync-hub/internal/audit"
	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/engine"
)

func TestSyncRunner_OneWayCopyDispatchAndAudit(t *testing.T) {
	tmp := t.TempDir()
	db, err := audit.OpenDB(filepath.Join(tmp, "audit.db"))
	if err != nil {
		t.Fatalf("failed to open audit db: %v", err)
	}
	defer db.Close()

	var gotPath, gotGroup string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sync/copy":
			gotPath = r.URL.Path
			gotGroup = r.URL.Query().Get("_group")
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 91})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"finished": true,
				"success":  true,
				"output":   map[string]any{"transfers": 2},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{
		BaseDir:                  tmp,
		ProfileID:                "prof_copy",
		ProfileName:              "Photos Copy",
		EngineMode:               "one_way_copy",
		LocalPath:                tmp,
		RemotePath:               "b2:photos",
		LogFile:                  filepath.Join(tmp, "bisync.log"),
		LockFile:                 filepath.Join(tmp, "copy.lock"),
		AuditDBPath:              filepath.Join(tmp, "audit.db"),
		RCAPIURL:                 srv.URL,
		RcloneCommonArgs:         []string{"--exclude", "*.tmp"},
		JobPollInitialSleepSec:   0.01,
		JobPollMaxSleepSec:       0.05,
		JobPollBackoffMultiplier: 1.0,
		JobTimeoutSeconds:        5,
	}

	r := NewSyncRunner(cfg)
	if r.Audit == nil {
		t.Fatal("expected runner.Audit to be initialized from AuditDBPath")
	}
	ok, err := r.RunWithError(context.Background(), false, false, false, "dashboard", "run_copy_01", true)
	if !ok || err != nil {
		t.Fatalf("expected copy run to succeed, got ok=%v err=%v", ok, err)
	}
	if gotPath != "/sync/copy" {
		t.Fatalf("expected /sync/copy endpoint, got %q", gotPath)
	}
	if !strings.HasPrefix(gotGroup, "copy-") {
		t.Fatalf("expected copy-* group, got %q", gotGroup)
	}
	if gotBody["srcFs"] != tmp || gotBody["dstFs"] != "b2:photos" {
		t.Fatalf("unexpected copy payload: %+v", gotBody)
	}
	if r.FSM.Current() != engine.StateCompleted {
		t.Fatalf("expected FSM COMPLETED, got %s", r.FSM.Current())
	}

	records, total, err := audit.QueryRecords(db, audit.Filter{})
	if err != nil || total != 1 {
		t.Fatalf("expected 1 audit record, got total=%d err=%v", total, err)
	}
	var details map[string]any
	_ = json.Unmarshal(records[0].Details, &details)
	if details["engine_mode"] != "one_way_copy" {
		t.Fatalf("expected engine_mode=one_way_copy in audit details, got %+v", details)
	}
	if details["origin"] != "dashboard" {
		t.Fatalf("expected origin=dashboard in audit details, got %+v", details)
	}
	if details["deletes"] != float64(0) {
		t.Fatalf("expected deletes=0 in audit details, got %+v", details)
	}
}

func TestSyncRunner_OneWayCopyCanaryPreflight(t *testing.T) {
	tmp := t.TempDir()
	calledCopy := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sync/copy" {
			calledCopy = true
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 92})
			return
		}
		if r.URL.Path == "/job/status" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"finished": true,
				"success":  true,
				"output":   map[string]any{"transfers": 0},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := &config.Config{
		BaseDir:                  tmp,
		ProfileID:                "prof_copy_canary",
		ProfileName:              "Copy Canary",
		EngineMode:               "one_way_copy",
		LocalPath:                tmp,
		RemotePath:               "b2:photos",
		LogFile:                  filepath.Join(tmp, "bisync.log"),
		LockFile:                 filepath.Join(tmp, "copy_canary.lock"),
		RCAPIURL:                 srv.URL,
		RcloneCommonArgs:         []string{},
		JobPollInitialSleepSec:   0.01,
		JobPollMaxSleepSec:       0.05,
		JobPollBackoffMultiplier: 1.0,
		JobTimeoutSeconds:        5,
		GlobalDefaults:           config.GlobalDefaults{CanaryValidation: true},
	}

	// Missing RCLONE_TEST must abort before calling /sync/copy.
	r := NewSyncRunner(cfg)
	ok, err := r.RunWithError(context.Background(), false, false, false, "dashboard", "run_canary_miss", true)
	if ok || err == nil || !strings.Contains(err.Error(), "RCLONE_TEST") {
		t.Fatalf("expected canary abort error, got ok=%v err=%v", ok, err)
	}
	if calledCopy {
		t.Fatal("expected /sync/copy NOT to be called when canary is missing")
	}

	// Creating RCLONE_TEST allows the copy run to proceed.
	if err := os.WriteFile(filepath.Join(tmp, "RCLONE_TEST"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	ok, err = r.RunWithError(context.Background(), false, false, false, "dashboard", "run_canary_ok", true)
	if !ok || err != nil {
		t.Fatalf("expected copy run to succeed with canary present, got ok=%v err=%v", ok, err)
	}
	if !calledCopy {
		t.Fatal("expected /sync/copy to be called when canary is present")
	}
}

func TestSyncRunner_OneWayCopyCanaryRejectsSymlink(t *testing.T) {
	// SEC-P1-03: A symlink named RCLONE_TEST pointing to an external regular file MUST abort.
	tmp := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "real_file")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(tmp, "RCLONE_TEST")); err != nil {
		t.Fatal(err)
	}

	calledCopy := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sync/copy" {
			calledCopy = true
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := &config.Config{
		BaseDir:                  tmp,
		ProfileID:                "prof_copy_symlink",
		ProfileName:              "Copy Symlink Canary",
		EngineMode:               "one_way_copy",
		LocalPath:                tmp,
		RemotePath:               "b2:photos",
		LogFile:                  filepath.Join(tmp, "bisync.log"),
		LockFile:                 filepath.Join(tmp, "copy_symlink.lock"),
		RCAPIURL:                 srv.URL,
		RcloneCommonArgs:         []string{},
		JobPollInitialSleepSec:   0.01,
		JobPollMaxSleepSec:       0.05,
		JobPollBackoffMultiplier: 1.0,
		JobTimeoutSeconds:        5,
		GlobalDefaults:           config.GlobalDefaults{CanaryValidation: true},
	}

	r := NewSyncRunner(cfg)
	ok, err := r.RunWithError(context.Background(), false, false, false, "dashboard", "run_canary_sym", true)
	if ok || err == nil || !strings.Contains(err.Error(), "RCLONE_TEST") {
		t.Fatalf("expected symlink canary abort error, got ok=%v err=%v", ok, err)
	}
	if calledCopy {
		t.Fatal("expected /sync/copy NOT to be called when RCLONE_TEST is a symlink")
	}
}

func TestSyncRunner_OneWayCopyCanaryEmitsWebhook(t *testing.T) {
	// SEC-P2-02: Missing RCLONE_TEST on one_way_copy must emit a canary_missing webhook event.
	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	tmp := t.TempDir()
	evtCh := make(chan string, 1)
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := json.Marshal(body)
		evtCh <- string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	rcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected RC call %s when canary is missing", r.URL.Path)
	}))
	defer rcSrv.Close()

	cfg := &config.Config{
		BaseDir:                  tmp,
		ProfileID:                "prof_copy_wh",
		ProfileName:              "Copy Canary Webhook",
		EngineMode:               "one_way_copy",
		LocalPath:                tmp,
		RemotePath:               "b2:photos",
		LogFile:                  filepath.Join(tmp, "bisync.log"),
		LockFile:                 filepath.Join(tmp, "copy_wh.lock"),
		RCAPIURL:                 rcSrv.URL,
		RcloneCommonArgs:         []string{},
		JobPollInitialSleepSec:   0.01,
		JobPollMaxSleepSec:       0.05,
		JobPollBackoffMultiplier: 1.0,
		JobTimeoutSeconds:        5,
		GlobalDefaults:           config.GlobalDefaults{CanaryValidation: true},
	}

	r := NewSyncRunner(cfg)
	disp := notifier.NewDispatcher("BisyncHub", webhookSrv.URL, 5, false, 1.0, "")
	disp.EnabledWebhookAlerts = true
	r.Notifier = disp

	ok, err := r.RunWithError(context.Background(), false, false, false, "dashboard", "run_canary_wh", false)
	if ok || err == nil || !strings.Contains(err.Error(), "RCLONE_TEST") {
		t.Fatalf("expected canary abort error, got ok=%v err=%v", ok, err)
	}

	select {
	case payload := <-evtCh:
		if !strings.Contains(payload, "Canary Safety Guard") || !strings.Contains(payload, "RCLONE_TEST") {
			t.Fatalf("expected canary safety guard webhook payload, got %q", payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for canary_missing webhook event")
	}
}
