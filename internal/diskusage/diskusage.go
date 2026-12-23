// Package diskusage measures how much disk space files and directories use.
package diskusage

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
)

// DirSize returns the disk space used by everything under root, in bytes.
// It counts allocated blocks where the platform reports them (like du),
// so sparse and compressed files are not overstated. Symlinks are not followed.
// Files that disappear or cannot be read during the walk are skipped.
func DirSize(ctx context.Context, root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == root {
				return err
			}
			// Unreadable or vanished entries are common in caches; skip them.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			// The entry vanished between listing and stat; skip it.
			return nil
		}
		total += allocatedSize(info)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("measure %s: %w", root, err)
	}
	return total, nil
}

// Format renders a byte count for humans using decimal units (kB, MB, GB),
// matching how macOS Finder reports sizes.
func Format(bytes int64) string {
	const unit = 1000
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "kMGTPE"[exp])
}
