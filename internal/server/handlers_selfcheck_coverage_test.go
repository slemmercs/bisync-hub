package server

import (
	"context"
	"embed"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/services"
)

func TestSelfCheckHandlers_OptionsAndExportGuards(t *testing.T) {
	cfg := &config.Config{BaseDir: t.TempDir()}
	srv := NewServer(cfg, nil, embed.FS{})
	srv.TelemetryService = services.NewTelemetryService(cfg, client.NewRcloneClient("http://127.0.0.1:1", "", ""))

	// selfCheckOptions wires DaemonPing returning error when daemon unreachable
	opts := srv.selfCheckOptions(cfg, true)
	if opts.DaemonPing == nil {
		t.Fatal("expected DaemonPing to be populated")
	}
	if err := opts.DaemonPing(context.Background()); err == nil {
		t.Fatal("expected DaemonPing error when daemon is unreachable")
	}

	// Export returns 429 when already busy
	srv.selfCheckBusy.Store(true)
	recBusy := httptest.NewRecorder()
	srv.handleSelfCheckExport(recBusy, httptest.NewRequest(http.MethodPost, "/api/selfcheck/export?offline=true", nil))
	if recBusy.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when selfCheckBusy=true, got %d", recBusy.Code)
	}
	srv.selfCheckBusy.Store(false)

	// Export returns 503 when config is nil
	srvNilCfg := &Server{}
	recNil := httptest.NewRecorder()
	srvNilCfg.handleSelfCheckExport(recNil, httptest.NewRequest(http.MethodPost, "/api/selfcheck/export", nil))
	if recNil.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when config is nil, got %d", recNil.Code)
	}

	// handleSelfCheck offline returns 200
	recOK := httptest.NewRecorder()
	srv.handleSelfCheck(recOK, httptest.NewRequest(http.MethodGet, "/api/selfcheck?offline=true", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 from offline selfcheck, got %d", recOK.Code)
	}
}
