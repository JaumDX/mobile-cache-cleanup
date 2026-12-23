// Command mobile-cache-cleanup is a terminal UI for finding and cleaning
// caches left by mobile development tools (Xcode, Android, Flutter, ...).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	tea "charm.land/bubbletea/v2"

	"mobile-cache-cleanup/internal/simulator"
	"mobile-cache-cleanup/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	dir, err := simulator.DefaultDevicesDir()
	if err != nil {
		return err
	}

	if _, err := tea.NewProgram(tui.New(ctx, dir, simulator.Delete)).Run(); err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	return nil
}
