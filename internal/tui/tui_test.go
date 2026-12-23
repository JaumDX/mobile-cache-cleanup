package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"mobile-cache-cleanup/internal/cleanup"
)

// fakeSource is an in-memory cleanup.Source. It records deletions and never
// touches the filesystem or real simulators.
type fakeSource struct {
	name    string
	items   []cleanup.Item
	scanErr error
	fail    map[string]error
	deleted []string
}

func (f *fakeSource) Name() string { return f.name }
func (f *fakeSource) Path() string { return "/fake/" + f.name }

func (f *fakeSource) Scan(context.Context) ([]cleanup.Item, error) {
	if f.scanErr != nil {
		return nil, f.scanErr
	}
	return slices.Clone(f.items), nil
}

func (f *fakeSource) Delete(_ context.Context, it cleanup.Item) error {
	f.deleted = append(f.deleted, it.ID)
	return f.fail[it.ID]
}

// newFakes returns three locations: simulators, DerivedData, and a missing one.
func newFakes() (sims, dd, missing *fakeSource) {
	sims = &fakeSource{name: "Simulators", items: []cleanup.Item{
		{ID: "SIM-1", Name: "iPhone 18 Pro", Detail: "iOS 27.2", Path: "/fake/sim/1", Size: 3_400_000_000},
		{ID: "SIM-2", Name: "iPad Air", Detail: "iOS 27.2", Path: "/fake/sim/2", Size: 18_300_000},
		{ID: "SIM-3", Name: "Apple Watch", Detail: "watchOS 27.0", Path: "/fake/sim/3", Size: 8_200, Warning: "running"},
	}}
	dd = &fakeSource{name: "DerivedData", items: []cleanup.Item{
		{ID: "MyApp-abc", Name: "MyApp", Detail: "3 days ago", Path: "/fake/dd/MyApp-abc", Size: 1_200_000_000},
		{ID: "Other-def", Name: "Other", Detail: "5 months ago", Path: "/fake/dd/Other-def", Size: 600_000_000},
	}}
	missing = &fakeSource{name: "CocoaPods cache", scanErr: cleanup.ErrNotFound}
	return sims, dd, missing
}

// newLoadedModel returns a 120x40 model with every location scanned. The
// sources are grouped as iOS (sims, dd) and Android (missing), mirroring the
// real layout closely enough to exercise grouping.
func newLoadedModel(t *testing.T, sims, dd, missing *fakeSource) Model {
	t.Helper()
	return loadGroups(t, []cleanup.Group{
		{Name: "iOS", Sources: []cleanup.Source{sims, dd}},
		{Name: "Android", Sources: []cleanup.Source{missing}},
	})
}

func loadGroups(t *testing.T, groups []cleanup.Group) Model {
	t.Helper()
	m := New(context.Background(), groups)
	m = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	for i := range m.cats {
		m = update(t, m, m.scan(i)())
	}
	return m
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
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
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

// screen renders the model as plain text.
func screen(m Model) string { return ansi.Strip(m.View().Content) }

func TestInitialScanStates(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)

	view := screen(m)
	for _, want := range []string{"Simulators", "3.4 GB", "DerivedData", "1.8 GB", "CocoaPods cache", "not found", "iPhone 18 Pro", "Nothing selected"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
	if !strings.Contains(view, "5.2 GB in 2 locations") {
		t.Errorf("header should total the locations found:\n%s", view)
	}
}

func TestSwitchLocationKeepsCursor(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)

	m = press(t, m, "down", "down", "tab")
	if m.cur != 1 {
		t.Fatalf("after tab: cur = %d, want 1", m.cur)
	}
	if view := screen(m); !strings.Contains(view, "MyApp") || strings.Contains(view, "iPad Air") {
		t.Errorf("DerivedData panel should be shown:\n%s", view)
	}
	m = press(t, m, "right")
	if view := screen(m); !strings.Contains(view, "does not exist") {
		t.Errorf("missing location should say so:\n%s", view)
	}
	m = press(t, m, "right") // wraps around to Simulators
	if m.cur != 0 || m.table.Cursor() != 2 {
		t.Errorf("back on Simulators: cur = %d cursor = %d, want 0 and 2", m.cur, m.table.Cursor())
	}
	m = press(t, m, "2") // Android group
	if m.cur != 2 {
		t.Errorf("after 2: cur = %d, want 2 (first Android location)", m.cur)
	}
	m = press(t, m, "1") // iOS group
	if m.cur != 0 {
		t.Errorf("after 1: cur = %d, want 0", m.cur)
	}
}

func TestSelectAcrossLocations(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)

	m = press(t, m, "space", "tab", "a")
	if got := len(m.selected); got != 3 {
		t.Fatalf("selected %d items, want 3", got)
	}
	view := screen(m)
	for _, want := range []string{
		"3 items selected in 2 locations · 5.2 GB will be deleted",
		"✓ 1 selected · 3.4 GB",
		"✓ 2 selected · 1.8 GB",
		"[x]",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}

	// a again clears only this location.
	m = press(t, m, "a")
	if len(m.selected) != 1 {
		t.Errorf("after second a: %d selected, want 1 (simulator kept)", len(m.selected))
	}
}

