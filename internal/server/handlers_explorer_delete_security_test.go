package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slemmercs/bisync-hub/internal/models"
)

func TestHandleDeleteItem_RejectsCrossProfileTicketReplay(t *testing.T) {
	srv, defaultLocal, profileLocal := setupTestServerWithProfilesAndExplorer(t)

	defaultTarget := filepath.Join(defaultLocal, "shared.txt")
	profileTarget := filepath.Join(profileLocal, "shared.txt")
	if err := os.WriteFile(defaultTarget, []byte("default-data"), 0644); err != nil {
		t.Fatalf("write default target: %v", err)
	}
	if err := os.WriteFile(profileTarget, []byte("profile-data"), 0644); err != nil {
		t.Fatalf("write profile target: %v", err)
	}

	postDelete := func(payload models.DeleteRequest) models.DeleteResponse {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/browse/delete", bytes.NewBuffer(body))
		req.Header.Set("X-Dashboard-Request", "1")
		req.Header.Set("Origin", "http://localhost:8080")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp models.DeleteResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		return resp
	}

	// Step 1: Issue ticket bound to default profile.
	issued := postDelete(models.DeleteRequest{
		Remote:    "local",
		Path:      "shared.txt",
		IsDir:     false,
		ProfileID: "default",
	})
	if issued.Status != "confirmation_required" || issued.TicketID == "" {
		t.Fatalf("expected confirmation_required with ticket_id, got %+v", issued)
	}

	// Step 2: Replay ticket against prof_onedrive -> must be rejected.
	replayed := postDelete(models.DeleteRequest{
		Remote:            "local",
		Path:              "shared.txt",
		IsDir:             false,
		ProfileID:         "prof_onedrive",
		ConfirmationToken: issued.TicketID,
	})
	if replayed.Status != "error" || !strings.Contains(replayed.Error, "invalid or expired confirmation token") {
		t.Fatalf("expected cross-profile replay to be rejected, got %+v", replayed)
	}

	// Neither file may be deleted.
	if _, err := os.Stat(defaultTarget); err != nil {
		t.Fatalf("expected default target to remain intact: %v", err)
	}
	if _, err := os.Stat(profileTarget); err != nil {
		t.Fatalf("expected profile target to remain intact: %v", err)
	}
}

func TestHandleDeleteItem_BlocksTicketMintingOutsideAllowedRoots(t *testing.T) {
	srv, defaultLocal, profileLocal := setupTestServerWithProfilesAndExplorer(t)
	srv.Config.AllowedLocalRoots = []string{defaultLocal}

	target := filepath.Join(profileLocal, "profile_file.txt")
	body, _ := json.Marshal(models.DeleteRequest{
		Remote:    "local",
		Path:      "profile_file.txt",
		IsDir:     false,
		ProfileID: "prof_onedrive",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/browse/delete", bytes.NewBuffer(body))
	req.Header.Set("X-Dashboard-Request", "1")
	req.Header.Set("Origin", "http://localhost:8080")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	var resp models.DeleteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Status != "error" || resp.TicketID != "" {
		t.Fatalf("expected policy rejection with no ticket issued, got %+v", resp)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected profile file to remain intact: %v", err)
	}
}
