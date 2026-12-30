package client

import (
	"context"
	"fmt"
	"time"

	"github.com/slemmercs/rclone-bisync/internal/models"
)

// ListRemoteEntries queries /operations/list and returns standardized directory entries.
func (c *RcloneClient) ListRemoteEntries(ctx context.Context, remote, path string) ([]models.RemoteDirEntry, error) {
	listing := c.ListDirectory(ctx, remote, path)
	if listing.Error != "" {
		return nil, fmt.Errorf("list directory %s:%s failed: %s", remote, path, listing.Error)
	}

	entries := make([]models.RemoteDirEntry, 0, len(listing.Items))
	for _, it := range listing.Items {
		name, _ := it["Name"].(string)
		p, _ := it["Path"].(string)
		isDir, _ := it["IsDir"].(bool)

		var modTime time.Time
		if mtStr, ok := it["ModTime"].(string); ok && mtStr != "" {
			if t, err := time.Parse(time.RFC3339Nano, mtStr); err == nil {
				modTime = t
			} else if t, err := time.Parse(time.RFC3339, mtStr); err == nil {
				modTime = t
			}
		}

		var size int64
		if f, ok := it["Size"].(float64); ok && f > 0 {
			size = int64(f)
		} else if n, ok := it["Size"].(int64); ok && n > 0 {
			size = n
		} else if n, ok := it["Size"].(int); ok && n > 0 {
			size = int64(n)
		}

		entries = append(entries, models.RemoteDirEntry{
			Name:    name,
			Path:    p,
			IsDir:   isDir,
			Size:    size,
			ModTime: modTime,
		})
	}

	return entries, nil
}
