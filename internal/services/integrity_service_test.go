package services_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/slemmercs/bisync-hub/internal/audit"
	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/core/logger"
	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/profiles"
	"github.com/slemmercs/bisync-hub/internal/services"
)

func setupIntegrityTest(t *testing.T, checkOutput map[string]interface{}, remoteType string) (*services.IntegrityService, *services.AuditService, *httptest.Server) {
	t.Helper()
	var checkCalls int32
	var statusCalls int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"type": remoteType,
			})
		case "/operations/check":
			atomic.AddInt32(&checkCalls, 1)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jobid": 777,
			})
		case "/job/status":
			atomic.AddInt32(&statusCalls, 1)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"finished": true,
				"success":  true,
				"output":   checkOutput,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	rcClient := client.NewRcloneClient(srv.URL, "", "")
	tmpDir := t.TempDir()
	logFile := filepath.Join(tmpDir, "bisync.log")
	testLogger, _ := logger.New(logFile, false)

	db, err := audit.OpenDB(filepath.Join(tmpDir, "audit.db"))
	if err != nil {
		t.Fatalf("failed to open audit db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	auditSvc := services.NewAuditService(db, testLogger)

	pStore, err := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	if err != nil {
		t.Fatalf("failed to create profile store: %v", err)
	}
	profSvc := profiles.NewService(pStore, nil, nil)

	_, _ = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "prof-integrity",
		Name:      "Parity Test",
		Remote:    "myremote",
		LocalPath: tmpDir,
		Safety: profiles.SafetySettings{
			DeepVerifyAfterSync: true,
		},
	})

	cfg := &config.Config{BaseDir: tmpDir}
	svc := services.NewIntegrityService(cfg, rcClient, testLogger, profSvc, auditSvc)
	svc.SetPollSleep(10 * time.Millisecond)

	return svc, auditSvc, srv
}

func TestIntegrityService_VerifiedSuccess(t *testing.T) {
	output := map[string]interface{}{
		"checks":       25,
		"differences":  0,
		"errors":       0,
		"missingOnOne": 0,
		"missingOn2":   0,
	}

	svc, auditSvc, srv := setupIntegrityTest(t, output, "drive")
	defer srv.Close()

	res, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator")
	if err != nil {
		t.Fatalf("expected successful start, got %v", err)
	}
	if res.JobID != 777 || res.Status != "running" {
		t.Fatalf("expected running job #777, got %+v", res)
	}

	// Poll until completed
	var latest *models.IntegrityCheckResult
	for i := 0; i < 50; i++ {
		time.Sleep(20 * time.Millisecond)
		latest, err = svc.GetIntegrityStatus("prof-integrity")
		if err == nil && latest.Status == "completed" {
			break
		}
	}

	if latest == nil || latest.Status != "completed" {
		t.Fatalf("expected completed status, got %+v", latest)
	}
	if latest.Checks != 25 || latest.Differences != 0 {
		t.Fatalf("unexpected result metrics: %+v", latest)
	}

	// Verify Audit Record
	records, _, err := auditSvc.Query(audit.Filter{ProfileID: "prof-integrity"})
	if err != nil || len(records) == 0 {
		t.Fatalf("expected audit record, err=%v len=%d", err, len(records))
	}
	if records[0].Action != audit.ActionIntegrityVerified {
		t.Fatalf("expected INTEGRITY_VERIFIED action, got %s", records[0].Action)
	}
}

