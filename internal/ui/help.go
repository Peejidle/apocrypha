package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The ? popup: every keybind, drawn in a box over the current screen. It
// opens from any mode where you aren't typing text (normal, link hints,
// the tab and bookmark lists, the form picker), and any key closes it.

var (
	helpBox   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("8")).Padding(0, 1)
	helpTitle = lipgloss.NewStyle().Bold(true)
	helpKey   = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	helpDim   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// helpAvailable reports whether ? opens help in the current mode.
func (m Model) helpAvailable() bool {
	switch m.input {
	case modeNormal, modeHint, modeTabList, modeBookmarks, modeFormPick, modeCodePick, modeHeadings:
		return true
	}
	return false
}

// openHelp shows the popup over the current mode.
func (m *Model) openHelp() {
	m.helpReturn = m.input
	m.pendingG = false
	m.input = modeHelp
}

// handleHelpKey closes the popup. ctrl+c still quits.
func (m Model) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.shutdown()
		return m, tea.Quit
	}
	m.input = m.helpReturn
	return m, nil
}

// helpRows lists every binding as key / description pairs.
func (m Model) helpRows() [][2]string {
	var rows [][2]string
	for _, a := range m.keys.actions() {
		keys := a.b.Keys()
		if len(keys) == 0 {
			continue
		}
		keys = keys[:min(len(keys), 2)] // the rest are alternatives like pgdown
		labels := make([]string, len(keys))
		for i, k := range keys {
			labels[i] = keyLabel(k)
		}
		rows = append(rows, [2]string{strings.Join(labels, " "), a.b.Help().Desc})
		switch a.name {
		case "bottom":
			rows = append(rows, [2]string{"gg", "top"})
		case "close_tab":
			rows = append(rows, [2]string{"gt gT", "next / previous tab"})
		}
	}
	return rows
}

// helpView renders the popup's box for a screen of the given size.
func (m Model) helpView(width, height int) string {
	rows := m.helpRows()
	keyW, descW := 0, 0
	for _, r := range rows {
		keyW = max(keyW, ansi.StringWidth(r[0]))
		descW = max(descW, ansi.StringWidth(r[1]))
	}
	cell := func(r [2]string) string {
		return helpKey.Render(r[0]) + strings.Repeat(" ", keyW-ansi.StringWidth(r[0])+2) +
			r[1] + strings.Repeat(" ", descW-ansi.StringWidth(r[1]))
	}
	colW := keyW + 2 + descW

	// Two columns if they fit, else one.
	cols := 1
	if 2*colW+4+4 <= width {
		cols = 2
	}
	per := (len(rows) + cols - 1) / cols
	var lines []string
	for i := range per {
		var parts []string
		for c := range cols {
			if j := c*per + i; j < len(rows) {
				parts = append(parts, cell(rows[j]))
			}
		}
		lines = append(lines, strings.Join(parts, "    "))
	}

	other := []string{
		"",
		helpTitle.Render("Elsewhere"),
		helpDim.Render("link hints (f F)  type the number; enter if it could go on"),
		helpDim.Render("copy code (c)     type the number on the box's border"),
		helpDim.Render("lists (T B i)     j/k move · enter open · x delete · esc back"),
		helpDim.Render("forms             tab/shift-tab move · space toggle · enter submit"),
		helpDim.Render("typing (o / )     enter accept · esc cancel"),
	}
	if names := m.shortcutNames(); names != "" {
		other = append(other, helpDim.Render("shortcuts (o)     "+names+"  e.g. pkg slices"))
	}
	body := append([]string{helpTitle.Render("Keys"), ""}, lines...)
	body = append(body, other...)
	body = append(body, "", helpDim.Render("any key closes"))

	// Fit the height: drop lines from the middle section if needed.
	if room := height - 2; room > 0 && len(body) > room {
		body = append(body[:room-1], helpDim.Render(fmt.Sprintf("… (%d more; a taller window shows all)", len(body)-room+1)))
	}
	maxW := max(width-2, 10)
	for i, l := range body {
		body[i] = ansi.Truncate(l, maxW-4, "…")
	}
	return helpBox.Render(strings.Join(body, "\n"))
}

// overlay draws box centred over base (both multi-line strings), within a
// screen width columns wide.
func overlay(base, box string, width int) string {
	baseLines := strings.Split(base, "\n")
	boxLines := strings.Split(box, "\n")
	boxW := 0
	for _, l := range boxLines {
		boxW = max(boxW, ansi.StringWidth(l))
	}
	x := max((width-boxW)/2, 0)
	y := max((len(baseLines)-len(boxLines))/2, 0)
	for i, bl := range boxLines {
		row := y + i
		if row >= len(baseLines) {
			break
		}
		under := baseLines[row]
		left := ansi.Truncate(under, x, "")
		if w := ansi.StringWidth(left); w < x {
			left += strings.Repeat(" ", x-w)
		}
		bl += strings.Repeat(" ", boxW-ansi.StringWidth(bl))
		right := ansi.TruncateLeft(under, x+boxW, "")
		baseLines[row] = left + "\x1b[0m" + bl + "\x1b[0m" + right
	}
	return strings.Join(baseLines, "\n")
}

// shortcutNames lists the search shortcuts, alphabetically.
func (m Model) shortcutNames() string {
	names := make([]string, 0, len(m.resolver.Shortcuts))
	for n := range m.resolver.Shortcuts {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, " ")
}
