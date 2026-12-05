package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/render"
)

// navTimeout bounds a whole navigation, from request to rendered text.
const navTimeout = 45 * time.Second

// navKind says how a finished navigation should update history.
type navKind int

const (
	navPush    navKind = iota // a new page: push it
	navBack                   // H: step back
	navForward                // L: step forward
	navReload                 // r: stay put
)

// Messages produced by commands. Each names the tab it belongs to, since the
// user may have switched tabs (or closed this one) by the time it arrives.
type (
	// loadedMsg carries a fully fetched and rendered page.
	loadedMsg struct {
		tabID   int
		seq     int
		kind    navKind
		page    *browser.Page
		doc     render.Document
		opts    render.Options
		content string // ANSI, rendered at width
		width   int
	}
	// loadErrMsg reports a failed navigation.
	loadErrMsg struct {
		tabID int
		seq   int
		err   error
	}
	// renderedMsg carries a re-render of a tab's cached Markdown (after a
	// resize, a tab switch, or a mode change).
	renderedMsg struct {
		tabID   int
		seq     int
		content string
		width   int
		err     error
	}
)

// step goes back (delta -1) or forward (+1) in the active tab's history.
func (m *Model) step(delta int) tea.Cmd {
	u, ok := m.tab.history.Peek(delta)
	if !ok {
		if delta < 0 {
			m.setInfo("no previous page")
		} else {
			m.setInfo("no next page")
		}
		return nil
	}
	kind := navBack
	if delta > 0 {
		kind = navForward
	}
	return m.navigate(m.tab, u, kind)
}

// navigate starts loading raw in tab t and returns the command that does the
// work. Any navigation already in flight in t is cancelled.
func (m *Model) navigate(t *tab, raw string, kind navKind) tea.Cmd {
	target, err := browser.NormalizeURL(raw)
	if err != nil {
		m.setError(err)
		return nil
	}
	sess := t.sess
	return m.load(t, target, kind, func(ctx context.Context) (*browser.Page, error) {
		return sess.Navigate(ctx, target)
	})
}

// load runs fetch, which produces a page in tab t (a navigation or a form
// submission), then extracts and renders it in the background. label is
// shown in the status bar while it runs. Anything already in flight in t is
// cancelled first.
func (m *Model) load(t *tab, label string, kind navKind, fetch func(context.Context) (*browser.Page, error)) tea.Cmd {
	target := label
	if t.cancel != nil {
		t.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), navTimeout)
	t.cancel = cancel
	t.seq++
	seq, id := t.seq, t.id

	// Remember where we were on the page we are leaving.
	if t.page != nil {
		t.history.SetOffset(m.offsetOf(t))
	}

	var tick tea.Cmd
	if !m.anyLoading() {
		tick = m.spinner.Tick // start the spinner only if it isn't running
	}
	t.loading = true
	t.target = target
	if t == m.tab {
		m.clearMessage()
	}

	renderer, opts, width := m.renderer, m.renderOptions(), m.vp.Width
	load := func() (msg tea.Msg) {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				msg = loadErrMsg{tabID: id, seq: seq, err: fmt.Errorf("internal error: %v", r)}
			}
		}()

		page, err := fetch(ctx)
		if err != nil {
			// Backends report cancellation in their own words; normalise
			// it so Update can tell "stopped" from a real failure.
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			return loadErrMsg{tabID: id, seq: seq, err: err}
		}
		doc, err := render.ToMarkdown(page.HTML, page.URL, opts)
		if err != nil {
			return loadErrMsg{tabID: id, seq: seq, err: err}
		}
		content, err := renderer.Render(doc.Markdown, width)
		if err != nil {
			return loadErrMsg{tabID: id, seq: seq, err: err}
		}
		content = fillSlots(content, nil, width) // pictures come later
		return loadedMsg{tabID: id, seq: seq, kind: kind, page: page, doc: doc, opts: opts, content: content, width: width}
	}
	return tea.Batch(tick, load)
}

// handleLoaded installs a freshly loaded page in its tab.
func (m Model) handleLoaded(msg loadedMsg) (tea.Model, tea.Cmd) {
	t := m.tabByID(msg.tabID)
	if t == nil || msg.seq != t.seq {
		return m, nil // tab closed, or superseded by a later navigation
	}
	t.loading = false
	t.page = msg.page
	t.doc, t.docOpts = msg.doc, msg.opts
	t.content, t.contentWidth = msg.content, msg.width
	t.renderSeq++ // any re-render of the previous page is now stale
	m.recordVisit(t)
	cmds := []tea.Cmd{m.forgetImages(t), m.fetchImages(t)}

	// Update history now that the navigation has actually succeeded.
	offset := 0
	switch msg.kind {
	case navPush:
		t.history.Push(msg.page.URL)
	case navBack, navForward:
		delta := -1
		if msg.kind == navForward {
			delta = 1
		}
		t.history.Move(delta)
		t.history.SetURL(msg.page.URL)
		if cur, ok := t.history.Current(); ok {
			offset = cur.Offset
		}
	case navReload:
		t.history.SetURL(msg.page.URL)
		offset = m.offsetOf(t)
	}

	if t != m.tab {
		// Loaded in the background: it is shown when the user switches.
		t.offset = offset
		return m, tea.Batch(cmds...)
	}

	m.search = searchState{} // a new page: the old search is meaningless
	m.setView(msg.content)
	m.vp.SetYOffset(offset)
	cmds = append(cmds, m.windowTitle())
	if msg.width != m.vp.Width {
		cmds = append(cmds, m.rerender(t)) // terminal resized mid-load
	}
	return m, tea.Batch(cmds...)
}

