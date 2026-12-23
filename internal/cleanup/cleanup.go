// Package cleanup defines the cache locations the tool can clean and the
// items inside them. Each location is a Source; the TUI only talks to Sources.
package cleanup

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"mobile-cache-cleanup/internal/diskusage"
)

// ErrNotFound is returned by Source.Scan when the location does not exist
// on this machine. It is not a failure: there is simply nothing to clean.
var ErrNotFound = errors.New("not found")

// Item is one deletable thing inside a Source: a simulator, a DerivedData
// folder, a cached pod, and so on.
type Item struct {
	ID      string    // unique within its Source
	Name    string    // what the user sees
	Detail  string    // extra context, e.g. "iOS 27.2" or "modified 3 days ago"
	Warning string    // non-empty if deleting it may fail or hurt, e.g. "running"
	Path    string    // absolute path on disk
	ModTime time.Time // zero if unknown
	Size    int64     // bytes on disk
	Err     error     // set if the size could not be measured
}

// Source is a cache location that can be scanned and cleaned.
type Source interface {
	// Name is the short label shown in the category list.
	Name() string
	// Path is the root folder this source looks after.
	Path() string
	// Scan lists the items in the source, largest first, with their sizes.
	// It returns ErrNotFound if the root folder does not exist.
	Scan(ctx context.Context) ([]Item, error)
	// Delete removes one item that Scan returned.
	Delete(ctx context.Context, it Item) error
}

// Defaults returns the sources the tool looks after, rooted at home,
// in the order they are shown.
func Defaults(home string) []Source {
	lib := filepath.Join(home, "Library")
	return []Source{
		NewSimulators(filepath.Join(lib, "Developer", "CoreSimulator", "Devices")),
		NewFolder("DerivedData", filepath.Join(lib, "Developer", "Xcode", "DerivedData"), DerivedDataName),
		NewFolder("SwiftUI Previews", filepath.Join(lib, "Developer", "Xcode", "UserData", "Previews"), nil),
		NewFolder("CocoaPods cache", filepath.Join(lib, "Caches", "CocoaPods"), nil),
		NewFolder("CocoaPods home", filepath.Join(home, ".cocoapods"), nil),
	}
}

// measure fills in the Size of every item concurrently, then sorts the items
// largest first.
func measure(ctx context.Context, items []Item) error {
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for i := range items {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			items[i].Size, items[i].Err = diskusage.DirSize(ctx, items[i].Path)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	sortBySize(items)
	return nil
}

func sortBySize(items []Item) {
	slices.SortFunc(items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.Name, b.Name))
	})
}
