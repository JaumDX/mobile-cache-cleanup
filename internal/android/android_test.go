package android

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSDKDir(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	tests := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"ANDROID_HOME": "/sdk/home", "ANDROID_SDK_ROOT": "/sdk/root"}, "/sdk/home"},
		{map[string]string{"ANDROID_SDK_ROOT": "/sdk/root/"}, "/sdk/root"},
		{nil, "/Users/me/Library/Android/sdk"},
	}
	for _, tt := range tests {
		if got := SDKDir("/Users/me", env(tt.env)); got != tt.want {
			t.Errorf("SDKDir with %v = %q, want %q", tt.env, got, tt.want)
		}
	}
	if got := AVDDir("/Users/me", env(nil)); got != "/Users/me/.android/avd" {
		t.Errorf("AVDDir = %q", got)
	}
}

func TestListSystemImages(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "android-36.1", "google_apis_playstore", "arm64-v8a", "source.properties"),
		"Pkg.Desc=System Image arm64-v8a with Google Play.\nAndroidVersion.ApiLevel=36.1\nSystemImage.Abi=arm64-v8a\nSystemImage.TagId=google_apis_playstore\nSystemImage.TagDisplay=Google Play\n")
	// No source.properties: names come from the folders.
	write(t, filepath.Join(root, "android-34", "default", "x86_64", "system.img"), "x")
	// Stray files at each level are ignored.
	write(t, filepath.Join(root, "README"), "x")
	write(t, filepath.Join(root, "android-34", "default", "notes.txt"), "x")

	got, err := ListSystemImages(root)
	if err != nil {
		t.Fatalf("ListSystemImages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d images, want 2: %+v", len(got), got)
	}
	if got[0].Rel != "android-34/default/x86_64" || got[0].Name() != "Android API 34 · default" || got[0].ABI != "x86_64" {
		t.Errorf("first image = %+v (%s)", got[0], got[0].Name())
	}
	if got[1].Name() != "Android API 36.1 · Google Play" || got[1].ABI != "arm64-v8a" {
		t.Errorf("second image = %+v (%s)", got[1], got[1].Name())
	}
}

func TestListSystemImagesMissingRoot(t *testing.T) {
	got, err := ListSystemImages(filepath.Join(t.TempDir(), "nope"))
	if err != nil || len(got) != 0 {
		t.Errorf("ListSystemImages(missing) = %v, %v; want empty, nil", got, err)
	}
}

func TestAVDUsage(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Pixel_9.avd", "config.ini"), "hw.lcd.density=420\nimage.sysdir.1=system-images/android-36.1/google_apis_playstore/arm64-v8a/\n")
	write(t, filepath.Join(dir, "Pixel_Tablet.avd", "config.ini"), "image.sysdir.1 = system-images/android-36.1/google_apis_playstore/arm64-v8a/\n")
	write(t, filepath.Join(dir, "Old.avd", "config.ini"), "image.sysdir.1=system-images/android-34/default/x86_64/\n")
	write(t, filepath.Join(dir, "Pixel_9.ini"), "path=/somewhere\n")

	got, err := AVDUsage(dir)
	if err != nil {
		t.Fatalf("AVDUsage: %v", err)
	}
	if got["android-36.1/google_apis_playstore/arm64-v8a"] != 2 || got["android-34/default/x86_64"] != 1 || len(got) != 2 {
		t.Errorf("AVDUsage = %v", got)
	}

	if got, err := AVDUsage(filepath.Join(dir, "missing")); err != nil || len(got) != 0 {
		t.Errorf("AVDUsage(missing) = %v, %v; want empty, nil", got, err)
	}
}
