package ui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/render"
)

// tab is one browsing context: its own backend session (a Chromium page
// target), history, and rendered content.
type tab struct {
	id   int // stable identity; async results are matched by it
	sess browser.Session

	history History

	page *browser.Page   // last successfully loaded page; nil before the first
	doc  render.Document // its Markdown, cached so resizes only re-run glamour
	// docOpts are the options doc was converted with; if the settings
	// change (R, I), the page is converted again from its snapshot.
	docOpts render.Options
	pics    map[int]pic // images sent to the terminal, by image N

	// content is doc rendered at contentWidth. The viewport shows the active
	// tab's content; other tabs keep theirs (and their scroll offset) here
	// until they are switched to.
	content      string
	contentWidth int
	offset       int

	loading bool
	target  string // URL being loaded, shown in the status bar while loading

	seq       int                // bumped per navigation; stale results are ignored
	renderSeq int                // bumped per render; stale renders are ignored
	cancel    context.CancelFunc // cancels the in-flight navigation, if any
}

// newTab makes a tab showing the welcome page. It does not add it to m.tabs.
func (m *Model) newTab() *tab {
	m.nextTabID++
	return &tab{
		id:   m.nextTabID,
		sess: m.backend.NewSession(),
		doc:  render.Document{Markdown: welcomeMarkdown},
	}
}

// tabByID finds an open tab, or returns nil if it has been closed.
func (m Model) tabByID(id int) *tab {
	for _, t := range m.tabs {
		if t.id == id {
			return t
		}
	}
	return nil
}

// indexOf returns t's position in the tab list, or -1.
func (m Model) indexOf(t *tab) int {
	for i, x := range m.tabs {
		if x == t {
			return i
		}
	}
	return -1
}

// openInNewTab opens raw in a new tab right after the current one and
// switches to it.
func (m *Model) openInNewTab(raw string) tea.Cmd {
	if _, err := browser.NormalizeURL(raw); err != nil {
		m.setError(err) // don't leave an empty tab behind for a typo
		return nil
	}
	t := m.newTab()
	at := m.active + 1
	m.tabs = append(m.tabs[:at], append([]*tab{t}, m.tabs[at:]...)...)
	return tea.Batch(m.activate(at), m.navigate(t, raw, navPush))
}

// activate switches to tab i (wrapping around), restoring its content and
// scroll position.
func (m *Model) activate(i int) tea.Cmd {
	n := len(m.tabs)
	i = ((i % n) + n) % n

	if m.tab != nil && m.indexOf(m.tab) >= 0 {
		m.tab.offset = m.vp.YOffset
	}
	m.active = i
	m.tab = m.tabs[i]
	m.search = searchState{}
	m.layout() // the tab bar appears or disappears with the second tab

	m.vp.SetContent(m.tab.content)
	m.vp.SetYOffset(m.tab.offset)

	cmds := []tea.Cmd{m.windowTitle()}
	stale := m.tab.page != nil && m.tab.docOpts != m.renderOptions()
	if m.tab.contentWidth != m.vp.Width || stale {
		cmds = append(cmds, m.rerender(m.tab))
	}
	return tea.Batch(cmds...)
}

// closeTab closes tab i. Closing the last tab leaves a fresh welcome tab
// rather than quitting, so a stray x can't end the session.
func (m *Model) closeTab(i int) tea.Cmd {
	t := m.tabs[i]
	if t.cancel != nil {
		t.cancel()
	}
	sess := t.sess
	closeSess := func() tea.Msg {
		_ = sess.Close() // best effort; the page is gone either way
		return nil
	}
	closeSess = tea.Batch(closeSess, m.forgetImages(t))

	m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
	if len(m.tabs) == 0 {
		m.tabs = []*tab{m.newTab()}
		m.tab = nil
		m.setInfo("closed the last tab")
		return tea.Batch(closeSess, m.activate(0))
	}

	next := m.active
	if i < m.active || next >= len(m.tabs) {
		next--
	}
	if i == m.active {
		m.tab = nil // don't save the closed tab's scroll position
	}
	return tea.Batch(closeSess, m.activate(next))
}