func TestIntegrityService_DriftDetected(t *testing.T) {
	output := map[string]interface{}{
		"checks":       20,
		"differences":  3,
		"errors":       0,
		"missingOnOne": 1,
		"missingOn2":   2,
		"diffFiles":    []interface{}{"doc1.txt", "doc2.txt"},
	}

	svc, auditSvc, srv := setupIntegrityTest(t, output, "s3")
	defer srv.Close()

	_, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator")
	if err != nil {
		t.Fatalf("failed to start check: %v", err)
	}

	var latest *models.IntegrityCheckResult
	for i := 0; i < 50; i++ {
		time.Sleep(20 * time.Millisecond)
		latest, err = svc.GetIntegrityStatus("prof-integrity")
		if err == nil && latest.Status == "completed" {
			break
		}
	}

	if latest == nil || latest.Differences != 3 {
		t.Fatalf("expected 3 differences, got %+v", latest)
	}
	if len(latest.DiffFiles) != 2 {
		t.Fatalf("expected 2 diffFiles, got %+v", latest.DiffFiles)
	}

	records, _, err := auditSvc.Query(audit.Filter{ProfileID: "prof-integrity"})
	if err != nil || len(records) == 0 {
		t.Fatalf("expected audit record, err=%v", err)
	}
	if records[0].Action != audit.ActionIntegrityDriftDetected {
		t.Fatalf("expected INTEGRITY_DRIFT_DETECTED action, got %s", records[0].Action)
	}
}

func TestIntegrityService_CryptRemote(t *testing.T) {
	output := map[string]interface{}{
		"checks":      10,
		"differences": 0,
	}

	svc, _, srv := setupIntegrityTest(t, output, "crypt")
	defer srv.Close()

	res, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator")
	if err != nil {
		t.Fatalf("failed to start: %v", err)
	}
	if !res.IsCrypt {
		t.Fatal("expected IsCrypt to be true for crypt remote")
	}
}

func TestIntegrityService_SystemTriggerRespectsFlag(t *testing.T) {
	output := map[string]interface{}{"checks": 5, "differences": 0}
	svc, _, srv := setupIntegrityTest(t, output, "drive")
	defer srv.Close()

	// Update profile to have DeepVerifyAfterSync: false
	p, _ := svc.Profiles.Get("prof-integrity")
	p.Safety.DeepVerifyAfterSync = false
	_, _ = svc.Profiles.Update(context.Background(), p, "disable deep verify")

	res, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "SYSTEM")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil result when SYSTEM trigger has DeepVerifyAfterSync=false, got %+v", res)
	}
}

func TestIntegrityService_DuplicateGuardAndCloning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"type": "drive"})
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobid": 999})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"finished": false})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rcClient := client.NewRcloneClient(srv.URL, "", "")
	tmpDir := t.TempDir()
	store, _ := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	profSvc := profiles.NewService(store, rcClient, nil)
	_, _ = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "p-dup",
		Name:      "Dup Test",
		LocalPath: filepath.Join(tmpDir, "local"),
		Remote:    "drive",
	})

	svc := services.NewIntegrityService(&config.Config{}, rcClient, nil, profSvc, nil)

	res1, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{ProfileID: "p-dup"}, "user")
	if err != nil {
		t.Fatalf("first start failed: %v", err)
	}
	if res1.Status != "running" {
		t.Fatalf("expected running status, got: %s", res1.Status)
	}

	// Second start without Force should fail
	_, err = svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{ProfileID: "p-dup"}, "user")
	if err == nil {
		t.Fatal("expected error on duplicate start without force")
	}

	// Second start WITH Force should succeed
	resForced, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{ProfileID: "p-dup", Force: true}, "user")
	if err != nil {
		t.Fatalf("forced start failed: %v", err)
	}
	if resForced == nil {
		t.Fatal("expected non-nil forced result")
	}

	// Verify deep cloning from GetIntegrityStatus
	status, err := svc.GetIntegrityStatus("p-dup")
	if err != nil {
		t.Fatalf("get status failed: %v", err)
	}
	status.Status = "tampered"
	status2, _ := svc.GetIntegrityStatus("p-dup")
	if status2.Status == "tampered" {
		t.Fatal("mutating status pointer mutated internal service state; cloning missing")
	}
}

