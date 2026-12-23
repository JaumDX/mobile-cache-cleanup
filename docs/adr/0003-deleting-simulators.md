# 0003. Deleting simulators: explicit selection, confirmation, and `simctl`

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

The TUI now lets users delete simulator devices. ADR 0001 said "default to dry-run, deleting
requires an explicit flag", which fits a CLI but not an interactive screen. We need to decide how
the TUI guards against accidental deletion and how a simulator is actually removed.

A simulator is more than its folder in `CoreSimulator/Devices`: CoreSimulator keeps a registry of
devices. Removing the folder by hand can leave Xcode showing a stale device.

## Decision

- **Guarding:** nothing is selected when the screen opens. The user checks devices
  (space, or `a` for all), presses `d`, and sees a prompt stating how many simulators and how many
  bytes will be deleted. Only `y` confirms. Any other key keeps the prompt open, and `n`/`esc` cancel.
  This replaces the dry-run flag for the interactive mode.
- **Deleting:** use `xcrun simctl delete <UDID>`, one device at a time, so CoreSimulator
  stays consistent and each failure is reported separately.
- **Validation:** only a UUID-shaped UDID is passed to `simctl`. Its keywords (`all`, `unavailable`,
  `booted`) are rejected, so a bug can never turn into "delete every simulator".
- After deletion the screen rescans, so it shows what is really left on disk.
- Running simulators are flagged in the list and in the prompt, as deleting them can fail.

## Consequences

- Deleting requires Xcode command line tools (`xcrun`). Without them, deletion fails with a clear error.
  Listing and measuring still work.
- `simctl delete` acts on the default device set only, which matches the folder we scan.
- Deletion is sequential: slower than one batched call, but failures are reported per device.
- The TUI takes the delete function as a dependency, so tests use a fake and never touch real simulators.
