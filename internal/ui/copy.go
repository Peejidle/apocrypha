package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/clip"
	"github.com/Peejidle/apocrypha/internal/render"
)

// Copying: y copies the page's URL; c copies a code block. With one code
// box on screen, c copies it at once; with several, their numbers appear
// on the boxes' top borders and you type one, as with link hints. The text
// comes from the page's <pre>, so it's exact: no borders, padding, or
// changed tabs.

// show is which hidden labels the view draws in the current mode.
func (m Model) show() render.Show {
	return render.Show{Links: m.input == modeHint, Code: m.input == modeCodePick}
}

// copyText puts text on the clipboard: with wl-copy / xclip, or failing
// that by asking the terminal (OSC 52). what describes it for the status bar.
func (m *Model) copyText(text, what string) tea.Cmd {
	err := m.clipboard(text)
	if errors.Is(err, clip.ErrNoTool) {
		m.setInfo("copied " + what + " (via the terminal)")
		return m.emitGraphics(clip.OSC52(text))
	}
	if err != nil {
		m.setError(fmt.Errorf("copying: %w", err))
		return nil
	}
	m.setInfo("copied " + what)
	return nil
}

// copyURL copies the current page's address (y).
func (m *Model) copyURL() tea.Cmd {
	if m.tab.page == nil {
		m.setInfo("no page to copy the address of")
		return nil
	}
	return m.copyText(m.tab.page.URL, m.tab.page.URL)
}

// visibleBoxes returns the indices (into boxes) of code boxes at least
// partly on screen.
func (m Model) visibleBoxes(boxes []render.CodeBox) []int {
	top, bottom := m.vp.YOffset, m.vp.YOffset+m.vp.Height-1
	var vis []int
	for i, b := range boxes {
		if b.Bottom >= top && b.Top <= bottom {
			vis = append(vis, i)
		}
	}
	return vis
}

// startCodeCopy handles c.
func (m *Model) startCodeCopy() tea.Cmd {
	boxes := render.CodeBoxes(m.tab.content)
	if len(boxes) == 0 {
		m.setInfo("no code blocks on this page")
		return nil
	}
	vis := m.visibleBoxes(boxes)
	switch len(vis) {
	case 0:
		m.setInfo("no code block on screen: scroll to one first")
		return nil
	case 1:
		return m.copyBox(boxes, vis[0])
	}
	m.codeBuf = ""
	m.clearMessage()
	m.input = modeCodePick
	return nil
}

// copyBox copies box i.
func (m *Model) copyBox(boxes []render.CodeBox, i int) tea.Cmd {
	text := render.CodeText(m.tab.doc.Code, boxes, i)
	if text == "" {
		m.setError(errors.New("couldn't find that code block's text"))
		return nil
	}
	lines := strings.Count(text, "\n") + 1
	what := "1 line of code"
	if lines > 1 {
		what = fmt.Sprintf("%d lines of code", lines)
	}
	return m.copyText(text, what)
}

// handleCodePickKey reads a box number. As with link hints, the box is
// copied as soon as the number can't be the start of a longer one; enter
// copies what's typed; anything else cancels.
func (m Model) handleCodePickKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	boxes := render.CodeBoxes(m.tab.content)
	byNum := map[int]int{}
	maxNum := 0
	for i, b := range boxes {
		byNum[b.Label] = i
		maxNum = max(maxNum, b.Label)
	}
	pick := func() (tea.Model, tea.Cmd) {
		m.input = modeNormal
		n, _ := strconv.Atoi(m.codeBuf)
		i, ok := byNum[n]
		if !ok {
			m.setError(fmt.Errorf("no code block %s", m.codeBuf))
			return m, nil
		}
		return m, m.copyBox(boxes, i)
	}

	s := msg.String()
	switch {
	case len(s) == 1 && s[0] >= '0' && s[0] <= '9':
		m.codeBuf += s
		n, _ := strconv.Atoi(m.codeBuf)
		if n*10 > maxNum {
			return pick()
		}
	case s == "backspace" && m.codeBuf != "":
		m.codeBuf = m.codeBuf[:len(m.codeBuf)-1]
	case s == "enter" && m.codeBuf != "":
		return pick()
	case s == "ctrl+c":
		m.shutdown()
		return m, tea.Quit
	default:
		m.input = modeNormal
	}
	return m, nil
}

// codePickLine is the bottom line in code-pick mode.
func (m Model) codePickLine() string {
	if m.codeBuf == "" {
		return " copy: type a code block's number (shown on its border), esc to cancel"
	}
	return " copy: " + m.codeBuf
}