func TestIntegrityService_ScheduledAudit_CapAndLockSkip(t *testing.T) {
	var checkCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"type": "drive"})
		case "/operations/check":
			id := atomic.AddInt32(&checkCalls, 1)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobid": int(id)})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"finished": true,
				"success":  true,
				"output":   map[string]interface{}{"checks": 3, "differences": 0, "errors": 0},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rcClient := client.NewRcloneClient(srv.URL, "", "")
	tmpDir := t.TempDir()
	store, _ := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	profSvc := profiles.NewService(store, rcClient, nil)

	_, _ = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "p-a",
		Name:      "Profile A",
		Enabled:   true,
		LocalPath: filepath.Join(tmpDir, "a"),
		Remote:    "drive",
		Safety:    profiles.SafetySettings{DeepVerifyAfterSync: false, IntegrityAuditSchedule: "daily"},
	})
	_, _ = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "p-b",
		Name:      "Profile B",
		Enabled:   true,
		LocalPath: filepath.Join(tmpDir, "b"),
		Remote:    "drive",
		Safety:    profiles.SafetySettings{DeepVerifyAfterSync: false, IntegrityAuditSchedule: "daily"},
	})
	_, _ = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "p-disabled",
		Name:      "Disabled",
		Enabled:   true,
		LocalPath: filepath.Join(tmpDir, "c"),
		Remote:    "drive",
		Safety:    profiles.SafetySettings{IntegrityAuditSchedule: "disabled"},
	})

	svc := services.NewIntegrityService(&config.Config{}, rcClient, nil, profSvc, nil)
	svc.SetPollSleep(10 * time.Millisecond)

	// Mark p-a busy -> scheduler should skip p-a and dispatch p-b.
	svc.SetSyncBusyChecker(func(id string) bool { return id == "p-a" })
	now := time.Now().UTC()
	dispatched := svc.RunDueScheduledChecks(context.Background(), now)
	if dispatched != "p-b" {
		t.Fatalf("expected p-b dispatched while p-a busy, got %q", dispatched)
	}

	var pB *profiles.Profile
	for i := 0; i < 50; i++ {
		time.Sleep(15 * time.Millisecond)
		pB, _ = profSvc.Get("p-b")
		if pB != nil && pB.State.LastIntegrityAudit != nil {
			break
		}
	}
	if pB == nil || pB.State.LastIntegrityAudit == nil {
		t.Fatal("expected LastIntegrityAudit to be persisted after scheduled check")
	}

	// Unblock p-a; second tick dispatches at most 1 profile (p-a). p-b is no longer due.
	svc.SetSyncBusyChecker(nil)
	if got := svc.RunDueScheduledChecks(context.Background(), now.Add(time.Minute)); got != "p-a" {
		t.Fatalf("expected p-a dispatched on next tick, got %q", got)
	}
	if got := svc.RunDueScheduledChecks(context.Background(), now.Add(2*time.Minute)); got != "" {
		t.Fatalf("expected no profile due, got %q", got)
	}
	if atomic.LoadInt32(&checkCalls) != 2 {
		t.Fatalf("expected 2 total check calls, got %d", atomic.LoadInt32(&checkCalls))
	}
}

func TestIntegrityService_ManualCheckUpdatesLastIntegrityAudit(t *testing.T) {
	output := map[string]interface{}{"checks": 5, "differences": 0, "errors": 0}
	svc, _, srv := setupIntegrityTest(t, output, "drive")
	defer srv.Close()

	p, _ := svc.Profiles.Get("prof-integrity")
	p.Enabled = true
	p.Safety.IntegrityAuditSchedule = "daily"
	_, _ = svc.Profiles.Update(context.Background(), p, "enable daily audit")

	_, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator")
	if err != nil {
		t.Fatalf("manual check start failed: %v", err)
	}

	for i := 0; i < 50; i++ {
		time.Sleep(15 * time.Millisecond)
		updated, _ := svc.Profiles.Get("prof-integrity")
		if updated != nil && updated.State.LastIntegrityAudit != nil {
			break
		}
	}
	updated, _ := svc.Profiles.Get("prof-integrity")
	if updated == nil || updated.State.LastIntegrityAudit == nil {
		t.Fatal("expected manual check completion to persist State.LastIntegrityAudit")
	}

	if got := svc.RunDueScheduledChecks(context.Background(), time.Now().UTC().Add(time.Minute)); got != "" {
		t.Fatalf("expected scheduler to skip recently manually-verified profile, got %q", got)
	}
}

