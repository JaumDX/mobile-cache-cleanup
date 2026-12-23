# AGENTS.md

Guidance for AI coding agents (Claude Code, Codex, Cursor, etc.) working in this repo.

## Project

`mobile-cache-cleanup` is a small Go TUI (terminal UI) that shows how much disk space the caches
left behind by mobile development tooling use, and lets the user clean them up. Tooling covered:
Xcode (DerivedData, Archives, simulators), Flutter/Dart (pub cache),
Android (Gradle, AVD, build dirs), CocoaPods, and similar.

Layout:

- `main.go`: entry point. Sets up the context, builds the sources and starts the TUI. Keep it thin.
- `internal/cleanup`: the `Source` interface (a cache location: `Scan`, `Delete`) and `Item`.
  `Defaults(home)` lists the locations shown, grouped by platform (`Group`: Flutter, iOS, Android).
  `Folder` is the generic source: items are the entries a fixed depth below one root (`NewFolder`)
  or several labelled roots (`NewFolderSet`). Options: `WithPrefix` (name filter), `WithDepth`,
  `WithDisplayName`, `WithWarning` (on every item), `WithNewestWarning` (on the highest version). `Simulators` and `SimRuntimes` adapt `internal/simulator`; `SystemImages` and `Emulators` adapt `internal/android`.
  `Paths` carries the machine-specific folders (home, Android SDK, AVD folder) that `main.go` resolves.
- `internal/tui`: Bubble Tea model (`tui.go`: state and keys) and rendering (`view.go`).
  The only package that imports Charm libraries. It only talks to `cleanup.Source`.
- `internal/simulator`: finds Xcode simulator devices (reads `device.plist`) and runtimes
  (`simctl runtime list -j`), and deletes both via `simctl`.
- `internal/android`: finds the Android SDK, its emulator system images, and the emulators (AVDs).
- `internal/diskusage`: measures directory sizes (allocated blocks, like `du`, subfolders in parallel)
  and formats bytes.

To add a cache location: if "delete a child folder" is right for it, add a `cleanup.NewFolder(...)`
line to the right platform group in `Defaults`. If its folder also holds things that are not caches
(like `~/Library/Caches/Google`, which also holds Chrome), use `WithPrefix`. If it needs special listing or a tool's own delete command (like simulators),
write a new `Source`, with tool-specific code in its own package. See ADR 0004.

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
- With `strings.Builder`, write each piece with its own `WriteString` call instead of
  concatenating (`b.WriteString(x); b.WriteString("\n")`, not `b.WriteString(x + "\n")`),
  and use `fmt.Fprintf(&b, ...)` instead of `b.WriteString(fmt.Sprintf(...))`.
- TUI layout must fit the window: `TestViewFitsWindow` checks several sizes. Keep it passing
  when changing what is drawn.
- Names: short, clear, no stutter (`cache.Scanner`, not `cache.CacheScanner`). Exported identifiers need doc comments.

## Safety rules (this tool deletes files)

- Never delete anything outside a known, explicitly listed cache location.
- Nothing is deleted by default. In the TUI, deletion needs an explicit selection *and* a
  confirmation prompt that states how much will be removed and only accepts `y`.
  A future non-interactive mode must be dry-run unless given an explicit flag. See ADR 0003.
- Prefer the owning tool's own delete command over removing files (e.g. `xcrun simctl delete <UDID>`
  for simulators), and validate every argument before passing it on (simctl also accepts `all`).
- Tests must never perform real deletions outside `t.TempDir()`. TUI tests use a fake
  `cleanup.Source`. Test validation helpers directly, never `simulator.Delete`.
- `Folder.Delete` only removes a direct child of its root (never the root, a parent, a deeper path
  or a relative path). Symlinked children are removed as links; their targets are left alone.
- `SystemImages.Delete` only removes a folder exactly `<api>/<tag>/<abi>` below `system-images`,
  then removes parent folders only if they are empty.
- Simulator runtimes live in system-managed storage: never touch their files, only `simctl runtime delete <UUID>`.
- A `Folder` with `WithPrefix` neither lists nor deletes children outside the prefix.
- `Folder.Delete` only removes an entry exactly `depth` levels below one of its roots, then removes
  parent folders only if empty, never the root itself.
- `Emulators.Delete` only removes a `<name>.avd` folder directly in the AVD folder, plus `<name>.ini`.
- When deleting something loses data that cannot be rebuilt (archives, current IDE settings),
  mark it with `WithWarning` / `WithNewestWarning` so it shows in the list and the confirmation.
- Scans check that a location exists before walking it, and report a missing one as `ErrNotFound`.
- Report what would be or was removed, and the space reclaimed.

## ADRs

Write an ADR in `docs/adr/` for any decision that is hard to reverse or that a future
contributor would ask "why?" about (new dependency, package layout, deletion strategy, CLI framework).

- File name: `NNNN-short-title.md`, numbered sequentially.
- Copy [`docs/adr/template.md`](docs/adr/template.md).
- Never rewrite an accepted ADR. To change a decision, write a new one and mark the old one
  `Superseded by NNNN`.
