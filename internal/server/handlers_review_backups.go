package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/slemmercs/bisync-hub/internal/engine/review"
	"github.com/slemmercs/bisync-hub/internal/models"
	"github.com/slemmercs/bisync-hub/internal/services"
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
	sessionID := strings.TrimSpace(req.SessionID)
	if !isSafeSessionID(sessionID) || sessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid session_id"})
		return
	}
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "local" && side != "remote" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "side must be 'local' or 'remote'"})
		return
	}
	relPath := strings.TrimSpace(req.RelPath)
	if relPath == "" || review.IsUnsafeBackupRelPath(relPath) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or forbidden rel_path"})
		return
	}
	targetPath := strings.TrimSpace(req.TargetPath)
	if targetPath == "" {
		targetPath = relPath
	} else if review.IsUnsafeBackupRelPath(targetPath) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or forbidden target_path"})
		return
	}

	profileID := strings.TrimSpace(r.URL.Query().Get("profile_id"))
	ticketParams := map[string]string{
		"session_id":           sessionID,
		"side":                 side,
		"rel_path":             relPath,
		"target_path":          targetPath,
		"touch_mod_time":       strconv.FormatBool(req.TouchModTime),
		"mirror_to_both_sides": strconv.FormatBool(req.MirrorToBothSides),
		"profile_id":           profileID,
	}

	if req.ConfirmationToken == "" {
		ticket := s.getTicketManager().CreateTicket("review:restore_backup", sessionID, ticketParams)
		writeJSON(w, http.StatusOK, models.RestoreBackupResponse{
			Status:     "confirmation_required",
			Message:    "Restoring a review backup writes to local and/or remote storage and requires confirmation.",
			TicketID:   ticket.ID,
			Token:      ticket.ID,
			ExpiresAt:  ticket.ExpiresAt.Format(time.RFC3339),
			TTLSeconds: int(time.Until(ticket.ExpiresAt).Seconds()),
		})
		return
	}

	if _, err := s.getTicketManager().ConsumeTicket(req.ConfirmationToken, "review:restore_backup", sessionID, ticketParams); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid or expired confirmation token: " + err.Error()})
		return
	}

	req.SessionID = sessionID
	req.Side = side
	req.RelPath = relPath
	req.TargetPath = targetPath

	resp, err := s.ReviewService.RestoreBackup(r.Context(), profileID, "USER", req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": services.SanitizeBackupError(err)})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
