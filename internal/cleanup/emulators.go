package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"mobile-cache-cleanup/internal/android"
)

// Emulators is the Source for Android emulators (AVDs). Deleting one removes
// its <name>.avd folder and the <name>.ini file next to it, which is what
// `avdmanager delete avd` does.
type Emulators struct {
	dir string
}

// NewEmulators returns the Source for the emulators in avdDir.
func NewEmulators(avdDir string) *Emulators {
	return &Emulators{dir: filepath.Clean(avdDir)}
}

// Name implements Source.
func (e *Emulators) Name() string { return "Emulators" }

// Path implements Source.
func (e *Emulators) Path() string { return e.dir }

// Scan implements Source.
func (e *Emulators) Scan(ctx context.Context) ([]Item, error) {
	if _, err := os.Stat(e.dir); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check %s: %w", e.dir, err)
	}
	avds, err := android.ListAVDs(e.dir)
	if err != nil {
		return nil, fmt.Errorf("list emulators: %w", err)
	}
	items := make([]Item, 0, len(avds))
	for _, avd := range avds {
		it := Item{ID: avd.Name, Name: avd.Display, Path: avd.Path}
		if api, _, ok := strings.Cut(avd.ImageRel, "/"); ok {
			it.Detail = strings.Replace(api, "android-", "API ", 1)
		}
		if avd.Running {
			it.Warning = "running"
		}
		items = append(items, it)
	}
	if err := measure(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// Delete implements Source. It only removes a <name>.avd folder directly in
// the AVD folder, and the matching <name>.ini file.
func (e *Emulators) Delete(ctx context.Context, it Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clean := filepath.Clean(it.Path)
	name, ok := strings.CutSuffix(filepath.Base(clean), ".avd")
	if !filepath.IsAbs(clean) || filepath.Dir(clean) != e.dir || !ok || name == "" {
		return fmt.Errorf("refusing to delete %q: not an emulator in %s", it.Path, e.dir)
	}
	if err := os.RemoveAll(clean); err != nil {
		return fmt.Errorf("delete %s: %w", clean, err)
	}
	if err := os.Remove(filepath.Join(e.dir, name+".ini")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s.ini: %w", name, err)
	}
	return nil
}
