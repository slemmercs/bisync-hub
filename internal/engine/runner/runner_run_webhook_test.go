package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/notifier"
	"github.com/slemmercs/bisync-hub/internal/core/state"
)

func TestSyncRunner_EmitPreflightWebhook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	stateFile := filepath.Join(t.TempDir(), "notify.json")
	n := notifier.NewDispatcher("TestApp", srv.URL, 2, true, 1.0, "")

	r := &SyncRunner{
		Config:   &config.Config{NotificationStateFile: stateFile},
		Notifier: n,
	}

	// noNotify=true must not write cooldown state
	r.emitPreflightWebhook(context.Background(), "run-1", "low_disk_space", "Low Disk", "msg", true)
	if ns := state.LoadNotificationState(stateFile); ns.LastErrorType != "" {
		t.Fatalf("expected no notification state when noNotify=true, got %+v", ns)
	}

	// First call emits webhook and records cooldown state
	r.emitPreflightWebhook(context.Background(), "run-2", "low_disk_space", "Low Disk", "msg", false)
	ns := state.LoadNotificationState(stateFile)
	if ns.LastErrorType != "LOW_DISK_SPACE" || ns.LastErrorTimestamp == 0 {
		t.Fatalf("expected LOW_DISK_SPACE notification state, got %+v", ns)
	}
	firstTS := ns.LastErrorTimestamp

	// Immediate second call with same event must be suppressed by cooldown
	time.Sleep(10 * time.Millisecond)
	r.emitPreflightWebhook(context.Background(), "run-3", "low_disk_space", "Low Disk", "msg", false)
	ns2 := state.LoadNotificationState(stateFile)
	if ns2.LastErrorTimestamp != firstTS {
		t.Fatalf("expected cooldown to keep timestamp %v, got %v", firstTS, ns2.LastErrorTimestamp)
	}
}
