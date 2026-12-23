# 0004. Multiple cache locations behind one `Source` interface

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Simulators were the first thing to clean. We now also look after:

| Location | Path |
| --- | --- |
| DerivedData | `~/Library/Developer/Xcode/DerivedData` |
| SwiftUI Previews | `~/Library/Developer/Xcode/UserData/Previews` |
| CocoaPods cache | `~/Library/Caches/CocoaPods` |
| CocoaPods home | `~/.cocoapods` |

More will follow (Gradle, Flutter, ...). Many of these may not exist on a given machine.
The TUI needs to show them together and let the user delete items from several of them at once.

## Decision

- Every location is a `cleanup.Source` with `Name`, `Path`, `Scan` and `Delete`. The TUI depends only
  on this interface.
- Items are the **direct children** of the location's folder (e.g. one DerivedData folder per project,
  `repos` in `~/.cocoapods`). This lets users keep what they still need, and select everything
  with one key when they don't. The generic `cleanup.Folder` source implements this.
- Simulators keep their own source, because their items come from `device.plist` and are deleted
  with `simctl` (ADR 0003).
- Each scan first checks that the location exists (`os.Stat`) and returns `cleanup.ErrNotFound` if not,
  so missing locations cost nothing and are shown as "not found" rather than as errors.
  All locations are scanned concurrently.
- `Folder.Delete` uses `os.RemoveAll`, but only on a direct child of the root. The check is purely
  path-based and refuses the root, parents, deeper paths and relative paths.
- UI: a sidebar lists locations with their size and selection count, and a panel shows the
  highlighted location's items. The selection spans all locations, and the confirmation prompt
  lists how many items and bytes go from each.
- DerivedData folders are shown without Xcode's hash suffix. Items show when they were last modified,
  so stale projects are easy to spot.

## Consequences

- Adding a plain folder cache is one line in `cleanup.Defaults`.
- Deleting SwiftUI Previews data or DerivedData while Xcode is using it can break the running build or
  preview until Xcode regenerates it. Xcode recreates both on demand, so we do not block it yet.
- Deleting `~/.cocoapods/repos` forces CocoaPods to fetch the specs repo again on the next `pod install`.
  This is intended, but it is the slowest cache to rebuild.
- Item modification times come from the child folder itself, which Xcode does not always update.
  They are a hint, not exact.
