package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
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

	mu       sync.Mutex // guards launcher, browser and tempProfile
	launcher *launcher.Launcher
	browser  *rod.Browser
	// tempProfile is set when the real profile was in use by another apoc
	// and Chromium runs on a throwaway one instead.
	tempProfile bool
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

// Name implements Backend. It notes when a temporary profile is in use, so
// the status bar shows why saved logins are missing.
func (r *Rod) Name() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tempProfile {
		return "chromium (temp profile)"
	}
	return "chromium"
}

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

	// Chromium allows one browser per profile. If another apoc has it
	// (a second window, say), use a throwaway profile rather than fail:
	// no saved logins in this window, but it works.
	profile, temp := r.profileDir, false
	if profileInUse(r.profileDir) {
		dir, err := os.MkdirTemp("", "apocrypha-profile-")
		if err != nil {
			return nil, fmt.Errorf("profile in use by another apoc, and no temporary one: %w", err)
		}
		profile, temp = dir, true
	}

	l := launcher.New().
		Bin(bin).
		UserDataDir(profile).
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
		if temp {
			_ = os.RemoveAll(profile)
		}
		return nil, fmt.Errorf("launching chromium: %w", err)
	}

	b := rod.New().ControlURL(u)
	if err := b.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("connecting to chromium: %w", err)
	}
	r.launcher, r.browser, r.tempProfile = l, b, temp
	return b, nil
}

// profileInUse reports whether a running Chromium holds the profile.
// Chromium marks a profile with a SingletonLock symlink pointing at
// "hostname-pid"; a lock left by a crashed browser (dead pid) doesn't
// count, as Chromium takes those over itself.
func profileInUse(dir string) bool {
	target, err := os.Readlink(filepath.Join(dir, "SingletonLock"))
	if err != nil {
		return false
	}
	i := strings.LastIndexByte(target, '-')
	if i < 0 {
		return false
	}
	host, _ := os.Hostname()
	pid, err := strconv.Atoi(target[i+1:])
	if err != nil || target[:i] != host {
		return false
	}
	// Signal 0 checks the process exists without touching it.
	err = syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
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
		if r.tempProfile {
			r.launcher.Cleanup() // waits for Chromium to exit, then deletes the profile
		}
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

// findControlJS returns the live element for a Field: by position in
// form.elements, or among the page's form-less controls for the pseudo-form.
// If the element at that position has a different name (the page changed
// since it was parsed), it falls back to looking the name up.
const findControlJS = `(formIndex, index, name) => {
	let el;
	if (formIndex < 0) {
		el = Array.from(document.querySelectorAll("input,select,textarea,button")).filter(e => !e.form)[index];
	} else {
		const f = document.forms[formIndex];
		if (!f) return null;
		el = f.elements[index];
		if (name && (!el || el.name !== name)) el = f.elements.namedItem(name);
		if (el && el.length !== undefined && !el.tagName) el = el[0]; // RadioNodeList
	}
	return el || null;
}`

// setValueJS sets a control's value the way a framework will notice: through
// the native setter (React and friends wrap the value property), then input
// and change events.
const setValueJS = `function(v, checked) {
	if (this.type === "checkbox" || this.type === "radio") {
		if (this.checked !== checked) this.click();
		return;
	}
	const proto = this instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype
		: this instanceof HTMLSelectElement ? HTMLSelectElement.prototype
		: HTMLInputElement.prototype;
	Object.getOwnPropertyDescriptor(proto, "value").set.call(this, v);
	this.dispatchEvent(new Event("input", {bubbles: true}));
	this.dispatchEvent(new Event("change", {bubbles: true}));
}`

// Submit implements Session. It fills the live page's form and submits it
// as a user would: typing into text fields, clicking the chosen button (or
// requesting submission), or pressing Enter for form-less fields. It then
// waits for whatever the page does: a full navigation, or an in-page update
// by script.
func (s *rodSession) Submit(ctx context.Context, sub Submission) (*Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.page == nil {
		return nil, errors.New("no page loaded in this tab")
	}
	p := s.page.Context(ctx)

	find := func(f Field) (*rod.Element, error) {
		el, err := p.ElementByJS(rod.Eval(findControlJS, sub.Form.Index, f.Index, f.Name))
		if err != nil {
			return nil, fmt.Errorf("field %q is no longer on the page: %w", f.Label, err)
		}
		return el, nil
	}

	var last *rod.Element
	for _, f := range sub.Form.Fields {
		val, hasVal := sub.Values[f.Index]
		chk, hasChk := sub.Checked[f.Index]
		if !hasVal && !hasChk {
			continue
		}
		el, err := find(f)
		if err != nil {
			return nil, err
		}
		if err := fill(el, f, val, chk); err != nil {
			return nil, fmt.Errorf("filling %q: %w", f.Label, err)
		}
		if f.Kind != KindCheckbox && f.Kind != KindRadio {
			last = el
		}
	}

	// Watch for the navigation the submission usually causes. Both waits
	// are armed before acting so the events can't be missed.
	navCtx, stopNav := context.WithCancel(ctx)
	defer stopNav()
	started := p.Context(navCtx).WaitEvent(&proto.PageFrameStartedLoading{})
	startedCh := make(chan struct{})
	go func() { started(); close(startedCh) }()

	if err := submit(p, sub, find, last); err != nil {
		return nil, err
	}

	// A navigation starts almost at once; if none has after a moment, the
	// page handled the submit in script and we capture it once it settles.
	select {
	case <-startedCh:
		if err := waitLoaded(ctx, p); err != nil {
			return nil, err
		}
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return snapshot(ctx, p)
}

// fill sets one control: real keystrokes for text (so script-heavy pages
// see genuine input), falling back to setting the value directly when the
// element can't take focus (hidden behind a custom widget, say).
func fill(el *rod.Element, f Field, val string, checked bool) error {
	switch f.Kind {
	case KindText, KindPassword, KindTextArea:
		if err := el.SelectAllText(); err == nil {
			if err := el.Input(val); err == nil {
				return nil
			}
		}
	}
	_, err := el.Eval(setValueJS, val, checked)
	return err
}

// submit triggers the submission.
func submit(p *rod.Page, sub Submission, find func(Field) (*rod.Element, error), last *rod.Element) error {
	if sub.Submitter >= 0 {
		for _, f := range sub.Form.Fields {
			if f.Index == sub.Submitter {
				el, err := find(f)
				if err != nil {
					return err
				}
				return el.Click(proto.InputMouseButtonLeft, 1)
			}
		}
	}
	if sub.Form.Index >= 0 {
		// requestSubmit runs validation and submit handlers, like pressing
		// Enter does, and includes the default button.
		_, err := p.Eval(`(i) => { const f = document.forms[i]; f.requestSubmit ? f.requestSubmit() : f.submit(); }`, sub.Form.Index)
		return err
	}
	// Form-less fields: press Enter in the last one filled, which is what
	// script-driven login pages listen for.
	if last == nil {
		return errors.New("nothing to submit: fill in a field first")
	}
	return last.Type(input.Enter)
}

// waitLoaded waits for the document a navigation brings in to finish
// loading. Early in a navigation the old document's context is torn down,
// so the first attempts can fail; retry until the new one answers.
func waitLoaded(ctx context.Context, p *rod.Page) error {
	var err error
	for range 20 {
		if err = p.WaitLoad(); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return fmt.Errorf("waiting for page load: %w", err)
}
