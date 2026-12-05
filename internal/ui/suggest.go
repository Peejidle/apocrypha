package ui

import (
	"strings"
)

// The URL bar completes from bookmarks and history: what you type is
// matched against the start of each address, with or without its
// https:// and www., and the rest is shown greyed; tab accepts it, ↑/↓
// pick another. Enter always opens what was actually typed.

// recordVisit adds a loaded page to the history.
func (m *Model) recordVisit(t *tab) {
	if m.history == nil || t.page == nil {
		return
	}
	u := t.page.URL
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return
	}
	if err := m.history.Add(u, t.title()); err != nil && t == m.tab {
		m.setError(err)
	}
}

// urlSuggestions lists what the URL bar can complete to.
func (m Model) urlSuggestions() []string {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		if m.isSearchResult(u) {
			return // completing to an old results page isn't useful
		}
		bare := strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
		for _, s := range []string{bare, strings.TrimPrefix(bare, "www."), u} {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	if m.bookmarks != nil {
		for _, bm := range m.bookmarks.List() {
			add(bm.URL)
		}
	}
	if m.history != nil {
		for _, v := range m.history.List() {
			add(v.URL)
		}
	}
	return out
}

// isSearchResult reports whether u is a page of results from the search
// engine or a search shortcut.
func (m Model) isSearchResult(u string) bool {
	prefix := func(tmpl string) string {
		p, _, found := strings.Cut(tmpl, "%s")
		if !found {
			return ""
		}
		return p
	}
	if p := prefix(m.resolver.SearchURL); p != "" && strings.HasPrefix(u, p) {
		return true
	}
	for _, tmpl := range m.resolver.Shortcuts {
		if p := prefix(tmpl); p != "" && strings.HasPrefix(u, p) {
			return true
		}
	}
	return false
}
