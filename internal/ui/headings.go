package ui

import (
	"strings"

	kb "github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Peejidle/apocrypha/internal/render"
)

// The heading list (h) shows the page's outline; enter jumps there.

// openHeadings shows the heading list, with the cursor on the section
// being read.
func (m *Model) openHeadings() {
	hs := render.Headings(m.tab.content)
	if len(hs) == 0 {
		m.setInfo("no headings on this page")
		return
	}
	m.hdCursor = 0
	for i, h := range hs {
		if h.Line <= m.vp.YOffset {
			m.hdCursor = i
		}
	}
	m.clearMessage()
	m.input = modeHeadings
}

// handleHeadingsKey handles keys in the heading list.
func (m Model) handleHeadingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	hs := render.Headings(m.tab.content)
	if len(hs) == 0 {
		m.input = modeNormal
		return m, nil
	}
	m.hdCursor = min(m.hdCursor, len(hs)-1)
	s := msg.String()
	switch {
	case s == "esc" || s == "q" || kb.Matches(msg, m.keys.Headings):
		m.input = modeNormal
	case s == "j" || s == "down" || s == "tab":
		m.hdCursor = min(m.hdCursor+1, len(hs)-1)
	case s == "k" || s == "up" || s == "shift+tab":
		m.hdCursor = max(m.hdCursor-1, 0)
	case s == "g" || s == "home":
		m.hdCursor = 0
	case s == "G" || s == "end":
		m.hdCursor = len(hs) - 1
	case s == "ctrl+d" || s == "pgdown":
		m.hdCursor = min(m.hdCursor+m.vp.Height/2, len(hs)-1)
	case s == "ctrl+u" || s == "pgup":
		m.hdCursor = max(m.hdCursor-m.vp.Height/2, 0)
	case s == "enter" || s == "l":
		m.input = modeNormal
		m.vp.SetYOffset(hs[m.hdCursor].Line)
		m.setInfo(hs[m.hdCursor].Text)
	case s == "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	}
	return m, nil
}

// headingsView fills the page area with the heading list, indented by
// level.
func (m Model) headingsView() string {
	hs := render.Headings(m.tab.content)
	lines := []string{"", "  Headings   j/k move · enter jump · esc back", ""}
	minLevel := 6
	for _, h := range hs {
		minLevel = min(minLevel, h.Level)
	}
	for i, h := range hs {
		row := "    " + strings.Repeat("  ", h.Level-minLevel) + h.Text
		row = ansi.Truncate(row, m.width, "…")
		if i == m.hdCursor {
			row = listCursor.Render(row + strings.Repeat(" ", max(m.width-ansi.StringWidth(row), 0)))
		}
		lines = append(lines, row)
	}
	return fitList(lines, m.vp.Height, 3+m.hdCursor)
}
