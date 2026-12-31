package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/profiles"
)

func TestHandleProfile_CopyCollisionAndModeTransition(t *testing.T) {
	s, svc := setupTestServerWithProfiles(t)
	tmp := t.TempDir()

	// Seed an active bisync profile.
	base := &profiles.Profile{
		ID:         "p_base",
		Name:       "Base Bisync",
		Remote:     "gdrive",
		RemotePath: "Backup/Photos",
		LocalPath:  filepath.Join(tmp, "base"),
		EngineMode: profiles.EngineModeBisync,
		Enabled:    true,
	}
	if _, err := svc.Create(context.Background(), base); err != nil {
		t.Fatalf("failed to create base profile: %v", err)
	}

	// 1. Creating a one_way_copy profile with the same destination returns 409 Conflict.
	dupBody, _ := json.Marshal(map[string]any{
		"id":          "p_dup",
		"name":        "Dup Copy",
		"remote":      "gdrive:",
		"remote_path": "/Backup/Photos/",
		"local_path":  filepath.Join(tmp, "dup"),
		"engine_mode": "one_way_copy",
		"enabled":     true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/profiles", bytes.NewReader(dupBody))
	rec := httptest.NewRecorder()
	s.handleCreateProfile(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on destination collision, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Updating engine_mode without confirm_mode_transition returns 409 with code.
	updBody, _ := json.Marshal(map[string]any{
		"name":        "Base Bisync",
		"remote":      "gdrive",
		"remote_path": "Backup/Photos",
		"local_path":  filepath.Join(tmp, "base"),
		"engine_mode": "one_way_copy",
		"enabled":     true,
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updBody))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict without confirm_mode_transition, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "mode_transition_confirmation_required" {
		t.Fatalf("expected mode_transition_confirmation_required code, got %+v", errResp)
	}

	// 3. Updating engine_mode WITH confirm_mode_transition: true succeeds.
	updConfirmBody, _ := json.Marshal(map[string]any{
		"name":                    "Base Bisync",
		"remote":                  "gdrive",
		"remote_path":             "Backup/Photos",
		"local_path":              filepath.Join(tmp, "base"),
		"engine_mode":             "one_way_copy",
		"enabled":                 true,
		"confirm_mode_transition": true,
		"reason":                  "switch to copy",
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updConfirmBody))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with confirm_mode_transition, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Never-synced one_way_copy profile bypasses requires_resync gate.
	req = httptest.NewRequest(http.MethodPost, "/api/profiles/p_base/sync", bytes.NewReader([]byte(`{}`)))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleProfileSync(rec, req)
	var syncResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &syncResp)
	if syncResp["requires_resync"] == true || syncResp["status"] == "requires_resync" {
		t.Fatalf("expected one_way_copy profile to bypass requires_resync gate, got %+v", syncResp)
	}
	waitForProfileIdle(t, svc, "p_base")
}
