package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// These tests cover SystemImages only, inside t.TempDir(). SimRuntimes runs
// xcrun and is not exercised here; its parsing is tested in package simulator.

func TestSystemImagesMissingSDK(t *testing.T) {
	s := NewSystemImages(filepath.Join(t.TempDir(), "no-sdk"), "")
	if _, err := s.Scan(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Scan = %v, want ErrNotFound", err)
	}
}

func TestSystemImagesScanAndDelete(t *testing.T) {
	base := t.TempDir()
	sdk := filepath.Join(base, "sdk")
	avd := filepath.Join(base, "avd")
	root := filepath.Join(sdk, "system-images")
	writeFile(t, filepath.Join(root, "android-36", "google_apis", "arm64-v8a", "system.img"), 256*1024)
	writeFile(t, filepath.Join(root, "android-36", "google_apis_playstore", "arm64-v8a", "system.img"), 64*1024)
	writeFile(t, filepath.Join(root, "android-34", "default", "x86_64", "system.img"), 16*1024)
	if err := os.MkdirAll(filepath.Join(avd, "Pixel.avd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(avd, "Pixel.avd", "config.ini"),
		[]byte("image.sysdir.1=system-images/android-36/google_apis/arm64-v8a/\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := NewSystemImages(sdk, avd)
	items, err := s.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("Scan returned %d items, want 3", len(items))
	}
	big := items[0]
	if big.ID != "android-36/google_apis/arm64-v8a" || big.Name != "Android API 36 · google_apis" || big.Warning != "used by 1 emulator" {
		t.Errorf("largest item = %+v", big)
	}

	// Deleting android-34's only image also removes its now-empty parents.
	old := items[2]
	if err := s.Delete(context.Background(), old); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "android-34")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty android-34 folder left behind (stat err = %v)", err)
	}

	// Deleting one of two android-36 images keeps the shared parent and the sibling.
	if err := s.Delete(context.Background(), items[1]); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "android-36", "google_apis", "arm64-v8a", "system.img")); err != nil {
		t.Errorf("sibling image was touched: %v", err)
	}
}

func TestSystemImagesDeleteRefusesOtherPaths(t *testing.T) {
	base := t.TempDir()
	sdk := filepath.Join(base, "sdk")
	root := filepath.Join(sdk, "system-images")
	writeFile(t, filepath.Join(root, "android-36", "google_apis", "arm64-v8a", "deep", "f"), 10)
	writeFile(t, filepath.Join(sdk, "platforms", "android-36", "f"), 10)

	s := NewSystemImages(sdk, "")
	refused := []string{
		root,
		sdk,
		filepath.Join(root, "android-36"),
		filepath.Join(root, "android-36", "google_apis"),
		filepath.Join(root, "android-36", "google_apis", "arm64-v8a", "deep"),
		filepath.Join(sdk, "platforms", "android-36"),
		filepath.Join(root, "..", "platforms", "android-36"),
		"android-36/google_apis/arm64-v8a",
		"",
	}
	for _, p := range refused {
		if err := s.Delete(context.Background(), Item{Path: p}); err == nil {
			t.Errorf("Delete(%q) = nil, want refusal", p)
		}
	}
	for _, p := range []string{
		filepath.Join(root, "android-36", "google_apis", "arm64-v8a", "deep", "f"),
		filepath.Join(sdk, "platforms", "android-36", "f"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
}
