# 0001. Build the cache cleaner as a Go CLI

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

Mobile development tools leave large caches on disk: Xcode DerivedData and simulators,
Gradle and Android build output, Flutter and pub caches, CocoaPods. Cleaning them by hand
means remembering many paths and commands. We want one tool that finds these caches,
shows how much space they use, and removes them safely.

## Decision

- Write it in Go, as a single command-line binary.
- Use the standard library first. The module is `mobile-cache-cleanup`.
- Target macOS first, since Xcode only runs there. Keep paths per platform so Linux can be added later.
- Default to dry-run. Deleting requires an explicit flag.

## Consequences

- One static binary with no runtime to install. Easy to distribute (`go install`, Homebrew, release builds).
- Fast filesystem walking and simple concurrency for measuring cache sizes.
- Cache locations must be kept in code and updated as the tools change their layouts.
- Dry-run by default adds a step for users, but a deletion mistake costs far more.
