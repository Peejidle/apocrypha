package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Styles for the footer. ANSI 16-colour indexes are used so the bar follows
// the user's terminal theme (kitty/foot colour schemes) instead of fighting it.
var (
	barStyle    = lipgloss.NewStyle().Background(lipgloss.Color("0")).Foreground(lipgloss.Color("7"))
	normalBadge = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	openBadge   = lipgloss.NewStyle().Background(lipgloss.Color("3")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	hintBadge   = lipgloss.NewStyle().Background(lipgloss.Color("5")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	segStyle    = lipgloss.NewStyle().Background(lipgloss.Color("8")).Foreground(lipgloss.Color("15")).Padding(0, 1)
	loadStyle   = lipgloss.NewStyle().Background(lipgloss.Color("0")).Foreground(lipgloss.Color("3")).Padding(0, 1)
	errSegStyle = lipgloss.NewStyle().Background(lipgloss.Color("1")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
	urlStyle    = lipgloss.NewStyle().Background(lipgloss.Color("0")).Foreground(lipgloss.Color("7")).Padding(0, 1)
	errText     = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	dimText     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// statusBar renders the full-width status line:
//
//	NORMAL  https://example.com/page             ⠋ loading  reader  chromium  1/1
func (m Model) statusBar() string {
	var badge string
	switch m.input {
	case modeURLBar:
		badge = openBadge.Render(m.input.String())
	case modeHint, modeTabList, modeSearch, modeFormPick, modeForm, modeBookmarks, modeCodePick, modeHeadings:
		badge = hintBadge.Render(m.input.String())
	default:
		badge = normalBadge.Render(m.input.String())
	}

	// Loading state: spinner while loading, ERR after a failure, else
	// nothing (a quiet bar is the "ready" state).
	var state string
	switch {
	case m.tab.loading:
		state = loadStyle.Render(m.spinner.View() + " loading")
	case m.isError:
		state = errSegStyle.Render("ERR")
	}

	right := state +
		segStyle.Render(m.modeLabel()) +
		segStyle.Render(m.backend.Name()) +
		segStyle.Render(fmt.Sprintf("tab %d/%d", m.active+1, len(m.tabs)))

	// While loading, show where we are going rather than where we were.
	url := "about:welcome"
	if m.tab.loading {
		url = m.tab.target
	} else if m.tab.page != nil {
		url = m.tab.page.URL
	}

	room := m.width - lipgloss.Width(badge) - lipgloss.Width(right)
	if room < 1 {
		// Terminal too narrow for everything: the badge and state win.
		return ansi.Truncate(badge+state, m.width, "")
	}
	middle := urlStyle.Render(ansi.Truncate(url, max(room-2, 0), "…"))
	gap := room - lipgloss.Width(middle)
	return badge + middle + barStyle.Render(strings.Repeat(" ", max(gap, 0))) + right
}

// bottomLine is the URL bar while it is open, otherwise the last message or
// the page title.
func (m Model) bottomLine() string {
	switch m.input {
	case modeURLBar:
		return m.urlbar.View()
	case modeSearch:
		return m.findbar.View() + "  " + dimText.Render(m.searchStatus())
	}

	var line string
	switch {
	case m.input == modeHint && m.message == "":
		line = m.hintLine()
	case m.input == modeCodePick:
		line = m.codePickLine()
	case m.message != "" && m.isError:
		line = errText.Render(" error: " + oneLine(m.message))
	case m.message != "":
		line = " " + oneLine(m.message)
	case m.search.query != "":
		line = fmt.Sprintf(" /%s  %s", m.search.query, dimText.Render(m.searchStatus()+"   n/N next/prev · esc clear"))
	case m.tab.page != nil:
		line = dimText.Render(" " + m.pageTitle())
	default:
		line = dimText.Render(" o: open URL   q: quit")
	}
	return ansi.Truncate(line, m.width, "…")
}

// oneLine flattens multi-line error text (rod errors can span lines) so it
// fits the single message row.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
