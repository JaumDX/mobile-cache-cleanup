package diskusage

import (
	"context"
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
