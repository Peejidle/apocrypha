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

func TestLinksOpenInTheRightPlace(t *testing.T) {
	tests := []struct {
		name    string
		href    string
		keys    string
		wantRan string // external program, "" for none
		wantNav int    // backend calls after the initial load
		wantMsg string
	}{
		{"mailto goes to xdg-open", "mailto:a@b.test", "f1", "xdg-open mailto:a@b.test", 0, "opened externally"},
		{"youtube plays in mpv", "https://www.youtube.com/watch?v=abc", "f1", "mpv --force-window=immediate -- https://www.youtube.com/watch?v=abc", 0, "playing in mpv"},
		{"F on a video also plays, without a new tab", "https://example.com/clip.webm", "F1", "mpv --force-window=immediate -- https://example.com/clip.webm", 0, "playing in mpv"},
		{"ordinary page navigates", "https://example.com/page", "f1", "", 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fb := newTestModel(t)
			fb.pages["https://start.test"] = `<a href="` + tt.href + `">go</a>`
			m = open(t, m, "start.test")
			m = send(t, m, keys(tt.keys))
			if got := strings.Join(fb.ran, "|"); got != tt.wantRan {
				t.Errorf("ran %q, want %q", got, tt.wantRan)
			}
			if got := len(fb.calls) - 1; got != tt.wantNav {
				t.Errorf("navigations = %d, want %d", got, tt.wantNav)
			}
			if len(m.tabs) != 1 {
				t.Errorf("tabs = %d", len(m.tabs))
			}
			if tt.wantMsg != "" && !strings.Contains(m.View(), tt.wantMsg) {
				t.Errorf("view missing %q", tt.wantMsg)
			}
		})
	}
}

func TestOpenPageExternally(t *testing.T) {
	m, fb := newTestModel(t)
	m = send(t, m, keys("O"))
	if len(fb.ran) != 0 || !strings.Contains(m.View(), "no page to open") {
		t.Errorf("O with no page: ran %v", fb.ran)
	}
	m = open(t, m, "example.com/a")
	m = send(t, m, keys("O"))
	if got := strings.Join(fb.ran, "|"); got != "xdg-open https://example.com/a" {
		t.Errorf("ran %q", got)
	}
}

func TestURLBarVideoPlaysInMPV(t *testing.T) {
	m, fb := newTestModel(t)
	m = open(t, m, "youtu.be/abc")
	if got := strings.Join(fb.ran, "|"); got != "mpv --force-window=immediate -- https://youtu.be/abc" || len(fb.calls) != 0 {
		t.Errorf("ran %q, calls %v", got, fb.calls)
	}
	_ = m
}
