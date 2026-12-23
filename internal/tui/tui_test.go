package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"mobile-cache-cleanup/internal/simulator"
)

// fakeDeleter records which UDIDs it was asked to delete. It never touches
// real simulators.
type fakeDeleter struct {
	calls []string
	fail  map[string]error
}

func (f *fakeDeleter) delete(_ context.Context, udid string) error {
	f.calls = append(f.calls, udid)
	return f.fail[udid]
}

var testDevices = []simulator.Device{
	{UDID: "AAAAAAAA-0000-0000-0000-000000000001", Name: "iPhone 18 Pro", Runtime: "iOS 27.2", Size: 3_400_000_000},
	{UDID: "AAAAAAAA-0000-0000-0000-000000000002", Name: "iPad Air", Runtime: "iOS 27.2", Size: 18_300_000},
	{UDID: "AAAAAAAA-0000-0000-0000-000000000003", Name: "Apple Watch", Runtime: "watchOS 27.0", Size: 8_200, Booted: true},
}

// newLoadedModel returns a model that has finished scanning testDevices.
func newLoadedModel(t *testing.T, f *fakeDeleter) Model {
	t.Helper()
	m := New(context.Background(), t.TempDir(), f.delete)
	m = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	return update(t, m, scanDoneMsg{devices: slices.Clone(testDevices)})
}

func update(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	return next.(Model)
}

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		m = update(t, m, key(k))
	}
	return m
}

func key(k string) tea.KeyPressMsg {
	switch k {
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

// runUntil executes cmd (expanding batches) and returns the first message of type T.
func runUntil[T any](t *testing.T, cmd tea.Cmd) T {
	t.Helper()
	var zero T
	if cmd == nil {
		t.Fatalf("no command to run, want %T", zero)
	}
	switch msg := cmd().(type) {
	case T:
		return msg
	case tea.BatchMsg:
		for _, c := range msg {
			if c == nil {
				continue
			}
			if got, ok := c().(T); ok {
				return got
			}
		}
	}
	t.Fatalf("command did not produce a %T", zero)
	return zero
}

func TestSelectShowsSizeToDelete(t *testing.T) {
	m := newLoadedModel(t, &fakeDeleter{})

	view := plain(m.View().Content)
	if !strings.Contains(view, "[ ]") || !strings.Contains(view, "Nothing selected") {
		t.Fatalf("initial view should show empty checkboxes and no selection:\n%s", view)
	}

	m = press(t, m, "space", "down", "space")
	if got := len(m.selected); got != 2 {
		t.Fatalf("selected %d devices, want 2", got)
	}
	view = plain(m.View().Content)
	if !strings.Contains(view, "[x]") {
		t.Errorf("view should show checked boxes:\n%s", view)
	}
	if !strings.Contains(view, "2 simulators selected") || !strings.Contains(view, "3.4 GB will be deleted") {
		t.Errorf("view should describe the selection and its size:\n%s", view)
	}

	// Toggling again deselects.
	m = press(t, m, "space")
	if m.selected[testDevices[1].UDID] {
		t.Error("second press of space should deselect the device")
	}
}

func TestSelectAllToggles(t *testing.T) {
	m := newLoadedModel(t, &fakeDeleter{})
	m = press(t, m, "a")
	if len(m.selected) != len(testDevices) {
		t.Fatalf("after a: %d selected, want %d", len(m.selected), len(testDevices))
	}
	m = press(t, m, "a")
	if len(m.selected) != 0 {
		t.Fatalf("after a twice: %d selected, want 0", len(m.selected))
	}
}

func TestDeleteNeedsSelection(t *testing.T) {
	m := newLoadedModel(t, &fakeDeleter{})
	m = press(t, m, "d")
	if m.mode != modeBrowse {
		t.Fatalf("d with nothing selected: mode = %v, want browse", m.mode)
	}
}

func TestDeleteCanBeCancelled(t *testing.T) {
	f := &fakeDeleter{}
	m := newLoadedModel(t, f)
	m = press(t, m, "space", "d")
	if m.mode != modeConfirm {
		t.Fatalf("mode = %v, want confirm", m.mode)
	}
	if view := plain(m.View().Content); !strings.Contains(view, "Delete 1 simulator and free 3.4 GB?") {
		t.Errorf("confirm prompt missing:\n%s", view)
	}

	// Keys other than y must not confirm.
	m = press(t, m, "d", "enter", "space")
	if m.mode != modeConfirm {
		t.Fatalf("unrelated keys changed mode to %v", m.mode)
	}

	m = press(t, m, "n")
	if m.mode != modeBrowse {
		t.Fatalf("after n: mode = %v, want browse", m.mode)
	}
	if len(f.calls) != 0 {
		t.Fatalf("deleter called after cancel: %v", f.calls)
	}
	if len(m.selected) != 1 {
		t.Errorf("cancel should keep the selection")
	}
}

func TestConfirmDeletesOnlySelected(t *testing.T) {
	f := &fakeDeleter{}
	m := newLoadedModel(t, f)
	m = press(t, m, "space", "down", "space", "d")

	next, cmd := m.Update(key("y"))
	m = next.(Model)
	if m.mode != modeDeleting {
		t.Fatalf("after y: mode = %v, want deleting", m.mode)
	}
	done := runUntil[deleteDoneMsg](t, cmd)

	want := []string{testDevices[0].UDID, testDevices[1].UDID}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("deleted %v, want %v", f.calls, want)
	}

	m = update(t, m, done)
	if m.mode != modeLoading {
		t.Errorf("after deletion: mode = %v, want loading (rescan)", m.mode)
	}
	if len(m.selected) != 0 {
		t.Errorf("selection should be cleared after deletion")
	}
	if !strings.Contains(plain(m.status), "Deleted 2 simulators, freed 3.4 GB.") {
		t.Errorf("status = %q", m.status)
	}
}

func TestDeleteReportsFailures(t *testing.T) {
	boom := errors.New("device is booted")
	f := &fakeDeleter{fail: map[string]error{testDevices[2].UDID: boom}}
	m := newLoadedModel(t, f)
	m = press(t, m, "a", "d")
	if view := plain(m.View().Content); !strings.Contains(view, "running") {
		t.Errorf("confirm prompt should warn about running simulators:\n%s", view)
	}

	next, cmd := m.Update(key("y"))
	m = update(t, next.(Model), runUntil[deleteDoneMsg](t, cmd))

	if !strings.Contains(plain(m.status), "Deleted 2 simulators") {
		t.Errorf("status should report the successes: %q", m.status)
	}
	if !strings.Contains(plain(m.status), "Could not delete Apple Watch: device is booted") {
		t.Errorf("status should report the failure: %q", m.status)
	}
}

func TestRescanDropsVanishedSelections(t *testing.T) {
	m := newLoadedModel(t, &fakeDeleter{})
	m = press(t, m, "a")
	m = update(t, m, scanDoneMsg{devices: slices.Clone(testDevices[:1])})
	if len(m.selected) != 1 || !m.selected[testDevices[0].UDID] {
		t.Errorf("selected = %v, want only the remaining device", m.selected)
	}
}

// plain strips terminal styling so tests can match on visible text.
func plain(s string) string { return ansi.Strip(s) }
