# AGENTS.md

Guidance for AI coding agents (Claude Code, Codex, Cursor, etc.) working in this repo.

## Project

`mobile-cache-cleanup` is a small Go CLI that finds and removes caches left behind by
mobile development tooling: Xcode (DerivedData, Archives, simulators), Flutter/Dart (pub cache),
Android (Gradle, AVD, build dirs), CocoaPods, and similar.

Architecture decisions live in [`docs/adr/`](docs/adr/). Read them before making structural changes.

## Commands

```sh
go run .            # run the CLI
go build ./...      # build
go test ./...       # run tests
go vet ./...        # static checks
gofmt -l .          # list unformatted files (must be empty)
```

Before you consider a change done, run `gofmt -l .`, `go vet ./...` and `go test ./...` and make sure all pass.

## Go conventions

- Follow [Effective Go](https://go.dev/doc/effective_go) and the
  [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments).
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
- Dry-run must be the default; actual deletion requires an explicit flag.
- Resolve and validate paths before deleting (no following symlinks out of the target, no empty or root paths).
- Report what would be or was removed, and the space reclaimed.

## ADRs

Write an ADR in `docs/adr/` for any decision that is hard to reverse or that a future
contributor would ask "why?" about (new dependency, package layout, deletion strategy, CLI framework).

- File name: `NNNN-short-title.md`, numbered sequentially.
- Copy [`docs/adr/template.md`](docs/adr/template.md).
- Never rewrite an accepted ADR. To change a decision, write a new one and mark the old one
  `Superseded by NNNN`.
