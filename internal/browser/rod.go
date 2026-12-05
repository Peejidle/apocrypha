package browser

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// settleTimeout bounds how long we wait, after the load event, for
// JavaScript to stop mutating the DOM. Pages that never settle (tickers,
// carousels) are captured as they are when it expires.
const settleTimeout = 3 * time.Second

// Rod is a Backend that drives a headless Chromium through the DevTools
// protocol. The browser runs with a persistent profile, so cookies and
// logins survive restarts. Each Session (tab) gets its own page target;
// all of them share the profile's cookies.
//
// Chromium is started lazily on the first navigation so that the TUI appears
// immediately.
type Rod struct {
	profileDir string

	mu       sync.Mutex // guards launcher and browser
	launcher *launcher.Launcher
	browser  *rod.Browser
}

// NewRod returns a Chromium backend whose profile lives under DataDir().
// It does not start Chromium.
func NewRod() (*Rod, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	return &Rod{profileDir: filepath.Join(dir, "profile")}, nil
}

// Name implements Backend.
func (r *Rod) Name() string { return "chromium" }

// NewSession implements Backend.
func (r *Rod) NewSession() Session { return &rodSession{r: r} }

// ensureBrowser starts Chromium if it is not running and returns it.
func (r *Rod) ensureBrowser() (*rod.Browser, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.browser != nil {
		return r.browser, nil
	}

	bin, ok := launcher.LookPath()
	if !ok {
		return nil, errors.New("chromium not found: install it (pacman -S chromium) or run with --lite")
	}

	l := launcher.New().
		Bin(bin).
		UserDataDir(r.profileDir).
		Headless(true).
		// Without this, a fresh profile asks the desktop keyring (over
		// D-Bus) for a cookie-encryption key, and every network request
		// blocks on the answer, which never comes when no keyring is
		// running (common on Hyprland). "basic" uses Chromium's built-in
		// key instead.
		Set("password-store", "basic").
		// Leakless guarantees Chromium dies with us even on SIGKILL.
		Leakless(true)
	u, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launching chromium: %w (is another apoc using the profile?)", err)
	}

	b := rod.New().ControlURL(u)
	if err := b.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("connecting to chromium: %w", err)
	}
	r.launcher, r.browser = l, b
	return b, nil
}

// Close implements Backend. It shuts Chromium down if it was started, which
// also closes every session's page.
func (r *Rod) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	var err error
	if r.browser != nil {
		err = r.browser.Close()
	}
	if r.launcher != nil {
		r.launcher.Kill()
	}
	r.browser, r.launcher = nil, nil
	return err
}

// rodSession is one tab: a Chromium page target, created on first use.
type rodSession struct {
	r *Rod

	mu   sync.Mutex // serialises navigation and guards page
	page *rod.Page
}

// ensurePage returns the session's page, creating it on first use. Callers
// hold s.mu.
func (s *rodSession) ensurePage() (*rod.Page, error) {
	if s.page != nil {
		return s.page, nil
	}
	b, err := s.r.ensureBrowser()
	if err != nil {
		return nil, err
	}
	p, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("opening page: %w", err)
	}
	s.page = p
	return p, nil
}

// Navigate implements Session. It loads the URL, waits for the load event,
// gives scripts a moment to settle, then serialises the live DOM.
func (s *rodSession) Navigate(ctx context.Context, rawURL string) (*Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	page, err := s.ensurePage()
	if err != nil {
		return nil, err
	}

	p := page.Context(ctx)
	if err := p.Navigate(rawURL); err != nil {
		return nil, err
	}
	if err := p.WaitLoad(); err != nil {
		return nil, err
	}
	return snapshot(ctx, p)
}

// snapshot waits briefly for the DOM to settle, then captures it.
func snapshot(ctx context.Context, p *rod.Page) (*Page, error) {
	// Best effort: wait until the DOM stops changing much. Hitting the
	// timeout is normal for busy pages and not an error.
	_ = p.Timeout(settleTimeout).WaitDOMStable(300*time.Millisecond, 0.01)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	doc, err := p.HTML()
	if err != nil {
		return nil, fmt.Errorf("reading DOM: %w", err)
	}
	info, err := p.Info()
	if err != nil {
		return nil, fmt.Errorf("reading page info: %w", err)
	}
	return &Page{URL: info.URL, Title: info.Title, HTML: doc}, nil
}

// Close implements Session. It closes the tab's page target, if any.
func (s *rodSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.page == nil {
		return nil
	}
	err := s.page.Close()
	s.page = nil
	return err
}
