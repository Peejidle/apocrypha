package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/config"
)

func TestKeyOverrides(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string][]string
		wantErr   string
		check     func(t *testing.T, km keyMap)
	}{
		{
			name:      "rebind and alias",
			overrides: map[string][]string{"quit": {"Q"}, "page_down": {"space"}, "down": {"j", "ctrl+n"}},
			check: func(t *testing.T, km keyMap) {
				if strings.Join(km.Quit.Keys(), ",") != "Q" || km.Quit.Help().Key != "Q" {
					t.Errorf("quit = %v", km.Quit.Keys())
				}
				if strings.Join(km.PageDown.Keys(), ",") != " " || km.PageDown.Help().Key != "space" {
					t.Errorf("page_down = %q", km.PageDown.Keys())
				}
				if strings.Join(km.Down.Keys(), ",") != "j,ctrl+n" {
					t.Errorf("down = %v", km.Down.Keys())
				}
			},
		},
		{
			name:      "unknown action",
			overrides: map[string][]string{"teleport": {"z"}, "reload": {"ctrl+r"}},
			wantErr:   `unknown action "teleport"`,
			check: func(t *testing.T, km keyMap) {
				if km.Reload.Keys()[0] != "ctrl+r" {
					t.Error("valid overrides should still apply")
				}
			},
		},
		{
			name:      "g is reserved",
			overrides: map[string][]string{"bottom": {"g"}},
			wantErr:   "g is reserved",
		},
		{
			name:      "conflict",
			overrides: map[string][]string{"reload": {"x"}},
			wantErr:   `"x" is bound to both close_tab and reload`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			km := defaultKeyMap()
			err := km.apply(tt.overrides)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, km)
			}
		})
	}
}

func TestDefaultKeysHaveNoConflicts(t *testing.T) {
	km := defaultKeyMap()
	if err := km.apply(nil); err != nil {
		t.Fatal(err)
	}
}

// The example config must name every action and nothing else, with the
// real defaults, so it documents the keymap accurately.
func TestExampleConfigMatchesKeymap(t *testing.T) {
	cfg, err := config.Load("../../config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	km := defaultKeyMap()
	for _, a := range km.actions() {
		keys, ok := cfg.Keys[a.name]
		if !ok {
			t.Errorf("example config lacks action %q", a.name)
			continue
		}
		var want []string
		for _, k := range a.b.Keys() {
			want = append(want, keyLabel(k))
		}
		if strings.Join(keys, ",") != strings.ReplaceAll(strings.Join(want, ","), "ctrl-", "ctrl+") {
			t.Errorf("%s: example says %v, default is %v", a.name, keys, a.b.Keys())
		}
	}
	if len(cfg.Keys) != len(km.actions()) {
		t.Errorf("example has %d actions, keymap %d", len(cfg.Keys), len(km.actions()))
	}
}

func TestReboundKeysWork(t *testing.T) {
	m, fb := newTestModelWith(t, func(o *Options) {
		o.Keys = map[string][]string{"follow": {"e"}, "open": {"O"}, "external": {"ctrl+o"}}
	})
	if !strings.Contains(m.tab.doc.Markdown, "| e | follow link by number |") ||
		!strings.Contains(m.tab.doc.Markdown, "Press **O** to open") {
		t.Errorf("welcome page doesn't reflect the keymap:\n%s", m.tab.doc.Markdown)
	}
	fb.pages["https://start.test"] = `<a href="https://next.test/">next</a>`
	m = send(t, m, keys("o"))
	if m.input != modeNormal {
		t.Fatalf("o should no longer open the URL bar")
	}
	m = send(t, m, keys("O"))
	m = send(t, m, keys("start.test"))
	m = send(t, m, enter)
	m = send(t, m, keys("e1"))
	if got := currentURL(m); got != "https://next.test/" {
		t.Errorf("after e1: %s", got)
	}
}

func TestStartupWarningSurvivesStartPage(t *testing.T) {
	m, _ := newTestModelWith(t, func(o *Options) {
		o.Warning = errors.New("config.toml: unknown setting colour")
		o.StartURL = "https://start.test"
	})
	if !strings.Contains(m.View(), "unknown setting colour") {
		t.Errorf("warning not shown:\n%s", m.View())
	}
}

func TestBookmarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bookmarks")
	store, err := config.LoadBookmarks(path)
	if err != nil {
		t.Fatal(err)
	}
	m, fb := newTestModelWith(t, func(o *Options) { o.Bookmarks = store })
	fb.pages["https://a.test"] = "<p>a</p>"
	fb.pages["https://b.test"] = "<p>b</p>"

	m = send(t, m, keys("B"))
	if m.input != modeNormal || !strings.Contains(m.View(), "no bookmarks yet") {
		t.Errorf("empty list: %s", m.View())
	}
	m = send(t, m, keys("b"))
	if !strings.Contains(m.View(), "no page to bookmark") {
		t.Error("b on the welcome page")
	}

	m = open(t, m, "a.test")
	m = send(t, m, keys("b"))
	if !strings.Contains(m.View(), "bookmarked: title of https://a.test") {
		t.Errorf("b: %s", m.View())
	}
	m = send(t, m, keys("b"))
	if !strings.Contains(m.View(), "already bookmarked") {
		t.Error("second b")
	}
	m = open(t, m, "b.test")
	m = send(t, m, keys("b"))

	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "https://a.test title of https://a.test\nhttps://b.test title of https://b.test\n") {
		t.Errorf("file:\n%s", raw)
	}

	// The list: open the first in this tab, the second in a new one.
	m = send(t, m, keys("B"))
	if m.input != modeBookmarks || !strings.Contains(m.View(), "title of https://a.test") || !strings.Contains(m.View(), "MARKS") {
		t.Fatalf("list: %s", m.View())
	}
	m = send(t, m, enter)
	if currentURL(m) != "https://a.test" || len(m.tabs) != 1 {
		t.Errorf("enter: %s, %d tabs", currentURL(m), len(m.tabs))
	}
	m = send(t, m, keys("Bjt"))
	if currentURL(m) != "https://b.test" || len(m.tabs) != 2 {
		t.Errorf("t: %s, %d tabs", currentURL(m), len(m.tabs))
	}

	// Delete both; the list closes when it empties.
	m = send(t, m, keys("Bx"))
	if !strings.Contains(m.View(), "removed bookmark: title of https://a.test") || m.input != modeBookmarks {
		t.Errorf("x: %s", m.View())
	}
	m = send(t, m, keys("x"))
	if m.input != modeNormal || len(store.List()) != 0 {
		t.Errorf("after deleting all: mode %v, %v", m.input, store.List())
	}
}

