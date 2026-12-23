# 0007. More locations, to show where space goes

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Some of the largest folders on a mobile developer's machine were still missing. On the first machine
we checked: the Dart analysis server cache (6.4 GB), the Android NDK (3.3 GB), Swift Package Manager's
cache (522 MB) and Xcode's documentation cache (510 MB). Others are often large on machines that use
physical devices or run many UI tests. Even small ones are worth showing so users can follow how they grow.

We considered and dropped FVM's Flutter SDK versions (`~/fvm/versions`): FVM manages and removes those itself.

## Decision

Add these locations:

| Platform | Location | Path | Items |
| --- | --- | --- | --- |
| Flutter | Dart analysis | `~/.dartServer` | children |
| iOS | Device support | `~/Library/Developer/Xcode/{iOS,watchOS,tvOS} DeviceSupport` | one per OS build, labelled by platform |
| iOS | Archives | `~/Library/Developer/Xcode/Archives` | one per `.xcarchive` (two levels down), warned "has dSYMs" |
| iOS | Swift packages | `~/Library/Caches/org.swift.swiftpm` | children |
| iOS | Documentation | `~/Library/Developer/Xcode/DocumentationCache` | children |
| iOS | Test devices | `~/Library/Developer/XCTestDevices` | one per cloned simulator, named from its `device.plist` |
| iOS | Simulator caches | `~/Library/Developer/CoreSimulator/Caches` | children |
| Android | Emulators | `$ANDROID_AVD_HOME` or `~/.android/avd` | one per `<name>.avd`, with its `<name>.ini` |
| Android | NDK versions | `<sdk>/ndk` | one per NDK version |
| Android | Studio settings | `~/Library/{Application Support,Logs}/Google/AndroidStudio*` | one per version and kind; the newest warned "current version" |

The existing "Android Studio" location becomes "Studio caches" to tell it apart from "Studio settings".

To support these, `cleanup.Folder` gains several labelled roots (`NewFolderSet`), a depth (`WithDepth`),
and warnings (`WithWarning`, `WithNewestWarning`). Deleting an item at depth > 1 removes parent folders
left empty, but never the root. `Application Support/Google` also holds Google's updater, so Studio
settings uses `WithPrefix("AndroidStudio")` like Studio caches.

`diskusage.DirSize` now measures subfolders in parallel: the Dart cache's ~650,000 small files took
~10 s with a sequential walk (as long as `du`) and ~2.7 s in parallel.

## Consequences

- 22 locations in total. The sidebar scrolls in small windows. A TUI test renders the real list at 80×20.
- Deleting an archive loses its dSYMs, so crash reports for that build can no longer be symbolicated,
  unless the dSYMs were uploaded elsewhere (App Store Connect, Crashlytics, ...).
- Deleting the newest Android Studio's settings resets the IDE. "Newest" is a heuristic based on the
  version in the folder name. With two Android Studio versions in use, only one is marked.
- Deleting an NDK version a project pins (`ndkVersion`) makes the next build download it again.
- Emulators are deleted by removing their files, like simulators' folders would be. A running emulator
  is detected from its lock file and marked "running".
