package simulator

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Runtime is an installed simulator runtime (an iOS, watchOS, tvOS or
// visionOS version that simulators run on), as reported by
// `xcrun simctl runtime list -j`.
type Runtime struct {
	ID        string // runtime image identifier (a UUID), used to delete it
	RuntimeID string // e.g. "com.apple.CoreSimulator.SimRuntime.iOS-27-2", as in device.plist
	Platform  string // e.g. "iOS"
	Version   string // e.g. "27.2"
	Build     string // e.g. "24B8117"
	Path      string // where the image lives on disk
	State     string // e.g. "Ready"
	Size      int64  // bytes on disk
	Deletable bool
}

// ListRuntimes returns the installed simulator runtimes, largest first.
// It returns ErrNoXcode if the Xcode command line tools are missing.
func ListRuntimes(ctx context.Context) ([]Runtime, error) {
	out, err := xcrun(ctx, "simctl", "runtime", "list", "-j")
	if err != nil {
		return nil, err
	}
	return parseRuntimes(out)
}

// DeleteRuntime removes one runtime with `xcrun simctl runtime delete <id>`.
// Simulators that use it become unavailable.
func DeleteRuntime(ctx context.Context, id string) error {
	if err := validateUDID(id); err != nil {
		return err
	}
	_, err := xcrun(ctx, "simctl", "runtime", "delete", id)
	return err
}

// parseRuntimes decodes the output of `simctl runtime list -j`: an object
// keyed by image identifier.
func parseRuntimes(data []byte) ([]Runtime, error) {
	var raw map[string]struct {
		Identifier         string `json:"identifier"`
		RuntimeIdentifier  string `json:"runtimeIdentifier"`
		PlatformIdentifier string `json:"platformIdentifier"`
		Version            string `json:"version"`
		Build              string `json:"build"`
		Path               string `json:"path"`
		State              string `json:"state"`
		SizeBytes          int64  `json:"sizeBytes"`
		Deletable          bool   `json:"deletable"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse simctl runtime list: %w", err)
	}
	runtimes := make([]Runtime, 0, len(raw))
	for key, r := range raw {
		id := cmp.Or(r.Identifier, key)
		runtimes = append(runtimes, Runtime{
			ID:        id,
			RuntimeID: r.RuntimeIdentifier,
			Platform:  platformName(r.PlatformIdentifier, r.RuntimeIdentifier),
			Version:   r.Version,
			Build:     r.Build,
			Path:      r.Path,
			State:     r.State,
			Size:      r.SizeBytes,
			Deletable: r.Deletable,
		})
	}
	slices.SortFunc(runtimes, func(a, b Runtime) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.ID, b.ID))
	})
	return runtimes, nil
}

// platformName turns "com.apple.platform.iphonesimulator" into "iOS". For
// platforms it does not know, it falls back to the runtime identifier.
func platformName(platformID, runtimeID string) string {
	switch platformID {
	case "com.apple.platform.iphonesimulator":
		return "iOS"
	case "com.apple.platform.watchsimulator":
		return "watchOS"
	case "com.apple.platform.appletvsimulator":
		return "tvOS"
	case "com.apple.platform.xrsimulator":
		return "visionOS"
	}
	if s := formatRuntime(runtimeID); s != runtimeID {
		if name, _, ok := strings.Cut(s, " "); ok {
			return name
		}
	}
	return "Simulator"
}

// RuntimeUsage counts the simulator devices in dir by the runtime they use
// (keyed by runtime identifier, as in Runtime.RuntimeID). It only reads
// device.plist files and does not measure anything, so it is fast.
func RuntimeUsage(dir string) (map[string]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read simulator devices: %w", err)
	}
	usage := make(map[string]int)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := readDevicePlist(filepath.Join(dir, e.Name(), "device.plist"))
		if err != nil {
			continue
		}
		if rt := info["runtime"]; rt != "" {
			usage[rt]++
		}
	}
	return usage, nil
}
