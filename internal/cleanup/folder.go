package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Root is one folder a Folder source lists items from. Label, if set, is
// shown before each item's name, e.g. "watchOS" for watchOS DeviceSupport.
type Root struct {
	Label string
	Path  string
}

// Folder is a Source whose items are the folders (or files) a fixed number
// of levels below one or more roots: direct children by default.
// Deleting an item removes it and everything under it.
type Folder struct {
	name          string
	roots         []Root
	depth         int
	displayName   func(string) string
	include       func(string) bool
	warning       string // shown on every item
	newestWarning string // shown on the item with the highest version, per root
	now           func() time.Time
}

// FolderOption customises a Folder.
type FolderOption func(*Folder)

// WithDisplayName turns an item's file name into the name shown to the user.
func WithDisplayName(fn func(string) string) FolderOption {
	return func(f *Folder) { f.displayName = fn }
}

// WithPrefix limits the folder to items whose names start with prefix.
// Other entries are neither listed nor deletable. Use it when the root also
// holds things that are not ours to clean, like Chrome next to Android Studio.
func WithPrefix(prefix string) FolderOption {
	return func(f *Folder) {
		f.include = func(name string) bool { return strings.HasPrefix(name, prefix) }
	}
}

// WithDepth makes items the entries exactly depth levels below each root,
// e.g. 2 for Xcode archives (Archives/<date>/<name>.xcarchive).
func WithDepth(depth int) FolderOption {
	return func(f *Folder) { f.depth = max(depth, 1) }
}

// WithWarning shows warning on every item, for locations where deleting
// loses something that cannot be rebuilt.
func WithWarning(warning string) FolderOption {
	return func(f *Folder) { f.warning = warning }
}

// WithNewestWarning shows warning on the item whose name has the highest
// version number in each root, e.g. the Android Studio version in use.
func WithNewestWarning(warning string) FolderOption {
	return func(f *Folder) { f.newestWarning = warning }
}

// NewFolder returns a Source for the items of one root folder.
func NewFolder(name, root string, opts ...FolderOption) *Folder {
	return NewFolderSet(name, []Root{{Path: root}}, opts...)
}

// NewFolderSet returns a Source that lists items from several root folders
// together, e.g. iOS, watchOS and tvOS DeviceSupport.
func NewFolderSet(name string, roots []Root, opts ...FolderOption) *Folder {
	f := &Folder{name: name, depth: 1, now: time.Now}
	for _, r := range roots {
		f.roots = append(f.roots, Root{Label: r.Label, Path: filepath.Clean(r.Path)})
	}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

// includes reports whether an item with this file name belongs to the folder.
func (f *Folder) includes(name string) bool {
	return name != ".DS_Store" && (f.include == nil || f.include(name))
}

// Name implements Source.
func (f *Folder) Name() string { return f.name }

// Path implements Source. With several roots it is the folder that holds them all.
func (f *Folder) Path() string {
	if len(f.roots) == 1 {
		return f.roots[0].Path
	}
	common := f.roots[0].Path
	for _, r := range f.roots[1:] {
		for !isWithin(r.Path, common) {
			parent := filepath.Dir(common)
			if parent == common {
				return common // reached the filesystem root
			}
			common = parent
		}
	}
	return common
}

// isWithin reports whether path is dir or inside it.
func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Scan implements Source. It checks that each root exists before walking it,
// and returns ErrNotFound only if none of them do.
func (f *Folder) Scan(ctx context.Context) ([]Item, error) {
	now := f.now()
	found := false
	var items []Item
	for _, root := range f.roots {
		info, err := os.Stat(root.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", root.Path, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a folder", root.Path)
		}
		found = true

		rootItems, err := f.list(root, now)
		if err != nil {
			return nil, err
		}
		f.markNewest(rootItems)
		items = append(items, rootItems...)
	}
	if !found {
		return nil, ErrNotFound
	}
	if err := measure(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// list returns the items depth levels below root.
func (f *Folder) list(root Root, now time.Time) ([]Item, error) {
	pattern := root.Path
	for range f.depth {
		pattern = filepath.Join(pattern, "*")
	}
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", root.Path, err)
	}
	items := make([]Item, 0, len(paths))
	for _, path := range paths {
		base := filepath.Base(path)
		if !f.includes(base) {
			continue
		}
		rel, err := filepath.Rel(root.Path, path)
		if err != nil {
			continue
		}
		it := Item{ID: filepath.ToSlash(rel), Name: base, Path: path, Warning: f.warning}
		if f.displayName != nil {
			it.Name = f.displayName(base)
		}
		if root.Label != "" {
			it.ID = root.Label + "/" + it.ID
			it.Name = fmt.Sprintf("%s · %s", root.Label, it.Name)
		}
		if info, err := os.Lstat(path); err == nil {
			it.ModTime = info.ModTime()
			it.Detail = Age(it.ModTime, now)
		}
		items = append(items, it)
	}
	return items, nil
}

// markNewest sets newestWarning on the item with the highest version number.
func (f *Folder) markNewest(items []Item) {
	if f.newestWarning == "" || len(items) == 0 {
		return
	}
	newest := slices.MaxFunc(items, func(a, b Item) int {
		return compareVersions(filepath.Base(a.Path), filepath.Base(b.Path))
	})
	for i := range items {
		if items[i].Path == newest.Path {
			items[i].Warning = f.newestWarning
		}
	}
}

// Delete implements Source. It only removes an item exactly depth levels
// below one of the roots. With depth > 1 it then removes parent folders left
// empty, up to (never including) the root.
func (f *Folder) Delete(ctx context.Context, it Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := f.checkItem(it.Path)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(it.Path); err != nil {
		return fmt.Errorf("delete %s: %w", it.Path, err)
	}
	// os.Remove only removes empty folders, so this never deletes another item.
	for dir := filepath.Dir(filepath.Clean(it.Path)); dir != root; dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			break
		}
	}
	return nil
}

