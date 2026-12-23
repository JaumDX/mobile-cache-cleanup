// Package tui is the interactive terminal interface for mobile-cache-cleanup.
package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mobile-cache-cleanup/internal/diskusage"
	"mobile-cache-cleanup/internal/simulator"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	warnStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
)

// DeleteFunc deletes one simulator device. Production code passes
// simulator.Delete; tests pass a fake.
type DeleteFunc func(ctx context.Context, udid string) error

// mode is what the screen is currently doing.
type mode int

const (
	modeLoading  mode = iota // scanning and measuring
	modeBrowse               // showing the table, selecting devices
	modeConfirm              // asking the user to confirm deletion
	modeDeleting             // deletion in progress
)

// scanDoneMsg carries the result of scanning the simulator devices folder.
type scanDoneMsg struct {
	devices []simulator.Device
	err     error
}

// deleteFailure is one device that could not be deleted.
type deleteFailure struct {
	device simulator.Device
	err    error
}

// deleteDoneMsg carries the result of deleting the selected devices.
type deleteDoneMsg struct {
	deleted []simulator.Device
	failed  []deleteFailure
}

// Model is the Bubble Tea model for the simulator screen.
type Model struct {
	ctx      context.Context
	dir      string
	deleteFn DeleteFunc

	mode     mode
	err      error  // scan error
	status   string // result of the last deletion, shown in the footer
	devices  []simulator.Device
	selected map[string]bool // by UDID
	total    int64

	spinner spinner.Model
	table   table.Model
	width   int
	height  int
}

// New returns a model that scans the simulator devices in dir and deletes
// the ones the user selects with deleteFn.
func New(ctx context.Context, dir string, deleteFn DeleteFunc) Model {
	return Model{
		ctx:      ctx,
		dir:      dir,
		deleteFn: deleteFn,
		mode:     modeLoading,
		selected: make(map[string]bool),
		spinner:  spinner.New(spinner.WithSpinner(spinner.Dot)),
		table:    table.New(table.WithFocused(true)),
	}
}

// Init starts the spinner and the scan.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.scan)
}

func (m Model) scan() tea.Msg {
	devices, err := simulator.Scan(m.ctx, m.dir)
	return scanDoneMsg{devices: devices, err: err}
}

// deleteSelected returns a command that deletes the selected devices one by one.
func (m Model) deleteSelected() tea.Cmd {
	targets := m.selectedDevices()
	ctx, deleteFn := m.ctx, m.deleteFn
	return func() tea.Msg {
		var res deleteDoneMsg
		for _, d := range targets {
			if err := deleteFn(ctx, d.UDID); err != nil {
				res.failed = append(res.failed, deleteFailure{device: d, err: err})
				continue
			}
			res.deleted = append(res.deleted, d)
		}
		return res
	}
}

// selectedDevices returns the selected devices in table order.
func (m Model) selectedDevices() []simulator.Device {
	var out []simulator.Device
	for _, d := range m.devices {
		if m.selected[d.UDID] {
			out = append(out, d)
		}
	}
	return out
}

// selectedSize returns the total size of the selected devices.
func (m Model) selectedSize() int64 {
	var n int64
	for _, d := range m.selectedDevices() {
		n += d.Size
	}
	return n
}

// Update handles keys, window resizes, scan and delete results.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeConfirm:
			return m.updateConfirm(msg)
		case modeBrowse:
			if next, cmd, handled := m.updateBrowse(msg); handled {
				return next, cmd
			}
		case modeLoading:
			if msg.String() == "q" || msg.String() == "esc" {
				return m, tea.Quit
			}
			return m, nil
		default:
			// While deleting, ignore keys so a deletion is not cut short.
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layoutTable()
		return m, nil

	case scanDoneMsg:
		m.mode = modeBrowse
		m.err = msg.err
		m.devices = msg.devices
		m.total = 0
		present := make(map[string]bool, len(m.devices))
		for _, d := range m.devices {
			m.total += d.Size
			present[d.UDID] = true
		}
		// Drop selections for devices that no longer exist.
		for udid := range m.selected {
			if !present[udid] {
				delete(m.selected, udid)
			}
		}
		m.layoutTable()
		return m, nil

	case deleteDoneMsg:
		m.status = deleteSummary(msg)
		clear(m.selected)
		// Rescan so the table reflects what is really left on disk.
		m.mode = modeLoading
		return m, tea.Batch(m.spinner.Tick, m.scan)

	case spinner.TickMsg:
		if m.mode != modeLoading && m.mode != modeDeleting {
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

// updateBrowse handles keys while the table is shown. It reports whether it
// handled the key; unhandled keys go to the table for navigation.
func (m Model) updateBrowse(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit, true
	case "r":
		m.mode = modeLoading
		m.err = nil
		m.status = ""
		return m, tea.Batch(m.spinner.Tick, m.scan), true
	case "space", "x":
		if i := m.table.Cursor(); i >= 0 && i < len(m.devices) {
			udid := m.devices[i].UDID
			if m.selected[udid] {
				delete(m.selected, udid)
			} else {
				m.selected[udid] = true
			}
			m.refreshRows()
		}
		return m, nil, true
	case "a":
		if len(m.selected) == len(m.devices) {
			clear(m.selected)
		} else {
			for _, d := range m.devices {
				m.selected[d.UDID] = true
			}
		}
		m.refreshRows()
		return m, nil, true
	case "d", "enter":
		if len(m.selected) > 0 {
			m.mode = modeConfirm
			m.status = ""
		}
		return m, nil, true
	}
	return m, nil, false
}

