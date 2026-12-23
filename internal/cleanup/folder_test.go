package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All paths in these tests live under t.TempDir(), including the ones Delete
// is expected to refuse, so a validation bug can never touch real files.

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFolderScanMissingRoot(t *testing.T) {
	f := NewFolder("Missing", filepath.Join(t.TempDir(), "nope"))
	if _, err := f.Scan(context.Background()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Scan of missing root = %v, want ErrNotFound", err)
	}
}

func TestFolderScanRootIsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	writeFile(t, path, 10)
	if _, err := NewFolder("File", path).Scan(context.Background()); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Scan of a file root = %v, want a non-ErrNotFound error", err)
	}
}

func TestFolderScan(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Small-aaaaaaaaaaaaaaaaaaaaaaaaaaaa", "f"), 8*1024)
	writeFile(t, filepath.Join(root, "Big-bbbbbbbbbbbbbbbbbbbbbbbbbbbb", "nested", "f"), 512*1024)
	writeFile(t, filepath.Join(root, "loose-file.log"), 1024)
	writeFile(t, filepath.Join(root, ".DS_Store"), 1024)

	f := NewFolder("DerivedData", root, WithDisplayName(DerivedDataName))
	items, err := f.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("Scan returned %d items, want 3 (.DS_Store skipped): %+v", len(items), items)
	}
	if items[0].Name != "Big" || items[1].Name != "Small" || items[2].Name != "loose-file.log" {
		t.Errorf("items = %q, %q, %q; want Big, Small, loose-file.log (largest first, hash trimmed)",
			items[0].Name, items[1].Name, items[2].Name)
	}
	if items[0].ID != "Big-bbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Errorf("ID = %q, want the real folder name", items[0].ID)
	}
	if items[0].Size < 512*1024 {
		t.Errorf("Big size = %d, want at least %d", items[0].Size, 512*1024)
	}
	if items[0].Detail != "today" {
		t.Errorf("Detail = %q, want %q", items[0].Detail, "today")
	}
}

func TestFolderDelete(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "keep", "f"), 10)
	writeFile(t, filepath.Join(root, "remove", "deep", "f"), 10)

	f := NewFolder("Test", root)
	if err := f.Delete(context.Background(), Item{Path: filepath.Join(root, "remove")}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "remove")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("removed folder still exists (stat err = %v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, "keep", "f")); err != nil {
		t.Errorf("sibling folder was touched: %v", err)
	}
}

func TestFolderDeleteSymlinkKeepsTarget(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	target := filepath.Join(base, "target")
	writeFile(t, filepath.Join(target, "precious"), 10)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := NewFolder("Test", root).Delete(context.Background(), Item{Path: link}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Lstat(link); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("symlink still exists")
	}
	if _, err := os.Stat(filepath.Join(target, "precious")); err != nil {
		t.Errorf("symlink target was deleted: %v", err)
	}
}

func TestFolderDeleteRefusesOutsideRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	writeFile(t, filepath.Join(root, "child", "grandchild", "f"), 10)
	writeFile(t, filepath.Join(base, "sibling", "f"), 10)

	f := NewFolder("Test", root)
	refused := []string{
		root,                                 // the root itself
		root + string(filepath.Separator),    // root with trailing slash
		base,                                 // its parent
		filepath.Join(base, "sibling"),       // outside the root
		filepath.Join(root, "..", "sibling"), // escapes with ..
		filepath.Join(root, "child", "grandchild"), // not a direct child
		"child", // relative path
		"",
	}
	for _, p := range refused {
		if err := f.Delete(context.Background(), Item{Path: p}); err == nil {
			t.Errorf("Delete(%q) = nil, want refusal", p)
		}
	}
	for _, p := range []string{filepath.Join(root, "child", "grandchild", "f"), filepath.Join(base, "sibling", "f")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
}

func TestDerivedDataName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"MyApp-bxyzqwertyuiopasdfghjklzxcvb", "MyApp"},
		{"My-App-bxyzqwertyuiopasdfghjklzxcvb", "My-App"},
		{"ModuleCache.noindex", "ModuleCache.noindex"},
		{"MyApp-short", "MyApp-short"},
	}
	for _, tt := range tests {
		if got := DerivedDataName(tt.in); got != tt.want {
			t.Errorf("DerivedDataName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{-time.Hour, "today"},
		{time.Hour, "today"},
		{day, "yesterday"},
		{5 * day, "5 days ago"},
		{40 * day, "1 month ago"},
		{100 * day, "3 months ago"},
		{400 * day, "1 year ago"},
		{800 * day, "2 years ago"},
	}
	for _, tt := range tests {
		if got := Age(now.Add(-tt.ago), now); got != tt.want {
			t.Errorf("Age(-%v) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}

func TestFolderWithPrefix(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "AndroidStudio2025.1", "f"), 4096)
	writeFile(t, filepath.Join(root, "AndroidStudio2025.2", "f"), 4096)
	writeFile(t, filepath.Join(root, "Chrome", "precious"), 4096)

	f := NewFolder("Android Studio", root, WithPrefix("AndroidStudio"))
	items, err := f.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("Scan returned %d items, want only the 2 AndroidStudio folders: %+v", len(items), items)
	}
	for _, it := range items {
		if it.ID == "Chrome" {
			t.Errorf("Chrome listed as an Android Studio item")
		}
	}

	// Even a hand-made Item pointing at Chrome must be refused.
	if err := f.Delete(context.Background(), Item{Path: filepath.Join(root, "Chrome")}); err == nil {
		t.Errorf("Delete(Chrome) = nil, want refusal")
	}
	if _, err := os.Stat(filepath.Join(root, "Chrome", "precious")); err != nil {
		t.Errorf("Chrome was touched: %v", err)
	}
	if err := f.Delete(context.Background(), items[0]); err != nil {
		t.Errorf("Delete(%s): %v", items[0].ID, err)
	}
}

func TestDefaults(t *testing.T) {
	home := t.TempDir()
	groups := Defaults(Paths{Home: home, AndroidSDK: filepath.Join(home, "sdk"), AVD: filepath.Join(home, "avd")})
	var names []string
	for _, g := range groups {
		names = append(names, g.Name)
		for _, s := range g.Sources {
			if _, ok := s.(*SimRuntimes); ok {
				continue // managed by simctl, not a folder
			}
			rel, err := filepath.Rel(home, s.Path())
			if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
				t.Errorf("%s/%s path %s is not strictly inside home", g.Name, s.Name(), s.Path())
			}
		}
	}
	if got := strings.Join(names, ","); got != "Flutter,iOS,Android" {
		t.Errorf("groups = %s, want Flutter,iOS,Android", got)
	}
}
