// Package tui is the interactive terminal interface for mobile-cache-cleanup.
//
// The screen has a sidebar listing the cache locations (one per
// cleanup.Source) and a panel with the items of the highlighted location.
// Items can be selected across locations and deleted together after a
// confirmation prompt.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"mobile-cache-cleanup/internal/cleanup"
	"mobile-cache-cleanup/internal/diskusage"
)

// mode is what the screen is currently doing.
type mode int

const (
	modeBrowse   mode = iota // browsing locations and selecting items
	modeConfirm              // asking the user to confirm deletion
	modeDeleting             // deletion in progress
)

// catState is the scan state of one location.
type catState int

const (
	catScanning catState = iota
	catReady
	catMissing // the folder does not exist on this machine
	catFailed
)

// category is one cache location and what its last scan found.
type category struct {
	group  int // index into Model.groups
	src    cleanup.Source
	state  catState
	items  []cleanup.Item
	err    error
	total  int64
	cursor int // remembered table cursor while another location is shown
}

// selKey identifies a selected item across locations.
type selKey struct {
	cat int
	id  string
}

// target is an item queued for deletion.
type target struct {
	cat  int
	item cleanup.Item
}

// scanDoneMsg carries the result of scanning one location.
type scanDoneMsg struct {
	cat   int
	items []cleanup.Item
	err   error
}

// deleteFailure is one item that could not be deleted.
type deleteFailure struct {
	target
	err error
}

// deleteDoneMsg carries the result of deleting the selected items.
type deleteDoneMsg struct {
	deleted []target
	failed  []deleteFailure
}

// Model is the Bubble Tea model for the whole screen.
type Model struct {
	ctx      context.Context
	home     string // shown as ~ in paths
	groups   []string
	cats     []category
	cur      int // highlighted location
	selected map[selKey]bool
	mode     mode
	status   string // outcome of the last deletion

	spinner spinner.Model
	table   table.Model
	width   int
	height  int
}

// New returns a model for the given groups of sources. Nothing is scanned until Init.
func New(ctx context.Context, groups []cleanup.Group) Model {
	var names []string
	var cats []category
	for gi, g := range groups {
		names = append(names, g.Name)
		for _, src := range g.Sources {
			cats = append(cats, category{group: gi, src: src, state: catScanning})
		}
	}
	m := Model{
		ctx:      ctx,
		home:     homeDir(),
		groups:   names,
		cats:     cats,
		selected: make(map[selKey]bool),
		spinner:  spinner.New(spinner.WithSpinner(spinner.Dot)),
		table:    table.New(table.WithFocused(true)),
		width:    100,
		height:   30,
	}
	m.sync()
	return m
}

// Init starts the spinner and scans every location concurrently.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	for i := range m.cats {
		cmds = append(cmds, m.scan(i))
	}
	return tea.Batch(cmds...)
}

// scan returns a command that scans location i.
func (m Model) scan(i int) tea.Cmd {
	ctx, src := m.ctx, m.cats[i].src
	return func() tea.Msg {
		items, err := src.Scan(ctx)
		return scanDoneMsg{cat: i, items: items, err: err}
	}
}

// busy reports whether anything is running that needs the spinner.
func (m Model) busy() bool {
	if m.mode == modeDeleting {
		return true
	}
	for _, c := range m.cats {
		if c.state == catScanning {
			return true
		}
	}
	return false
}

// Update handles a message and brings the table in line with the new state.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	next.sync()
	return next, cmd
}

// update handles keys, window resizes, scan and delete results.
func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeConfirm:
			return m.updateConfirm(msg)
		case modeDeleting:
			// Ignore keys so a deletion is not cut short.
			return m, nil
		}
		if next, cmd, handled := m.updateBrowse(msg); handled {
			return next, cmd
		}

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.sync()
		return m, nil

	case scanDoneMsg:
		m.applyScan(msg)
		return m, nil

	case deleteDoneMsg:
		return m.applyDelete(msg)

	case spinner.TickMsg:
		if !m.busy() {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// updateBrowse handles keys while browsing. It reports whether it handled
// the key; unhandled keys go to the table for up/down navigation.
func (m Model) updateBrowse(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch k := msg.String(); k {
	case "q", "esc":
		return m, tea.Quit, true
	case "tab", "right", "l":
		m.switchTo((m.cur + 1) % len(m.cats))
		return m, nil, true
	case "shift+tab", "left", "h":
		m.switchTo((m.cur - 1 + len(m.cats)) % len(m.cats))
		return m, nil, true
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		// Jump to the first location of platform group N.
		g := int(k[0] - '1')
		for i, c := range m.cats {
			if c.group == g {
				m.switchTo(i)
				break
			}
		}
		return m, nil, true
	case "space", "x":
		m.toggleCurrent()
		return m, nil, true
	case "a":
		m.toggleAll()
		return m, nil, true
	case "d", "enter":
		if len(m.selected) > 0 {
			m.mode = modeConfirm
			m.status = ""
			m.sync()
		}
		return m, nil, true
	case "r":
		if m.busy() {
			return m, nil, true
		}
		m.status = ""
		cmds := []tea.Cmd{m.spinner.Tick}
		for i := range m.cats {
			m.cats[i].state = catScanning
			cmds = append(cmds, m.scan(i))
		}
		return m, tea.Batch(cmds...), true
	}
	return m, nil, false
}

// updateConfirm handles the yes/no answer to the delete prompt.
func (m Model) updateConfirm(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		m.mode = modeDeleting
		m.sync()
		return m, tea.Batch(m.spinner.Tick, m.deleteSelected())
	case "n", "N", "esc", "q":
		m.mode = modeBrowse
		m.sync()
	}
	// Any other key keeps the prompt open: deletion needs an explicit "y".
	return m, nil
}