// tabBarHeight is 1 when the tab bar is shown (more than one tab), else 0.
func (m Model) tabBarHeight() int {
	if len(m.tabs) > 1 {
		return 1
	}
	return 0
}

var (
	tabActive   = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	tabInactive = lipgloss.NewStyle().Background(lipgloss.Color("0")).Foreground(lipgloss.Color("7")).Padding(0, 1)
	tabLoading  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

// tabBar renders one line with a cell per tab: "1 Title". Titles share the
// width equally; the active tab is highlighted. Hidden with a single tab.
func (m Model) tabBar() string {
	if len(m.tabs) < 2 {
		return ""
	}
	cell := max(m.width/len(m.tabs)-2, 4) // -2 for padding
	var b strings.Builder
	for i, t := range m.tabs {
		label := fmt.Sprintf("%d %s", i+1, t.title())
		if t.loading {
			label = fmt.Sprintf("%d %s %s", i+1, tabLoading.Render("…"), t.title())
		}
		label = ansi.Truncate(label, cell, "…")
		label += strings.Repeat(" ", max(cell-ansi.StringWidth(label), 0))
		if i == m.active {
			b.WriteString(tabActive.Render(label))
		} else {
			b.WriteString(tabInactive.Render(label))
		}
	}
	return ansi.Truncate(b.String(), m.width, "")
}

// handleTabListKey drives the tab list: j/k move, enter switches, x closes,
// 1-9 jump straight to a tab, esc or T leaves.
func (m Model) handleTabListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch s := msg.String(); {
	case s == "esc" || s == "T" || s == "q":
		m.input = modeNormal
	case s == "j" || s == "down":
		m.tabCursor = min(m.tabCursor+1, len(m.tabs)-1)
	case s == "k" || s == "up":
		m.tabCursor = max(m.tabCursor-1, 0)
	case s == "enter":
		m.input = modeNormal
		return m, m.activate(m.tabCursor)
	case s == "x":
		cmd := m.closeTab(m.tabCursor)
		m.tabCursor = min(m.tabCursor, len(m.tabs)-1)
		return m, cmd
	case len(s) == 1 && s[0] >= '1' && s[0] <= '9':
		if i := int(s[0] - '1'); i < len(m.tabs) {
			m.input = modeNormal
			return m, m.activate(i)
		}
	case s == "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	}
	return m, nil
}

var (
	listCursor = lipgloss.NewStyle().Background(lipgloss.Color("4")).Foreground(lipgloss.Color("0")).Bold(true)
	listURL    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// tabListView fills the page area with the list of tabs.
func (m Model) tabListView() string {
	lines := []string{"", "  Tabs   j/k move · enter switch · x close · 1-9 jump · esc back", ""}
	for i, t := range m.tabs {
		url := "about:welcome"
		if t.page != nil {
			url = t.page.URL
		}
		if t.loading {
			url = "loading " + t.target
		}
		marker := "  "
		if i == m.active {
			marker = "* "
		}
		row := fmt.Sprintf("  %s%2d  %s", marker, i+1, t.title())
		row = ansi.Truncate(row, m.width, "…")
		if i == m.tabCursor {
			row = listCursor.Render(row + strings.Repeat(" ", max(m.width-ansi.StringWidth(row), 0)))
		}
		lines = append(lines, row, listURL.Render(ansi.Truncate("        "+url, m.width, "…")))
	}

	// Pad (or clip) to exactly the viewport height so the footer stays put.
	h := m.vp.Height
	if len(lines) > h {
		// Keep the cursor row visible.
		start := min(max(0, 3+2*m.tabCursor-h/2), len(lines)-h)
		lines = lines[start : start+h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
