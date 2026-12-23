# 0002. Interactive TUI built with Bubble Tea

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

ADR 0001 made this a command-line tool. Deciding what to clean is a visual task: users need
to see each cache location and how much space it uses before choosing what to delete. A plain
CLI that prints a list and asks for flags makes that awkward. We want an interactive terminal UI.

Writing a TUI on the standard library alone means handling raw terminal mode, key parsing,
resizing and redrawing ourselves. That is a lot of code that has nothing to do with cleaning caches.

## Decision

- The tool is an interactive TUI.
- Use [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) (`charm.land/bubbletea/v2`) for the
  program loop, [Bubbles v2](https://github.com/charmbracelet/bubbles) for ready-made components
  (table, spinner), and [Lip Gloss v2](https://github.com/charmbracelet/lipgloss) for styling.
- All UI code lives in `internal/tui`. Scanning and measuring live in their own packages
  (`internal/simulator`, `internal/diskusage`) and know nothing about the UI, so they can be
  tested without a terminal and reused for a non-interactive mode later.

## Consequences

- This is the first set of third-party dependencies, an exception to "standard library first"
  that we accept for the TUI only.
- Bubble Tea is widely used and actively maintained, and its Elm-style model
  (`Init` / `Update` / `View`) keeps UI state in one place and easy to reason about.
- v2 moved to the `charm.land` import paths. Much of the code and examples online still target
  v1 (`github.com/charmbracelet/...`) and won't compile here as written.
- Long work (scanning, measuring) must run inside `tea.Cmd`s so the UI never blocks.
