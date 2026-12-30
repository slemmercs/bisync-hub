package review

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PruneExpiredBackups removes review backups older than ttl.
func PruneExpiredBackups(backupsDir string, ttl time.Duration) (int, error) {
	if backupsDir == "" || ttl <= 0 {
		return 0, nil
	}

	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	cutoff := time.Now().Add(-ttl)
	pruned := 0

	for _, entry := range entries {
		if !entry.IsDir() || !isSafeBackupSessionName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if info.ModTime().Before(cutoff) {
			target := filepath.Join(backupsDir, entry.Name())
			if err := os.RemoveAll(target); err == nil {
				pruned++
			}
		}
	}

	return pruned, nil
}

// PruneExpiredRemoteBackups removes remote review backups older than ttl under .review_backups/ on the given remote.
// If all backup sessions are pruned and .review_backups/ is left empty, the top-level directory is purged as well.
func PruneExpiredRemoteBackups(ctx context.Context, client RemoteListingClient, remoteName string, ttl time.Duration) (int, error) {
	if client == nil || remoteName == "" || ttl <= 0 {
		return 0, nil
	}

	remoteFs := FormatRemoteFs(remoteName)
	entries, err := client.ListRemoteEntries(ctx, remoteFs, ".review_backups")
	if err != nil {
		// Directory does not exist or remote does not respond
		return 0, nil
	}

	cutoff := time.Now().Add(-ttl)
	pruned := 0
	remaining := 0

	for _, entry := range entries {
		if !entry.IsDir {
			continue
		}

		sessionID := entry.Name
		if !IsValidSessionID(sessionID) || strings.Contains(sessionID, "/") || strings.Contains(sessionID, "\\") || strings.Contains(sessionID, "..") {
			remaining++
			continue
		}
		if strings.Contains(strings.ToUpper(sessionID), "RCLONE_TEST") {
			remaining++
			continue
		}

		modTime := entry.ModTime
		if modTime.IsZero() {
			// Backend did not provide directory modtime; inspect items within session folder
			subEntries, err := client.ListRemoteEntries(ctx, remoteFs, ".review_backups/"+sessionID)
			if err == nil {
				if len(subEntries) == 0 {
					// Empty session folder - eligible for cleanup
					modTime = cutoff.Add(-time.Hour)
				} else {
					var maxSub time.Time
					for _, sub := range subEntries {
						if sub.ModTime.After(maxSub) {
							maxSub = sub.ModTime
						}
					}
					modTime = maxSub
				}
			}
		}

		if !modTime.IsZero() && modTime.Before(cutoff) {
			targetPath := ".review_backups/" + sessionID
			ok, err := client.PurgeDir(ctx, remoteFs, targetPath)
			if err == nil && ok {
				pruned++
			} else {
				remaining++
			}
		} else {
			remaining++
		}
	}

	// If all sessions have been pruned and none remain, purge the parent .review_backups folder
	if pruned > 0 && remaining == 0 {
		_, _ = client.PurgeDir(ctx, remoteFs, ".review_backups")
	}

	return pruned, nil
}

type backupSessionStat struct {
	name    string
	path    string
	modTime time.Time
	size    int64
}

func isSafeBackupSessionName(name string) bool {
	if !IsValidSessionID(name) {
		return false
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return false
	}
	return !strings.Contains(strings.ToUpper(name), "RCLONE_TEST")
}

// PruneBackupsBySize removes oldest local review backup sessions until total size is <= maxBytes.
func PruneBackupsBySize(backupsDir string, maxBytes int64) (int, error) {
	if backupsDir == "" || maxBytes <= 0 {
		return 0, nil
	}

	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	var sessions []backupSessionStat
	var totalBytes int64

	for _, entry := range entries {
		if !entry.IsDir() || !isSafeBackupSessionName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		dirPath := filepath.Join(backupsDir, entry.Name())
		var dirSize int64
		_ = filepath.Walk(dirPath, func(_ string, fi os.FileInfo, wErr error) error {
			if wErr != nil || fi == nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			if fi.Size() > 0 {
				dirSize += fi.Size()
			}
			return nil
		})
		sessions = append(sessions, backupSessionStat{
			name:    entry.Name(),
			path:    dirPath,
			modTime: info.ModTime(),
			size:    dirSize,
		})
		totalBytes += dirSize
	}

	if totalBytes <= maxBytes {
		return 0, nil
	}

	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].modTime.Equal(sessions[j].modTime) {
			return sessions[i].modTime.Before(sessions[j].modTime)
		}
		return sessions[i].name < sessions[j].name
	})

	pruned := 0
	for _, sess := range sessions {
		if totalBytes <= maxBytes {
			break
		}
		if err := os.RemoveAll(sess.path); err == nil {
			totalBytes -= sess.size
			pruned++
		}
	}

	return pruned, nil
}

