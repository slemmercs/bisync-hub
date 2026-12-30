package review

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

func sortBackupItemsNewestFirst(items []models.ReviewBackupItem) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].ModTime.Equal(items[j].ModTime) {
			return items[i].ModTime.After(items[j].ModTime)
		}
		if items[i].SessionID != items[j].SessionID {
			return items[i].SessionID > items[j].SessionID
		}
		return items[i].RelPath < items[j].RelPath
	})
}

const (
	maxBackupWalkDepth = 16
	maxBackupWalkItems = 5000
)

// IsUnsafeBackupRelPath reports whether rel is empty, absolute, contains backslashes,
// NUL bytes, parent traversal segments, or references the RCLONE_TEST canary file.
func IsUnsafeBackupRelPath(rel string) bool {
	if rel == "" || strings.ContainsAny(rel, "\\\x00") {
		return true
	}
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "..") || strings.Contains(clean, "/../") {
		return true
	}
	return strings.Contains(strings.ToUpper(clean), "RCLONE_TEST")
}

// ListLocalBackups enumerates backed-up files inside local review backup sessions.
// Invalid session IDs, symlinks, and RCLONE_TEST canary paths are excluded.
func ListLocalBackups(backupsDir string) ([]models.ReviewBackupItem, int64, error) {
	if backupsDir == "" {
		return nil, 0, nil
	}

	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	var items []models.ReviewBackupItem
	var totalBytes int64

	for _, entry := range entries {
		if !entry.IsDir() || !isSafeBackupSessionName(entry.Name()) {
			continue
		}
		sessionID := entry.Name()
		sessionRoot := filepath.Join(backupsDir, sessionID)

		_ = filepath.Walk(sessionRoot, func(path string, fi os.FileInfo, wErr error) error {
			if len(items) >= maxBackupWalkItems {
				return filepath.SkipAll
			}
			if wErr != nil || fi == nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			rel, err := filepath.Rel(sessionRoot, path)
			if err != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if IsUnsafeBackupRelPath(relSlash) {
				return nil
			}
			size := fi.Size()
			if size < 0 {
				size = 0
			}
			items = append(items, models.ReviewBackupItem{
				SessionID: sessionID,
				Side:      "local",
				RelPath:   relSlash,
				Size:      size,
				ModTime:   fi.ModTime(),
			})
			totalBytes += size
			return nil
		})
	}

	sortBackupItemsNewestFirst(items)
	return items, totalBytes, nil
}

func walkRemoteBackupItems(ctx context.Context, client RemoteListingClient, remoteFs, sessionID, sessionPrefix, currentDir string, depth int, out *[]models.ReviewBackupItem, total *int64) {
	if depth > maxBackupWalkDepth || len(*out) >= maxBackupWalkItems || ctx.Err() != nil {
		return
	}
	entries, err := client.ListRemoteEntries(ctx, remoteFs, currentDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if len(*out) >= maxBackupWalkItems || ctx.Err() != nil {
			return
		}
		if strings.Contains(strings.ToUpper(e.Name), "RCLONE_TEST") {
			continue
		}
		fullPath := e.Path
		if fullPath == "" {
			fullPath = currentDir + "/" + e.Name
		}
		fullSlash := filepath.ToSlash(fullPath)
		if !strings.HasPrefix(fullSlash, currentDir+"/") {
			continue
		}
		relSlash := strings.TrimPrefix(fullSlash, sessionPrefix+"/")
		if IsUnsafeBackupRelPath(relSlash) {
			continue
		}
		if e.IsDir {
			walkRemoteBackupItems(ctx, client, remoteFs, sessionID, sessionPrefix, fullSlash, depth+1, out, total)
			continue
		}
		size := e.Size
		if size < 0 {
			size = 0
		}
		*out = append(*out, models.ReviewBackupItem{
			SessionID: sessionID,
			Side:      "remote",
			RelPath:   relSlash,
			Size:      size,
			ModTime:   e.ModTime,
		})
		*total += size
	}
}

// ListRemoteBackups enumerates backed-up files inside remote .review_backups sessions.
func ListRemoteBackups(ctx context.Context, client RemoteListingClient, remoteName string) ([]models.ReviewBackupItem, int64, error) {
	if client == nil || remoteName == "" {
		return nil, 0, nil
	}

	remoteFs := FormatRemoteFs(remoteName)
	entries, err := client.ListRemoteEntries(ctx, remoteFs, ".review_backups")
	if err != nil {
		return nil, 0, nil
	}

	var items []models.ReviewBackupItem
	var totalBytes int64

	for _, entry := range entries {
		if !entry.IsDir || !isSafeBackupSessionName(entry.Name) {
			continue
		}
		sessionID := entry.Name
		prefix := ".review_backups/" + sessionID
		walkRemoteBackupItems(ctx, client, remoteFs, sessionID, prefix, prefix, 0, &items, &totalBytes)
	}

	sortBackupItemsNewestFirst(items)
	return items, totalBytes, nil
}

// CopyLocalFileInRoots atomically copies srcRel from srcRoot to dstRel inside dstRoot using
// os.Root confinement so neither reads nor writes can escape their respective root directories.
// It never creates a hardlink, preserving backup inode timestamps when touchModTime is enabled.
func CopyLocalFileInRoots(srcRoot, srcRel, dstRoot, dstRel string, touchModTime bool) error {
	if srcRoot == "" || srcRel == "" || dstRoot == "" || dstRel == "" {
		return fmt.Errorf("source and destination paths must not be empty")
	}

	sr, err := os.OpenRoot(srcRoot)
	if err != nil {
		return err
	}
	defer sr.Close()

	in, err := sr.Open(filepath.FromSlash(srcRel))
	if err != nil {
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("source path is a directory")
	}

	dr, err := os.OpenRoot(dstRoot)
	if err != nil {
		return err
	}
	defer dr.Close()

	dstRelClean := filepath.FromSlash(dstRel)
	dstDir := filepath.Dir(dstRelClean)
	if dstDir != "." {
		if err := dr.MkdirAll(dstDir, 0750); err != nil {
			return err
		}
	}

	var randBuf [8]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		return err
	}
	tmpName := filepath.Base(dstRelClean) + ".tmp." + hex.EncodeToString(randBuf[:])
	tmpRel := tmpName
	if dstDir != "." {
		tmpRel = filepath.Join(dstDir, tmpName)
	}

	out, err := dr.OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if err := out.Chmod(info.Mode().Perm()); err != nil {
		_ = out.Close()
		_ = dr.Remove(tmpRel)
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = dr.Remove(tmpRel)
		return err
	}
	if err := out.Close(); err != nil {
		_ = dr.Remove(tmpRel)
		return err
	}

	if err := dr.Rename(tmpRel, dstRelClean); err != nil {
		_ = dr.Remove(tmpRel)
		return err
	}

	if touchModTime {
		now := time.Now()
		if err := dr.Chtimes(dstRelClean, now, now); err != nil {
			return err
		}
	}

	return nil
}

// CopyLocalFileNoHardlink atomically copies bytes from src to dst without creating a hardlink,
// ensuring backup inode timestamps are never mutated when touchModTime is enabled.
func CopyLocalFileNoHardlink(src, dst string, touchModTime bool) error {
	if src == "" || dst == "" {
		return fmt.Errorf("source and destination paths must not be empty")
	}
	dstDir := filepath.Dir(dst)
	if err := os.MkdirAll(dstDir, 0750); err != nil {
		return err
	}
	return CopyLocalFileInRoots(filepath.Dir(src), filepath.Base(src), dstDir, filepath.Base(dst), touchModTime)
}
