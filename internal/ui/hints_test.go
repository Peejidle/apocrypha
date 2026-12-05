package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// linkPage returns a body with n links to /p1 … /pn.
func linkPage(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<p>Item <a href="/p%d">link %d</a></p>`, i, i)
	}
	return b.String()
}

func TestLinkHints(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	bksp := tea.KeyMsg{Type: tea.KeyBackspace}

	tests := []struct {
		name     string
		links    int
		input    []tea.Msg
		wantURL  string // "" means we must still be on the start page
		wantMode inputMode
		wantView string // substring of the rendered view
	}{
		{name: "unambiguous digit follows at once", links: 3, input: []tea.Msg{keys("f"), keys("2")}, wantURL: "https://start.test/p2"},
		{name: "ambiguous digit waits with a preview", links: 25, input: []tea.Msg{keys("f"), keys("1")}, wantMode: modeHint, wantView: "link 1 → https://start.test/p1"},
		{name: "second digit resolves it", links: 25, input: []tea.Msg{keys("f"), keys("1"), keys("2")}, wantURL: "https://start.test/p12"},
		{name: "high first digit is unambiguous", links: 25, input: []tea.Msg{keys("f"), keys("3")}, wantURL: "https://start.test/p3"},
		{name: "enter follows a prefix", links: 25, input: []tea.Msg{keys("f"), keys("1"), enter}, wantURL: "https://start.test/p1"},
		{name: "number past the end is refused", links: 25, input: []tea.Msg{keys("f"), keys("2"), keys("9")}, wantMode: modeHint, wantView: "no link 29"},
		{name: "backspace edits", links: 25, input: []tea.Msg{keys("f"), keys("1"), bksp, keys("2"), enter}, wantURL: "https://start.test/p2"},
		{name: "esc cancels", links: 25, input: []tea.Msg{keys("f"), keys("1"), esc}, wantMode: modeNormal},
		{name: "a non-digit leaves and acts as a command", links: 3, input: []tea.Msg{keys("f"), keys("/")}, wantMode: modeSearch},
		{name: "enter with nothing typed leaves", links: 3, input: []tea.Msg{keys("f"), enter}, wantMode: modeNormal},
		{name: "burst f2 in one read", links: 3, input: []tea.Msg{keys("f2")}, wantURL: "https://start.test/p2"},
		{name: "F opens a new tab", links: 3, input: []tea.Msg{keys("F"), keys("1")}, wantURL: "https://start.test/p1", wantView: "tab 2/2"},
		{name: "page without links", links: 0, input: []tea.Msg{keys("f")}, wantMode: modeNormal, wantView: "no links on this page"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fb := newTestModel(t)
			fb.pages["https://start.test"] = linkPage(tt.links)
			m = open(t, m, "start.test")

			for _, msg := range tt.input {
				m = send(t, m, msg)
			}

			want := tt.wantURL
			if want == "" {
				want = "https://start.test"
			}
			if got := currentURL(m); got != want {
				t.Errorf("current URL = %q, want %q", got, want)
			}
			if m.input != tt.wantMode {
				t.Errorf("mode = %v, want %v", m.input, tt.wantMode)
			}
			if tt.wantView != "" && !strings.Contains(m.View(), tt.wantView) {
				t.Errorf("view missing %q:\n%s", tt.wantView, m.View())
			}
		})
	}
}

func TestHintMarkersAreRendered(t *testing.T) {
	m, fb := newTestModel(t)
	fb.pages["https://start.test"] = linkPage(3)
	m = open(t, m, "start.test")
	view := m.View()
	for _, s := range []string{"link 1[1]", "link 3[3]"} {
		if !strings.Contains(view, s) {
			t.Errorf("view missing %q:\n%s", s, view)
		}
	}
	if strings.Contains(view, "https://start.test/p1") {
		t.Error("link URLs should not be printed inline")
	}
}

func TestNonWebLinksAreRefused(t *testing.T) {
	m, fb := newTestModel(t)
	fb.pages["https://start.test"] = `<a href="mailto:a@b.test">mail us</a>`
	m = open(t, m, "start.test")
	m = send(t, m, keys("f1"))
	if !strings.Contains(m.View(), "can't open mailto:a@b.test") {
		t.Errorf("expected refusal:\n%s", m.View())
	}
	if len(fb.calls) != 1 {
		t.Errorf("backend called for mailto: %v", fb.calls)
	}
}
