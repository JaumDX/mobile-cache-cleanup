# AGENTS.md

Guidance for AI coding agents (Claude Code, Codex, Cursor, etc.) working in this repo.

## Project

`mobile-cache-cleanup` is a small Go TUI (terminal UI) that shows how much disk space the caches
left behind by mobile development tooling use, and lets the user clean them up. Tooling covered:
Xcode (DerivedData, Archives, simulators), Flutter/Dart (pub cache),
Android (Gradle, AVD, build dirs), CocoaPods, and similar.

Layout:

- `main.go`: entry point. Sets up the context and starts the TUI. Keep it thin.
- `internal/tui`: Bubble Tea model and views. The only package that imports Charm libraries.
- `internal/simulator`: finds Xcode simulator devices and reads their `device.plist`.
- `internal/diskusage`: measures directory sizes (allocated blocks, like `du`) and formats bytes.

New cache sources (DerivedData, Gradle, pub cache, ...) get their own package under `internal/`,
with no UI code in them.

Architecture decisions live in [`docs/adr/`](docs/adr/). Read them before making structural changes.

## Commands

```sh
go run .            # run the TUI
go build ./...      # build
go test ./...       # run tests
go vet ./...        # static checks
gofmt -l .          # list unformatted files (must be empty)
```

Before you consider a change done, run `gofmt -l .`, `go vet ./...` and `go test ./...` and make sure all pass.

## Go conventions

- Follow [Effective Go](https://go.dev/doc/effective_go) and the
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments).
- TUI uses Bubble Tea **v2** (`charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2`).
  Do not use v1 import paths or v1 APIs: `View()` returns `tea.View`, keys arrive as `tea.KeyPressMsg`,
  alt screen is set with `view.AltScreen = true`. See ADR 0002.
- Never block in `Update`: run scans and other slow work in a `tea.Cmd` that returns a message.
- Prefer the standard library. Add a third-party dependency only when it clearly earns its place,
  and record why in an ADR.
- Keep `main.go` thin: parse flags, wire things up, call into packages under `internal/`.
- Errors: return them, don't panic. Wrap with context using `fmt.Errorf("...: %w", err)`.
  Handle each error once (log *or* return, not both).
- Accept interfaces, return concrete types. Define interfaces where they are consumed, and keep them small.
- Pass `context.Context` as the first parameter to anything that does I/O or may be slow.
- Use table-driven tests. Use `t.TempDir()` for anything touching the filesystem; never touch real user caches in tests.
- Names: short, clear, no stutter (`cache.Scanner`, not `cache.CacheScanner`). Exported identifiers need doc comments.

## Safety rules (this tool deletes files)

- Never delete anything outside a known, explicitly listed cache location.
- Nothing is deleted by default. In the TUI, deletion needs an explicit selection *and* a
  confirmation prompt that states how much will be removed and only accepts `y`.
  A future non-interactive mode must be dry-run unless given an explicit flag. See ADR 0003.
- Prefer the owning tool's own delete command over removing files (e.g. `xcrun simctl delete <UDID>`
  for simulators), and validate every argument before passing it on (simctl also accepts `all`).
- Tests must never perform real deletions. Inject the delete function and use a fake
  (see `tui.DeleteFunc`); test validation helpers directly, never the real delete call.
- Resolve and validate paths before deleting (no following symlinks out of the target, no empty or root paths).
- Report what would be or was removed, and the space reclaimed.

## ADRs

Write an ADR in `docs/adr/` for any decision that is hard to reverse or that a future
contributor would ask "why?" about (new dependency, package layout, deletion strategy, CLI framework).

- File name: `NNNN-short-title.md`, numbered sequentially.
- Copy [`docs/adr/template.md`](docs/adr/template.md).
- Never rewrite an accepted ADR. To change a decision, write a new one and mark the old one
  `Superseded by NNNN`.
