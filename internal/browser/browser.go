// Package browser defines how Apocrypha fetches pages and provides two
// implementations: a headless-Chromium backend driven by go-rod (full JS,
// persistent cookies) and a "lite" net/http backend with no JavaScript.
//
// The UI only ever talks to the Backend interface, so the two can be swapped
// with the --lite flag without the rest of the program noticing.
package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Page is the result of a navigation: the final URL after redirects, the
// document title, and the serialised DOM (or raw HTML for the lite backend).
type Page struct {
	URL   string
	Title string
	HTML  string
}

// Backend creates browsing sessions. There is one Session per tab, so that
// each tab has its own page state (in Chromium, its own page target) while
// sharing cookies with the others.
type Backend interface {
	// NewSession returns a session for a new tab. It must be cheap: any
	// expensive setup (starting Chromium) happens on first navigation.
	NewSession() Session

	// Name is a short label for the status bar, e.g. "chromium" or "lite".
	Name() string

	// Close releases everything, including any sessions still open.
	Close() error
}

// Session is one tab's connection to the backend. Implementations must be
// safe to call from multiple goroutines, because the UI issues each
// navigation from its own tea.Cmd; a session serialises its own navigations.
type Session interface {
	// Navigate loads rawURL and returns the resulting page. The context
	// bounds the whole operation, including waiting for the page to settle.
	Navigate(ctx context.Context, rawURL string) (*Page, error)

	// Close releases the session's resources (for rod, its page target).
	Close() error
}

// ErrEmptyURL is returned by NormalizeURL for blank input.
var ErrEmptyURL = errors.New("empty URL")

// NormalizeURL turns what a user typed in the URL bar into an absolute URL.
// A missing scheme defaults to https (http for localhost), so "example.com"
// and "localhost:8080/x" both work.
func NormalizeURL(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", ErrEmptyURL
	}
	if s == "about:blank" {
		return s, nil
	}

	if !strings.Contains(s, "://") {
		scheme := "https://"
		if isLocal(s) {
			scheme = "http://"
		}
		s = scheme + s
	}

	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid URL %q: %w", input, err)
	}
	switch u.Scheme {
	case "http", "https", "file":
	default:
		return "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	if u.Scheme != "file" && u.Host == "" {
		return "", fmt.Errorf("invalid URL %q: missing host", input)
	}
	return u.String(), nil
}

// isLocal reports whether a scheme-less address points at this machine,
// where plain http is the sensible default.
func isLocal(s string) bool {
	host := s
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	return host == "localhost" || host == "127.0.0.1" || host == "[::1]"
}

// DataDir returns ~/.local/share/apocrypha (honouring $XDG_DATA_HOME),
// creating it if needed. The Chromium profile lives underneath it.
func DataDir() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	dir := filepath.Join(base, "apocrypha")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
