// Package android finds Android SDK emulator system images and the
// emulators (AVDs) that use them.
package android

import (
	"bufio"
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SDKDir returns the Android SDK folder: $ANDROID_HOME, then
// $ANDROID_SDK_ROOT, then Android Studio's default ~/Library/Android/sdk.
func SDKDir(home string, getenv func(string) string) string {
	if dir := cmp.Or(getenv("ANDROID_HOME"), getenv("ANDROID_SDK_ROOT")); dir != "" {
		return filepath.Clean(dir)
	}
	return filepath.Join(home, "Library", "Android", "sdk")
}

// AVDDir returns the folder holding emulator definitions: $ANDROID_AVD_HOME,
// or ~/.android/avd.
func AVDDir(home string, getenv func(string) string) string {
	if dir := getenv("ANDROID_AVD_HOME"); dir != "" {
		return filepath.Clean(dir)
	}
	return filepath.Join(home, ".android", "avd")
}

// SystemImage is one emulator system image, stored in the SDK at
// system-images/<api>/<tag>/<abi>, e.g. system-images/android-36/google_apis/arm64-v8a.
type SystemImage struct {
	Rel        string // path relative to the system-images folder, e.g. "android-36/google_apis/arm64-v8a"
	Path       string // absolute path
	APILevel   string // e.g. "36"
	Tag        string // e.g. "google_apis_playstore"
	TagDisplay string // e.g. "Google Play"
	ABI        string // e.g. "arm64-v8a"
}

// Name describes the image for people, e.g. "Android API 36 · Google Play".
func (s SystemImage) Name() string {
	return fmt.Sprintf("Android API %s · %s", s.APILevel, cmp.Or(s.TagDisplay, s.Tag))
}

// ListSystemImages returns the images under root (the SDK's system-images
// folder). Images are the folders exactly three levels down.
func ListSystemImages(root string) ([]SystemImage, error) {
	matches, err := filepath.Glob(filepath.Join(root, "*", "*", "*"))
	if err != nil {
		return nil, err
	}
	var images []SystemImage
	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		parts := strings.Split(rel, string(filepath.Separator))
		img := SystemImage{
			Rel:      filepath.ToSlash(rel),
			Path:     path,
			APILevel: strings.TrimPrefix(parts[0], "android-"),
			Tag:      parts[1],
			ABI:      parts[2],
		}
		// source.properties has the official names; the folder names are the fallback.
		if props, err := readProperties(filepath.Join(path, "source.properties")); err == nil {
			img.APILevel = cmp.Or(props["AndroidVersion.ApiLevel"], img.APILevel)
			img.TagDisplay = props["SystemImage.TagDisplay"]
			img.ABI = cmp.Or(props["SystemImage.Abi"], img.ABI)
		}
		images = append(images, img)
	}
	slices.SortFunc(images, func(a, b SystemImage) int { return cmp.Compare(a.Rel, b.Rel) })
	return images, nil
}

// AVDUsage counts the emulators in avdDir by the system image they use, keyed
// like SystemImage.Rel. A missing avdDir means no emulators.
func AVDUsage(avdDir string) (map[string]int, error) {
	configs, err := filepath.Glob(filepath.Join(avdDir, "*.avd", "config.ini"))
	if err != nil {
		return nil, err
	}
	usage := make(map[string]int)
	for _, cfg := range configs {
		props, err := readProperties(cfg)
		if err != nil {
			continue
		}
		// e.g. "system-images/android-36/google_apis/arm64-v8a/"
		sysdir := filepath.ToSlash(filepath.Clean(props["image.sysdir.1"]))
		if rel, ok := strings.CutPrefix(sysdir, "system-images/"); ok {
			usage[rel]++
		}
	}
	return usage, nil
}

// readProperties reads a key=value file such as source.properties or config.ini.
func readProperties(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	props := make(map[string]string)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			props[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return props, nil
}

// AVD is one emulator definition: a <name>.avd folder (its disk images and
// settings) next to a <name>.ini file that points to it.
type AVD struct {
	Name     string // the folder name without ".avd", e.g. "Pixel_9_API_36"
	Display  string // e.g. "Pixel 9 API 36"; falls back to Name
	Path     string // the .avd folder
	IniPath  string // the .ini file next to it
	ImageRel string // system image used, keyed like SystemImage.Rel
	Running  bool   // a lock file says the emulator is running
}

// ListAVDs returns the emulators in avdDir. A missing avdDir means none.
func ListAVDs(avdDir string) ([]AVD, error) {
	dirs, err := filepath.Glob(filepath.Join(avdDir, "*.avd"))
	if err != nil {
		return nil, err
	}
	var avds []AVD
	for _, dir := range dirs {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(dir), ".avd")
		avd := AVD{
			Name:    name,
			Display: name,
			Path:    dir,
			IniPath: filepath.Join(avdDir, name+".ini"),
		}
		if props, err := readProperties(filepath.Join(dir, "config.ini")); err == nil {
			avd.Display = cmp.Or(props["avd.ini.displayname"], name)
			sysdir := filepath.ToSlash(filepath.Clean(props["image.sysdir.1"]))
			avd.ImageRel, _ = strings.CutPrefix(sysdir, "system-images/")
		}
		// The emulator holds this lock while it runs.
		if _, err := os.Stat(filepath.Join(dir, "hardware-qemu.ini.lock")); err == nil {
			avd.Running = true
		}
		avds = append(avds, avd)
	}
	return avds, nil
}
