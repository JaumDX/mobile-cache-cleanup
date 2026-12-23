package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mobile-cache-cleanup/internal/diskusage"
)

var (
	accent = lipgloss.Color("212")
	muted  = lipgloss.Color("241")
	border = lipgloss.Color("238")

	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(accent)
	boldStyle   = lipgloss.NewStyle().Bold(true)
	dimStyle    = lipgloss.NewStyle().Foreground(muted)
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	warnStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	activeStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	pickedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Padding(0, 1)
)

const (
	sidebarWidth = 32 // including border and padding
	minWidth     = 80
	minHeight    = 20

	checkW = 3
	infoW  = 18
	sizeW  = 10
	// table cells have one column of padding on each side
	cellPad = 2
	// below this name width the Info column is dropped to make room
	minNameWithInfo = 20

	headerLines = 2 // title line + blank line
	panelTop    = 3 // location title + path + blank line
	panelBottom = 2 // blank line + path of the highlighted item
)

// sync brings the table in line with the current location, selection and
// window size, keeping the cursor where it is.
func (m *Model) sync() {
	_, innerW, innerH := m.bodySize()

	nameW := innerW - checkW - infoW - sizeW - 4*cellPad
	showInfo := nameW >= minNameWithInfo
	if !showInfo {
		nameW = innerW - checkW - sizeW - 3*cellPad
	}
	cols := []table.Column{
		{Title: "", Width: checkW},
		{Title: "Name", Width: max(nameW, 8)},
	}
	if showInfo {
		cols = append(cols, table.Column{Title: "Info", Width: infoW})
	}
	cols = append(cols, table.Column{Title: fmt.Sprintf("%*s", sizeW, "Size"), Width: sizeW})

	c := m.cats[m.cur]
	var rows []table.Row
	if c.state == catReady {
		rows = make([]table.Row, 0, len(c.items))
		for _, it := range c.items {
			check := "[ ]"
			if m.selected[selKey{m.cur, it.ID}] {
				check = "[x]"
			}
			name := it.Name
			if it.Warning != "" {
				name = fmt.Sprintf("%s (%s)", name, it.Warning)
			}
			size := diskusage.Format(it.Size)
			if it.Err != nil {
				size = "error"
			}
			row := table.Row{check, name}
			if showInfo {
				row = append(row, it.Detail)
			}
			rows = append(rows, append(row, fmt.Sprintf("%*s", sizeW, size)))
		}
	}

	// Clear rows before changing columns: the table panics if a row has
	// fewer cells than there are columns.
	cursor := m.table.Cursor()
	m.table.SetRows(nil)
	m.table.SetColumns(cols)
	m.table.SetRows(rows)
	m.table.SetWidth(innerW)
	m.table.SetHeight(max(innerH-panelTop-panelBottom, 3))
	m.table.SetCursor(cursor)
}

// bodySize returns the height of the two boxes and the inner size of the
// item panel, given the current window size and footer.
func (m Model) bodySize() (boxH, innerW, innerH int) {
	width, height := max(m.width, minWidth), max(m.height, minHeight)
	footerH := lipgloss.Height(m.footerView())
	boxH = max(height-headerLines-footerH, 8)
	innerW = width - sidebarWidth - 4 // border + padding
	innerH = boxH - 2                 // border
	return boxH, innerW, innerH
}

// View renders the screen.
func (m Model) View() tea.View {
	width := max(m.width, minWidth)
	boxH, _, _ := m.bodySize()

	sidebar := boxStyle.Width(sidebarWidth).Height(boxH).Render(m.sidebarView(boxH - 2))
	panel := boxStyle.Width(width - sidebarWidth).Height(boxH).Render(m.panelView())

	var b strings.Builder
	b.WriteString(m.headerView())
	b.WriteString("\n\n")
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, sidebar, panel))
	b.WriteString("\n")
	b.WriteString(m.footerView())

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// headerView is the title line with the total found so far.
func (m Model) headerView() string {
	var total int64
	found := 0
	for _, c := range m.cats {
		if c.state == catReady {
			total += c.total
			found++
		}
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("Mobile cache cleanup"))
	b.WriteString("  ")
	if m.busy() && m.mode != modeDeleting {
		b.WriteString(m.spinner.View())
		b.WriteString(" ")
		b.WriteString(dimStyle.Render("scanning…"))
		return b.String()
	}
	b.WriteString(dimStyle.Render(fmt.Sprintf("%s in %s", diskusage.Format(total), plural(found, "location"))))
	return b.String()
}

// sidebarView lists the locations grouped by platform, with their size and
// selection. If they do not fit in height lines, it scrolls to keep the
// highlighted location in view.
func (m Model) sidebarView(height int) string {
	const inner = sidebarWidth - 4
	const sizeCol = 9
	nameCol := inner - 2 - sizeCol

	var lines []string
	curLine := 0
	for gi, group := range m.groups {
		if gi > 0 {
			lines = append(lines, "")
		}
		total, scanning := int64(0), false
		for _, c := range m.cats {
			if c.group == gi {
				total += c.total
				scanning = scanning || c.state == catScanning
			}
		}
		groupSize := diskusage.Format(total)
		if scanning {
			groupSize = m.spinner.View()
		}
		lines = append(lines, fmt.Sprintf("%s%s",
			boldStyle.Render(fmt.Sprintf("%-*s", inner-sizeCol, group)),
			dimStyle.Render(fmt.Sprintf("%*s", sizeCol, groupSize))))

		for i, c := range m.cats {
			if c.group != gi {
				continue
			}
			marker := "  "
			if i == m.cur {
				marker = "▸ "
				curLine = len(lines)
			}
			var size string
			switch c.state {
			case catScanning:
				size = m.spinner.View()
			case catMissing:
				size = "not found"
			case catFailed:
				size = "error"
			default:
				size = diskusage.Format(c.total)
			}
			line := fmt.Sprintf("%s%-*s%*s", marker, nameCol, truncate(c.src.Name(), nameCol), sizeCol, size)
			switch {
			case i == m.cur:
				lines = append(lines, activeStyle.Render(line))
			case c.state == catMissing:
				lines = append(lines, dimStyle.Render(line))
			default:
				lines = append(lines, line)
			}
			if n, size := m.selectedIn(i); n > 0 {
				lines = append(lines, pickedStyle.Render(fmt.Sprintf("  ✓ %d selected · %s", n, diskusage.Format(size))))
			}
		}
	}

	if len(lines) > height {
		start := min(max(curLine-height/2, 0), len(lines)-height)
		lines = lines[start : start+height]
	}
	return strings.Join(lines, "\n")
}

