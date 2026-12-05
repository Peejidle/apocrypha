// Package ui is Apocrypha's Bubble Tea front end: the URL bar, the page
// viewport, the status bar and all key handling.
//
// The model never blocks. Anything slow (fetching, extracting, rendering) runs
// inside a tea.Cmd and reports back with a message tagged by a sequence
// number; results for a sequence that is no longer current are dropped, so
// a slow page can never overwrite one the user navigated to afterwards.
package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/render"
)

// navTimeout bounds a whole navigation, from request to rendered text.
const navTimeout = 45 * time.Second

// footerHeight is the number of rows below the viewport: the status bar and
// the message / URL-bar line.
const footerHeight = 2

// inputMode says where keystrokes go.
type inputMode int

const (
	modeNormal inputMode = iota // keys drive the browser
	modeURLBar                  // keys go to the URL bar
	modeHint                    // typing a link number after f / F
)

func (m inputMode) String() string {
	switch m {
	case modeURLBar:
		return "OPEN"
	case modeHint:
		return "FOLLOW"
	}
	return "NORMAL"
}

// navKind says how a finished navigation should update history.
type navKind int

const (
	navPush    navKind = iota // a new page: push it
	navBack                   // H: step back
	navForward                // L: step forward
	navReload                 // r: stay put
)

// tab is one browsing context. Milestone 1 has exactly one; milestone 3 turns
// Model.tab into a slice.
type tab struct {
	history History

	page    *browser.Page   // last successfully loaded page; nil before the first
	doc     render.Document // its Markdown, cached so resizes only re-run glamour
	loading bool
	target  string // URL being loaded, shown in the status bar while loading

	seq    int                // bumped per navigation; stale results are ignored
	cancel context.CancelFunc // cancels the in-flight navigation, if any
}

// Messages produced by commands.
type (
	// loadedMsg carries a fully fetched and rendered page.
	loadedMsg struct {
		seq     int
		kind    navKind
		page    *browser.Page
		doc     render.Document
		content string // ANSI, rendered at width
		width   int
	}
	// loadErrMsg reports a failed navigation.
	loadErrMsg struct {
		seq int
		err error
	}
	// renderedMsg carries a re-render of the cached Markdown (e.g. after a
	// resize).
	renderedMsg struct {
		seq     int
		content string
		width   int
		err     error
	}
)

// Options configure a Model.
type Options struct {
	Backend  browser.Backend
	Renderer *render.Renderer
	// StartURL, if set, is opened as soon as the terminal size is known.
	StartURL string
}

// Model is the root Bubble Tea model.
type Model struct {
	backend  browser.Backend
	renderer *render.Renderer
	keys     keyMap

	tab      *tab
	mode     render.Mode
	input    inputMode
	pendingG bool // "g" was pressed; waiting for the second key

	hintBuf    string // digits typed so far in hint mode
	hintNewTab bool   // hint mode was entered with F

	vp      viewport.Model
	urlbar  textinput.Model
	spinner spinner.Model

	width, height int
	ready         bool // a WindowSizeMsg has arrived
	renderSeq     int  // bumped per render; stale renders are ignored
	startURL      string

	message string // shown on the bottom line in normal mode
	isError bool   // message is an error
}

// New builds the initial model.
func New(opts Options) Model {
	ti := textinput.New()
	ti.Prompt = " open: "
	ti.Placeholder = "URL"
	ti.CharLimit = 4096

	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))

	m := Model{
		backend:  opts.Backend,
		renderer: opts.Renderer,
		keys:     defaultKeyMap(),
		tab:      &tab{},
		mode:     render.Reader,
		urlbar:   ti,
		spinner:  sp,
		startURL: opts.StartURL,
	}
	m.tab.doc = render.Document{Markdown: welcomeMarkdown}
	return m
}

// Init implements tea.Model. Nothing can be loaded or rendered until the
// first WindowSizeMsg tells us how wide to wrap.
func (m Model) Init() tea.Cmd {
	return tea.SetWindowTitle("apocrypha")
}

// Update implements tea.Model.
//
// A panic anywhere in handling a message is caught and shown in the status
// bar: the browser should never take the terminal down with it.
func (m Model) Update(msg tea.Msg) (res tea.Model, cmd tea.Cmd) {
	defer func() {
		if r := recover(); r != nil {
			m.setError(fmt.Errorf("internal error: %v", r))
			res, cmd = m, nil
		}
	}()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)

	case spinner.TickMsg:
		// Let the spinner die out once nothing is loading.
		if !m.tab.loading {
			return m, nil
		}
		var c tea.Cmd
		m.spinner, c = m.spinner.Update(msg)
		return m, c

	case loadedMsg:
		return m.handleLoaded(msg)

	case loadErrMsg:
		if msg.seq != m.tab.seq {
			return m, nil
		}
		m.tab.loading = false
		switch {
		case errors.Is(msg.err, context.Canceled):
			m.setInfo("stopped")
		case errors.Is(msg.err, context.DeadlineExceeded):
			m.setError(fmt.Errorf("timed out loading %s", m.tab.target))
		default:
			m.setError(msg.err)
		}
		return m, nil

	case renderedMsg:
		if msg.seq != m.renderSeq {
			return m, nil
		}
		if msg.err != nil {
			m.setError(msg.err)
			return m, nil
		}
		m.setContentKeepPosition(msg.content)
		return m, nil
	}

	// Anything else (cursor blinks, mainly) belongs to the URL bar.
	if m.input == modeURLBar {
		var c tea.Cmd
		m.urlbar, c = m.urlbar.Update(msg)
		return m, c
	}
	return m, nil
}

