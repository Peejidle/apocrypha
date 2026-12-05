package ui

import tea "github.com/charmbracelet/bubbletea"

// Mouse support is opt-in (mouse = true in the config), because capturing
// the mouse means holding shift to select text in the terminal. The wheel
// scrolls the page, or moves through a list.

// wheelLines is how far one wheel step scrolls.
const wheelLines = 3

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	var up bool
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		up = true
	case tea.MouseButtonWheelDown:
	default:
		return m, nil
	}
	switch m.input {
	case modeTabList, modeBookmarks, modeHeadings, modeFormPick:
		k := tea.KeyMsg{Type: tea.KeyDown}
		if up {
			k.Type = tea.KeyUp
		}
		return m.handleKey(k)
	case modeNormal, modeHint, modeSearch, modeCodePick, modeURLBar:
		if up {
			m.vp.ScrollUp(wheelLines)
		} else {
			m.vp.ScrollDown(wheelLines)
		}
	}
	return m, nil
}
