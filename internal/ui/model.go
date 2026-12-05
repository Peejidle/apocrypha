// Package ui is Apocrypha's Bubble Tea front end: the URL bar, the page
// viewport, tabs, the status bar and all key handling.
//
// The model never blocks. Anything slow (fetching, extracting, rendering) runs
// inside a tea.Cmd and reports back with a message tagged by tab ID and a
// sequence number; results for a tab that has since navigated elsewhere, or
// been closed, are dropped, so a slow page can never overwrite one the user
// moved on to.
//
// Files:
//
//	model.go     Model, Update dispatch, View
//	nav.go       navigation, history, rendering
//	tabs.go      tab bookkeeping, tab bar, tab list
//	hints.go     link hints (f / F)
//	keys.go      key bindings
//	statusbar.go status bar and bottom line
package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/browser"
	"github.com/Peejidle/apocrypha/internal/clip"
	"github.com/Peejidle/apocrypha/internal/config"
	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
)

// footerHeight is the number of rows below the viewport: the status bar and
// the message / URL-bar line.
const footerHeight = 2

// inputMode says where keystrokes go.
type inputMode int

const (
	modeNormal    inputMode = iota // keys drive the browser
	modeURLBar                     // keys go to the URL bar
	modeHint                       // typing a link number after f / F
	modeTabList                    // choosing from the tab list (T)
	modeSearch                     // typing an in-page search (/)
	modeFormPick                   // choosing which form to fill (i)
	modeForm                       // filling in a form
	modeBookmarks                  // choosing from the bookmark list (B)
	modeHelp                       // the ? popup
	modeCodePick                   // choosing a code block to copy (c)
	modeHeadings                   // the heading list (h)
)

func (m inputMode) String() string {
	switch m {
	case modeURLBar:
		return "OPEN"
	case modeHint:
		return "FOLLOW"
	case modeTabList:
		return "TABS"
	case modeSearch:
		return "SEARCH"
	case modeFormPick, modeForm:
		return "FORM"
	case modeBookmarks:
		return "MARKS"
	case modeHelp:
		return "HELP"
	case modeCodePick:
		return "COPY"
	case modeHeadings:
		return "HEADINGS"
	}
	return "NORMAL"
}

// Options configure a Model.
type Options struct {
	Backend  browser.Backend
	Renderer *render.Renderer
	// StartURL, if set, is opened as soon as the terminal size is known. It
	// is resolved like URL-bar input: a URL, or words to search for.
	StartURL string
	// PromptOnStart opens the URL bar at startup when there is no StartURL,
	// so you can type straight away.
	PromptOnStart bool
	// SearchURL is the search engine template for bare words typed in the
	// URL bar, with %s for the query. Empty means DuckDuckGo HTML.
	SearchURL string
	// Shortcuts are search shortcuts ("pkg slices"): first word → URL
	// template. See browser.Resolver.
	Shortcuts map[string]string
	// Keys overrides keybinds by action name (from the config file).
	Keys map[string][]string
	// Bookmarks is the bookmark store; nil disables b and B.
	Bookmarks *config.Bookmarks
	// Warning, if set, is shown in the status bar at startup (a config
	// problem, say).
	Warning error
	// History records visited pages and feeds URL-bar suggestions. Nil
	// turns both off.
	History *config.History
	// Clipboard copies text. Nil means clip.Copy (wl-copy, xclip, xsel).
	Clipboard func(string) error
	// Launcher starts mpv and xdg-open. The zero value runs them for real.
	Launcher media.Launcher
	// Graphics says the terminal supports kitty graphics. Without it only
	// [img] placeholders show.
	Graphics bool
	// NoImages starts with inline images off (I turns them on).
	NoImages bool
	// ImageFetch downloads an image. Nil means media.Fetch with
	// media.DefaultClient.
	ImageFetch func(ctx context.Context, url string) (*media.Picture, error)
}

