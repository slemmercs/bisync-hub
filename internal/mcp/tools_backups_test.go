package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slemmercs/rclone-bisync/internal/app"
	"github.com/slemmercs/rclone-bisync/internal/config"
	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/services"
)

func newTestBackupMCPServer(t *testing.T, readOnly bool) (*Server, string, string) {
	t.Helper()
	root := t.TempDir()
	localDir := filepath.Join(root, "local")
	backupsDir := filepath.Join(root, "review_backups")
	if err := os.MkdirAll(localDir, 0750); err != nil {
		t.Fatal(err)
	}
	sessDir := filepath.Join(backupsDir, "rev-2026-01")
	if err := os.MkdirAll(sessDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "note.txt"), []byte("backup-content"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		LocalPath:             localDir,
		ReviewBackupsDir:      backupsDir,
		ReviewBackupTTLHours:  48,
		ReviewBackupMaxSizeMB: 50,
	}
	ctr := &app.Container{
		Config: cfg,
		ReviewService: &services.ReviewService{
			Config: cfg,
		},
	}

	srv, err := NewServer(ctr, ServerConfig{ReadOnly: readOnly})
	if err != nil {
		t.Fatal(err)
	}
	return srv, localDir, backupsDir
}

func TestListReviewBackups_ReturnsLocalEntries(t *testing.T) {
	srv, _, _ := newTestBackupMCPServer(t, true)

	res, err := srv.handleListReviewBackups(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res.IsError {
		t.Fatalf("expected success, got error: %+v", res.Content)
	}

	text := res.Content[0].(mcp.TextContent).Text
	var parsed models.ReviewBackupListResponse
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(parsed.Items) != 1 || parsed.Items[0].RelPath != "note.txt" {
		t.Fatalf("unexpected items: %+v", parsed.Items)
	}
}

func TestRestoreReviewBackup_ReadOnlyRejected(t *testing.T) {
	srv, _, _ := newTestBackupMCPServer(t, true)
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{
		"session_id": "rev-2026-01",
		"side":       "local",
		"rel_path":   "note.txt",
	}
	res, err := srv.handleRestoreReviewBackup(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected error in read-only mode")
	}
}

func TestRestoreReviewBackup_ConfirmationGateAndExecute(t *testing.T) {
	srv, localDir, _ := newTestBackupMCPServer(t, false)

	baseArgs := map[string]any{
		"session_id":     "rev-2026-01",
		"side":           "local",
		"rel_path":       "note.txt",
		"target_path":    "restored/note.txt",
		"touch_mod_time": true,
	}

	// Phase 1: without confirmation_token -> confirmation_required
	req1 := mcp.CallToolRequest{}
	req1.Params.Arguments = baseArgs
	res1, err := srv.handleRestoreReviewBackup(context.Background(), req1)
	if err != nil || res1.IsError {
		t.Fatalf("expected confirmation_required, got err=%v res=%+v", err, res1)
	}
	var gate map[string]any
	if err := json.Unmarshal([]byte(res1.Content[0].(mcp.TextContent).Text), &gate); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if gate["status"] != "confirmation_required" {
		t.Fatalf("expected confirmation_required, got %v", gate["status"])
	}
	token, _ := gate["token"].(string)
	if token == "" {
		t.Fatalf("expected non-empty confirmation token")
	}

	// Mismatched param must fail
	mismatchArgs := map[string]any{
		"session_id":         "rev-2026-01",
		"side":               "local",
		"rel_path":           "note.txt",
		"target_path":        "other/note.txt",
		"touch_mod_time":     true,
		"confirmation_token": token,
	}
	reqMismatch := mcp.CallToolRequest{}
	reqMismatch.Params.Arguments = mismatchArgs
	resMismatch, err := srv.handleRestoreReviewBackup(context.Background(), reqMismatch)
	if err != nil || !resMismatch.IsError {
		t.Fatalf("expected mismatched token rejection")
	}

	// Phase 2: valid token -> executes restore
	execArgs := map[string]any{
		"session_id":         "rev-2026-01",
		"side":               "local",
		"rel_path":           "note.txt",
		"target_path":        "restored/note.txt",
		"touch_mod_time":     true,
		"confirmation_token": token,
	}
	req2 := mcp.CallToolRequest{}
	req2.Params.Arguments = execArgs
	res2, err := srv.handleRestoreReviewBackup(context.Background(), req2)
	if err != nil || res2.IsError {
		t.Fatalf("expected restore success, got err=%v res=%+v", err, res2)
	}

	got, err := os.ReadFile(filepath.Join(localDir, "restored", "note.txt"))
	if err != nil {
		t.Fatalf("restored file missing: %v", err)
	}
	if string(got) != "backup-content" {
		t.Fatalf("unexpected content: %q", string(got))
	}

	// Replay must fail (single-use ticket)
	resReplay, err := srv.handleRestoreReviewBackup(context.Background(), req2)
	if err != nil || !resReplay.IsError {
		t.Fatalf("expected replayed confirmation token to be rejected")
	}
}

func TestRestoreReviewBackup_RejectsCanaryAndTraversal(t *testing.T) {
	srv, _, _ := newTestBackupMCPServer(t, false)
	cases := []map[string]any{
		{"session_id": "../evil", "side": "local", "rel_path": "note.txt"},
		{"session_id": "rev-2026-01", "side": "local", "rel_path": "RCLONE_TEST"},
		{"session_id": "rev-2026-01", "side": "local", "rel_path": "..\\secret.txt"},
		{"session_id": "rev-2026-01", "side": "local", "rel_path": "note.txt", "target_path": "RCLONE_TEST"},
	}
	for _, args := range cases {
		req := mcp.CallToolRequest{}
		req.Params.Arguments = args
		res, err := srv.handleRestoreReviewBackup(context.Background(), req)
		if err != nil || !res.IsError {
			t.Fatalf("expected rejection for args %+v", args)
		}
	}
}

func TestRestoreReviewBackup_CanonicalizesEmptyTargetAndSanitizesNotExist(t *testing.T) {
	srv, localDir, _ := newTestBackupMCPServer(t, false)

	// Phase 1 with empty target_path
	req1 := mcp.CallToolRequest{}
	req1.Params.Arguments = map[string]any{
		"session_id": "rev-2026-01",
		"side":       "local",
		"rel_path":   "note.txt",
	}
	res1, err := srv.handleRestoreReviewBackup(context.Background(), req1)
	if err != nil || res1.IsError {
		t.Fatalf("expected confirmation_required, got err=%v res=%+v", err, res1)
	}
	var gate map[string]any
	if err := json.Unmarshal([]byte(res1.Content[0].(mcp.TextContent).Text), &gate); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	token, _ := gate["token"].(string)

	// Phase 2 with explicit target_path equal to rel_path must succeed
	req2 := mcp.CallToolRequest{}
	req2.Params.Arguments = map[string]any{
		"session_id":         "rev-2026-01",
		"side":               "local",
		"rel_path":           "note.txt",
		"target_path":        "note.txt",
		"confirmation_token": token,
	}
	res2, err := srv.handleRestoreReviewBackup(context.Background(), req2)
	if err != nil || res2.IsError {
		t.Fatalf("expected canonicalized target_path restore success, got err=%v res=%+v", err, res2)
	}
	if _, err := os.Stat(filepath.Join(localDir, "note.txt")); err != nil {
		t.Fatalf("expected restored file at localDir/note.txt: %v", err)
	}

	// Missing file error must NOT leak localDir path
	miss1 := mcp.CallToolRequest{}
	miss1.Params.Arguments = map[string]any{
		"session_id": "rev-2026-01",
		"side":       "local",
		"rel_path":   "missing.txt",
	}
	resM1, _ := srv.handleRestoreReviewBackup(context.Background(), miss1)
	var gateM map[string]any
	_ = json.Unmarshal([]byte(resM1.Content[0].(mcp.TextContent).Text), &gateM)
	miss2 := mcp.CallToolRequest{}
	miss2.Params.Arguments = map[string]any{
		"session_id":         "rev-2026-01",
		"side":               "local",
		"rel_path":           "missing.txt",
		"confirmation_token": gateM["token"],
	}
	resM2, err := srv.handleRestoreReviewBackup(context.Background(), miss2)
	if err != nil || !resM2.IsError {
		t.Fatalf("expected error for missing file")
	}
	msg := resM2.Content[0].(mcp.TextContent).Text
	if msg != "failed to restore review backup: backup file not found" {
		t.Fatalf("expected sanitized error message, got: %q", msg)
	}
}