// resize adapts the layout to a new terminal size and re-renders the page at
// the new width. The first resize also kicks off the start page.
func (m Model) resize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	m.width, m.height = msg.Width, msg.Height
	h := max(msg.Height-footerHeight, 1)

	if !m.ready {
		m.vp = viewport.New(msg.Width, h)
		// We handle every key ourselves; the viewport's defaults would clash
		// with ours (f, b, d, u, h, l...).
		m.vp.KeyMap = viewport.KeyMap{}
		m.ready = true
	} else {
		m.vp.Width, m.vp.Height = msg.Width, h
	}
	m.urlbar.Width = max(msg.Width-len(m.urlbar.Prompt)-1, 10)

	cmds := []tea.Cmd{m.rerender()}
	if m.startURL != "" {
		cmds = append(cmds, m.navigate(m.startURL, navPush))
		m.startURL = ""
	}
	return m, tea.Batch(cmds...)
}

// handleKey routes a key press to the handler for the current input mode.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.input == modeURLBar {
		return m.handleURLBarKey(msg)
	}

	// Keys that arrive in the same read (fast typing, a slow link) come as
	// one message with several runes. Outside the URL bar each rune is its
	// own command, and one may switch modes ("o", "f"), so replay them one
	// at a time, re-routing after each.
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Paste {
		cur := m
		var cmds []tea.Cmd
		for i, r := range msg.Runes {
			if cur.input == modeURLBar {
				// An "o" earlier in the burst opened the URL bar: the rest
				// is what the user typed into it.
				rest := tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes[i:]}
				next, c := cur.handleURLBarKey(rest)
				return next, tea.Batch(append(cmds, c)...)
			}
			next, c := cur.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			cur = next.(Model)
			cmds = append(cmds, c)
		}
		return cur, tea.Batch(cmds...)
	}

	if m.input == modeHint {
		return m.handleHintKey(msg)
	}
	return m.handleNormalKey(msg)
}

// handleNormalKey dispatches a key in normal mode.
func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Resolve a pending "g" prefix first.
	if m.pendingG {
		m.pendingG = false
		switch msg.String() {
		case "g":
			m.vp.GotoTop()
		}
		// Unknown g-sequences are dropped, as in vim.
		return m, nil
	}

	k := m.keys
	switch {
	case msg.String() == "g":
		m.pendingG = true
	case key.Matches(msg, k.Quit):
		m.shutdown()
		return m, tea.Quit
	case key.Matches(msg, k.Open):
		m.input = modeURLBar
		m.urlbar.Reset()
		return m, m.urlbar.Focus()
	case key.Matches(msg, k.Follow), key.Matches(msg, k.FollowTab):
		m.startHint(key.Matches(msg, k.FollowTab))
	case key.Matches(msg, k.Down):
		m.vp.ScrollDown(1)
	case key.Matches(msg, k.Up):
		m.vp.ScrollUp(1)
	case key.Matches(msg, k.HalfDown):
		m.vp.HalfPageDown()
	case key.Matches(msg, k.HalfUp):
		m.vp.HalfPageUp()
	case key.Matches(msg, k.PageDown):
		m.vp.PageDown()
	case key.Matches(msg, k.PageUp):
		m.vp.PageUp()
	case key.Matches(msg, k.Bottom):
		m.vp.GotoBottom()
	case key.Matches(msg, k.Back):
		return m, m.step(-1)
	case key.Matches(msg, k.Forward):
		return m, m.step(+1)
	case key.Matches(msg, k.Reload):
		cur, ok := m.tab.history.Current()
		if !ok {
			m.setInfo("nothing to reload")
			return m, nil
		}
		return m, m.navigate(cur.URL, navReload)
	case key.Matches(msg, k.Stop):
		if m.tab.loading && m.tab.cancel != nil {
			m.tab.cancel() // the command returns context.Canceled → "stopped"
		} else {
			m.clearMessage()
		}
	}
	return m, nil
}

// handleURLBarKey sends keys to the URL bar; Enter navigates, Esc cancels.
func (m Model) handleURLBarKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.input = modeNormal
		m.urlbar.Blur()
		return m, nil
	case tea.KeyEnter:
		m.input = modeNormal
		m.urlbar.Blur()
		return m, m.navigate(m.urlbar.Value(), navPush)
	case tea.KeyCtrlC:
		m.shutdown()
		return m, tea.Quit
	}
	var c tea.Cmd
	m.urlbar, c = m.urlbar.Update(msg)
	return m, c
}

