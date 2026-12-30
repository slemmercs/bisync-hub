package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slemmercs/rclone-bisync/internal/engine/review"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

func (s *Server) registerBackupTools() {
	s.mcpServer.AddTool(
		mcp.NewTool("bisync_list_review_backups",
			mcp.WithDescription("List local and remote .review_backups snapshot entries along with retention and conflict policy metadata"),
			mcp.WithString("profile_id", mcp.Description("Optional profile ID to resolve local/remote paths and conflict policy")),
		),
		s.handleListReviewBackups,
	)

	s.mcpServer.AddTool(
		mcp.NewTool("bisync_restore_review_backup",
			mcp.WithDescription("Safely restore a single backed-up file from local or remote .review_backups (two-phase confirmation required)"),
			mcp.WithString("session_id", mcp.Required(), mcp.Description("Backup session ID containing the file")),
			mcp.WithString("side", mcp.Required(), mcp.Description("Backup side: 'local' or 'remote'")),
			mcp.WithString("rel_path", mcp.Required(), mcp.Description("Relative path of the file inside the backup session")),
			mcp.WithString("target_path", mcp.Description("Optional relative destination path (defaults to rel_path)")),
			mcp.WithBoolean("touch_mod_time", mcp.DefaultBool(false), mcp.Description("Touch local modification time to now after restore (recommended for conflict_resolve=newer)")),
			mcp.WithBoolean("mirror_to_both_sides", mcp.DefaultBool(false), mcp.Description("Mirror the restored file to both local and remote sides")),
			mcp.WithString("profile_id", mcp.Description("Optional profile ID to scope paths and audit record")),
			mcp.WithString("confirmation_token", mcp.Description("Confirmation token returned by previous invocation")),
		),
		s.handleRestoreReviewBackup,
	)
}

func (s *Server) handleListReviewBackups(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.container == nil || s.container.ReviewService == nil {
		return mcp.NewToolResultError("ReviewService is not initialized"), nil
	}
	profileID := strings.TrimSpace(req.GetString("profile_id", ""))
	resp, err := s.container.ReviewService.ListBackups(ctx, profileID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to list review backups: %v", err)), nil
	}
	return jsonResult(resp)
}

func (s *Server) handleRestoreReviewBackup(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.cfg.ReadOnly {
		return mcp.NewToolResultError("operation rejected: MCP server is running in read-only mode"), nil
	}
	if s.container == nil || s.container.ReviewService == nil {
		return mcp.NewToolResultError("ReviewService is not initialized"), nil
	}

	sessionID, err := req.RequireString("session_id")
	if err != nil || !review.IsValidSessionID(sessionID) || strings.ContainsAny(sessionID, "/\\\x00") || strings.Contains(sessionID, "..") {
		return mcp.NewToolResultError("invalid or missing session_id"), nil
	}

	sideRaw, err := req.RequireString("side")
	side := strings.ToLower(strings.TrimSpace(sideRaw))
	if err != nil || (side != "local" && side != "remote") {
		return mcp.NewToolResultError("invalid side: must be 'local' or 'remote'"), nil
	}

	relPath, err := req.RequireString("rel_path")
	relPath = strings.TrimSpace(relPath)
	if err != nil || relPath == "" || strings.ContainsAny(relPath, "\\\x00") {
		return mcp.NewToolResultError("invalid or missing rel_path"), nil
	}
	if strings.Contains(strings.ToUpper(relPath), "RCLONE_TEST") {
		return mcp.NewToolResultError("refusing to restore RCLONE_TEST canary file"), nil
	}

	targetPath := strings.TrimSpace(req.GetString("target_path", ""))
	if strings.ContainsAny(targetPath, "\\\x00") {
		return mcp.NewToolResultError("invalid target_path"), nil
	}
	if strings.Contains(strings.ToUpper(targetPath), "RCLONE_TEST") {
		return mcp.NewToolResultError("refusing to overwrite RCLONE_TEST canary file"), nil
	}
	if targetPath == "" {
		targetPath = relPath
	}

	touchModTime := req.GetBool("touch_mod_time", false)
	mirrorBoth := req.GetBool("mirror_to_both_sides", false)
	profileID := strings.TrimSpace(req.GetString("profile_id", ""))
	token := req.GetString("confirmation_token", "")

	ticketParams := map[string]string{
		"session_id":           sessionID,
		"side":                 side,
		"rel_path":             relPath,
		"target_path":          targetPath,
		"touch_mod_time":       fmt.Sprintf("%t", touchModTime),
		"mirror_to_both_sides": fmt.Sprintf("%t", mirrorBoth),
		"profile_id":           profileID,
	}

	if token == "" {
		ticket := s.tickets.CreateTicket("restore_review_backup", sessionID, ticketParams)
		return jsonResult(map[string]any{
			"status":       "confirmation_required",
			"message":      "Restoring a review backup writes to local and/or remote storage and requires confirmation.",
			"ticket_id":    ticket.ID,
			"token":        ticket.ID,
			"expires_at":   ticket.ExpiresAt,
			"ttl_seconds":  int(time.Until(ticket.ExpiresAt).Seconds()),
			"instructions": "Call bisync_restore_review_backup with confirmation_token set to the provided token to execute.",
		})
	}

	if _, err := s.tickets.ConsumeTicket(token, "restore_review_backup", sessionID, ticketParams); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("invalid or expired confirmation token: %v", err)), nil
	}

	resp, err := s.container.ReviewService.RestoreBackup(ctx, profileID, "AGENT", models.RestoreBackupRequest{
		SessionID:         sessionID,
		Side:              side,
		RelPath:           relPath,
		TargetPath:        targetPath,
		TouchModTime:      touchModTime,
		MirrorToBothSides: mirrorBoth,
	})
	if err != nil {
		msg := err.Error()
		switch {
		case errors.Is(err, os.ErrNotExist):
			msg = "backup file not found"
		case errors.Is(err, os.ErrPermission):
			msg = "backup access denied"
		case errors.Is(err, context.DeadlineExceeded):
			msg = "backup restore timed out"
		}
		return mcp.NewToolResultError(fmt.Sprintf("failed to restore review backup: %s", msg)), nil
	}

	return jsonResult(resp)
}
