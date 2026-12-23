// Package diskusage measures how much disk space files and directories use.
package diskusage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
)

// DirSize returns the disk space used by everything under root, in bytes.
// It counts allocated blocks where the platform reports them (like du),
// so sparse and compressed files are not overstated. Symlinks are not followed.
// Files that disappear or cannot be read during the walk are skipped.
//
// Subfolders are measured in parallel, which matters for caches made of
// hundreds of thousands of small files, like the Dart analysis cache.
func DirSize(ctx context.Context, root string) (int64, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return 0, fmt.Errorf("measure %s: %w", root, err)
	}
	if !info.IsDir() {
		return allocatedSize(info), nil
	}

	var total atomic.Int64
	total.Add(allocatedSize(info))
	var wg sync.WaitGroup
	workers := make(chan struct{}, runtime.NumCPU())

	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return // unreadable or vanished folders are common in caches; skip them
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return
			}
			info, err := e.Info()
			if err != nil {
				continue // vanished between listing and stat
			}
			total.Add(allocatedSize(info))
			if !e.IsDir() { // symlinks to folders are not folders here, so they are not followed
				continue
			}
			sub := filepath.Join(dir, e.Name())
			select {
			case workers <- struct{}{}:
				wg.Go(func() {
					defer func() { <-workers }()
					walk(sub)
				})
			default:
				walk(sub) // all workers busy: do it on this goroutine
			}
		}
	}
	walk(root)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return 0, fmt.Errorf("measure %s: %w", root, err)
	}
	return total.Load(), nil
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
