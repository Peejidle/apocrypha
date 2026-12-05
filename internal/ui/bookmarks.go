package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Peejidle/apocrypha/internal/config"
)

// addBookmark bookmarks the current page (b).
func (m *Model) addBookmark() {
	if m.bookmarks == nil {
		m.setError(fmt.Errorf("bookmarks are unavailable"))
		return
	}
	if m.tab.page == nil {
		m.setInfo("no page to bookmark")
		return
	}
	added, err := m.bookmarks.Add(m.tab.page.URL, m.tab.title())
	switch {
	case err != nil:
		m.setError(fmt.Errorf("saving bookmark: %w", err))
	case !added:
		m.setInfo("already bookmarked")
	default:
		m.setInfo("bookmarked: " + m.tab.title())
	}
}

// openBookmarks shows the bookmark list (B).
func (m *Model) openBookmarks() {
	if m.bookmarks == nil {
		m.setError(fmt.Errorf("bookmarks are unavailable"))
		return
	}
	if len(m.bookmarks.List()) == 0 {
		m.setInfo("no bookmarks yet: press " + m.keys.Bookmark.Help().Key + " to add this page")
		return
	}
	m.bmCursor = 0
	m.clearMessage()
	m.input = modeBookmarks
}

// handleBookmarksKey handles keys in the bookmark list.
func (m Model) handleBookmarksKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := m.bookmarks.List()
	switch s := msg.String(); s {
	case "esc", "q", "B":
		m.input = modeNormal
	case "j", "down":
		m.bmCursor = min(m.bmCursor+1, len(list)-1)
	case "k", "up":
		m.bmCursor = max(m.bmCursor-1, 0)
	case "g", "home":
		m.bmCursor = 0
	case "G", "end":
		m.bmCursor = len(list) - 1
	case "enter", "t":
		if m.bmCursor >= len(list) {
			return m, nil
		}
		m.input = modeNormal
		return m, m.open(list[m.bmCursor].URL, s == "t")
	case "x", "d":
		if m.bmCursor >= len(list) {
			return m, nil
		}
		bm := list[m.bmCursor]
		if err := m.bookmarks.Remove(bm.URL); err != nil {
			m.setError(fmt.Errorf("removing bookmark: %w", err))
			return m, nil
		}
		m.setInfo("removed bookmark: " + bookmarkTitle(bm))
		if len(list) == 1 {
			m.input = modeNormal
		}
		m.bmCursor = min(m.bmCursor, len(list)-2)
	case "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	}
	return m, nil
}

func bookmarkTitle(bm config.Bookmark) string {
	if bm.Title != "" {
		return bm.Title
	}
	return bm.URL
}

// bookmarksView fills the page area with the bookmark list.
func (m Model) bookmarksView() string {
	lines := []string{"", "  Bookmarks   j/k move · enter open · t new tab · x delete · esc back", ""}
	for i, bm := range m.bookmarks.List() {
		row := ansi.Truncate("    "+bookmarkTitle(bm), m.width, "…")
		if i == m.bmCursor {
			row = listCursor.Render(row + strings.Repeat(" ", max(m.width-ansi.StringWidth(row), 0)))
		}
		lines = append(lines, row, listURL.Render(ansi.Truncate("      "+bm.URL, m.width, "…")))
	}
	return fitList(lines, m.vp.Height, 3+2*m.bmCursor)
}

// fitList pads or clips list lines to height h, keeping line focus visible.
func fitList(lines []string, h, focus int) string {
	if len(lines) > h {
		start := min(max(0, focus-h/2), len(lines)-h)
		lines = lines[start : start+h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
