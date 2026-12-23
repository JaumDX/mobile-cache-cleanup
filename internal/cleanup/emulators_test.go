package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEmulators(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Pixel_9.avd", "userdata-qemu.img"), 256*1024)
	if err := os.WriteFile(filepath.Join(dir, "Pixel_9.avd", "config.ini"),
		[]byte("avd.ini.displayname=Pixel 9\nimage.sysdir.1=system-images/android-36/google_apis/arm64-v8a/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "Pixel_9.ini"), 10)
	writeFile(t, filepath.Join(dir, "Other.avd", "userdata-qemu.img"), 1024)
	writeFile(t, filepath.Join(dir, "Other.ini"), 10)

	e := NewEmulators(dir)
	items, err := e.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(items) != 2 || items[0].Name != "Pixel 9" || items[0].Detail != "API 36" {
		t.Fatalf("items = %+v", items)
	}

	if err := e.Delete(context.Background(), items[0]); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for _, p := range []string{"Pixel_9.avd", "Pixel_9.ini"} {
		if _, err := os.Stat(filepath.Join(dir, p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists", p)
		}
	}
	for _, p := range []string{"Other.avd", "Other.ini"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("%s was touched: %v", p, err)
		}
	}

	refused := []string{dir, filepath.Join(dir, "Other.ini"), filepath.Join(dir, ".avd"),
		filepath.Join(dir, "Other.avd", "userdata-qemu.img"), "Other.avd", filepath.Join(filepath.Dir(dir), "x.avd")}
	for _, p := range refused {
		if err := e.Delete(context.Background(), Item{Path: p}); err == nil {
			t.Errorf("Delete(%q) = nil, want refusal", p)
		}
	}
}
