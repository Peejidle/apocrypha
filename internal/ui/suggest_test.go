package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/config"
)

func TestHistorySuggestions(t *testing.T) {
	h, err := config.LoadHistory(filepath.Join(t.TempDir(), "history"))
	if err != nil {
		t.Fatal(err)
	}
	m, fb := newTestModelWith(t, func(o *Options) {
		o.History = h
		o.SearchURL = "https://search.test/?q=%s"
	})
	fb.pages["https://www.docs.test/guide/install"] = "<p>x</p>"
	m = open(t, m, "www.docs.test/guide/install")
	m = open(t, m, "some words") // a search: recorded, but not suggested
	if got := h.List(); len(got) != 2 || got[1].URL != "https://www.docs.test/guide/install" {
		t.Fatalf("history = %+v", got)
	}

	m = send(t, m, keys("o"))
	m = send(t, m, keys("docs.test/g"))
	if !strings.Contains(m.View(), "docs.test/guide/install") {
		t.Errorf("completion not shown:\n%s", m.View())
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if v := m.urlbar.Value(); v != "docs.test/guide/install" {
		t.Errorf("after tab: %q", v)
	}
	for _, s := range m.urlSuggestions() {
		if strings.Contains(s, "search.test") {
			t.Errorf("search results suggested: %q", s)
		}
	}
}
