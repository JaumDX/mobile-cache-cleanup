# 0006. List iOS simulator runtimes and Android system images

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

The biggest items on a mobile developer's disk are often not caches but **runtimes**: the OS
images that simulators and emulators boot. On the first machine we checked, iOS 27.2 and
watchOS 27.0 runtimes took 12.1 GB and one Android system image took 2.5 GB, against 3.6 GB
for all simulator devices together. Old runtimes pile up as Xcode and the Android SDK update.

- iOS runtimes are disk images in system-managed storage (`/System/Library/AssetsV2/...`),
  mounted by `cryptexd`. `xcrun simctl runtime list -j` reports them with their size and whether they
  can be deleted. `xcrun simctl runtime delete <identifier>` removes one.
- Android system images live in the SDK at `system-images/<api>/<tag>/<abi>`, each with a
  `source.properties`. Emulators (AVDs) point at an image in their `config.ini` (`image.sysdir.1`).

## Decision

- Add **iOS › Runtimes** (`cleanup.SimRuntimes`), listed and deleted only through `xcrun simctl runtime`.
  Identifiers are validated as UUIDs like device UDIDs, because `simctl runtime delete` also accepts `all`.
  Sizes come from simctl, so nothing is walked. Without Xcode the location shows as "not found".
- Add **Android › System images** (`cleanup.SystemImages`). Items are the `<api>/<tag>/<abi>` folders,
  named from `source.properties` (e.g. "Android API 36.1 · Google Play"). Deleting removes the folder,
  then removes its parent folders if they are now empty. We do not use `sdkmanager --uninstall`: it needs
  Java and the command-line tools, which many machines lack, and it does the same thing to the disk.
- Find the SDK from `$ANDROID_HOME`, then `$ANDROID_SDK_ROOT`, then `~/Library/Android/sdk`.
  Find AVDs from `$ANDROID_AVD_HOME`, then `~/.android/avd`. `main.go` resolves these and passes them in
  `cleanup.Paths`, so `cleanup` itself does not read the environment.
- Warn about what depends on each runtime: "used by N simulators" / "used by N emulators", and
  "not deletable" when simctl says so. The confirmation prompt repeats these under "Check before deleting".

## Consequences

- Deleting a runtime makes the simulators or emulators that use it unusable until it is reinstalled
  (Xcode › Settings › Components, or the Android SDK Manager). Those simulators are not deleted with it.
- `simctl runtime delete` shuts down any booted simulator on that runtime first.
- Runtime deletion through simctl has not been exercised end to end in tests: tests cover parsing,
  identifier validation and usage counting only, never a real `simctl` call.