// panelView shows the highlighted location's items.
func (m Model) panelView() string {
	c := m.cats[m.cur]
	_, innerW, _ := m.bodySize()
	var b strings.Builder
	b.WriteString(boldStyle.Render(m.label(m.cur)))
	if c.state == catReady {
		b.WriteString(dimStyle.Render(fmt.Sprintf(" · %s · %s", plural(len(c.items), "item"), diskusage.Format(c.total))))
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(truncate(m.tildify(c.src.Path()), innerW)))
	b.WriteString("\n\n")

	switch c.state {
	case catScanning:
		b.WriteString(m.spinner.View())
		b.WriteString(" Scanning…")
	case catMissing:
		b.WriteString(dimStyle.Render("This folder does not exist on this Mac. Nothing to clean."))
	case catFailed:
		b.WriteString(errStyle.Render(fmt.Sprintf("Could not scan: %v", c.err)))
	default:
		if len(c.items) == 0 {
			b.WriteString(dimStyle.Render("Empty. Nothing to clean."))
			break
		}
		b.WriteString(m.table.View())
		b.WriteString("\n\n")
		if i := m.table.Cursor(); i >= 0 && i < len(c.items) {
			b.WriteString(dimStyle.Render(truncate("→ "+m.tildify(c.items[i].Path), innerW)))
		}
	}
	return b.String()
}

// footerView shows the selection (or the confirm prompt), the last status and
// the keys, wrapped to the window width.
func (m Model) footerView() string {
	var b strings.Builder
	b.WriteString(m.selectionView())
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(m.status)
	}
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render(m.helpLine()))
	return lipgloss.NewStyle().Width(max(m.width, minWidth)).Render(b.String())
}

// selectionView summarises the selection, or asks for confirmation.
func (m Model) selectionView() string {
	targets := m.selectedTargets()
	var total int64
	locations := make(map[int]bool)
	for _, t := range targets {
		total += t.item.Size
		locations[t.cat] = true
	}

	switch {
	case m.mode == modeDeleting:
		return fmt.Sprintf("%s Deleting %s…", m.spinner.View(), plural(len(targets), "item"))
	case len(targets) == 0:
		return dimStyle.Render("Nothing selected · space selects an item · a selects all in this location")
	case m.mode != modeConfirm:
		var b strings.Builder
		fmt.Fprintf(&b, "%s selected in %s · ", plural(len(targets), "item"), plural(len(locations), "location"))
		b.WriteString(titleStyle.Render(diskusage.Format(total)))
		b.WriteString(" will be deleted")
		return b.String()
	}

	var b strings.Builder
	b.WriteString(warnStyle.Render(fmt.Sprintf("Delete %s and free %s? This cannot be undone.",
		plural(len(targets), "item"), diskusage.Format(total))))
	// One line per platform, naming its locations, so the prompt stays short
	// however many locations are involved.
	width := max(m.width, minWidth)
	for gi, group := range m.groups {
		var n int
		var size int64
		var parts []string
		for ci, c := range m.cats {
			if c.group != gi {
				continue
			}
			if cn, csize := m.selectedIn(ci); cn > 0 {
				n += cn
				size += csize
				parts = append(parts, fmt.Sprintf("%s %d", c.src.Name(), cn))
			}
		}
		if n == 0 {
			continue
		}
		b.WriteString("\n")
		line := fmt.Sprintf("  • %s: %s, %s (%s)", group, plural(n, "item"), diskusage.Format(size), strings.Join(parts, ", "))
		b.WriteString(truncate(line, width))
	}
	var warned []string
	for _, t := range targets {
		if t.item.Warning != "" {
			warned = append(warned, fmt.Sprintf("%s (%s)", t.item.Name, t.item.Warning))
		}
	}
	if len(warned) > 0 {
		b.WriteString("\n")
		line := fmt.Sprintf("  ! Check before deleting: %s", strings.Join(warned, ", "))
		b.WriteString(warnStyle.Render(truncate(line, width)))
	}
	b.WriteString("\n")
	b.WriteString(warnStyle.Render("Press y to delete, n to cancel."))
	return b.String()
}

// selectedIn returns how many items are selected in location ci, and their size.
func (m Model) selectedIn(ci int) (int, int64) {
	n, size := 0, int64(0)
	for _, it := range m.cats[ci].items {
		if m.selected[selKey{ci, it.ID}] {
			n++
			size += it.Size
		}
	}
	return n, size
}

// helpLine lists the keys available in the current mode.
func (m Model) helpLine() string {
	switch m.mode {
	case modeConfirm:
		return "y delete · n cancel"
	case modeDeleting:
		return "please wait…"
	default:
		return fmt.Sprintf("↑↓ move · ←→ location · 1-%d platform · space select · a all · d delete · r rescan · q quit", len(m.groups))
	}
}

// truncate shortens s to at most w columns, ending with "…" if cut.
func truncate(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
