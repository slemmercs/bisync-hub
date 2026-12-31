package mcp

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

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slemmercs/bisync-hub/internal/app"
	"github.com/slemmercs/bisync-hub/internal/config"
	"github.com/slemmercs/bisync-hub/internal/core/client"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/profiles"
	"github.com/slemmercs/bisync-hub/internal/services"
)

func TestIntegrityTools_VerifyAndSimulate(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	_ = os.MkdirAll(dataDir, 0750)
	_ = os.WriteFile(filepath.Join(dataDir, "photo.jpg"), []byte("jpg data"), 0600)
	_ = os.WriteFile(filepath.Join(dataDir, "temp.log"), []byte("log data"), 0600)

	// Mock Rclone RC API Server
	rcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/operations/check":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 99})
		case "/job/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"finished": true,
				"success":  true,
				"error":    "",
			})
		case "/config/get":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "drive"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	}))
	defer rcServer.Close()

	rcClient := client.NewRcloneClient(rcServer.URL, "", "")
	cfg := &config.Config{BaseDir: tmpDir}

	pStore, _ := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	profSvc := profiles.NewService(pStore, nil, nil)
	_, err := profSvc.Create(context.Background(), &profiles.Profile{
		ID:         "prof-mcp-verify",
		Name:       "MCP Verify Test",
		Remote:     "drive",
		RemotePath: "backup",
		LocalPath:  dataDir,
	})
	if err != nil {
		t.Fatalf("failed to create profile: %v", err)
	}

	integritySvc := services.NewIntegrityService(cfg, rcClient, nil, profSvc, nil)
	integritySvc.SetPollSleep(10 * time.Millisecond)

	filterSvc := services.NewFilterSimulatorService(cfg, rcClient, nil, profSvc, nil)

	ctr := &app.Container{
		Config:                 cfg,
		Client:                 rcClient,
		ProfileService:         profSvc,
		IntegrityService:       integritySvc,
		FilterSimulatorService: filterSvc,
	}

	srv, err := NewServer(ctr, ServerConfig{
		Version:  "v1.0.0-test",
		ReadOnly: false,
	})
	if err != nil {
		t.Fatalf("failed to create MCP server: %v", err)
	}

	// 1. bisync_verify_integrity (start)
	res, err := callMCP(srv.handleVerifyIntegrity, map[string]any{
		"profile_id": "prof-mcp-verify",
		"action":     "start",
		"download":   false,
		"one_way":    true,
	})
	if err != nil || res.IsError {
		t.Fatalf("verify start failed: %v, res: %+v", err, res)
	}
	var checkRes models.IntegrityCheckResult
	_ = json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &checkRes)
	if checkRes.ProfileID != "prof-mcp-verify" || checkRes.JobID != 99 {
		t.Errorf("unexpected check result: %+v", checkRes)
	}

	// 2. bisync_verify_integrity (status)
	res, err = callMCP(srv.handleVerifyIntegrity, map[string]any{
		"profile_id": "prof-mcp-verify",
		"action":     "status",
	})
	if err != nil || res.IsError {
		t.Fatalf("verify status failed: %v, res: %+v", err, res)
	}

	// 3. bisync_simulate_filters
	res, err = callMCP(srv.handleSimulateFilters, map[string]any{
		"profile_id":   "prof-mcp-verify",
		"filter_rules": []any{"+ *.jpg", "- *.log"},
	})
	if err != nil || res.IsError {
		t.Fatalf("filter simulation failed: %v, res: %+v", err, res)
	}
	var simRes models.FilterSimulationResponse
	_ = json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &simRes)
	if !simRes.Valid || simRes.IncludedCount != 1 || simRes.ExcludedCount != 1 {
		t.Errorf("unexpected simulation response: %+v", simRes)
	}
}

func TestHandleVerifyIntegrity_ReadOnlyBlocksNonStatus(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	_ = os.MkdirAll(dataDir, 0750)

	checkCalled := false
	rcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/operations/check" {
			checkCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"jobid": 42})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "drive"})
	}))
	defer rcServer.Close()

	rcClient := client.NewRcloneClient(rcServer.URL, "", "")
	cfg := &config.Config{BaseDir: tmpDir}
	pStore, _ := profiles.NewStore(filepath.Join(tmpDir, "profiles.json"), "")
	profSvc := profiles.NewService(pStore, nil, nil)
	_, err := profSvc.Create(context.Background(), &profiles.Profile{
		ID:         "prof-ro",
		Name:       "RO Profile",
		Remote:     "drive",
		RemotePath: "backup",
		LocalPath:  dataDir,
	})
	if err != nil {
		t.Fatalf("failed to create profile: %v", err)
	}

	integritySvc := services.NewIntegrityService(cfg, rcClient, nil, profSvc, nil)
	ctr := &app.Container{
		Config:           cfg,
		Client:           rcClient,
		ProfileService:   profSvc,
		IntegrityService: integritySvc,
	}

	srv, err := NewServer(ctr, ServerConfig{Version: "v1.0.0-test", ReadOnly: true})
	if err != nil {
		t.Fatalf("failed to create MCP server: %v", err)
	}

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{name: "default_action_start", args: map[string]any{"profile_id": "prof-ro"}},
		{name: "explicit_start", args: map[string]any{"profile_id": "prof-ro", "action": "start"}},
		{name: "unknown_action", args: map[string]any{"profile_id": "prof-ro", "action": "force_check"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := callMCP(srv.handleVerifyIntegrity, tc.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !res.IsError {
				t.Fatalf("expected read-only rejection for %s, got: %+v", tc.name, res)
			}
		})
	}

	if checkCalled {
		t.Fatalf("expected /operations/check not to be called in read-only mode")
	}

	// action='status' must bypass the read-only guard and reach GetIntegrityStatus.
	statusRes, err := callMCP(srv.handleVerifyIntegrity, map[string]any{
		"profile_id": "prof-ro",
		"action":     "status",
	})
	if err != nil {
		t.Fatalf("unexpected error on status: %v", err)
	}
	if len(statusRes.Content) > 0 {
		if tc, ok := statusRes.Content[0].(mcp.TextContent); ok && strings.Contains(tc.Text, "read-only mode") {
			t.Fatalf("expected action='status' not to be blocked by read-only mode, got: %s", tc.Text)
		}
	}
}
