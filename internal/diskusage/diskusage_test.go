package diskusage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDirSize(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 64*1024)
	for _, p := range []string{"one.bin", filepath.Join("a", "two.bin"), filepath.Join("a", "b", "three.bin")} {
		if err := os.WriteFile(filepath.Join(root, p), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := DirSize(context.Background(), root)
	if err != nil {
		t.Fatalf("DirSize: %v", err)
	}
	if min := int64(3 * len(data)); got < min {
		t.Errorf("DirSize = %d, want at least %d", got, min)
	}
}

func TestDirSizeMissingRoot(t *testing.T) {
	_, err := DirSize(context.Background(), filepath.Join(t.TempDir(), "nope"))
	if err == nil {
		t.Fatal("DirSize on missing root: want error, got nil")
	}
}

func TestDirSizeCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DirSize(ctx, t.TempDir()); err == nil {
		t.Fatal("DirSize with canceled context: want error, got nil")
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{999, "999 B"},
		{1000, "1.0 kB"},
		{1_500_000, "1.5 MB"},
		{3_300_000_000, "3.3 GB"},
		{2_000_000_000_000, "2.0 TB"},
	}
	for _, tt := range tests {
		if got := Format(tt.in); got != tt.want {
			t.Errorf("Format(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDirSizeSingleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := DirSize(context.Background(), path)
	if err != nil || got < 8192 {
		t.Errorf("DirSize(file) = %d, %v; want at least 8192", got, err)
	}
}

func TestDirSizeDoesNotFollowSymlinks(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "big"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	got, err := DirSize(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got >= 1<<20 {
		t.Errorf("DirSize = %d: followed the symlink into a 1 MiB folder", got)
	}
}

func TestDirSizeManyFolders(t *testing.T) {
	root := t.TempDir()
	const dirs, files, size = 40, 5, 4096
	for d := range dirs {
		for f := range files {
			p := filepath.Join(root, fmt.Sprintf("%02d", d), "nested", fmt.Sprintf("%d", f))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := DirSize(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(dirs * files * size); got < want {
		t.Errorf("DirSize = %d, want at least %d", got, want)
	}
}
