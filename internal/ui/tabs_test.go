package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// openTab opens url in a new tab with t.
func openTab(t *testing.T, m Model, url string) Model {
	t.Helper()
	m = send(t, m, keys("t"))
	m = send(t, m, keys(url))
	return send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
}

// tabURLs lists each tab's current URL ("" for the welcome page).
func tabURLs(m Model) []string {
	var out []string
	for _, t := range m.tabs {
		u := ""
		if t.page != nil {
			u = strings.TrimPrefix(t.page.URL, "https://")
		}
		out = append(out, u)
	}
	return out
}

func TestTabs(t *testing.T) {
	tests := []struct {
		name       string
		build      func(t *testing.T, m Model) Model
		wantTabs   []string
		wantActive int
	}{
		{
			name:       "t opens a new tab after the current one and switches to it",
			build:      func(t *testing.T, m Model) Model { return openTab(t, open(t, m, "a.test"), "b.test") },
			wantTabs:   []string{"a.test", "b.test"},
			wantActive: 1,
		},
		{
			name: "gt and gT wrap around",
			build: func(t *testing.T, m Model) Model {
				m = openTab(t, openTab(t, open(t, m, "a.test"), "b.test"), "c.test")
				m = send(t, m, keys("gt")) // c → a (wrap)
				return send(t, m, keys("gT"))
			},
			wantTabs:   []string{"a.test", "b.test", "c.test"},
			wantActive: 2,
		},
		{
			name: "new tab is inserted next to the current tab",
			build: func(t *testing.T, m Model) Model {
				m = openTab(t, openTab(t, open(t, m, "a.test"), "b.test"), "c.test")
				m = send(t, m, keys("gt")) // to a
				return openTab(t, m, "d.test")
			},
			wantTabs:   []string{"a.test", "d.test", "b.test", "c.test"},
			wantActive: 1,
		},
		{
			name: "x closes the current tab and shows the next one",
			build: func(t *testing.T, m Model) Model {
				m = openTab(t, openTab(t, open(t, m, "a.test"), "b.test"), "c.test")
				m = send(t, m, keys("gT")) // to b
				return send(t, m, keys("x"))
			},
			wantTabs:   []string{"a.test", "c.test"},
			wantActive: 1,
		},
		{
			name: "closing the last tab leaves a welcome tab",
			build: func(t *testing.T, m Model) Model {
				return send(t, open(t, m, "a.test"), keys("x"))
			},
			wantTabs:   []string{""},
			wantActive: 0,
		},
		{
			name: "tab list: j then enter switches",
			build: func(t *testing.T, m Model) Model {
				m = openTab(t, open(t, m, "a.test"), "b.test")
				m = send(t, m, keys("T"))
				m = send(t, m, keys("k"))
				return send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			},
			wantTabs:   []string{"a.test", "b.test"},
			wantActive: 0,
		},
		{
			name: "tab list: digit jumps, x closes",
			build: func(t *testing.T, m Model) Model {
				m = openTab(t, openTab(t, open(t, m, "a.test"), "b.test"), "c.test")
				m = send(t, m, keys("T"))
				m = send(t, m, keys("k"))
				m = send(t, m, keys("x")) // closes b
				return send(t, m, keys("1"))
			},
			wantTabs:   []string{"a.test", "c.test"},
			wantActive: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := newTestModel(t)
			m = tt.build(t, m)
			if got := strings.Join(tabURLs(m), ","); got != strings.Join(tt.wantTabs, ",") {
				t.Errorf("tabs = %s, want %s", got, strings.Join(tt.wantTabs, ","))
			}
			if m.active != tt.wantActive {
				t.Errorf("active = %d, want %d", m.active, tt.wantActive)
			}
			if m.tab != m.tabs[m.active] {
				t.Error("m.tab is out of sync with m.tabs[m.active]")
			}
		})
	}
}

func TestTabsKeepTheirOwnHistoryAndScroll(t *testing.T) {
	m, _ := newTestModel(t)
	m = open(t, m, "a.test")
	m = open(t, m, "a2.test")
	m = send(t, m, tea.KeyMsg{Type: tea.KeyCtrlD})
	scrolled := m.vp.YOffset

	m = openTab(t, m, "b.test")
	if m.vp.YOffset != 0 {
		t.Errorf("new tab starts scrolled to %d", m.vp.YOffset)
	}
	m = send(t, m, keys("H")) // nothing behind b.test in this tab
	if !strings.Contains(m.View(), "no previous page") {
		t.Error("new tab should have its own empty history")
	}

	m = send(t, m, keys("gT"))
	if m.vp.YOffset != scrolled {
		t.Errorf("tab 1 scroll = %d, want %d", m.vp.YOffset, scrolled)
	}
	if !strings.Contains(m.View(), "a2.test line") {
		t.Error("tab 1 content not restored")
	}
	m = send(t, m, keys("H"))
	if got := currentURL(m); got != "https://a.test" {
		t.Errorf("back in tab 1 went to %q", got)
	}
}

func TestBackgroundLoadLandsInItsOwnTab(t *testing.T) {
	m, _ := newTestModel(t)
	m = open(t, m, "a.test")

	// Start a navigation in tab 1, switch to a new tab, then let it finish.
	pending := m.navigate(m.tab, "slow.test", navPush)
	m = openTab(t, m, "b.test")
	m = send(t, m, runLoad(t, pending))

	if got := strings.Join(tabURLs(m), ","); got != "slow.test,b.test" {
		t.Errorf("tabs = %s", got)
	}
	if !strings.Contains(m.View(), "b.test line") {
		t.Error("background load replaced the visible page")
	}
	m = send(t, m, keys("gT"))
	if !strings.Contains(m.View(), "slow.test line") {
		t.Errorf("background tab content missing:\n%s", m.View())
	}
}

func TestResultForClosedTabIsDropped(t *testing.T) {
	m, _ := newTestModel(t)
	m = openTab(t, open(t, m, "a.test"), "b.test")
	pending := m.navigate(m.tab, "late.test", navPush)
	m = send(t, m, keys("x"))
	m = send(t, m, runLoad(t, pending))
	if got := strings.Join(tabURLs(m), ","); got != "a.test" {
		t.Errorf("tabs = %s", got)
	}
}

func TestTabBarAppearsWithSecondTab(t *testing.T) {
	m, _ := newTestModel(t)
	m = open(t, m, "a.test")
	h1 := m.vp.Height
	m = openTab(t, m, "b.test")
	if m.vp.Height != h1-1 {
		t.Errorf("viewport height %d, want %d", m.vp.Height, h1-1)
	}
	if lines := strings.Split(m.View(), "\n"); len(lines) != 24 {
		t.Errorf("view is %d lines, want 24", len(lines))
	}
	if !strings.Contains(m.View(), "2 title of https://b.test") {
		t.Errorf("tab bar missing:\n%s", m.View())
	}
	m = send(t, m, keys("x"))
	if m.vp.Height != h1 {
		t.Errorf("viewport height %d after closing, want %d", m.vp.Height, h1)
	}
}