// updateConfirm handles the yes/no answer to the delete prompt.
func (m Model) updateConfirm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		m.mode = modeDeleting
		return m, tea.Batch(m.spinner.Tick, m.deleteSelected())
	case "n", "N", "esc", "q":
		m.mode = modeBrowse
	}
	// Any other key keeps the prompt open: deletion needs an explicit "y".
	return m, nil
}

// deleteSummary describes the outcome of a deletion for the footer.
func deleteSummary(res deleteDoneMsg) string {
	var freed int64
	for _, d := range res.deleted {
		freed += d.Size
	}
	var b strings.Builder
	if len(res.deleted) > 0 {
		b.WriteString(okStyle.Render(fmt.Sprintf("Deleted %s, freed %s.",
			plural(len(res.deleted), "simulator"), diskusage.Format(freed))))
	}
	for _, f := range res.failed {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(errStyle.Render(fmt.Sprintf("Could not delete %s: %v", displayName(f.device), f.err)))
	}
	return b.String()
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func displayName(d simulator.Device) string {
	if d.Name == "" {
		return "(unknown device)"
	}
	return d.Name
}

const (
	checkW   = 3
	runtimeW = 14
	sizeW    = 10
	udidW    = 36
)

// layoutTable sizes the columns to the window and fills in the rows.
func (m *Model) layoutTable() {
	width := max(m.width, 60)
	showUDID := width >= 100
	// Each column has one cell of padding on both sides.
	nameW := width - checkW - runtimeW - sizeW - 8
	if showUDID {
		nameW -= udidW + 2
	}
	nameW = max(nameW, 16)

	cols := []table.Column{
		{Title: "", Width: checkW},
		{Title: "Device", Width: nameW},
		{Title: "Runtime", Width: runtimeW},
		{Title: "Size", Width: sizeW},
	}
	if showUDID {
		cols = append(cols, table.Column{Title: "UDID", Width: udidW})
	}

	// Clear rows before changing columns so the table never renders a row
	// with more cells than columns; refreshRows restores the cursor.
	cursor := m.table.Cursor()
	m.table.SetRows(nil)
	m.table.SetColumns(cols)
	m.table.SetWidth(width)
	m.table.SetHeight(max(m.height-footerHeight, 5))
	m.refreshRows()
	m.table.SetCursor(cursor)
}

// footerHeight is the number of lines reserved for the title and footer.
const footerHeight = 9

// refreshRows rebuilds the table rows (checkboxes, sizes) keeping the cursor in place.
func (m *Model) refreshRows() {
	showUDID := len(m.table.Columns()) == 5
	rows := make([]table.Row, 0, len(m.devices))
	for _, d := range m.devices {
		check := "[ ]"
		if m.selected[d.UDID] {
			check = "[x]"
		}
		name := displayName(d)
		if d.Booted {
			name += " (running)"
		}
		size := fmt.Sprintf("%*s", sizeW, diskusage.Format(d.Size))
		if d.Err != nil {
			size = fmt.Sprintf("%*s", sizeW, "error")
		}
		row := table.Row{check, name, d.Runtime, size}
		if showUDID {
			row = append(row, d.UDID)
		}
		rows = append(rows, row)
	}
	cursor := m.table.Cursor()
	m.table.SetRows(rows)
	m.table.SetCursor(cursor)
}

// View renders the screen.
func (m Model) View() tea.View {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Simulator devices"))
	b.WriteString("  " + dimStyle.Render(m.dir) + "\n\n")

	switch {
	case m.mode == modeLoading:
		fmt.Fprintf(&b, "%s Measuring simulator devices…\n", m.spinner.View())
		if m.status != "" {
			b.WriteString("\n" + m.status + "\n")
		}
	case m.mode == modeDeleting:
		n := len(m.selected)
		fmt.Fprintf(&b, "%s Deleting %s…\n", m.spinner.View(), plural(n, "simulator"))
	case m.err != nil:
		b.WriteString(errStyle.Render("Error: "+m.err.Error()) + "\n")
	case len(m.devices) == 0:
		b.WriteString("No simulator devices found.\n")
		if m.status != "" {
			b.WriteString("\n" + m.status + "\n")
		}
	default:
		b.WriteString(m.table.View() + "\n\n")
		fmt.Fprintf(&b, "%s · %s total\n",
			plural(len(m.devices), "device"), diskusage.Format(m.total))
		b.WriteString(m.selectionLine() + "\n")
		if m.status != "" {
			b.WriteString(m.status + "\n")
		}
	}

	b.WriteString("\n" + dimStyle.Render(m.helpLine()))

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// selectionLine describes the selection, or the confirmation prompt.
func (m Model) selectionLine() string {
	n := len(m.selected)
	if n == 0 {
		return dimStyle.Render("Nothing selected.")
	}
	size := diskusage.Format(m.selectedSize())
	if m.mode == modeConfirm {
		line := warnStyle.Render(fmt.Sprintf("Delete %s and free %s? This cannot be undone. [y/N]",
			plural(n, "simulator"), size))
		for _, d := range m.selectedDevices() {
			if d.Booted {
				line += "\n" + warnStyle.Render("Some selected simulators are running; deleting them may fail.")
				break
			}
		}
		return line
	}
	return fmt.Sprintf("%s selected · %s will be deleted",
		plural(n, "simulator"), titleStyle.Render(size))
}

// helpLine lists the keys available in the current mode.
func (m Model) helpLine() string {
	switch m.mode {
	case modeConfirm:
		return "y delete · n cancel"
	case modeBrowse:
		if len(m.devices) > 0 {
			return "↑/↓ move · space select · a all/none · d delete selected · r rescan · q quit"
		}
		return "r rescan · q quit"
	case modeDeleting:
		return "please wait…"
	default:
		return "q quit"
	}
}
