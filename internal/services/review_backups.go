package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/audit"
	"github.com/slemmercs/rclone-bisync/internal/engine/review"
	"github.com/slemmercs/rclone-bisync/internal/models"
)

// SanitizeBackupError maps low-level filesystem/context errors to client-safe messages
// without exposing host paths.
func SanitizeBackupError(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "backup file not found"
	case errors.Is(err, os.ErrPermission):
		return "backup access denied"
	case errors.Is(err, context.DeadlineExceeded):
		return "backup restore timed out"
	default:
		return err.Error()
	}
}

func (s *ReviewService) resolveBackupPathsAndPolicy(profileID string) (localPath, remotePath, conflictResolve string) {
	conflictResolve = "newer"
	if s.Config != nil {
		localPath = s.Config.LocalPath
		remotePath = s.Config.RemotePath
	}
	if s.Profiles != nil && profileID != "" {
		if p, err := s.Profiles.Get(profileID); err == nil && p != nil {
			if p.LocalPath != "" {
				localPath = p.LocalPath
			}
			if target := p.FullRemoteTarget(); target != "" {
				remotePath = target
			}
			if p.Flags.ConflictResolve != nil && strings.TrimSpace(*p.Flags.ConflictResolve) != "" {
				conflictResolve = strings.TrimSpace(*p.Flags.ConflictResolve)
			}
		}
	}
	return localPath, remotePath, conflictResolve
}

// ListBackups enumerates local and remote .review_backups entries along with retention and conflict policy metadata.
func (s *ReviewService) ListBackups(ctx context.Context, profileID string) (*models.ReviewBackupListResponse, error) {
	_, remotePath, conflictResolve := s.resolveBackupPathsAndPolicy(profileID)

	resp := &models.ReviewBackupListResponse{
		Items:           []models.ReviewBackupItem{},
		ConflictResolve: conflictResolve,
	}
	if s.Config != nil {
		resp.RetentionTTLHours = s.Config.ReviewBackupTTLHours
		resp.RetentionMaxSizeMB = s.Config.ReviewBackupMaxSizeMB
	}

	localItems, localTotal, err := review.ListLocalBackups(s.backupsDirPath())
	if err != nil {
		return nil, fmt.Errorf("failed listing local backups: %w", err)
	}
	resp.Items = append(resp.Items, localItems...)
	resp.LocalTotalBytes = localTotal

	if s.Client != nil && remotePath != "" {
		if remoteItems, remoteTotal, err := review.ListRemoteBackups(ctx, s.Client, remotePath); err == nil {
			resp.Items = append(resp.Items, remoteItems...)
			resp.RemoteTotalBytes = remoteTotal
		}
	}

	sort.Slice(resp.Items, func(i, j int) bool {
		if !resp.Items[i].ModTime.Equal(resp.Items[j].ModTime) {
			return resp.Items[i].ModTime.After(resp.Items[j].ModTime)
		}
		if resp.Items[i].SessionID != resp.Items[j].SessionID {
			return resp.Items[i].SessionID > resp.Items[j].SessionID
		}
		return resp.Items[i].RelPath < resp.Items[j].RelPath
	})

	return resp, nil
}