func TestIntegrityService_WebhookAlerts(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	var mu sync.Mutex
	var events []map[string]string
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		events = append(events, body)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	disp := notifier.NewDispatcher("BisyncHub", webhookSrv.URL, 5, false, 1.0, "")
	disp.SetWebhookConfig(notifier.WebhookConfig{
		Mode: notifier.WebhookModeCustom,
		URL:  webhookSrv.URL,
	})
	disp.EnabledWebhookAlerts = true

	// Drift case -> integrity_drift_detected / warning
	driftOut := map[string]interface{}{"checks": 10, "differences": 2, "errors": 0}
	svc, _, srv := setupIntegrityTest(t, driftOut, "s3")
	defer srv.Close()
	svc.SetNotifier(disp)

	_, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{ProfileID: "prof-integrity"}, "SCHEDULER")
	if err != nil {
		t.Fatalf("start check failed: %v", err)
	}

	waitEvents := func(want int) []map[string]string {
		for i := 0; i < 60; i++ {
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			n := len(events)
			cp := append([]map[string]string(nil), events...)
			mu.Unlock()
			if n >= want {
				return cp
			}
		}
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]string(nil), events...)
	}

	got := waitEvents(1)
	if len(got) != 1 || got[0]["event"] != "integrity_drift_detected" || got[0]["severity"] != "warning" {
		t.Fatalf("expected integrity_drift_detected warning webhook, got %+v", got)
	}

	// Failure notification suppression when profile notification_pref == disabled
	p, _ := svc.Profiles.Get("prof-integrity")
	p.NotificationPref = profiles.NotifyDisabled
	_, _ = svc.Profiles.Update(context.Background(), p, "mute notifications")

	_, err = svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{ProfileID: "prof-integrity", Force: true}, "operator")
	if err != nil {
		t.Fatalf("second start check failed: %v", err)
	}
	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	countAfterMuted := len(events)
	mu.Unlock()
	if countAfterMuted != 1 {
		t.Fatalf("expected webhook suppressed when notification_pref=disabled, got %d events", countAfterMuted)
	}
}

func TestIntegrityService_SchedulerStartStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc := services.NewIntegrityService(&config.Config{}, client.NewRcloneClient(srv.URL, "", ""), nil, nil, nil)
	svc.SetSchedulerInterval(15 * time.Millisecond)
	svc.StartScheduler(context.Background())
	svc.StartScheduler(context.Background()) // idempotent
	time.Sleep(35 * time.Millisecond)
	svc.StopScheduler()
	svc.StopScheduler() // idempotent
}

func newLocalIntegritySvcForURL(t *testing.T, serverURL string) *services.IntegrityService {
	t.Helper()
	tmpDir := t.TempDir()
	pStore, err := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	if err != nil {
		t.Fatalf("failed to create profile store: %v", err)
	}
	profSvc := profiles.NewService(pStore, nil, nil)
	_, err = profSvc.Create(context.Background(), &profiles.Profile{
		ID:        "prof-integrity",
		Name:      "Parity Test",
		Remote:    "myremote",
		LocalPath: tmpDir,
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("failed to create profile: %v", err)
	}
	return services.NewIntegrityService(&config.Config{}, client.NewRcloneClient(serverURL, "", ""), nil, profSvc, nil)
}

func TestIntegrityService_ConcurrentStart_SingleTrigger(t *testing.T) {
	var triggerCount int
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
		case "/operations/check":
			time.Sleep(40 * time.Millisecond)
			mu.Lock()
			triggerCount++
			id := triggerCount
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": id})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"finished": false})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.SetPollSleep(20 * time.Millisecond)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
				ProfileID: "prof-integrity",
			}, "operator")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	svc.StopScheduler()

	var okCount, errCount int
	for err := range errs {
		if err == nil {
			okCount++
		} else {
			errCount++
		}
	}
	if okCount != 1 || errCount != 1 {
		t.Fatalf("expected exactly 1 success and 1 rejection, got ok=%d err=%d", okCount, errCount)
	}
	mu.Lock()
	gotTriggers := triggerCount
	mu.Unlock()
	if gotTriggers != 1 {
		t.Fatalf("expected exactly 1 TriggerCheck call, got %d", gotTriggers)
	}
}

