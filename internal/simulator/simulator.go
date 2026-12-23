// Package simulator finds Xcode simulator devices and measures their disk usage.
package simulator

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"mobile-cache-cleanup/internal/diskusage"
)

// Device is one simulator device folder under CoreSimulator/Devices.
type Device struct {
	UDID    string
	Name    string // e.g. "iPhone 17 Pro"; empty if device.plist is unreadable
	Runtime string // e.g. "iOS 26.0"
	Booted  bool   // the simulator is currently running
	Path    string
	Size    int64 // bytes on disk
	Err     error // set if the size could not be measured
}

// stateBooted is the CoreSimulator device state value for a running simulator.
const stateBooted = "3"

// Scan lists every device folder in dir, reads its device.plist and measures its size.
// Devices are returned largest first. Sizes are measured concurrently.
func Scan(ctx context.Context, dir string) ([]Device, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read simulator devices: %w", err)
	}

	var devices []Device
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		d := Device{UDID: e.Name(), Path: path}
		if info, err := readDevicePlist(filepath.Join(path, "device.plist")); err == nil {
			d.Name = info["name"]
			d.Runtime = formatRuntime(info["runtime"])
			d.Booted = info["state"] == stateBooted
		}
		devices = append(devices, d)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for i := range devices {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			devices[i].Size, devices[i].Err = diskusage.DirSize(ctx, devices[i].Path)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	slices.SortFunc(devices, func(a, b Device) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.Name, b.Name))
	})
	return devices, nil
}

// readDevicePlist reads the top-level string and integer values of an XML property list.
// device.plist is a flat dict, so a full plist decoder is not needed.
func readDevicePlist(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	values := make(map[string]string)
	dec := xml.NewDecoder(f)
	var key string
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return values, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			// depth 2 is the top-level <dict>; its children sit at depth 3.
			if depth != 3 {
				continue
			}
			var text string
			if err := dec.DecodeElement(&text, &t); err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
			depth--
			if t.Name.Local == "key" {
				key = text
			} else if key != "" {
				if t.Name.Local == "string" || t.Name.Local == "integer" {
					values[key] = text
				}
				key = ""
			}
		case xml.EndElement:
			depth--
		}
	}
}

// formatRuntime turns "com.apple.CoreSimulator.SimRuntime.iOS-26-0" into "iOS 26.0".
func formatRuntime(id string) string {
	const prefix = "com.apple.CoreSimulator.SimRuntime."
	s, ok := strings.CutPrefix(id, prefix)
	if !ok {
		return id
	}
	platform, version, ok := strings.Cut(s, "-")
	if !ok {
		return s
	}
	return platform + " " + strings.ReplaceAll(version, "-", ".")
}

// DeviceNameIn returns a function that names the device folder with the given
// UDID in dir from its device.plist, e.g. "iPhone 17 Pro (iOS 26.0)". It falls
// back to the UDID. Use it for device sets other than the default one, such
// as XCTestDevices.
func DeviceNameIn(dir string) func(udid string) string {
	return func(udid string) string {
		info, err := readDevicePlist(filepath.Join(dir, udid, "device.plist"))
		if err != nil || info["name"] == "" {
			return udid
		}
		if rt := formatRuntime(info["runtime"]); rt != "" {
			return fmt.Sprintf("%s (%s)", info["name"], rt)
		}
		return info["name"]
	}
}
