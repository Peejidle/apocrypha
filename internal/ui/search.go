package ui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// In-page search (/, n, N).
//
// Matching runs on the rendered text, line by line, with ANSI codes
// stripped, so what you search is exactly what you see. Matches that a line
// wrap splits in two are not found; that is the price of searching the
// screen rather than the source.
//
// Case is "smart": all-lowercase queries ignore case, a query with any
// capital letter matches case exactly (as in vim's smartcase).

// match is one hit: a line of rendered content and a rune range within its
// visible text.
type match struct {
	line       int
	start, end int // rune offsets into the ANSI-stripped line
}

// searchState is the active search. It belongs to the model rather than a
// tab and is cleared when the page or tab changes.
type searchState struct {
	query   string
	matches []match
	current int // index into matches
}

// Highlight styles: every match in reverse video, the current one in
// black on yellow. Raw SGR so they can be re-applied mid-line (see
// highlightLine).
const (
	hlOther   = "\x1b[7m"
	hlCurrent = "\x1b[30;43m"
	hlOff     = "\x1b[0m"
)

// startSearch opens the search prompt.
func (m *Model) startSearch() tea.Cmd {
	m.input = modeSearch
	m.findbar.Reset()
	m.searchOrigin = m.vp.YOffset
	return m.findbar.Focus()
}

// handleSearchKey edits the query, searching as you type. Enter keeps the
// result, Esc abandons it and returns to where you were.
func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.input = modeNormal
		m.findbar.Blur()
		m.clearSearch()
		m.vp.SetYOffset(m.searchOrigin)
		return m, nil
	case tea.KeyEnter:
		m.input = modeNormal
		m.findbar.Blur()
		if len(m.search.matches) == 0 && m.search.query != "" {
			m.setError(fmt.Errorf("not found: %s", m.search.query))
			m.clearSearch()
		}
		return m, nil
	case tea.KeyCtrlC:
		m.shutdown()
		return m, tea.Quit
	}
	var c tea.Cmd
	m.findbar, c = m.findbar.Update(msg)
	if q := m.findbar.Value(); q != m.search.query {
		m.runSearch(q, m.searchOrigin)
	}
	return m, c
}

// runSearch finds query in the active tab's content and jumps to the first
// match at or after line from.
func (m *Model) runSearch(query string, from int) {
	m.search = searchState{query: query}
	if query != "" {
		m.search.matches = findMatches(m.tab.content, query)
		for i, mt := range m.search.matches {
			if mt.line >= from {
				m.search.current = i
				break
			}
		}
	}
	m.showSearch()
}

// refreshSearch re-runs the current query after the content changed under
// it (a resize re-wraps lines), keeping roughly the same place.
func (m *Model) refreshSearch() {
	if m.search.query != "" {
		m.runSearch(m.search.query, m.vp.YOffset)
	}
}

// nextMatch moves to the next (+1) or previous (-1) match, wrapping.
func (m *Model) nextMatch(dir int) {
	n := len(m.search.matches)
	if n == 0 {
		if m.search.query == "" {
			m.setInfo("no search: press / to search")
		} else {
			m.setError(fmt.Errorf("not found: %s", m.search.query))
		}
		return
	}
	m.search.current = ((m.search.current+dir)%n + n) % n
	m.showSearch()
}

// clearSearch drops the search and its highlighting.
func (m *Model) clearSearch() {
	if m.search.query == "" {
		return
	}
	m.search = searchState{}
	m.vp.SetContent(m.tab.content)
}

// showSearch paints the highlights and scrolls the current match into view,
// about a third of the way down the screen.
func (m *Model) showSearch() {
	off := m.vp.YOffset
	m.vp.SetContent(highlight(m.tab.content, m.search.matches, m.search.current))
	if len(m.search.matches) == 0 {
		m.vp.SetYOffset(off)
		return
	}
	line := m.search.matches[m.search.current].line
	if line < off || line >= off+m.vp.Height {
		off = line - m.vp.Height/3
	}
	m.vp.SetYOffset(off)
}

// searchStatus is the "3/17" shown in the bottom line while searching.
func (m Model) searchStatus() string {
	switch {
	case m.search.query == "":
		return ""
	case len(m.search.matches) == 0:
		return "no matches"
	}
	return fmt.Sprintf("%d/%d", m.search.current+1, len(m.search.matches))
}

// findMatches returns every non-overlapping occurrence of query in the
// visible text of content, in reading order.
func findMatches(content, query string) []match {
	q := []rune(query)
	fold := !hasUpper(query)
	if fold {
		q = lowerRunes(q)
	}

	var out []match
	for i, line := range strings.Split(content, "\n") {
		text := []rune(ansi.Strip(line))
		if fold {
			text = lowerRunes(text)
		}
		for j := 0; j+len(q) <= len(text); {
			if equalRunes(text[j:j+len(q)], q) {
				out = append(out, match{line: i, start: j, end: j + len(q)})
				j += len(q)
			} else {
				j++
			}
		}
	}
	return out
}

// highlight returns content with every match highlighted.
func highlight(content string, matches []match, current int) string {
	if len(matches) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	for i := 0; i < len(matches); {
		// Gather this line's matches and rewrite the line once.
		j := i
		for j < len(matches) && matches[j].line == matches[i].line {
			j++
		}
		l := matches[i].line
		lines[l] = highlightLine(lines[l], matches[i:j], current-i)
		i = j
	}
	return strings.Join(lines, "\n")
}

// highlightLine wraps each match in line (given as rune offsets into its
// visible text) in highlight codes. current is the index within ms of the
// current match, or out of range if it is on another line.
//
// The line keeps its own styling: escape sequences are copied through, and
// since glamour ends styled runs with a full reset (ESC[0m), which would
// also cancel our highlight, the highlight is re-applied after every escape
// sequence that falls inside a match.
func highlightLine(line string, ms []match, current int) string {
	var b strings.Builder
	visible := 0 // runes of visible text consumed
	k := 0       // next match to open or close
	open := ""   // highlight code of the match we are inside, or ""

	for i := 0; i < len(line); {
		// Close a match as soon as its last rune is written, before any
		// escape sequence that follows, so our reset can't wipe styling
		// the line sets up for the text after it.
		if open != "" && visible == ms[k].end {
			b.WriteString(hlOff)
			open = ""
			k++
		}

		if line[i] == '\x1b' {
			n := escapeLen(line[i:])
			b.WriteString(line[i : i+n])
			if open != "" {
				b.WriteString(open)
			}
			i += n
			continue
		}
		// Open a match right before its first visible rune, after any
		// escape sequences that style it.
		if open == "" && k < len(ms) && visible == ms[k].start {
			open = hlOther
			if k == current {
				open = hlCurrent
			}
			b.WriteString(open)
		}

		// One rune of visible text. Invalid UTF-8 decodes as one RuneError
		// byte, matching how findMatches counted it.
		_, size := utf8.DecodeRuneInString(line[i:])
		b.WriteString(line[i : i+size])
		visible++
		i += size
	}
	if open != "" {
		b.WriteString(hlOff)
	}
	return b.String()
}

// escapeLen returns the length of the escape sequence at the start of s:
// CSI (ESC [ … final byte), OSC (ESC ] … BEL or ST), or a two-byte escape.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
	case ']':
		for i := 2; i < len(s); i++ {
			if s[i] == '\a' {
				return i + 1
			}
			if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
	default:
		return 2
	}
	return len(s)
}

func hasUpper(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

func lowerRunes(rs []rune) []rune {
	out := make([]rune, len(rs))
	for i, r := range rs {
		out[i] = unicode.ToLower(r)
	}
	return out
}

func equalRunes(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