// Model is the root Bubble Tea model.
type Model struct {
	backend  browser.Backend
	renderer *render.Renderer
	keys     keyMap

	tabs      []*tab
	active    int  // index into tabs
	tab       *tab // == tabs[active]; kept in sync by activate
	nextTabID int

	mode     render.Mode
	input    inputMode
	pendingG bool // "g" was pressed; waiting for the second key

	urlbarNewTab bool   // the open URL bar will open a new tab (t)
	hintBuf      string // digits typed so far in hint mode
	hintNewTab   bool   // hint mode was entered with F
	tabCursor    int    // highlighted row in the tab list

	search       searchState      // active in-page search, if any
	searchOrigin int              // scroll position when / was pressed
	resolver     browser.Resolver // URL-bar input → URL

	launcher      media.Launcher
	bookmarks     *config.Bookmarks
	bmCursor      int       // highlighted row in the bookmark list
	helpReturn    inputMode // the mode the ? popup was opened from
	promptOnStart bool      // open the URL bar on the first resize
	codeBuf       string    // digits typed while picking a code block
	hdCursor      int       // selected row in the heading list
	history       *config.History
	clipboard     func(string) error
	warning       error // startup warning, kept until the first page starts loading

	// Inline images (see images.go).
	graphicsOK   bool // the terminal can show them
	graphics     bool // they are on
	imageFetch   func(ctx context.Context, url string) (*media.Picture, error)
	nextImageID  uint32
	usedImageIDs map[uint32]bool
	gfx          string // graphics escapes to send with the next frame
	gfxGen       int

	formEd     formEditor  // the form being filled in (i)
	cursorMode cursor.Mode // for text fields; tests make it static

	vp      viewport.Model
	urlbar  textinput.Model
	findbar textinput.Model
	spinner spinner.Model

	width, height int
	ready         bool // a WindowSizeMsg has arrived
	startURL      string

	message string // shown on the bottom line in normal mode
	isError bool   // message is an error
}

// New builds the initial model with one tab showing the welcome page.
func New(opts Options) Model {
	ti := textinput.New()
	ti.Placeholder = "URL"
	ti.CharLimit = 4096

	fb := textinput.New()
	fb.Prompt = " /"
	fb.CharLimit = 256

	m := Model{
		backend:       opts.Backend,
		renderer:      opts.Renderer,
		keys:          defaultKeyMap(),
		mode:          render.Reader,
		urlbar:        ti,
		findbar:       fb,
		resolver:      browser.Resolver{SearchURL: opts.SearchURL, Shortcuts: opts.Shortcuts},
		cursorMode:    cursor.CursorBlink,
		launcher:      opts.Launcher,
		graphicsOK:    opts.Graphics,
		graphics:      opts.Graphics && !opts.NoImages,
		imageFetch:    opts.ImageFetch,
		usedImageIDs:  map[uint32]bool{},
		spinner:       spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		startURL:      opts.StartURL,
		promptOnStart: opts.PromptOnStart,
	}
	m.bookmarks = opts.Bookmarks
	m.clipboard = opts.Clipboard
	m.history = opts.History
	if m.clipboard == nil {
		m.clipboard = clip.Copy
	}
	warnings := []error{opts.Warning}
	if err := m.keys.apply(opts.Keys); err != nil {
		warnings = append(warnings, err)
	}
	if err := errors.Join(warnings...); err != nil {
		m.setError(err)
		m.warning = err
	}
	if m.imageFetch == nil {
		m.imageFetch = func(ctx context.Context, url string) (*media.Picture, error) {
			return media.Fetch(ctx, media.DefaultClient, url)
		}
	}
	m.tabs = []*tab{m.newTab()}
	m.tab = m.tabs[0]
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
		shown := m.show()
		res, cmd := m.handleKey(msg)
		if next, ok := res.(Model); ok && next.show() != shown {
			next.refreshView() // labels appear in hint and copy modes
			return next, cmd
		}
		return res, cmd

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case spinner.TickMsg:
		// Let the spinner die out once no tab is loading.
		if !m.anyLoading() {
			return m, nil
		}
		var c tea.Cmd
		m.spinner, c = m.spinner.Update(msg)
		return m, c

	case loadedMsg:
		return m.handleLoaded(msg)

	case loadErrMsg:
		return m.handleLoadErr(msg)

	case renderedMsg:
		return m.handleRendered(msg)

	case docMsg:
		return m.handleDoc(msg)

	case imagesMsg:
		return m.handleImages(msg)

	case gfxSentMsg:
		if msg.gen == m.gfxGen {
			m.gfx = ""
		}
		return m, nil
	}

	// Anything else (cursor blinks, mainly) belongs to the focused prompt.
	var c tea.Cmd
	switch m.input {
	case modeURLBar:
		m.urlbar, c = m.urlbar.Update(msg)
	case modeSearch:
		m.findbar, c = m.findbar.Update(msg)
	case modeForm:
		if r := &m.formEd.rows[m.formEd.cursor]; isTextRow(*r) {
			r.input, c = r.input.Update(msg)
		}
	}
	return m, c
}

