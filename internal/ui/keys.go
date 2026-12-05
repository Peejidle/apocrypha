package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
)

// keyMap holds the normal-mode bindings. They can be overridden from the
// config file by action name (see actions).
//
// "g" is deliberately absent: it is a prefix key (gg = top, gt/gT = tabs),
// handled in handleNormalKey, and can't be rebound.
type keyMap struct {
	Open       key.Binding
	OpenTab    key.Binding
	Follow     key.Binding
	FollowTab  key.Binding
	Down       key.Binding
	Up         key.Binding
	HalfDown   key.Binding
	HalfUp     key.Binding
	PageDown   key.Binding
	PageUp     key.Binding
	Bottom     key.Binding
	Search     key.Binding
	NextMatch  key.Binding
	PrevMatch  key.Binding
	Back       key.Binding
	Forward    key.Binding
	TabList    key.Binding
	CloseTab   key.Binding
	FillForm   key.Binding
	ReaderMode key.Binding
	Images     key.Binding
	External   key.Binding
	Headings   key.Binding
	CopyURL    key.Binding
	CopyCode   key.Binding
	Bookmark   key.Binding
	Bookmarks  key.Binding
	Reload     key.Binding
	Stop       key.Binding
	Quit       key.Binding
	Help       key.Binding
}

func bind(help string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(keyLabel(keys[0]), help))
}

func defaultKeyMap() keyMap {
	return keyMap{
		Open:       bind("open URL or search", "o"),
		OpenTab:    bind("open URL in a new tab", "t"),
		Follow:     bind("follow link by number", "f"),
		FollowTab:  bind("follow link in a new tab", "F"),
		Down:       bind("scroll down", "j", "down"),
		Up:         bind("scroll up", "k", "up"),
		HalfDown:   bind("half page down", "ctrl+d"),
		HalfUp:     bind("half page up", "ctrl+u"),
		PageDown:   bind("page down", " ", "pgdown", "ctrl+f"),
		PageUp:     bind("page up", "ctrl+b", "pgup"),
		Bottom:     bind("bottom", "G", "end"),
		Search:     bind("search in page", "/"),
		NextMatch:  bind("next match", "n"),
		PrevMatch:  bind("previous match", "N"),
		Back:       bind("back", "H"),
		Forward:    bind("forward", "L"),
		TabList:    bind("list tabs", "T"),
		CloseTab:   bind("close tab", "x"),
		FillForm:   bind("fill in a form", "i"),
		ReaderMode: bind("reader mode / full page", "R"),
		Images:     bind("inline images on/off", "I"),
		External:   bind("open page in your web browser", "O"),
		Headings:   bind("list headings, jump to one", "h"),
		CopyURL:    bind("copy the page's address", "y"),
		CopyCode:   bind("copy a code block", "c"),
		Bookmark:   bind("bookmark this page", "b"),
		Bookmarks:  bind("list bookmarks", "B"),
		Reload:     bind("reload", "r"),
		Stop:       bind("stop loading", "esc"),
		Quit:       bind("quit", "q", "ctrl+c"),
		Help:       bind("this help", "?"),
	}
}

// action is a bindable command, named as in the config file's [keys].
type action struct {
	name string
	b    *key.Binding
}

// actions lists every bindable action in display order.
func (km *keyMap) actions() []action {
	return []action{
		{"open", &km.Open}, {"open_tab", &km.OpenTab},
		{"follow", &km.Follow}, {"follow_tab", &km.FollowTab},
		{"down", &km.Down}, {"up", &km.Up},
		{"half_down", &km.HalfDown}, {"half_up", &km.HalfUp},
		{"page_down", &km.PageDown}, {"page_up", &km.PageUp},
		{"bottom", &km.Bottom},
		{"search", &km.Search}, {"next_match", &km.NextMatch}, {"prev_match", &km.PrevMatch},
		{"back", &km.Back}, {"forward", &km.Forward},
		{"tab_list", &km.TabList}, {"close_tab", &km.CloseTab},
		{"fill_form", &km.FillForm}, {"reader_mode", &km.ReaderMode},
		{"images", &km.Images}, {"external", &km.External},
		{"headings", &km.Headings}, {"copy_url", &km.CopyURL}, {"copy_code", &km.CopyCode},
		{"bookmark", &km.Bookmark}, {"bookmarks", &km.Bookmarks},
		{"reload", &km.Reload}, {"stop", &km.Stop}, {"quit", &km.Quit},
		{"help", &km.Help},
	}
}

// keyAliases map friendlier config spellings to Bubble Tea's key names.
var keyAliases = map[string]string{
	"space": " ", "pagedown": "pgdown", "pageup": "pgup", "escape": "esc", "return": "enter",
}

// keyLabel is how a key is shown in help.
func keyLabel(k string) string {
	switch k {
	case " ":
		return "space"
	}
	return strings.ReplaceAll(k, "ctrl+", "ctrl-")
}

// apply overrides bindings from the config. Every valid override is
// applied; problems (unknown actions, the reserved g prefix, two actions
// sharing a key) are reported together in the error.
func (km *keyMap) apply(overrides map[string][]string) error {
	byName := map[string]*key.Binding{}
	for _, a := range km.actions() {
		byName[a.name] = a.b
	}

	var problems []string
	names := make([]string, 0, len(overrides))
	for n := range overrides {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		b, ok := byName[name]
		if !ok {
			problems = append(problems, fmt.Sprintf("unknown action %q", name))
			continue
		}
		var keys []string
		for _, k := range overrides[name] {
			if len([]rune(k)) > 1 {
				// Named keys are case-insensitive ("F1", "Ctrl+D"); single
				// characters are not ("G" isn't "g").
				k = strings.ToLower(k)
			}
			if a, ok := keyAliases[k]; ok {
				k = a
			}
			if k == "g" {
				problems = append(problems, fmt.Sprintf("%s: g is reserved for gg/gt/gT", name))
				continue
			}
			keys = append(keys, k)
		}
		if len(keys) == 0 {
			continue
		}
		b.SetKeys(keys...)
		b.SetHelp(keyLabel(keys[0]), b.Help().Desc)
	}

	// The first matching action wins at runtime, so a shared key would
	// silently shadow one of them.
	owner := map[string]string{}
	for _, a := range km.actions() {
		for _, k := range a.b.Keys() {
			if prev, ok := owner[k]; ok {
				problems = append(problems, fmt.Sprintf("%q is bound to both %s and %s", keyLabel(k), prev, a.name))
				continue
			}
			owner[k] = a.name
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("keys: %s", strings.Join(problems, "; "))
	}
	return nil
}

// helpTable renders the bindings as a Markdown table for the welcome page.
func (km *keyMap) helpTable() string {
	var b strings.Builder
	b.WriteString("| Key | Action |\n|-----|--------|\n")
	row := func(k, desc string) { fmt.Fprintf(&b, "| %s | %s |\n", k, desc) }
	for _, a := range km.actions() {
		if len(a.b.Keys()) == 0 {
			continue
		}
		row(a.b.Help().Key, a.b.Help().Desc)
		if a.name == "bottom" {
			row("gg", "top")
		}
		if a.name == "tab_list" {
			row("gt / gT", "next / previous tab")
		}
	}
	return b.String()
}