func TestMissingLocationIgnoresSelectKeys(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)
	m = press(t, m, "2", "space", "a", "d")
	if len(m.selected) != 0 || m.mode != modeBrowse {
		t.Errorf("missing location: selected = %d, mode = %v; want 0, browse", len(m.selected), m.mode)
	}
}

func TestDeleteCanBeCancelled(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)
	m = press(t, m, "space", "tab", "space", "d")
	if m.mode != modeConfirm {
		t.Fatalf("mode = %v, want confirm", m.mode)
	}
	view := screen(m)
	for _, want := range []string{
		"Delete 2 items and free 4.6 GB? This cannot be undone.",
		"• iOS: 2 items, 4.6 GB (Simulators 1, DerivedData 1)",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("confirm prompt missing %q:\n%s", want, view)
		}
	}

	// Keys other than y must not confirm.
	m = press(t, m, "d", "enter", "space", "a")
	if m.mode != modeConfirm {
		t.Fatalf("unrelated keys changed mode to %v", m.mode)
	}
	m = press(t, m, "n")
	if m.mode != modeBrowse {
		t.Fatalf("after n: mode = %v, want browse", m.mode)
	}
	if len(sims.deleted)+len(dd.deleted) != 0 {
		t.Fatalf("deleted after cancel: %v %v", sims.deleted, dd.deleted)
	}
	if len(m.selected) != 2 {
		t.Errorf("cancel should keep the selection")
	}
}

func TestConfirmDeletesOnlySelected(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)
	m = press(t, m, "down", "space", "tab", "a", "d")

	next, cmd := m.Update(key("y"))
	m = next.(Model)
	if m.mode != modeDeleting {
		t.Fatalf("after y: mode = %v, want deleting", m.mode)
	}
	done := runUntil[deleteDoneMsg](t, cmd)
	if !slices.Equal(sims.deleted, []string{"SIM-2"}) {
		t.Errorf("simulators deleted %v, want [SIM-2]", sims.deleted)
	}
	if !slices.Equal(dd.deleted, []string{"MyApp-abc", "Other-def"}) {
		t.Errorf("DerivedData deleted %v, want both", dd.deleted)
	}
	if len(missing.deleted) != 0 {
		t.Errorf("missing location deleted %v", missing.deleted)
	}

	m = update(t, m, done)
	if m.mode != modeBrowse || len(m.selected) != 0 {
		t.Errorf("after deletion: mode = %v, selected = %d; want browse, 0", m.mode, len(m.selected))
	}
	if m.cats[0].state != catScanning || m.cats[1].state != catScanning || m.cats[2].state != catMissing {
		t.Errorf("only touched locations should rescan: states = %v %v %v",
			m.cats[0].state, m.cats[1].state, m.cats[2].state)
	}
	if !strings.Contains(ansi.Strip(m.status), "Deleted 3 items, freed 1.8 GB.") {
		t.Errorf("status = %q", ansi.Strip(m.status))
	}
}

func TestDeleteReportsFailures(t *testing.T) {
	sims, dd, missing := newFakes()
	sims.fail = map[string]error{"SIM-3": errors.New("device is booted")}
	m := newLoadedModel(t, sims, dd, missing)
	m = press(t, m, "a", "d")
	if view := screen(m); !strings.Contains(view, "Check before deleting: Apple Watch (running)") {
		t.Errorf("confirm prompt should warn about running simulators:\n%s", view)
	}

	next, cmd := m.Update(key("y"))
	m = update(t, next.(Model), runUntil[deleteDoneMsg](t, cmd))
	status := ansi.Strip(m.status)
	if !strings.Contains(status, "Deleted 2 items") {
		t.Errorf("status should report the successes: %q", status)
	}
	if !strings.Contains(status, "Could not delete Apple Watch (iOS › Simulators): device is booted") {
		t.Errorf("status should report the failure: %q", status)
	}
}

func TestRescanDropsVanishedSelections(t *testing.T) {
	sims, dd, missing := newFakes()
	m := newLoadedModel(t, sims, dd, missing)
	m = press(t, m, "a", "tab", "a")
	sims.items = sims.items[:1]
	m = update(t, m, m.scan(0)())
	if len(m.selected) != 3 || !m.selected[selKey{0, "SIM-1"}] {
		t.Errorf("selected = %v, want SIM-1 plus both DerivedData items", m.selected)
	}
}

