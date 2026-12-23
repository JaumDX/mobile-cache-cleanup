package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mobile-cache-cleanup/internal/android"
	"mobile-cache-cleanup/internal/simulator"
)

// SimRuntimes is the Source for installed simulator runtimes (iOS, watchOS,
// ...). They live in system-managed storage, so they are listed and deleted
// through `xcrun simctl runtime`, never by touching files.
type SimRuntimes struct {
	devicesDir string // to count which simulators use each runtime
}

// NewSimRuntimes returns the Source for simulator runtimes. devicesDir is the
// CoreSimulator devices folder, used to warn about runtimes still in use.
func NewSimRuntimes(devicesDir string) *SimRuntimes {
	return &SimRuntimes{devicesDir: devicesDir}
}

// Name implements Source.
func (s *SimRuntimes) Name() string { return "Runtimes" }

// Path implements Source. Runtimes have no single folder; this says where they come from.
func (s *SimRuntimes) Path() string { return "managed by Xcode (xcrun simctl runtime list)" }

// Scan implements Source. It reports ErrNotFound when Xcode is not installed.
func (s *SimRuntimes) Scan(ctx context.Context) ([]Item, error) {
	runtimes, err := simulator.ListRuntimes(ctx)
	if errors.Is(err, simulator.ErrNoXcode) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	usage, _ := simulator.RuntimeUsage(s.devicesDir) // no devices folder means no usage

	items := make([]Item, 0, len(runtimes))
	for _, rt := range runtimes {
		it := Item{
			ID:     rt.ID,
			Name:   strings.TrimSpace(fmt.Sprintf("%s %s", rt.Platform, rt.Version)),
			Detail: "build " + rt.Build,
			Path:   rt.Path,
			Size:   rt.Size,
		}
		switch n := usage[rt.RuntimeID]; {
		case !rt.Deletable:
			it.Warning = "not deletable"
		case n == 1:
			it.Warning = "used by 1 simulator"
		case n > 1:
			it.Warning = fmt.Sprintf("used by %d simulators", n)
		}
		items = append(items, it)
	}
	sortBySize(items)
	return items, nil
}

// Delete implements Source.
func (s *SimRuntimes) Delete(ctx context.Context, it Item) error {
	return simulator.DeleteRuntime(ctx, it.ID)
}

// SystemImages is the Source for Android emulator system images in the SDK's
// system-images folder. Each image is a folder three levels down
// (<api>/<tag>/<abi>); deleting one removes that folder, which is all the
// SDK manager does when uninstalling it.
type SystemImages struct {
	root   string // <sdk>/system-images
	avdDir string // to count which emulators use each image
}

// NewSystemImages returns the Source for the system images in sdkDir.
// avdDir is the emulator (AVD) folder, used to warn about images in use.
func NewSystemImages(sdkDir, avdDir string) *SystemImages {
	return &SystemImages{root: filepath.Join(filepath.Clean(sdkDir), "system-images"), avdDir: avdDir}
}

// Name implements Source.
func (s *SystemImages) Name() string { return "System images" }

// Path implements Source.
func (s *SystemImages) Path() string { return s.root }

// Scan implements Source.
func (s *SystemImages) Scan(ctx context.Context) ([]Item, error) {
	if _, err := os.Stat(s.root); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check %s: %w", s.root, err)
	}
	images, err := android.ListSystemImages(s.root)
	if err != nil {
		return nil, fmt.Errorf("list system images: %w", err)
	}
	usage, _ := android.AVDUsage(s.avdDir) // no AVD folder means no usage

	items := make([]Item, 0, len(images))
	for _, img := range images {
		it := Item{ID: img.Rel, Name: img.Name(), Detail: img.ABI, Path: img.Path}
		switch n := usage[img.Rel]; {
		case n == 1:
			it.Warning = "used by 1 emulator"
		case n > 1:
			it.Warning = fmt.Sprintf("used by %d emulators", n)
		}
		items = append(items, it)
	}
	if err := measure(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// Delete implements Source. It only removes a folder exactly three levels
// below system-images, then removes its parent folders if they are left empty.
func (s *SystemImages) Delete(ctx context.Context, it Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.checkImage(it.Path); err != nil {
		return err
	}
	if err := os.RemoveAll(it.Path); err != nil {
		return fmt.Errorf("delete %s: %w", it.Path, err)
	}
	// os.Remove only removes empty folders, so this never deletes another image.
	tag := filepath.Dir(it.Path)
	_ = os.Remove(tag)
	_ = os.Remove(filepath.Dir(tag))
	return nil
}

// checkImage makes sure path is <root>/<api>/<tag>/<abi> and nothing else.
func (s *SystemImages) checkImage(path string) error {
	clean := filepath.Clean(path)
	rel, err := filepath.Rel(s.root, clean)
	parts := strings.Split(rel, string(filepath.Separator))
	if !filepath.IsAbs(clean) || err != nil || len(parts) != 3 || slices.Contains(parts, "..") || slices.Contains(parts, ".") {
		return fmt.Errorf("refusing to delete %q: not a system image in %s", path, s.root)
	}
	return nil
}