// checkItem makes sure path is exactly depth levels below one of the roots
// and passes the name filter, so a bad Item can never make Delete remove a
// root, a parent, or anything elsewhere. It returns the matching root.
// An item that is a symlink is removed as a link; its target is left alone.
func (f *Folder) checkItem(path string) (string, error) {
	clean := filepath.Clean(path)
	if filepath.IsAbs(clean) {
		for _, root := range f.roots {
			rel, err := filepath.Rel(root.Path, clean)
			if err != nil {
				continue
			}
			parts := strings.Split(rel, string(filepath.Separator))
			if len(parts) != f.depth || slices.Contains(parts, "..") || slices.Contains(parts, ".") {
				continue
			}
			if !f.includes(filepath.Base(clean)) {
				return "", fmt.Errorf("refusing to delete %q: not one of the %s items", path, f.name)
			}
			return root.Path, nil
		}
	}
	return "", fmt.Errorf("refusing to delete %q: not an item of %s", path, f.name)
}

// compareVersions compares two names by the numbers in them, so that
// "AndroidStudio2025.10" sorts after "AndroidStudio2025.9".
func compareVersions(a, b string) int {
	na, nb := versionNumbers.FindAllString(a, -1), versionNumbers.FindAllString(b, -1)
	for i := range min(len(na), len(nb)) {
		x, y := strings.TrimLeft(na[i], "0"), strings.TrimLeft(nb[i], "0")
		if len(x) != len(y) {
			return len(x) - len(y)
		}
		if c := strings.Compare(x, y); c != 0 {
			return c
		}
	}
	return len(na) - len(nb)
}

var versionNumbers = regexp.MustCompile(`[0-9]+`)

// derivedDataSuffix matches the hash Xcode appends to DerivedData folder names,
// as in "MyApp-bxyzqwertyuiopasdfghjklzxcv".
var derivedDataSuffix = regexp.MustCompile(`-[a-z]{28}$`)

// DerivedDataName shows a DerivedData folder by its project name, without the hash.
func DerivedDataName(dir string) string {
	return derivedDataSuffix.ReplaceAllString(dir, "")
}

// ArchiveName shows "MyApp 1-12-26, 10.15.xcarchive" as "MyApp 1-12-26, 10.15".
func ArchiveName(file string) string {
	return strings.TrimSuffix(file, ".xcarchive")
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