func TestIntegrityService_StopScheduler_CancelsPoller(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 77})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"finished": false})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.SetPollSleep(10 * time.Millisecond)
	svc.StartScheduler(context.Background())

	if _, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "SCHEDULER"); err != nil {
		t.Fatalf("start check failed: %v", err)
	}

	done := make(chan struct{})
	go func() {
		svc.StopScheduler()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StopScheduler did not cancel in-flight poller promptly")
	}
}

func TestIntegrityService_WebhookErrorSanitizedAndTruncated(t *testing.T) {
	longErr := "token=supersecretvalue123 " + strings.Repeat("x", 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 88})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"finished": true,
				"error":    longErr,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	msgCh := make(chan string, 1)
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if m, ok := payload["message"].(string); ok {
			msgCh <- m
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer hookSrv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.SetPollSleep(5 * time.Millisecond)
	disp := notifier.NewDispatcher("TestApp", hookSrv.URL, 5, false, 0, "")
	disp.SetWebhookConfig(notifier.WebhookConfig{Mode: "custom", URL: hookSrv.URL, TimeoutSec: 5})
	disp.EnabledWebhookAlerts = true
	svc.SetNotifier(disp)

	if _, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "SCHEDULER"); err != nil {
		t.Fatalf("start check failed: %v", err)
	}

	select {
	case msg := <-msgCh:
		if strings.Contains(msg, "supersecretvalue123") {
			t.Fatalf("webhook error leaked secret token: %s", msg)
		}
		if !strings.Contains(msg, "truncated") {
			t.Fatalf("expected long webhook error to be truncated, got len=%d", len(msg))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for webhook payload")
	}
	svc.StopScheduler()
}

func TestIntegrityService_WebhookErrorValidUTF8OnTruncation(t *testing.T) {
	// 511 ASCII bytes + multi-byte UTF-8 rune ("é" = 2 bytes) straddling byte offset 512.
	utf8Err := strings.Repeat("a", 511) + "é" + strings.Repeat("b", 100)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 89})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"finished": true,
				"error":    utf8Err,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv("ALLOW_PRIVATE_WEBHOOK_URLS", "true")
	msgCh := make(chan string, 1)
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if m, ok := payload["message"].(string); ok {
			msgCh <- m
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer hookSrv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.SetPollSleep(5 * time.Millisecond)
	disp := notifier.NewDispatcher("TestApp", hookSrv.URL, 5, false, 0, "")
	disp.SetWebhookConfig(notifier.WebhookConfig{Mode: "custom", URL: hookSrv.URL, TimeoutSec: 5})
	disp.EnabledWebhookAlerts = true
	svc.SetNotifier(disp)

	if _, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "SCHEDULER"); err != nil {
		t.Fatalf("start check failed: %v", err)
	}

	select {
	case msg := <-msgCh:
		if !utf8.ValidString(msg) {
			t.Fatalf("truncated webhook error produced invalid UTF-8: %q", msg)
		}
		if !strings.Contains(msg, "truncated") {
			t.Fatalf("expected truncated suffix, got: %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for webhook payload")
	}
	svc.StopScheduler()
}

func TestIntegrityService_RejectsStartAfterStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/config/get" {
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.StopScheduler()

	_, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator")
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("expected ErrIntegrityServiceStopped after StopScheduler, got %v", err)
	}
}

func TestIntegrityService_ForgetProfileClearsState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "local"})
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 91})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"finished": true, "output": map[string]any{"checks": 1}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	svc := newLocalIntegritySvcForURL(t, srv.URL)
	svc.SetPollSleep(5 * time.Millisecond)

	if _, err := svc.StartIntegrityCheck(context.Background(), models.IntegrityCheckRequest{
		ProfileID: "prof-integrity",
	}, "operator"); err != nil {
		t.Fatalf("start check failed: %v", err)
	}
	svc.ForgetProfile("prof-integrity")
	if _, err := svc.GetIntegrityStatus("prof-integrity"); err == nil {
		t.Fatal("expected GetIntegrityStatus to fail after ForgetProfile")
	}
	svc.StopScheduler()
}
