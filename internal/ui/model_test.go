package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
)

// fakeBackend serves canned pages keyed by URL.
type fakeBackend struct {
	mu      sync.Mutex
	pages   map[string]string // url → body text
	calls   []string
	submits []browser.Submission
	ran     []string // external programs started
}

func (f *fakeBackend) Name() string { return "fake" }
func (f *fakeBackend) Close() error { return nil }

func (f *fakeBackend) NewSession() browser.Session { return fakeSession{f} }

// fakeSession forwards to the backend, which records every call.
type fakeSession struct{ f *fakeBackend }

func (s fakeSession) Navigate(ctx context.Context, u string) (*browser.Page, error) {
	return s.f.Navigate(ctx, u)
}
func (s fakeSession) Submit(ctx context.Context, sub browser.Submission) (*browser.Page, error) {
	return s.f.Submit(ctx, sub)
}
func (s fakeSession) Close() error { return nil }

func (f *fakeBackend) Navigate(_ context.Context, u string) (*browser.Page, error) {
	f.mu.Lock()
	f.calls = append(f.calls, u)
	f.mu.Unlock()

	switch {
	case strings.Contains(u, "panic"):
		panic("backend exploded")
	case strings.Contains(u, "fail"):
		return nil, errors.New("net::ERR_NAME_NOT_RESOLVED")
	}
	body, ok := f.pages[u]
	if !ok {
		// A long page so there is room to scroll.
		var b strings.Builder
		for i := range 200 {
			fmt.Fprintf(&b, "<p>%s line %d</p>", u, i)
		}
		body = b.String()
	}
	if strings.HasPrefix(body, "<!DOCTYPE") {
		return &browser.Page{URL: u, Title: "title of " + u, HTML: body}, nil // a whole fixture
	}
	return &browser.Page{URL: u, Title: "title of " + u, HTML: "<html><body>" + body + "</body></html>"}, nil
}

// Submit records the submission and returns a page echoing what was sent.
func (f *fakeBackend) Submit(_ context.Context, sub browser.Submission) (*browser.Page, error) {
	method, target, body, _, err := sub.Request()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.submits = append(f.submits, sub)
	f.mu.Unlock()
	echo := fmt.Sprintf("<p>%s %s body=%s</p>", method, target, body)
	return &browser.Page{URL: "https://result.test/", Title: "Result", HTML: "<html><body>" + echo + "</body></html>"}, nil
}

// launch records an external program instead of starting it.
func (f *fakeBackend) launch(name string, args ...string) error {
	f.ran = append(f.ran, name+" "+strings.Join(args, " "))
	return nil
}

func newTestModel(t *testing.T) (Model, *fakeBackend) {
	t.Helper()
	return newTestModelWith(t, nil)
}

// newTestModelWith is newTestModel with options adjusted by set.
func newTestModelWith(t *testing.T, set func(*Options)) (Model, *fakeBackend) {
	t.Helper()
	fb := &fakeBackend{pages: map[string]string{}}
	opts := Options{
		Backend:  fb,
		Renderer: render.NewRenderer("notty"),
		Launcher: media.Launcher{Start: fb.launch},
	}
	if set != nil {
		set(&opts)
	}
	m := New(opts)
	// A blinking cursor schedules timers; tests don't need the animation.
	m.urlbar.Cursor.SetMode(cursor.CursorStatic)
	m.findbar.Cursor.SetMode(cursor.CursorStatic)
	m.cursorMode = cursor.CursorStatic
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	return m, fb
}

// send delivers msg and then runs every resulting command to completion,
// feeding their messages back in, the way the Bubble Tea runtime would.
func send(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	res, cmd := m.Update(msg)
	m = res.(Model)
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 1000 {
			t.Fatal("command loop did not settle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch out := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, out...)
		case spinner.TickMsg:
			// Animation only; feeding it back would just schedule more.
		case nil:
		default:
			res, next := m.Update(out)
			m = res.(Model)
			queue = append(queue, next)
		}
	}
	return m
}

// runLoad executes a navigate command by hand and returns its loadedMsg.
// navigate may return a batch (load + spinner tick) or, when the spinner is
// already running, the bare load command.
func runLoad(t *testing.T, c tea.Cmd) tea.Msg {
	t.Helper()
	cmds := []tea.Cmd{c}
	if batch, ok := c().(tea.BatchMsg); ok {
		cmds = batch
	}
	for _, sub := range cmds {
		if sub == nil {
			continue
		}
		if msg, ok := sub().(loadedMsg); ok {
			return msg
		}
	}
	t.Fatal("no loadedMsg produced")
	return nil
}

