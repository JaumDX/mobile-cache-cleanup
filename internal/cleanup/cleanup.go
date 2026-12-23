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

// Group is a set of sources that belong to one platform, such as iOS.
type Group struct {
	Name    string
	Sources []Source
}

// Paths are the machine-specific folders Defaults needs.
type Paths struct {
	Home       string // the user's home folder
	AndroidSDK string // the Android SDK, see android.SDKDir
	AVD        string // the Android emulator definitions, see android.AVDDir
}

// Defaults returns the locations the tool looks after, grouped by platform
// in the order they are shown.
func Defaults(p Paths) []Group {
	home := p.Home
	lib := filepath.Join(home, "Library")
	gradle := filepath.Join(home, ".gradle")
	devices := filepath.Join(lib, "Developer", "CoreSimulator", "Devices")
	return []Group{
		{Name: "Flutter", Sources: []Source{
			NewFolder("Pub cache", filepath.Join(home, ".pub-cache")),
		}},
		{Name: "iOS", Sources: []Source{
			NewSimulators(devices),
			NewSimRuntimes(devices),
			NewFolder("DerivedData", filepath.Join(lib, "Developer", "Xcode", "DerivedData"), WithDisplayName(DerivedDataName)),
			NewFolder("SwiftUI Previews", filepath.Join(lib, "Developer", "Xcode", "UserData", "Previews")),
			NewFolder("CocoaPods cache", filepath.Join(lib, "Caches", "CocoaPods")),
			NewFolder("CocoaPods home", filepath.Join(home, ".cocoapods")),
		}},
		{Name: "Android", Sources: []Source{
			// ~/Library/Caches/Google also holds Chrome's cache: only AndroidStudio* is ours.
			NewSystemImages(p.AndroidSDK, p.AVD),
			NewFolder("Android Studio", filepath.Join(lib, "Caches", "Google"), WithPrefix("AndroidStudio")),
			NewFolder("Gradle caches", filepath.Join(gradle, "caches")),
			NewFolder("Gradle wrapper", filepath.Join(gradle, "wrapper", "dists")),
			NewFolder("Gradle daemon", filepath.Join(gradle, "daemon")),
		}},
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
