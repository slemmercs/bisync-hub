package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/slemmercs/bisync-hub/internal/config"
)

func TestServer_SecurityHeaders(t *testing.T) {
	frontendFS := fstest.MapFS{
		"dashboard/frontend/dist/index.html": &fstest.MapFile{
			Data: []byte("<!DOCTYPE html><html><head></head><body><div id=\"app\"></div></body></html>"),
		},
	}
	srv := NewServer(&config.Config{}, nil, frontendFS)

	// SPA route should include baseline headers + self-hosted CSP
	reqSPA := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSPA.Host = "localhost:8080"
	recSPA := httptest.NewRecorder()
	srv.ServeHTTP(recSPA, reqSPA)

	if recSPA.Code != http.StatusOK {
		t.Fatalf("expected 200 for SPA root, got %d", recSPA.Code)
	}
	if got := recSPA.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q; want nosniff", got)
	}
	if got := recSPA.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q; want DENY", got)
	}
	if got := recSPA.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q; want no-referrer", got)
	}
	csp := recSPA.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("unexpected SPA CSP: %q", csp)
	}

	// API route should include baseline security headers
	reqAPI := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	reqAPI.Host = "localhost:8080"
	recAPI := httptest.NewRecorder()
	srv.ServeHTTP(recAPI, reqAPI)

	if got := recAPI.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("API X-Content-Type-Options = %q; want nosniff", got)
	}
	if got := recAPI.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("API X-Frame-Options = %q; want DENY", got)
	}
	if got := recAPI.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("API Referrer-Policy = %q; want no-referrer", got)
	}
}
