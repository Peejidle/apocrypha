package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestMouseWheel(t *testing.T) {
	m, fb := newTestModel(t)
	fb.pages["https://docs.test/long"] = strings.Repeat("<p>line</p>", 200)
	m = open(t, m, "docs.test/long")
	wheel := func(b tea.MouseButton) tea.MouseMsg {
		return tea.MouseMsg{Button: b, Action: tea.MouseActionPress}
	}
	m = send(t, m, wheel(tea.MouseButtonWheelDown))
	m = send(t, m, wheel(tea.MouseButtonWheelDown))
	if m.vp.YOffset != 2*wheelLines {
		t.Errorf("offset = %d", m.vp.YOffset)
	}
	m = send(t, m, wheel(tea.MouseButtonWheelUp))
	if m.vp.YOffset != wheelLines {
		t.Errorf("offset = %d", m.vp.YOffset)
	}
	m = send(t, m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.vp.YOffset != wheelLines {
		t.Error("clicks do nothing")
	}
}
