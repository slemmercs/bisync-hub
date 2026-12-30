package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/slemmercs/rclone-bisync/internal/core/client"
)

func TestDeleteItem_RemoteDir_NilCanaryFailsClosed(t *testing.T) {
	var purgeCalled atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/operations/purge") {
			purgeCalled.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	svc := &ExplorerService{
		Client: client.NewRcloneClient(srv.URL, "", ""),
		Canary: nil,
	}

	resp, err := svc.DeleteItem(context.Background(), "gdrive", "folder", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "error" || !strings.Contains(resp.Error, "canary") {
		t.Fatalf("expected fail-closed canary error, got %+v", resp)
	}
	if purgeCalled.Load() {
		t.Fatalf("PurgeDir must not be called when Canary service is nil")
	}
}

func TestDeleteItem_RemoteFile_SetsRemoteField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	svc := &ExplorerService{
		Client: client.NewRcloneClient(srv.URL, "", ""),
	}

	resp, err := svc.DeleteItem(context.Background(), "gdrive", "docs/report.pdf", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "success" {
		t.Fatalf("expected success, got %+v", resp)
	}
	if resp.Remote != "gdrive" {
		t.Fatalf("expected Remote='gdrive', got %q", resp.Remote)
	}
	if resp.Path != "docs/report.pdf" {
		t.Fatalf("expected Path='docs/report.pdf', got %q", resp.Path)
	}
}