// resize adapts the layout to a new terminal size and re-renders the active
// page at the new width; other tabs re-render when they are next shown. The
// first resize also kicks off the start page.
func (m Model) resize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	m.width, m.height = msg.Width, msg.Height
	if !m.ready {
		m.vp = viewport.New(msg.Width, 1)
		// We handle every key ourselves; the viewport's defaults would clash
		// with ours (f, b, d, u, h, l...).
		m.vp.KeyMap = viewport.KeyMap{}
		m.ready = true
	}
	m.vp.Width = msg.Width
	m.layout()
	m.urlbar.Width = max(msg.Width-24, 10)
	m.findbar.Width = max(msg.Width-24, 10)

	cmds := []tea.Cmd{m.rerender(m.tab)}
	if m.startURL != "" {
		if target, err := m.resolver.Resolve(m.startURL); err != nil {
			m.setError(err)
		} else {
			cmds = append(cmds, m.open(target, false))
			if err := m.warning; err != nil {
				m.setError(err) // starting the load cleared it; show it again
			}
		}
		m.startURL = ""
	} else if m.promptOnStart {
		cmds = append(cmds, m.openURLBar(false))
	}
	m.promptOnStart = false
	m.warning = nil
	return m, tea.Batch(cmds...)
}

// layout sizes the viewport to whatever the tab bar and footer leave.
func (m *Model) layout() {
	m.vp.Height = max(m.height-footerHeight-m.tabBarHeight(), 1)
}

// handleKey routes a key press to the handler for the current input mode.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.input {
	case modeURLBar:
		return m.handleURLBarKey(msg)
	case modeSearch:
		return m.handleSearchKey(msg)
	case modeForm:
		// Text fields take whole bursts (and pastes) as typed text.
		return m.handleFormKey(msg)
	}

	// Keys that arrive in the same read (fast typing, a slow link) come as
	// one message with several runes. Outside the URL bar each rune is its
	// own command, and one may switch modes ("o", "f"), so replay them one
	// at a time, re-routing after each.
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Paste {
		cur := m
		var cmds []tea.Cmd
		for i, r := range msg.Runes {
			if cur.input == modeURLBar || cur.input == modeSearch || cur.input == modeForm {
				// An "o" or "/" earlier in the burst opened a prompt: the
				// rest is what the user typed into it.
				rest := tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes[i:]}
				next, c := cur.handleKey(rest)
				return next, tea.Batch(append(cmds, c)...)
			}
			next, c := cur.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			cur = next.(Model)
			cmds = append(cmds, c)
		}
		return cur, tea.Batch(cmds...)
	}

	if m.helpAvailable() && key.Matches(msg, m.keys.Help) {
		m.openHelp()
		return m, nil
	}

	switch m.input {
	case modeHint:
		return m.handleHintKey(msg)
	case modeTabList:
		return m.handleTabListKey(msg)
	case modeBookmarks:
		return m.handleBookmarksKey(msg)
	case modeHelp:
		return m.handleHelpKey(msg)
	case modeCodePick:
		return m.handleCodePickKey(msg)
	case modeHeadings:
		return m.handleHeadingsKey(msg)
	case modeFormPick:
		return m.handleFormPickKey(msg)
	}
	return m.handleNormalKey(msg)
}