func remoteDirSizeAndModTime(ctx context.Context, client RemoteListingClient, remoteFs, relPath string, depth int) (int64, time.Time) {
	if depth > maxBackupWalkDepth || ctx.Err() != nil {
		return 0, time.Time{}
	}
	entries, err := client.ListRemoteEntries(ctx, remoteFs, relPath)
	if err != nil {
		return 0, time.Time{}
	}
	var total int64
	var maxMod time.Time
	for _, e := range entries {
		if ctx.Err() != nil {
			break
		}
		if e.ModTime.After(maxMod) {
			maxMod = e.ModTime
		}
		if e.IsDir {
			subPath := e.Path
			if subPath == "" {
				subPath = relPath + "/" + e.Name
			}
			subSlash := filepath.ToSlash(subPath)
			if !strings.HasPrefix(subSlash, relPath+"/") || strings.ContainsAny(subSlash, "\\\x00") || strings.Contains(subSlash, "/../") || strings.Contains(strings.ToUpper(subSlash), "RCLONE_TEST") {
				continue
			}
			subSize, subMod := remoteDirSizeAndModTime(ctx, client, remoteFs, subSlash, depth+1)
			total += subSize
			if subMod.After(maxMod) {
				maxMod = subMod
			}
		} else if e.Size > 0 {
			total += e.Size
		}
	}
	return total, maxMod
}

// PruneRemoteBackupsBySize removes oldest remote backup sessions under .review_backups/ until total size is <= maxBytes.
// If all valid sessions are pruned and none remain, the parent .review_backups directory is purged as well.
func PruneRemoteBackupsBySize(ctx context.Context, client RemoteListingClient, remoteName string, maxBytes int64) (int, error) {
	if client == nil || remoteName == "" || maxBytes <= 0 {
		return 0, nil
	}

	remoteFs := FormatRemoteFs(remoteName)
	entries, err := client.ListRemoteEntries(ctx, remoteFs, ".review_backups")
	if err != nil {
		return 0, nil
	}

	var sessions []backupSessionStat
	var totalBytes int64
	nonPrunable := 0

	for _, entry := range entries {
		if !entry.IsDir {
			continue
		}
		sessionID := entry.Name
		if !isSafeBackupSessionName(sessionID) {
			nonPrunable++
			continue
		}
		targetPath := ".review_backups/" + sessionID
		dirSize, maxMod := remoteDirSizeAndModTime(ctx, client, remoteFs, targetPath, 0)
		modTime := entry.ModTime
		if modTime.IsZero() {
			modTime = maxMod
		}
		sessions = append(sessions, backupSessionStat{
			name:    sessionID,
			path:    targetPath,
			modTime: modTime,
			size:    dirSize,
		})
		totalBytes += dirSize
	}

	if totalBytes <= maxBytes {
		return 0, nil
	}

	sort.Slice(sessions, func(i, j int) bool {
		if !sessions[i].modTime.Equal(sessions[j].modTime) {
			return sessions[i].modTime.Before(sessions[j].modTime)
		}
		return sessions[i].name < sessions[j].name
	})

	pruned := 0
	remaining := nonPrunable
	for _, sess := range sessions {
		if totalBytes <= maxBytes {
			remaining++
			continue
		}
		ok, err := client.PurgeDir(ctx, remoteFs, sess.path)
		if err == nil && ok {
			totalBytes -= sess.size
			pruned++
		} else {
			remaining++
		}
	}

	if pruned > 0 && remaining == 0 {
		_, _ = client.PurgeDir(ctx, remoteFs, ".review_backups")
	}

	return pruned, nil
}