// fullGroups mirrors cleanup.Defaults: 3 platforms, 12 locations.
func fullGroups() []cleanup.Group {
	sims, dd, _ := newFakes()
	folder := func(name string) *fakeSource {
		return &fakeSource{name: name, items: []cleanup.Item{
			{ID: name + "-1", Name: name + " item", Detail: "today", Path: "/fake/" + name + "/1", Size: 1_000_000},
		}}
	}
	missing := func(name string) *fakeSource { return &fakeSource{name: name, scanErr: cleanup.ErrNotFound} }
	runtimes := &fakeSource{name: "Runtimes", items: []cleanup.Item{
		{ID: "RT-1", Name: "iOS 27.2", Detail: "build 24B8117", Size: 8_315_434_484, Warning: "used by 11 simulators"},
		{ID: "RT-2", Name: "watchOS 27.0", Detail: "build 24R362", Size: 3_814_435_665, Warning: "used by 8 simulators"},
	}}
	return []cleanup.Group{
		{Name: "Flutter", Sources: []cleanup.Source{folder("Pub cache")}},
		{Name: "iOS", Sources: []cleanup.Source{sims, runtimes, dd, folder("SwiftUI Previews"), missing("CocoaPods cache"), missing("CocoaPods home")}},
		{Name: "Android", Sources: []cleanup.Source{folder("System images"), missing("Android Studio"), folder("Gradle caches"), folder("Gradle wrapper"), folder("Gradle daemon")}},
	}
}

func TestSidebarGroupsAndScrolls(t *testing.T) {
	m := loadGroups(t, fullGroups())
	view := screen(m)
	for _, want := range []string{"Flutter", "iOS", "Android", "Pub cache", "Gradle daemon"} {
		if !strings.Contains(view, want) {
			t.Errorf("120x40 view missing %q:\n%s", want, view)
		}
	}

	// In a short window the sidebar scrolls to keep the highlighted location visible.
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	m = press(t, m, "3", "right", "right", "right", "right") // Android › Gradle daemon
	if view := screen(m); !strings.Contains(view, "▸ Gradle daemon") {
		t.Errorf("highlighted location scrolled out of view:\n%s", view)
	}
	if view := screen(m); !strings.Contains(view, "Android › Gradle daemon") {
		t.Errorf("panel title should name the platform:\n%s", view)
	}
}

func TestViewFitsWindow(t *testing.T) {
	sizes := []struct{ w, h int }{{80, 20}, {100, 30}, {160, 50}}
	for _, sz := range sizes {
		m := loadGroups(t, fullGroups())
		m = update(t, m, tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		for _, state := range []string{"browse", "confirm"} {
			if state == "confirm" {
				// Select something in every location that has items.
				for range m.cats {
					m = press(t, m, "a", "tab")
				}
				m = press(t, m, "d")
				if m.mode != modeConfirm {
					t.Fatalf("mode = %v, want confirm", m.mode)
				}
			}
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > sz.h {
				t.Errorf("%dx%d %s: %d lines, want at most %d", sz.w, sz.h, state, len(lines), sz.h)
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w > sz.w {
					t.Errorf("%dx%d %s: line %d is %d wide, want at most %d: %q", sz.w, sz.h, state, i, w, sz.w, ansi.Strip(l))
				}
			}
		}
	}
}

// TestRealDefaultsFit renders the real list of locations. Scan results are
// injected, so nothing touches the disk or runs xcrun.
func TestRealDefaultsFit(t *testing.T) {
	home := t.TempDir()
	groups := cleanup.Defaults(cleanup.Paths{Home: home, AndroidSDK: home + "/sdk", AVD: home + "/avd"})
	m := New(context.Background(), groups)
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	for i := range m.cats {
		msg := scanDoneMsg{cat: i, err: cleanup.ErrNotFound}
		if i%2 == 0 {
			msg = scanDoneMsg{cat: i, items: []cleanup.Item{
				{ID: "x", Name: "An item with a fairly long name to truncate", Detail: "today", Path: "/x", Size: 1_000_000, Warning: "current version"},
			}}
		}
		m = update(t, m, msg)
	}

	// Walk through every location and select its items; the screen must fit each time.
	seen := make(map[string]bool)
	for range m.cats {
		m = press(t, m, "a")
		seen[m.label(m.cur)] = true
		assertFits(t, m, 80, 20)
		if view := screen(m); !strings.Contains(view, "▸ "+truncate(m.cats[m.cur].src.Name(), 17)) {
			t.Errorf("highlighted %s not visible in sidebar:\n%s", m.label(m.cur), view)
		}
		m = press(t, m, "tab")
	}
	if len(seen) != len(m.cats) {
		t.Errorf("visited %d locations, want %d", len(seen), len(m.cats))
	}
	m = press(t, m, "d")
	assertFits(t, m, 80, 20)
}

func assertFits(t *testing.T, m Model, w, h int) {
	t.Helper()
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) > h {
		t.Errorf("%s: %d lines, want at most %d", m.label(m.cur), len(lines), h)
	}
	for i, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			t.Errorf("%s: line %d is %d wide: %q", m.label(m.cur), i, lw, ansi.Strip(l))
		}
	}
}