func TestHelpPopup(t *testing.T) {
	m, fb := newTestModel(t)
	fb.pages["https://a.test"] = `<p>page text</p><a href="/x">x</a>`
	m = open(t, m, "a.test")
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	m = send(t, m, keys("?"))
	v := m.View()
	for _, s := range []string{"Keys", "follow link by number", "next / previous tab", "any key closes"} {
		if !strings.Contains(v, s) {
			t.Errorf("help missing %q:\n%s", s, v)
		}
	}
	if strings.Count(v, "\n") != strings.Count(m.vp.View(), "\n")+2+m.tabBarHeight() {
		t.Errorf("overlay changed the screen height")
	}
	m = send(t, m, keys("j")) // any key closes, and does nothing else
	if m.input != modeNormal || m.vp.YOffset != 0 {
		t.Errorf("after closing: mode %v offset %d", m.input, m.vp.YOffset)
	}

	// From hint mode it returns to hint mode.
	m = send(t, m, keys("f?"))
	if m.input != modeHelp || m.helpReturn != modeHint {
		t.Fatalf("mode %v from %v", m.input, m.helpReturn)
	}
	m = send(t, m, escKey)
	if m.input != modeHint {
		t.Errorf("back in %v, want hint mode", m.input)
	}

	// While typing, ? is just a character.
	m = send(t, m, escKey)
	m = send(t, m, keys("o"))
	m = send(t, m, keys("what?"))
	if m.input != modeURLBar || m.urlbar.Value() != "what?" {
		t.Errorf("URL bar: mode %v value %q", m.input, m.urlbar.Value())
	}
}

func TestHelpFollowsRebinds(t *testing.T) {
	m, _ := newTestModelWith(t, func(o *Options) {
		o.Keys = map[string][]string{"help": {"F1"}, "follow": {"e"}}
	})
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(t, m, keys("?"))
	if m.input == modeHelp {
		t.Fatal("? should no longer open help")
	}
	m = send(t, m, tea.KeyMsg{Type: tea.KeyF1})
	if m.input != modeHelp || !strings.Contains(m.View(), "e  ") {
		t.Errorf("F1 help:\n%s", m.View())
	}
}

func TestStartWithSearchWords(t *testing.T) {
	m, fb := newTestModelWith(t, func(o *Options) { o.StartURL = "go slices sort" })
	want := "https://html.duckduckgo.com/html/?q=go+slices+sort"
	if len(fb.calls) != 1 || fb.calls[0] != want {
		t.Errorf("calls = %v, want %s", fb.calls, want)
	}
	if m.input != modeNormal {
		t.Errorf("mode %v", m.input)
	}
}

func TestStartWithURL(t *testing.T) {
	_, fb := newTestModelWith(t, func(o *Options) { o.StartURL = "pkg.go.dev/slices" })
	if len(fb.calls) != 1 || fb.calls[0] != "https://pkg.go.dev/slices" {
		t.Errorf("calls = %v", fb.calls)
	}
}

func TestPromptOnStart(t *testing.T) {
	m, fb := newTestModelWith(t, func(o *Options) { o.PromptOnStart = true })
	if m.input != modeURLBar {
		t.Fatalf("mode %v, want the URL bar", m.input)
	}
	m = send(t, m, keys("go generics"))
	m = send(t, m, enter)
	if len(fb.calls) != 1 || !strings.Contains(fb.calls[0], "q=go+generics") {
		t.Errorf("calls = %v", fb.calls)
	}
	// Only on startup: a later resize doesn't reopen it.
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if m.input != modeNormal {
		t.Errorf("resize reopened the URL bar")
	}
}

func TestSearchShortcuts(t *testing.T) {
	m, fb := newTestModelWith(t, func(o *Options) {
		o.Shortcuts = map[string]string{"pkg": "https://pkg.go.dev/search?q=%s"}
	})
	m = open(t, m, "pkg slices")
	if len(fb.calls) != 1 || fb.calls[0] != "https://pkg.go.dev/search?q=slices" {
		t.Errorf("calls = %v", fb.calls)
	}
	_ = m
}
