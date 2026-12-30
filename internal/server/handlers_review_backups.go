package server

import (
	"net/http"
	"strings"

	"github.com/slemmercs/rclone-bisync/internal/models"
	"github.com/slemmercs/rclone-bisync/internal/services"
)

func (s *Server) handleReviewBackupsList(w http.ResponseWriter, r *http.Request) {
	if s.ReviewService == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ReviewService not initialized"})
		return
	}
	profileID := strings.TrimSpace(r.URL.Query().Get("profile_id"))
	resp, err := s.ReviewService.ListBackups(r.Context(), profileID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list review backups"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleReviewBackupRestore(w http.ResponseWriter, r *http.Request) {
	if s.ReviewService == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "ReviewService not initialized"})
		return
	}
	var req models.RestoreBackupRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid request body: " + err.Error()})
		return
	}
	if !isSafeSessionID(req.SessionID) || strings.TrimSpace(req.SessionID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid session_id"})
		return
	}
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "local" && side != "remote" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "side must be 'local' or 'remote'"})
		return
	}
	if strings.TrimSpace(req.RelPath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rel_path is required"})
		return
	}
	profileID := strings.TrimSpace(r.URL.Query().Get("profile_id"))
	resp, err := s.ReviewService.RestoreBackup(r.Context(), profileID, "USER", req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": services.SanitizeBackupError(err)})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
