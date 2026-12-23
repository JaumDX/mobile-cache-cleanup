package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Folder is a Source whose items are the direct children of one folder.
// Deleting an item removes that child and everything under it.
type Folder struct {
	name        string
	root        string
	displayName func(string) string
	now         func() time.Time
}

// NewFolder returns a Source for the children of root. displayName, if not
// nil, turns a child's file name into the name shown to the user.
func NewFolder(name, root string, displayName func(string) string) *Folder {
	return &Folder{name: name, root: filepath.Clean(root), displayName: displayName, now: time.Now}
}

// Name implements Source.
func (f *Folder) Name() string { return f.name }

// Path implements Source.
func (f *Folder) Path() string { return f.root }

// Scan implements Source. It checks that the root exists before walking anything.
func (f *Folder) Scan(ctx context.Context) ([]Item, error) {
	info, err := os.Stat(f.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check %s: %w", f.root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", f.root)
	}

	entries, err := os.ReadDir(f.root)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.root, err)
	}
	now := f.now()
	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		if e.Name() == ".DS_Store" {
			continue
		}
		it := Item{
			ID:   e.Name(),
			Name: e.Name(),
			Path: filepath.Join(f.root, e.Name()),
		}
		if f.displayName != nil {
			it.Name = f.displayName(e.Name())
		}
		if info, err := e.Info(); err == nil {
			it.ModTime = info.ModTime()
			it.Detail = Age(it.ModTime, now)
		}
		items = append(items, it)
	}
	if err := measure(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// Delete implements Source. It only removes a direct child of the root.
func (f *Folder) Delete(ctx context.Context, it Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := f.checkChild(it.Path); err != nil {
		return err
	}
	if err := os.RemoveAll(it.Path); err != nil {
		return fmt.Errorf("delete %s: %w", it.Path, err)
	}
	return nil
}

// checkChild makes sure path is a direct child of the root, so a bad Item can
// never make Delete remove the root itself, a parent, or anything elsewhere.
// A child that is a symlink is removed as a link; its target is left alone.
func (f *Folder) checkChild(path string) error {
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if !filepath.IsAbs(clean) || filepath.Dir(clean) != f.root || base == "." || base == ".." || base == string(filepath.Separator) {
		return fmt.Errorf("refusing to delete %q: not inside %s", path, f.root)
	}
	return nil
}

// derivedDataSuffix matches the hash Xcode appends to DerivedData folder names,
// as in "MyApp-bxyzqwertyuiopasdfghjklzxcv".
var derivedDataSuffix = regexp.MustCompile(`-[a-z]{28}$`)

// DerivedDataName shows a DerivedData folder by its project name, without the hash.
func DerivedDataName(dir string) string {
	return derivedDataSuffix.ReplaceAllString(dir, "")
}

// Age describes how long ago t was, e.g. "today", "3 days ago", "5 months ago".
func Age(t, now time.Time) string {
	d := now.Sub(t)
	switch days := int(d.Hours() / 24); {
	case d < 0 || days == 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 31:
		return fmt.Sprintf("%d days ago", days)
	case days < 365:
		if m := days / 30; m > 1 {
			return fmt.Sprintf("%d months ago", m)
		}
		return "1 month ago"
	default:
		if y := days / 365; y > 1 {
			return fmt.Sprintf("%d years ago", y)
		}
		return "1 year ago"
	}
}