// handleNormalKey dispatches a key in normal mode.
func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Resolve a pending "g" prefix first. Unknown g-sequences are dropped,
	// as in vim.
	if m.pendingG {
		m.pendingG = false
		switch msg.String() {
		case "g":
			m.vp.GotoTop()
		case "t":
			return m, m.activate(m.active + 1)
		case "T":
			return m, m.activate(m.active - 1)
		}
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
		return m, m.openURLBar(false)
	case key.Matches(msg, k.OpenTab):
		return m, m.openURLBar(true)
	case key.Matches(msg, k.Search):
		return m, m.startSearch()
	case key.Matches(msg, k.NextMatch):
		m.nextMatch(+1)
	case key.Matches(msg, k.PrevMatch):
		m.nextMatch(-1)
	case key.Matches(msg, k.Follow), key.Matches(msg, k.FollowTab):
		m.startHint(key.Matches(msg, k.FollowTab))
	case key.Matches(msg, k.Headings):
		m.openHeadings()
		return m, nil
	case key.Matches(msg, k.CopyURL):
		return m, m.copyURL()
	case key.Matches(msg, k.CopyCode):
		return m, m.startCodeCopy()
	case key.Matches(msg, k.Bookmark):
		m.addBookmark()
	case key.Matches(msg, k.Bookmarks):
		m.openBookmarks()
	case key.Matches(msg, k.ReaderMode):
		return m, m.toggleReader()
	case key.Matches(msg, k.Images):
		return m, m.toggleGraphics()
	case key.Matches(msg, k.External):
		if m.tab.page == nil {
			m.setInfo("no page to open")
			return m, nil
		}
		m.openExternal(m.tab.page.URL)
	case key.Matches(msg, k.FillForm):
		return m, m.openForms()
	case key.Matches(msg, k.CloseTab):
		return m, m.closeTab(m.active)
	case key.Matches(msg, k.TabList):
		m.input = modeTabList
		m.tabCursor = m.active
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
		return m, m.navigate(m.tab, cur.URL, navReload)
	case key.Matches(msg, k.Stop):
		switch {
		case m.tab.loading && m.tab.cancel != nil:
			m.tab.cancel() // the command returns context.Canceled → "stopped"
		case m.search.query != "":
			m.clearSearch()
		default:
			m.clearMessage()
		}
	}
	return m, nil
}

// openURLBar focuses the URL bar; newTab makes Enter open a new tab.
func (m *Model) openURLBar(newTab bool) tea.Cmd {
	m.input = modeURLBar
	m.urlbarNewTab = newTab
	m.urlbar.Prompt = " open: "
	if newTab {
		m.urlbar.Prompt = " open in new tab: "
	}
	m.urlbar.Reset()
	m.urlbar.ShowSuggestions = true
	m.urlbar.SetSuggestions(m.urlSuggestions())
	return m.urlbar.Focus()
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
		target, err := m.resolver.Resolve(m.urlbar.Value())
		if err != nil {
			m.setError(err)
			return m, nil
		}
		return m, m.open(target, m.urlbarNewTab)
	case tea.KeyCtrlC:
		m.shutdown()
		return m, tea.Quit
	}
	var c tea.Cmd
	m.urlbar, c = m.urlbar.Update(msg)
	return m, c
}

// title returns the best available title for a tab.
func (t *tab) title() string {
	switch {
	case t.page == nil:
		return "apocrypha"
	case t.page.Title != "":
		return t.page.Title
	case t.doc.Title != "":
		return t.doc.Title
	default:
		return t.page.URL
	}
}

func (m Model) pageTitle() string { return m.tab.title() }

// shutdown cancels in-flight work before quitting. The backend (and with it
// every session) is closed by main once the program has exited.
func (m *Model) shutdown() {
	for _, t := range m.tabs {
		if t.cancel != nil {
			t.cancel()
		}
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
	if m.input == modeHelp {
		under := m
		under.input = m.helpReturn
		under.gfx = "" // sent with this frame below, not inside the overlay
		return m.gfx + overlay(under.View(), m.helpView(m.width, m.height), m.width)
	}
	var b strings.Builder
	// Pending image transmissions go first: they are invisible and take no
	// room, and the frame carries them to the terminal.
	b.WriteString(m.gfx)
	if bar := m.tabBar(); bar != "" {
		b.WriteString(bar + "\n")
	}
	switch m.input {
	case modeTabList:
		b.WriteString(m.tabListView())
	case modeBookmarks:
		b.WriteString(m.bookmarksView())
	case modeHeadings:
		b.WriteString(m.headingsView())
	case modeFormPick:
		b.WriteString(m.formPickView())
	case modeForm:
		b.WriteString(m.formView())
	default:
		b.WriteString(m.vp.View())
	}
	b.WriteString("\n" + m.statusBar() + "\n" + m.bottomLine())
	return b.String()
}

// welcomeMarkdown is shown in a tab before anything is opened. Its key
// table reflects the configured bindings.
func (m Model) welcomeMarkdown() string {
	return "# Apocrypha\n\nA terminal web browser.\n\n" +
		"Press **" + m.keys.Open.Help().Key + "** to open a URL, or type words to search the web.\n\n" +
		m.keys.helpTable()
}