// handleLoadErr reports a failed navigation. Failures in background tabs
// are reported too, labelled with the tab number.
func (m Model) handleLoadErr(msg loadErrMsg) (tea.Model, tea.Cmd) {
	t := m.tabByID(msg.tabID)
	if t == nil || msg.seq != t.seq {
		return m, nil
	}
	t.loading = false

	prefix := ""
	if t != m.tab {
		prefix = fmt.Sprintf("tab %d: ", m.indexOf(t)+1)
	}
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.setInfo(prefix + "stopped")
	case errors.Is(msg.err, context.DeadlineExceeded):
		m.setError(fmt.Errorf("%stimed out loading %s", prefix, t.target))
	default:
		m.setError(fmt.Errorf("%s%w", prefix, msg.err))
	}
	return m, nil
}

// rerender re-runs glamour on t's cached Markdown at the current width. If
// the conversion settings have changed since t's page was converted, it
// converts the page again instead.
func (m *Model) rerender(t *tab) tea.Cmd {
	if t.page != nil && t.docOpts != m.renderOptions() {
		return m.reextract(t)
	}
	t.renderSeq++
	id, seq, md, width, r := t.id, t.renderSeq, t.doc.Markdown, m.vp.Width, m.renderer
	pics := copyPics(t.pics)
	return func() (msg tea.Msg) {
		defer func() {
			if p := recover(); p != nil {
				msg = renderedMsg{tabID: id, seq: seq, err: fmt.Errorf("internal error: %v", p)}
			}
		}()
		out, err := r.Render(md, width)
		return renderedMsg{tabID: id, seq: seq, content: fillSlots(out, pics, width), width: width, err: err}
	}
}

// handleRendered installs a re-render.
func (m Model) handleRendered(msg renderedMsg) (tea.Model, tea.Cmd) {
	t := m.tabByID(msg.tabID)
	if t == nil || msg.seq != t.renderSeq {
		return m, nil
	}
	if msg.err != nil {
		m.setError(msg.err)
		return m, nil
	}
	t.content, t.contentWidth = msg.content, msg.width
	if t == m.tab {
		m.setContentKeepPosition(msg.content)
		m.refreshSearch() // lines re-wrapped: find the matches again
	}
	return m, nil
}

// setContentKeepPosition replaces the viewport content while keeping the
// reader at the same relative position, since rewrapping changes how many
// lines the page has.
func (m *Model) setContentKeepPosition(content string) {
	total := m.vp.TotalLineCount()
	ratio := 0.0
	if total > 0 {
		ratio = float64(m.vp.YOffset) / float64(total)
	}
	m.setView(content)
	m.vp.SetYOffset(int(ratio * float64(m.vp.TotalLineCount())))
}

// setView shows content (the active tab's rendered page, possibly with
// search highlights) in the viewport, with link numbers drawn in the
// configured style. They are always visible in hint mode.
func (m *Model) setView(content string) {
	m.vp.SetContent(m.renderer.Decorate(content, m.show()))
}

// refreshView redraws the viewport from the active tab without moving it,
// e.g. when hint mode starts or ends.
func (m *Model) refreshView() {
	off := m.vp.YOffset
	if m.search.query != "" {
		m.setView(highlight(m.tab.content, m.search.matches, m.search.current))
	} else {
		m.setView(m.tab.content)
	}
	m.vp.SetYOffset(off)
}

// offsetOf is t's scroll position: live from the viewport for the active
// tab, saved for the others.
func (m Model) offsetOf(t *tab) int {
	if t == m.tab {
		return m.vp.YOffset
	}
	return t.offset
}

// anyLoading reports whether any tab is loading (the spinner runs if so).
func (m Model) anyLoading() bool {
	for _, t := range m.tabs {
		if t.loading {
			return true
		}
	}
	return false
}

// windowTitle sets the terminal title to the active page's title.
func (m Model) windowTitle() tea.Cmd {
	if m.tab.page == nil {
		return tea.SetWindowTitle("apocrypha")
	}
	return tea.SetWindowTitle(m.tab.title() + " — apocrypha")
}
