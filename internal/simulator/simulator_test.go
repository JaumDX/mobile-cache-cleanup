package simulator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>UDID</key>
	<string>%s</string>
	<key>isDeleted</key>
	<false/>
	<key>name</key>
	<string>%s</string>
	<key>runtime</key>
	<string>%s</string>
	<key>state</key>
	<integer>%d</integer>
</dict>
</plist>
`

func writeDevice(t *testing.T, root, udid, name, runtime string, state, dataBytes int) {
	t.Helper()
	dir := filepath.Join(root, udid, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := fmt.Appendf(nil, plistTemplate, udid, name, runtime, state)
	if err := os.WriteFile(filepath.Join(root, udid, "device.plist"), plist, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob"), make([]byte, dataBytes), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	root := t.TempDir()
	writeDevice(t, root, "AAA", "iPhone 17", "com.apple.CoreSimulator.SimRuntime.iOS-26-0", 3, 16*1024)
	writeDevice(t, root, "BBB", "iPad Air", "com.apple.CoreSimulator.SimRuntime.iOS-18-2", 1, 256*1024)
	// A folder without device.plist must still be listed.
	if err := os.Mkdir(filepath.Join(root, "CCC"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Stray files in the devices folder are ignored.
	if err := os.WriteFile(filepath.Join(root, "device_set.plist"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Scan(context.Background(), root)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Scan returned %d devices, want 3", len(got))
	}
	if got[0].UDID != "BBB" || got[0].Name != "iPad Air" || got[0].Runtime != "iOS 18.2" {
		t.Errorf("largest device = %+v, want BBB / iPad Air / iOS 18.2", got[0])
	}
	if got[0].Booted {
		t.Errorf("BBB (state 1) reported as booted")
	}
	if got[1].UDID != "AAA" || !got[1].Booted {
		t.Errorf("second device = %+v, want AAA, booted", got[1])
	}
	if got[2].UDID != "CCC" || got[2].Name != "" {
		t.Errorf("third device = %+v, want CCC with no name", got[2])
	}
	for _, d := range got {
		if d.Err != nil {
			t.Errorf("device %s: unexpected error %v", d.UDID, d.Err)
		}
	}
}

func TestScanMissingDir(t *testing.T) {
	if _, err := Scan(context.Background(), filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("Scan on missing dir: want error, got nil")
	}
}

func TestFormatRuntime(t *testing.T) {
	tests := []struct{ in, want string }{
		{"com.apple.CoreSimulator.SimRuntime.iOS-26-0", "iOS 26.0"},
		{"com.apple.CoreSimulator.SimRuntime.watchOS-27-0", "watchOS 27.0"},
		{"com.apple.CoreSimulator.SimRuntime.xrOS-2-1-1", "xrOS 2.1.1"},
		{"something.else", "something.else"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := formatRuntime(tt.in); got != tt.want {
			t.Errorf("formatRuntime(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDeviceNameIn(t *testing.T) {
	root := t.TempDir()
	writeDevice(t, root, "AAA", "iPhone 17 Clone 1", "com.apple.CoreSimulator.SimRuntime.iOS-26-0", 1, 10)
	name := DeviceNameIn(root)
	if got := name("AAA"); got != "iPhone 17 Clone 1 (iOS 26.0)" {
		t.Errorf("name(AAA) = %q", got)
	}
	if got := name("MISSING"); got != "MISSING" {
		t.Errorf("name(MISSING) = %q, want the UDID", got)
	}
}
