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
	"mobile-cache-cleanup/internal/simulator"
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
	xcode := filepath.Join(lib, "Developer", "Xcode")
	devices := filepath.Join(lib, "Developer", "CoreSimulator", "Devices")
	testDevices := filepath.Join(lib, "Developer", "XCTestDevices")
	gradle := filepath.Join(home, ".gradle")

	return []Group{
		{Name: "Flutter", Sources: []Source{
			NewFolder("Pub cache", filepath.Join(home, ".pub-cache")),
			NewFolder("Dart analysis", filepath.Join(home, ".dartServer")),
		}},
		{Name: "iOS", Sources: []Source{
			NewSimulators(devices),
			NewSimRuntimes(devices),
			NewFolderSet("Device support", []Root{
				{Label: "iOS", Path: filepath.Join(xcode, "iOS DeviceSupport")},
				{Label: "watchOS", Path: filepath.Join(xcode, "watchOS DeviceSupport")},
				{Label: "tvOS", Path: filepath.Join(xcode, "tvOS DeviceSupport")},
			}),
			NewFolder("DerivedData", filepath.Join(xcode, "DerivedData"), WithDisplayName(DerivedDataName)),
			// Archives/<date>/<name>.xcarchive. They hold the dSYMs needed to symbolicate crash reports.
			NewFolder("Archives", filepath.Join(xcode, "Archives"),
				WithDepth(2), WithDisplayName(ArchiveName), WithWarning("has dSYMs")),
			NewFolder("SwiftUI Previews", filepath.Join(xcode, "UserData", "Previews")),
			NewFolder("Swift packages", filepath.Join(lib, "Caches", "org.swift.swiftpm")),
			NewFolder("CocoaPods cache", filepath.Join(lib, "Caches", "CocoaPods")),
			NewFolder("CocoaPods home", filepath.Join(home, ".cocoapods")),
			NewFolder("Documentation", filepath.Join(xcode, "DocumentationCache")),
			NewFolder("Test devices", testDevices, WithDisplayName(simulator.DeviceNameIn(testDevices))),
			NewFolder("Simulator caches", filepath.Join(lib, "Developer", "CoreSimulator", "Caches")),
		}},
		{Name: "Android", Sources: []Source{
			NewSystemImages(p.AndroidSDK, p.AVD),
			NewEmulators(p.AVD),
			NewFolder("NDK versions", filepath.Join(p.AndroidSDK, "ndk")),
			// ~/Library/Caches/Google also holds Chrome's cache: only AndroidStudio* is ours.
			NewFolder("Studio caches", filepath.Join(lib, "Caches", "Google"), WithPrefix("AndroidStudio")),
			// Settings and logs of every Android Studio version ever installed. The newest
			// is probably the one in use: deleting its settings resets the IDE.
			NewFolderSet("Studio settings", []Root{
				{Label: "settings", Path: filepath.Join(lib, "Application Support", "Google")},
				{Label: "logs", Path: filepath.Join(lib, "Logs", "Google")},
			}, WithPrefix("AndroidStudio"), WithNewestWarning("current version")),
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
