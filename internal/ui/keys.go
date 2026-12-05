package ui

import "github.com/charmbracelet/bubbles/key"

// keyMap holds the normal-mode bindings. It is a struct of key.Bindings
// (rather than a switch on strings) so milestone 8 can load overrides from
// the config file without touching the update logic.
//
// "g" is deliberately absent: it is a prefix key (gg = top, and gt/gT for
// tabs later), handled in handleNormalKey.
type keyMap struct {
	Open       key.Binding
	External   key.Binding
	Images     key.Binding
	ReaderMode key.Binding
	FillForm   key.Binding
	Search     key.Binding
	NextMatch  key.Binding
	PrevMatch  key.Binding
	OpenTab    key.Binding
	CloseTab   key.Binding
	TabList    key.Binding
	Follow     key.Binding
	FollowTab  key.Binding
	Down       key.Binding
	Up         key.Binding
	HalfDown   key.Binding
	HalfUp     key.Binding
	PageDown   key.Binding
	PageUp     key.Binding
	Bottom     key.Binding
	Back       key.Binding
	Forward    key.Binding
	Reload     key.Binding
	Stop       key.Binding
	Quit       key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Open:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open URL")),
		External:   key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "open in web browser")),
		Images:     key.NewBinding(key.WithKeys("I"), key.WithHelp("I", "toggle inline images")),
		ReaderMode: key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "reader / full page")),
		FillForm:   key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "fill in a form")),
		Search:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search page")),
		NextMatch:  key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next match")),
		PrevMatch:  key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "previous match")),
		OpenTab:    key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "open URL in new tab")),
		CloseTab:   key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "close tab")),
		TabList:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "list tabs")),
		Follow:     key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "follow link")),
		FollowTab:  key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "follow link in new tab")),
		Down:       key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j", "down")),
		Up:         key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k", "up")),
		HalfDown:   key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl-d", "half page down")),
		HalfUp:     key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl-u", "half page up")),
		PageDown:   key.NewBinding(key.WithKeys(" ", "pgdown", "ctrl+f"), key.WithHelp("space", "page down")),
		PageUp:     key.NewBinding(key.WithKeys("pgup", "ctrl+b"), key.WithHelp("ctrl-b", "page up")),
		Bottom:     key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "bottom")),
		Back:       key.NewBinding(key.WithKeys("H"), key.WithHelp("H", "back")),
		Forward:    key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "forward")),
		Reload:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reload")),
		Stop:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "stop loading")),
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}
