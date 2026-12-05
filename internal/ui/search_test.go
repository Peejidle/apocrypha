package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestFindMatches(t *testing.T) {
	const styled = "\x1b[38;5;252mThe \x1b[0m\x1b[1mLight\x1b[0mhouse keeper"
	tests := []struct {
		name    string
		content string
		query   string
		want    []match
	}{
		{"lowercase ignores case", "Lamp lamp LAMP", "lamp", []match{{0, 0, 4}, {0, 5, 9}, {0, 10, 14}}},
		{"capital makes it exact", "Lamp lamp LAMP", "Lamp", []match{{0, 0, 4}}},
		{"across ANSI codes", styled, "lighthouse", []match{{0, 4, 14}}},
		{"several lines", "a fog\nno\nfog fog", "fog", []match{{0, 2, 5}, {2, 0, 3}, {2, 4, 7}}},
		{"non-overlapping", "aaaa", "aa", []match{{0, 0, 2}, {0, 2, 4}}},
		{"unicode runes", "Ärger über Öl", "über", []match{{0, 6, 10}}},
		{"no match", "nothing here", "zzz", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findMatches(tt.content, tt.query)
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHighlightLine(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		ms      []match
		current int
		want    string
	}{
		{
			name: "plain text, current match",
			line: "a fog b", ms: []match{{0, 2, 5}}, current: 0,
			want: "a " + hlCurrent + "fog" + hlOff + " b",
		},
		{
			name: "match at end of line closes",
			line: "fog", ms: []match{{0, 0, 3}}, current: 1,
			want: hlOther + "fog" + hlOff,
		},
		{
			name: "highlight survives a reset inside the match",
			line: "\x1b[1mLight\x1b[0mhouse", ms: []match{{0, 0, 10}}, current: 0,
			want: "\x1b[1m" + hlCurrent + "Light\x1b[0m" + hlCurrent + "house" + hlOff,
		},
		{
			name: "two matches, second is current",
			line: "ab ab", ms: []match{{0, 0, 2}, {0, 3, 5}}, current: 1,
			want: hlOther + "ab" + hlOff + " " + hlCurrent + "ab" + hlOff,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlightLine(tt.line, tt.ms, tt.current)
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
			if ansi.Strip(got) != ansi.Strip(tt.line) {
				t.Errorf("visible text changed: %q → %q", ansi.Strip(tt.line), ansi.Strip(got))
			}
		})
	}
}

func TestInPageSearch(t *testing.T) {
	m, _ := newTestModel(t)
	m = open(t, m, "a.test") // 200 lines: "https://a.test line N"

	m = send(t, m, keys("/"))
	m = send(t, m, keys("line 150"))
	if m.input != modeSearch {
		t.Fatalf("mode = %v", m.input)
	}
	if got := m.searchStatus(); got != "1/1" {
		t.Errorf("status = %q", got)
	}
	if !strings.Contains(m.vp.View(), "line 150") {
		t.Error("match not scrolled into view")
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.input != modeNormal || !strings.Contains(m.View(), "/line 150") {
		t.Errorf("after enter: mode %v\n%s", m.input, m.View())
	}

	// A broader query from the top (searches start from where you are, as
	// in vim), then n / N with wrap-around.
	m = send(t, m, keys("gg"))
	m = send(t, m, keys("/"))
	m = send(t, m, keys("line 19"))
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	n := len(m.search.matches) // line 19 and 190–199
	if n != 11 {
		t.Fatalf("matches = %d, want 11", n)
	}
	m = send(t, m, keys("N"))
	if m.search.current != n-1 {
		t.Errorf("N from first should wrap to last, got %d", m.search.current)
	}
	m = send(t, m, keys("n"))
	if m.search.current != 0 {
		t.Errorf("n from last should wrap to first, got %d", m.search.current)
	}

	// Esc in normal mode clears the search and its highlighting.
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.search.query != "" || strings.Contains(m.vp.View(), hlCurrent) {
		t.Error("esc did not clear the search")
	}
}

func TestSearchEdgeCases(t *testing.T) {
	t.Run("esc while typing returns to where you were", func(t *testing.T) {
		m, _ := newTestModel(t)
		m = open(t, m, "a.test")
		m = send(t, m, keys("/"))
		m = send(t, m, keys("line 180"))
		m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		if m.vp.YOffset != 0 || m.search.query != "" {
			t.Errorf("offset %d, query %q", m.vp.YOffset, m.search.query)
		}
	})
	t.Run("enter with no match reports it", func(t *testing.T) {
		m, _ := newTestModel(t)
		m = open(t, m, "a.test")
		m = send(t, m, keys("/"))
		m = send(t, m, keys("zebra"))
		m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		if !strings.Contains(m.View(), "not found: zebra") {
			t.Errorf("view:\n%s", m.View())
		}
	})
	t.Run("navigating clears the search", func(t *testing.T) {
		m, _ := newTestModel(t)
		m = open(t, m, "a.test")
		m = send(t, m, keys("/line 5"))
		m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		m = open(t, m, "b.test")
		if m.search.query != "" {
			t.Error("search survived navigation")
		}
	})
	t.Run("n with no search explains itself", func(t *testing.T) {
		m, _ := newTestModel(t)
		m = send(t, m, keys("n"))
		if !strings.Contains(m.View(), "press / to search") {
			t.Errorf("view:\n%s", m.View())
		}
	})
}

func TestURLBarSearchesBareWords(t *testing.T) {
	m, fb := newTestModel(t)
	m = open(t, m, "lighthouse keepers")
	want := "https://html.duckduckgo.com/html/?q=lighthouse+keepers"
	if len(fb.calls) != 1 || fb.calls[0] != want {
		t.Errorf("calls = %v, want [%s]", fb.calls, want)
	}
	_ = m
}