// switchTo shows location i, remembering the cursor of the current one.
func (m *Model) switchTo(i int) {
	if i == m.cur {
		return
	}
	m.cats[m.cur].cursor = m.table.Cursor()
	m.cur = i
	m.sync()
	m.table.SetCursor(m.cats[i].cursor)
}

// toggleCurrent selects or deselects the highlighted item.
func (m *Model) toggleCurrent() {
	c := m.cats[m.cur]
	i := m.table.Cursor()
	if c.state != catReady || i < 0 || i >= len(c.items) {
		return
	}
	k := selKey{cat: m.cur, id: c.items[i].ID}
	if m.selected[k] {
		delete(m.selected, k)
	} else {
		m.selected[k] = true
	}
	m.sync()
}

// toggleAll selects every item in the current location, or clears them if
// all are already selected.
func (m *Model) toggleAll() {
	c := m.cats[m.cur]
	if c.state != catReady || len(c.items) == 0 {
		return
	}
	all := true
	for _, it := range c.items {
		if !m.selected[selKey{m.cur, it.ID}] {
			all = false
			break
		}
	}
	for _, it := range c.items {
		k := selKey{m.cur, it.ID}
		if all {
			delete(m.selected, k)
		} else {
			m.selected[k] = true
		}
	}
	m.sync()
}

// applyScan stores a scan result and drops selections that no longer exist.
func (m *Model) applyScan(msg scanDoneMsg) {
	c := &m.cats[msg.cat]
	c.items, c.err, c.total = msg.items, msg.err, 0
	switch {
	case errors.Is(msg.err, cleanup.ErrNotFound):
		c.state = catMissing
	case msg.err != nil:
		c.state = catFailed
	default:
		c.state = catReady
	}
	present := make(map[string]bool, len(c.items))
	for _, it := range c.items {
		c.total += it.Size
		present[it.ID] = true
	}
	for k := range m.selected {
		if k.cat == msg.cat && !present[k.id] {
			delete(m.selected, k)
		}
	}
	if msg.cat == m.cur {
		m.sync()
	}
}

// selectedTargets returns the selected items, grouped by location in screen order.
func (m Model) selectedTargets() []target {
	var out []target
	for ci, c := range m.cats {
		for _, it := range c.items {
			if m.selected[selKey{ci, it.ID}] {
				out = append(out, target{cat: ci, item: it})
			}
		}
	}
	return out
}

// deleteSelected returns a command that deletes the selected items one by one.
func (m Model) deleteSelected() tea.Cmd {
	targets := m.selectedTargets()
	sources := make([]cleanup.Source, len(m.cats))
	for i, c := range m.cats {
		sources[i] = c.src
	}
	ctx := m.ctx
	return func() tea.Msg {
		var res deleteDoneMsg
		for _, t := range targets {
			if err := sources[t.cat].Delete(ctx, t.item); err != nil {
				res.failed = append(res.failed, deleteFailure{target: t, err: err})
				continue
			}
			res.deleted = append(res.deleted, t)
		}
		return res
	}
}

// applyDelete reports a deletion and rescans the locations it touched.
func (m Model) applyDelete(msg deleteDoneMsg) (Model, tea.Cmd) {
	m.status = m.deleteSummary(msg)
	clear(m.selected)
	m.mode = modeBrowse

	touched := make(map[int]bool)
	for _, t := range msg.deleted {
		touched[t.cat] = true
	}
	for _, f := range msg.failed {
		touched[f.cat] = true
	}
	cmds := []tea.Cmd{m.spinner.Tick}
	for i := range m.cats {
		if touched[i] {
			m.cats[i].state = catScanning
			cmds = append(cmds, m.scan(i))
		}
	}
	m.sync()
	m.sync()
	return m, tea.Batch(cmds...)
}

// deleteSummary describes the outcome of a deletion.
func (m Model) deleteSummary(res deleteDoneMsg) string {
	var freed int64
	for _, t := range res.deleted {
		freed += t.item.Size
	}
	var lines []string
	if len(res.deleted) > 0 {
		lines = append(lines, okStyle.Render(fmt.Sprintf("✓ Deleted %s, freed %s.",
			plural(len(res.deleted), "item"), diskusage.Format(freed))))
	}
	for _, f := range res.failed {
		lines = append(lines, errStyle.Render(fmt.Sprintf("✗ Could not delete %s (%s): %v",
			f.item.Name, m.label(f.cat), f.err)))
	}
	return strings.Join(lines, "\n")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// label names location ci with its group, e.g. "iOS › Simulators".
func (m Model) label(ci int) string {
	c := m.cats[ci]
	return fmt.Sprintf("%s › %s", m.groups[c.group], c.src.Name())
}

// homeDir returns the user's home folder, or "" if it is unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// tildify shows paths under the home folder as ~/...
func (m Model) tildify(path string) string {
	if m.home == "" {
		return path
	}
	if rel, err := filepath.Rel(m.home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if rel == "." {
			return "~"
		}
		return filepath.Join("~", rel)
	}
	return path
}
