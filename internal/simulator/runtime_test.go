package simulator

import (
	"os"
	"path/filepath"
	"testing"
)

// Trimmed output of `xcrun simctl runtime list -j`.
const runtimeListJSON = `{
  "B6AB7048-FBA5-4E2A-AF6B-EDD6742F4B9F" : {
    "build" : "24B8117",
    "deletable" : true,
    "identifier" : "B6AB7048-FBA5-4E2A-AF6B-EDD6742F4B9F",
    "kind" : "Patchable Cryptex Disk Image",
    "path" : "\/System\/Library\/AssetsV2\/com_apple_MobileAsset_iOSSimulatorRuntime\/a.asset\/AssetData",
    "platformIdentifier" : "com.apple.platform.iphonesimulator",
    "runtimeIdentifier" : "com.apple.CoreSimulator.SimRuntime.iOS-27-2",
    "sizeBytes" : 8315434484,
    "state" : "Ready",
    "version" : "27.2"
  },
  "F9DA10EF-A61E-487A-8499-C8EDE77567E7" : {
    "build" : "24R362",
    "deletable" : false,
    "identifier" : "F9DA10EF-A61E-487A-8499-C8EDE77567E7",
    "path" : "\/System\/Library\/AssetsV2\/com_apple_MobileAsset_watchOSSimulatorRuntime\/b.asset\/AssetData",
    "platformIdentifier" : "com.apple.platform.watchsimulator",
    "runtimeIdentifier" : "com.apple.CoreSimulator.SimRuntime.watchOS-27-0",
    "sizeBytes" : 3814435665,
    "state" : "Ready",
    "version" : "27.0"
  }
}`

func TestParseRuntimes(t *testing.T) {
	got, err := parseRuntimes([]byte(runtimeListJSON))
	if err != nil {
		t.Fatalf("parseRuntimes: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d runtimes, want 2", len(got))
	}
	ios, watch := got[0], got[1] // largest first
	if ios.ID != "B6AB7048-FBA5-4E2A-AF6B-EDD6742F4B9F" || ios.Platform != "iOS" || ios.Version != "27.2" ||
		ios.Build != "24B8117" || ios.Size != 8315434484 || !ios.Deletable ||
		ios.RuntimeID != "com.apple.CoreSimulator.SimRuntime.iOS-27-2" {
		t.Errorf("iOS runtime = %+v", ios)
	}
	if watch.Platform != "watchOS" || watch.Deletable {
		t.Errorf("watchOS runtime = %+v", watch)
	}
}

func TestParseRuntimesEmptyAndInvalid(t *testing.T) {
	got, err := parseRuntimes([]byte("{}"))
	if err != nil || len(got) != 0 {
		t.Errorf("parseRuntimes({}) = %v, %v; want empty, nil", got, err)
	}
	if _, err := parseRuntimes([]byte("not json")); err == nil {
		t.Error("parseRuntimes(not json): want error")
	}
}

func TestPlatformName(t *testing.T) {
	tests := []struct{ platform, runtime, want string }{
		{"com.apple.platform.iphonesimulator", "", "iOS"},
		{"com.apple.platform.appletvsimulator", "", "tvOS"},
		{"com.apple.platform.xrsimulator", "", "visionOS"},
		{"com.apple.platform.newsimulator", "com.apple.CoreSimulator.SimRuntime.newOS-1-0", "newOS"},
		{"", "", "Simulator"},
	}
	for _, tt := range tests {
		if got := platformName(tt.platform, tt.runtime); got != tt.want {
			t.Errorf("platformName(%q, %q) = %q, want %q", tt.platform, tt.runtime, got, tt.want)
		}
	}
}

func TestRuntimeUsage(t *testing.T) {
	root := t.TempDir()
	writeDevice(t, root, "AAA", "iPhone", "com.apple.CoreSimulator.SimRuntime.iOS-27-2", 1, 10)
	writeDevice(t, root, "BBB", "iPad", "com.apple.CoreSimulator.SimRuntime.iOS-27-2", 1, 10)
	writeDevice(t, root, "CCC", "Watch", "com.apple.CoreSimulator.SimRuntime.watchOS-27-0", 1, 10)
	if err := os.Mkdir(filepath.Join(root, "no-plist"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := RuntimeUsage(root)
	if err != nil {
		t.Fatalf("RuntimeUsage: %v", err)
	}
	if got["com.apple.CoreSimulator.SimRuntime.iOS-27-2"] != 2 || got["com.apple.CoreSimulator.SimRuntime.watchOS-27-0"] != 1 || len(got) != 2 {
		t.Errorf("RuntimeUsage = %v", got)
	}
}
