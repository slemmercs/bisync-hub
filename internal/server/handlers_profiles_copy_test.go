package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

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

	// 2. Never-synced profile can switch engine_mode WITHOUT confirm_mode_transition.
	updUnsyncedBody, _ := json.Marshal(map[string]any{
		"name":        "Base Bisync",
		"remote":      "gdrive",
		"remote_path": "Backup/Photos",
		"local_path":  filepath.Join(tmp, "base"),
		"engine_mode": "one_way_copy",
		"enabled":     true,
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updUnsyncedBody))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK switching never-synced profile without confirmation, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Once synced (LastSync != nil), switching engine_mode WITHOUT confirm_mode_transition returns 409.
	now := time.Now().UTC()
	if err := svc.Store().UpdateStateFunc("p_base", func(st *profiles.OperationalState) {
		st.LastSync = &now
	}); err != nil {
		t.Fatalf("failed to seed LastSync: %v", err)
	}
	updSyncedNoConfirm, _ := json.Marshal(map[string]any{
		"name":        "Base Bisync",
		"remote":      "gdrive",
		"remote_path": "Backup/Photos",
		"local_path":  filepath.Join(tmp, "base"),
		"engine_mode": "bisync",
		"enabled":     true,
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updSyncedNoConfirm))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict switching synced profile without confirmation, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != "mode_transition_confirmation_required" {
		t.Fatalf("expected mode_transition_confirmation_required code, got %+v", errResp)
	}

	// 4. Updating engine_mode WITH confirm_mode_transition: true succeeds and keeps it as one_way_copy.
	updConfirmBody, _ := json.Marshal(map[string]any{
		"name":                    "Base Bisync",
		"remote":                  "gdrive",
		"remote_path":             "Backup/Photos",
		"local_path":              filepath.Join(tmp, "base"),
		"engine_mode":             "bisync",
		"enabled":                 true,
		"confirm_mode_transition": true,
		"reason":                  "switch back to bisync",
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updConfirmBody))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with confirm_mode_transition, got %d: %s", rec.Code, rec.Body.String())
	}

	// Switch back to one_way_copy to test resync-gate bypass.
	updBackCopy, _ := json.Marshal(map[string]any{
		"name":                    "Base Bisync",
		"remote":                  "gdrive",
		"remote_path":             "Backup/Photos",
		"local_path":              filepath.Join(tmp, "base"),
		"engine_mode":             "one_way_copy",
		"enabled":                 true,
		"confirm_mode_transition": true,
	})
	req = httptest.NewRequest(http.MethodPut, "/api/profiles/p_base", bytes.NewReader(updBackCopy))
	req.SetPathValue("id", "p_base")
	rec = httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK switching back to copy, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Never-synced one_way_copy profile bypasses requires_resync gate.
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

	// 6. Never-synced one_way_copy profile also bypasses requires_resync gate on POST /api/action.
	if err := svc.Store().UpdateStateFunc("p_base", func(st *profiles.OperationalState) {
		st.LastSync = nil
	}); err != nil {
		t.Fatalf("failed to clear LastSync: %v", err)
	}
	actionBody, _ := json.Marshal(map[string]any{
		"action":     "start_sync",
		"profile_id": "p_base",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/action", bytes.NewReader(actionBody))
	rec = httptest.NewRecorder()
	s.handleAction(rec, req)
	var actionResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &actionResp)
	if actionResp["requires_resync"] == true || actionResp["status"] == "requires_resync" {
		t.Fatalf("expected POST /api/action start_sync on never-synced one_way_copy profile to bypass requires_resync gate, got %+v", actionResp)
	}
	waitForProfileIdle(t, svc, "p_base")
}

func TestHandleUpdateProfile_ZeroLastSyncAllowedWithoutConfirm(t *testing.T) {
	// SEC-P2-01: A persisted zero time.Time{} must not be treated as a sync baseline.
	s, svc := setupTestServerWithProfiles(t)
	tmp := t.TempDir()

	base := &profiles.Profile{
		ID:         "p_zero_ts",
		Name:       "Zero Timestamp Profile",
		Remote:     "gdrive",
		RemotePath: "ZeroTS/Photos",
		LocalPath:  filepath.Join(tmp, "zero"),
		EngineMode: profiles.EngineModeBisync,
		Enabled:    true,
	}
	if _, err := svc.Create(context.Background(), base); err != nil {
		t.Fatalf("failed to create profile: %v", err)
	}
	if err := svc.Store().UpdateStateFunc("p_zero_ts", func(st *profiles.OperationalState) {
		zero := time.Time{}
		st.LastSync = &zero
	}); err != nil {
		t.Fatalf("failed to set zero LastSync: %v", err)
	}

	updBody, _ := json.Marshal(map[string]any{
		"name":        "Zero Timestamp Profile",
		"remote":      "gdrive",
		"remote_path": "ZeroTS/Photos",
		"local_path":  filepath.Join(tmp, "zero"),
		"engine_mode": "one_way_copy",
		"enabled":     true,
	})
	req := httptest.NewRequest(http.MethodPut, "/api/profiles/p_zero_ts", bytes.NewReader(updBody))
	req.SetPathValue("id", "p_zero_ts")
	rec := httptest.NewRecorder()
	s.handleUpdateProfile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK switching profile with zero LastSync without confirmation, got %d: %s", rec.Code, rec.Body.String())
	}
}