func keys(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func open(t *testing.T, m Model, url string) Model {
	t.Helper()
	m = send(t, m, keys("o"))
	m = send(t, m, keys(url))
	return send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
}

func currentURL(m Model) string {
	if m.tab.page == nil {
		return ""
	}
	return m.tab.page.URL
}

func TestNavigationAndHistory(t *testing.T) {
	m, _ := newTestModel(t)

	m = open(t, m, "a.test")
	if got := currentURL(m); got != "https://a.test" {
		t.Fatalf("after open: %q", got)
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyCtrlD}) // scroll so we can check restoration
	scrolled := m.vp.YOffset
	if scrolled == 0 {
		t.Fatal("ctrl-d did not scroll")
	}

	m = open(t, m, "b.test")
	if got := currentURL(m); got != "https://b.test" || m.vp.YOffset != 0 {
		t.Fatalf("after second open: %q offset %d", got, m.vp.YOffset)
	}

	m = send(t, m, keys("H"))
	if got := currentURL(m); got != "https://a.test" {
		t.Fatalf("after back: %q", got)
	}
	if m.vp.YOffset != scrolled {
		t.Errorf("back restored offset %d, want %d", m.vp.YOffset, scrolled)
	}

	m = send(t, m, keys("L"))
	if got := currentURL(m); got != "https://b.test" {
		t.Fatalf("after forward: %q", got)
	}

	m = send(t, m, keys("L"))
	if !strings.Contains(m.View(), "no next page") {
		t.Error("expected 'no next page' message")
	}
}

func TestErrorsGoToStatusBar(t *testing.T) {
	m, _ := newTestModel(t)
	m = open(t, m, "ok.test")

	tests := []struct {
		name string
		url  string
		want string
	}{
		{"network failure", "fail.test", "ERR_NAME_NOT_RESOLVED"},
		{"backend panic", "panic.test", "internal error: backend exploded"},
		{"bad scheme", "ftp://x", `unsupported scheme "ftp"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t, m, tt.url)
			view := m.View()
			if !strings.Contains(view, tt.want) || !strings.Contains(view, "ERR") {
				t.Errorf("view does not show %q:\n%s", tt.want, view)
			}
			if m.tab.loading {
				t.Error("still loading after failure")
			}
			// The page we were on stays, and history is untouched.
			if got := currentURL(m); got != "https://ok.test" {
				t.Errorf("current page changed to %q", got)
			}
			if m.tab.history.Len() != 1 {
				t.Errorf("history len = %d, want 1", m.tab.history.Len())
			}
		})
	}
}

func TestStaleResultsAreDropped(t *testing.T) {
	m, _ := newTestModel(t)

	// Start two navigations without running their commands, then deliver
	// the results out of order: the first (stale) one must be ignored.
	first := m.navigate(m.tab, "slow.test", navPush)
	second := m.navigate(m.tab, "fast.test", navPush)

	m = send(t, m, runLoad(t, second))
	m = send(t, m, runLoad(t, first))

	if got := currentURL(m); got != "https://fast.test" {
		t.Errorf("current = %q, want the later navigation", got)
	}
}

func TestBatchedKeystrokes(t *testing.T) {
	m, fb := newTestModel(t)
	m = open(t, m, "a.test")

	m = send(t, m, keys("G"))
	if m.vp.YOffset == 0 {
		t.Fatal("G did not scroll")
	}
	m = send(t, m, keys("gg")) // both g's in one message
	if m.vp.YOffset != 0 {
		t.Errorf("gg left offset at %d", m.vp.YOffset)
	}

	// "o" followed by the URL in one burst must land in the URL bar.
	m = send(t, m, keys("ob.test"))
	if m.input != modeURLBar || m.urlbar.Value() != "b.test" {
		t.Fatalf("mode %v, urlbar %q", m.input, m.urlbar.Value())
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := currentURL(m); got != "https://b.test" {
		t.Errorf("current = %q", got)
	}
	if n := len(fb.calls); n != 2 {
		t.Errorf("backend called %d times, want 2", n)
	}
}

func TestEscClosesURLBarWithoutNavigating(t *testing.T) {
	m, fb := newTestModel(t)
	m = send(t, m, keys("o"))
	m = send(t, m, keys("never.test"))
	m = send(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.input != modeNormal || len(fb.calls) != 0 {
		t.Errorf("mode %v, calls %v", m.input, fb.calls)
	}
}
