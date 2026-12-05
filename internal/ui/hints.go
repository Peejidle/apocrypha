package ui

import (
	"fmt"
	"net/url"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
)

// Link hints: every followable link is rendered with an inline [N] marker
// (see render.numberLinks). Pressing f (or F for a new tab) enters hint mode;
// typing N follows link N.
//
// Enter follows whatever has been typed. To save the keystroke, a link is
// also followed as soon as the number is unambiguous, i.e. no longer number
// starts with it: on a page with 40 links, "7" goes straight to link 7 but
// "3" waits, since 30–39 exist.

// startHint enters hint mode, if the page has anything to follow.
func (m *Model) startHint(newTab bool) {
	if len(m.links()) == 0 {
		m.setInfo("no links on this page")
		return
	}
	m.input = modeHint
	m.hintBuf = ""
	m.hintNewTab = newTab
	m.clearMessage()
}

// handleHintKey handles a key while a link number is being typed.
func (m Model) handleHintKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.input = modeNormal
		return m, nil
	case tea.KeyCtrlC:
		m.shutdown()
		return m, tea.Quit
	case tea.KeyBackspace:
		if len(m.hintBuf) > 0 {
			m.hintBuf = m.hintBuf[:len(m.hintBuf)-1]
		}
		return m, nil
	case tea.KeyEnter:
		n, err := strconv.Atoi(m.hintBuf)
		if err != nil {
			m.input = modeNormal // nothing typed: just leave
			return m, nil
		}
		return m, m.follow(n)
	case tea.KeyRunes:
		if len(msg.Runes) != 1 {
			return m, nil
		}
		r := msg.Runes[0]
		if r == '0' && m.hintBuf == "" {
			return m, nil // numbers start at 1
		}
		if r < '0' || r > '9' {
			// Changed your mind: leave hint mode and treat the key as a
			// normal command, so "f" then "/" searches.
			m.input = modeNormal
			return m.handleNormalKey(msg)
		}

		total := len(m.links())
		n, _ := strconv.Atoi(m.hintBuf + string(r))
		if n > total {
			m.setError(fmt.Errorf("no link %d (this page has 1–%d)", n, total))
			return m, nil
		}
		m.hintBuf += string(r)
		m.clearMessage()
		if n*10 > total {
			return m, m.follow(n) // unambiguous: no link N0..N9 exists
		}
	}
	return m, nil
}

// follow leaves hint mode and opens link n.
func (m *Model) follow(n int) tea.Cmd {
	m.input = modeNormal
	m.hintBuf = ""

	link, ok := m.link(n)
	if !ok {
		m.setError(fmt.Errorf("no link %d", n))
		return nil
	}
	return m.open(link.URL, m.hintNewTab)
}

// open goes to target, wherever it belongs: video to mpv, mailto: and other
// non-web schemes to the desktop's handler, pages to this tab or a new one.
func (m *Model) open(target string, newTab bool) tea.Cmd {
	if media.IsVideo(target) {
		if err := m.launcher.PlayVideo(target); err != nil {
			m.setError(fmt.Errorf("playing video: %w", err))
		} else {
			m.setInfo("playing in mpv: " + target)
		}
		return nil
	}
	if u, err := url.Parse(target); err == nil && u.Scheme != "" && !browsable(u.Scheme) {
		m.openExternal(target)
		return nil
	}
	if newTab {
		return m.openInNewTab(target)
	}
	return m.navigate(m.tab, target, navPush)
}

// openExternal hands target to xdg-open.
func (m *Model) openExternal(target string) {
	if err := m.launcher.OpenExternal(target); err != nil {
		m.setError(fmt.Errorf("opening externally: %w", err))
		return
	}
	m.setInfo("opened externally: " + target)
}

// browsable reports whether a URL scheme can be loaded as a page, as opposed
// to mailto:, tel: and the like.
func browsable(scheme string) bool {
	switch scheme {
	case "http", "https", "file":
		return true
	}
	return false
}

// links returns the current page's numbered links.
func (m Model) links() []render.Link {
	return m.tab.doc.Links
}

// link returns link number n (1-based).
func (m Model) link(n int) (render.Link, bool) {
	links := m.links()
	if n < 1 || n > len(links) {
		return render.Link{}, false
	}
	return links[n-1], true
}

// hintLine is the bottom line in hint mode: a prompt, then a live preview of
// the link the typed number points at.
func (m Model) hintLine() string {
	verb := "follow"
	if m.hintNewTab {
		verb = "follow in new tab"
	}
	if m.hintBuf == "" {
		return fmt.Sprintf(" %s: type a link number (1–%d), enter to go, esc to cancel", verb, len(m.links()))
	}
	n, _ := strconv.Atoi(m.hintBuf)
	link, _ := m.link(n)
	preview := link.URL
	if link.Text != "" && link.Text != link.URL {
		preview = link.Text + " → " + link.URL
	}
	return fmt.Sprintf(" %s: %s  %s", verb, m.hintBuf, dimText.Render(preview))
}
