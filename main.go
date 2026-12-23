// Command mobile-cache-cleanup is a terminal UI for finding and cleaning
// caches left by mobile development tools (Xcode, Android, Flutter, ...).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	tea "charm.land/bubbletea/v2"

	"mobile-cache-cleanup/internal/android"
	"mobile-cache-cleanup/internal/cleanup"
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

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find home directory: %w", err)
	}

	locations := cleanup.Defaults(cleanup.Paths{
		Home:       home,
		AndroidSDK: android.SDKDir(home, os.Getenv),
		AVD:        android.AVDDir(home, os.Getenv),
	})

	if _, err := tea.NewProgram(tui.New(ctx, locations)).Run(); err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	return nil
}
