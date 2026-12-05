package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/render"
)

// toggleReader switches between reader mode (the main content, extracted by
// readability) and the full page. The setting is global; the active tab is
// converted again from its snapshot straight away, other tabs when they are
// next shown. Nothing is re-fetched.
func (m *Model) toggleReader() tea.Cmd {
	if m.mode == render.Reader {
		m.mode = render.Full
		m.setInfo("full page")
	} else {
		m.mode = render.Reader
		m.setInfo("reader mode")
	}
	if m.tab.page == nil {
		return m.rerender(m.tab)
	}
	return m.reextract(m.tab)
}

// modeLabel is the render mode for the status bar. In reader mode it says
// so when the page had no article to extract and is shown whole.
func (m Model) modeLabel() string {
	t := m.tab
	if m.mode == render.Reader && t.page != nil && !t.loading &&
		t.docOpts.Mode == render.Reader && !t.doc.Extracted {
		if t.doc.MainArea {
			return "reader: main area"
		}
		return "reader: full page"
	}
	return m.mode.String()
}