// step goes back (delta -1) or forward (+1) in history.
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
	return m.navigate(u, kind)
}

// navigate starts loading raw and returns the command that does the work.
// Any navigation already in flight on the tab is cancelled.
func (m *Model) navigate(raw string, kind navKind) tea.Cmd {
	target, err := browser.NormalizeURL(raw)
	if err != nil {
		m.setError(err)
		return nil
	}

	t := m.tab
	if t.cancel != nil {
		t.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), navTimeout)
	t.cancel = cancel
	t.seq++
	seq := t.seq

	// Remember where we were on the page we are leaving.
	if t.page != nil {
		t.history.SetOffset(m.vp.YOffset)
	}

	var tick tea.Cmd
	if !t.loading {
		tick = m.spinner.Tick // start the spinner only if it isn't running
	}
	t.loading = true
	t.target = target
	m.clearMessage()

	backend, renderer, mode, width := m.backend, m.renderer, m.mode, m.vp.Width
	load := func() (msg tea.Msg) {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				msg = loadErrMsg{seq: seq, err: fmt.Errorf("internal error: %v", r)}
			}
		}()

		page, err := backend.Navigate(ctx, target)
		if err != nil {
			// Backends report cancellation in their own words; normalise
			// it so Update can tell "stopped" from a real failure.
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			return loadErrMsg{seq: seq, err: err}
		}
		doc, err := render.ToMarkdown(page.HTML, page.URL, mode)
		if err != nil {
			return loadErrMsg{seq: seq, err: err}
		}
		content, err := renderer.Render(doc.Markdown, width)
		if err != nil {
			return loadErrMsg{seq: seq, err: err}
		}
		return loadedMsg{seq: seq, kind: kind, page: page, doc: doc, content: content, width: width}
	}
	return tea.Batch(tick, load)
}

// handleLoaded installs a freshly loaded page.
func (m Model) handleLoaded(msg loadedMsg) (tea.Model, tea.Cmd) {
	t := m.tab
	if msg.seq != t.seq {
		return m, nil // superseded by a later navigation
	}
	t.loading = false
	t.page = msg.page
	t.doc = msg.doc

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
		offset = m.vp.YOffset
	}

	m.renderSeq++ // any re-render of the previous page is now stale
	m.vp.SetContent(msg.content)
	m.vp.SetYOffset(offset)

	cmds := []tea.Cmd{tea.SetWindowTitle(m.pageTitle() + " — apocrypha")}
	if msg.width != m.vp.Width {
		cmds = append(cmds, m.rerender()) // terminal resized mid-load
	}
	return m, tea.Batch(cmds...)
}

// rerender re-runs glamour on the cached Markdown at the current width.
func (m *Model) rerender() tea.Cmd {
	m.renderSeq++
	seq, md, width, r := m.renderSeq, m.tab.doc.Markdown, m.vp.Width, m.renderer
	return func() (msg tea.Msg) {
		defer func() {
			if p := recover(); p != nil {
				msg = renderedMsg{seq: seq, err: fmt.Errorf("internal error: %v", p)}
			}
		}()
		out, err := r.Render(md, width)
		return renderedMsg{seq: seq, content: out, width: width, err: err}
	}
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
	m.vp.SetContent(content)
	m.vp.SetYOffset(int(ratio * float64(m.vp.TotalLineCount())))
}

// pageTitle returns the best available title for the current page.
func (m Model) pageTitle() string {
	switch {
	case m.tab.page == nil:
		return "apocrypha"
	case m.tab.page.Title != "":
		return m.tab.page.Title
	case m.tab.doc.Title != "":
		return m.tab.doc.Title
	default:
		return m.tab.page.URL
	}
}

// shutdown cancels in-flight work before quitting. The backend itself is
// closed by main once the program has exited.
func (m *Model) shutdown() {
	if m.tab.cancel != nil {
		m.tab.cancel()
	}
}

func (m *Model) setError(err error) {
	m.message, m.isError = err.Error(), true
}

func (m *Model) setInfo(s string) {
	m.message, m.isError = s, false
}

func (m *Model) clearMessage() {
	m.message, m.isError = "", false
}

// View implements tea.Model.
func (m Model) View() string {
	if !m.ready {
		return "starting…"
	}
	return m.vp.View() + "\n" + m.statusBar() + "\n" + m.bottomLine()
}

// welcomeMarkdown is shown before any page is opened.
const welcomeMarkdown = `# Apocrypha

A terminal web browser.

Press **o** to open a URL.

| Key | Action |
|-----|--------|
| o | open URL |
| j / k | scroll down / up |
| ctrl-d / ctrl-u | half page down / up |
| space / ctrl-b | page down / up |
| gg / G | top / bottom |
| H / L | back / forward |
| f / F | follow link by number (F: new tab) |
| r | reload |
| esc | stop loading |
| q | quit |
`
