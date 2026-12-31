package mcp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slemmercs/bisync-hub/internal/app"
	"github.com/slemmercs/bisync-hub/internal/profiles"
)

func TestMCP_ProfileEngineModeAndCopyTrigger(t *testing.T) {
	tmp := t.TempDir()
	store, err := profiles.NewStore(filepath.Join(tmp, "profiles.json"), "")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	sched := profiles.NewScheduler(store, func(ctx context.Context, p *profiles.Profile, opts profiles.SyncOptions) error {
		return nil
	})
	svc := profiles.NewService(store, nil, sched)
	container := &app.Container{ProfileService: svc}
	srv, err := NewServer(container, ServerConfig{Version: "v1.0.0-test", ReadOnly: false})
	if err != nil {
		t.Fatalf("failed to create mcp server: %v", err)
	}

	// 1. Create one_way_copy profile via MCP.
	createReq := mcp.CallToolRequest{}
	createReq.Params.Arguments = map[string]any{
		"name":        "Photos Copy",
		"remote":      "b2",
		"local_path":  filepath.Join(tmp, "photos"),
		"remote_path": "photos",
		"engine_mode": "one_way_copy",
	}
	res, err := srv.handleCreateProfile(context.Background(), createReq)
	if err != nil || res.IsError {
		t.Fatalf("expected create to succeed, got res=%+v err=%v", res, err)
	}
	txt := res.Content[0].(mcp.TextContent).Text
	var created profiles.Profile
	if err := json.Unmarshal([]byte(txt), &created); err != nil {
		t.Fatalf("failed to decode created profile: %v", err)
	}
	if created.EngineMode != profiles.EngineModeOneWayCopy {
		t.Fatalf("expected engine_mode=one_way_copy, got %q", created.EngineMode)
	}

	// 2. Reject invalid engine_mode on create.
	badReq := mcp.CallToolRequest{}
	badReq.Params.Arguments = map[string]any{
		"name":        "Bad Mode",
		"remote":      "b2",
		"local_path":  filepath.Join(tmp, "bad"),
		"engine_mode": "invalid_mode",
	}
	badRes, _ := srv.handleCreateProfile(context.Background(), badReq)
	if badRes == nil || !badRes.IsError {
		t.Fatalf("expected error for invalid engine_mode, got %+v", badRes)
	}

	// 3. Triggering sync with resync=true/force=true on one_way_copy bypasses confirmation ticket.
	trigReq := mcp.CallToolRequest{}
	trigReq.Params.Arguments = map[string]any{
		"profile_id": created.ID,
		"dry_run":    false,
		"resync":     true,
		"force":      true,
	}
	trigRes, err := srv.handleTriggerSync(context.Background(), trigReq)
	if err != nil {
		t.Fatalf("unexpected trigger_sync error: %v", err)
	}
	trigTxt := trigRes.Content[0].(mcp.TextContent).Text
	if strings.Contains(trigTxt, "confirmation_required") {
		t.Fatalf("expected no confirmation_required for one_way_copy, got %s", trigTxt)
	}
	if trigRes.IsError && !strings.Contains(trigTxt, "not active") {
		t.Fatalf("expected trigger_sync to bypass confirmation ticket on one_way_copy, got %s", trigTxt)
	}
}
