package browser

import (
	"strings"
	"testing"
)

func TestResolverShortcuts(t *testing.T) {
	r := Resolver{Shortcuts: map[string]string{
		"pkg": "https://pkg.go.dev/search?q=%s",
		"gh":  "https://github.com",
	}}
	tests := []struct{ in, want string }{
		{"pkg slices", "https://pkg.go.dev/search?q=slices"},
		{"pkg  slices sort ", "https://pkg.go.dev/search?q=slices+sort"},
		{"pkg", "https://html.duckduckgo.com/html/?q=pkg"},               // no terms: an ordinary search
		{"gh", "https://github.com"},                                     // alias on its own
		{"gh actions", "https://html.duckduckgo.com/html/?q=gh+actions"}, // alias with words: search
		{"go.dev", "https://go.dev"},
		{"golang generics", "https://html.duckduckgo.com/html/?q=golang+generics"},
	}
	for _, tt := range tests {
		got, err := r.Resolve(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestMergeShortcuts(t *testing.T) {
	m, err := MergeShortcuts(map[string]string{
		"pkg":   "",                           // remove a default
		"godoc": "https://go.dev/search?q=%s", // add
		"bad":   "ftp://x/%s",                 // rejected
		"two":   "https://x.test/?a=%s&b=%s",  // rejected
	})
	if err == nil || !strings.Contains(err.Error(), "bad:") || !strings.Contains(err.Error(), "two:") {
		t.Errorf("err = %v", err)
	}
	if _, ok := m["pkg"]; ok {
		t.Error("pkg should be removed")
	}
	if m["godoc"] == "" || m["mdn"] == "" || m["bad"] != "" {
		t.Errorf("merged = %v", m)
	}
}