// RestoreBackup safely restores a single file from local or remote .review_backups.
// It rejects invalid session IDs, path traversal, and RCLONE_TEST canary paths.
func (s *ReviewService) RestoreBackup(ctx context.Context, profileID, actor string, req models.RestoreBackupRequest) (*models.RestoreBackupResponse, error) {
	if !review.IsValidSessionID(req.SessionID) {
		return nil, fmt.Errorf("invalid session_id: %q", req.SessionID)
	}
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "local" && side != "remote" {
		return nil, fmt.Errorf("invalid side %q: must be 'local' or 'remote'", req.Side)
	}
	rawRel := strings.TrimSpace(req.RelPath)
	if review.IsUnsafeBackupRelPath(rawRel) {
		return nil, fmt.Errorf("invalid rel_path: %q", req.RelPath)
	}
	relPath := filepath.ToSlash(rawRel)

	rawTarget := strings.TrimSpace(req.TargetPath)
	targetRel := relPath
	if rawTarget != "" {
		if review.IsUnsafeBackupRelPath(rawTarget) {
			return nil, fmt.Errorf("invalid target_path: %q", req.TargetPath)
		}
		targetRel = filepath.ToSlash(rawTarget)
	}

	localPath, remotePath, conflictResolve := s.resolveBackupPathsAndPolicy(profileID)
	if localPath == "" {
		return nil, fmt.Errorf("local path is not configured")
	}

	if _, err := review.ResolveSafePath(localPath, targetRel); err != nil {
		return nil, fmt.Errorf("invalid target_path: %w", err)
	}

	mirrored := false
	switch side {
	case "local":
		sessionRoot := filepath.Join(s.backupsDirPath(), req.SessionID)
		if _, err := review.ResolveSafePath(sessionRoot, relPath); err != nil {
			return nil, fmt.Errorf("invalid backup rel_path: %w", err)
		}
		if err := review.CopyLocalFileInRoots(sessionRoot, relPath, localPath, targetRel, req.TouchModTime); err != nil {
			return nil, fmt.Errorf("failed restoring local backup: %w", err)
		}
		if req.MirrorToBothSides {
			if s.Client == nil || remotePath == "" {
				return nil, fmt.Errorf("restored locally, but remote client or remote path is not configured for mirroring")
			}
			localFs := review.FormatRemoteFs(localPath)
			remoteFs := review.FormatRemoteFs(remotePath)
			ok, err := s.Client.CopyFile(ctx, localFs, targetRel, remoteFs, targetRel)
			if err != nil {
				return nil, fmt.Errorf("restored locally, but failed mirroring to remote: %w", err)
			}
			if !ok {
				return nil, fmt.Errorf("restored locally, but failed mirroring to remote: copy returned false")
			}
			mirrored = true
		}

	case "remote":
		if s.Client == nil || remotePath == "" {
			return nil, fmt.Errorf("remote client or remote path is not configured")
		}
		cleanRel := filepath.ToSlash(filepath.Clean(relPath))
		if cleanRel == "." || strings.HasPrefix(cleanRel, "/") || strings.HasPrefix(cleanRel, "..") || strings.Contains(cleanRel, "/../") {
			return nil, fmt.Errorf("invalid remote rel_path: %q", req.RelPath)
		}
		backupRemotePath := fmt.Sprintf(".review_backups/%s/%s", req.SessionID, cleanRel)
		if err := review.RestoreRemoteBackup(ctx, s.Client, remotePath, backupRemotePath, targetRel, false); err != nil {
			return nil, err
		}
		if req.MirrorToBothSides {
			localFs := review.FormatRemoteFs(localPath)
			remoteFs := review.FormatRemoteFs(remotePath)
			ok, err := s.Client.CopyFile(ctx, remoteFs, targetRel, localFs, targetRel)
			if err != nil {
				return nil, fmt.Errorf("restored remotely, but failed mirroring to local: %w", err)
			}
			if !ok {
				return nil, fmt.Errorf("restored remotely, but failed mirroring to local: copy returned false")
			}
			if req.TouchModTime {
				root, err := os.OpenRoot(localPath)
				if err != nil {
					return nil, fmt.Errorf("mirrored to local, but failed opening local root: %w", err)
				}
				defer root.Close()
				now := time.Now()
				if err := root.Chtimes(filepath.FromSlash(targetRel), now, now); err != nil {
					return nil, fmt.Errorf("mirrored to local, but failed updating modification time: %w", err)
				}
			}
			mirrored = true
		}
	}

	if s.Audit != nil {
		if actor == "" {
			actor = "USER"
		}
		auditProfile := profileID
		if auditProfile == "" {
			auditProfile = remotePath
		}
		_, _ = s.Audit.RecordEvent(auditProfile, audit.ActionReviewBackupRestored, actor, map[string]any{
			"session_id":       req.SessionID,
			"side":             side,
			"rel_path":         relPath,
			"restored_path":    targetRel,
			"mirrored":         mirrored,
			"touch_mod_time":   req.TouchModTime,
			"conflict_resolve": conflictResolve,
		})
	}

	return &models.RestoreBackupResponse{
		RestoredPath:    targetRel,
		Mirrored:        mirrored,
		Side:            side,
		SessionID:       req.SessionID,
		ConflictResolve: conflictResolve,
		TouchModTime:    req.TouchModTime,
	}, nil
}
