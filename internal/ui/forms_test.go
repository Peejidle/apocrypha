package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func formsPage(t *testing.T) (Model, *fakeBackend) {
	t.Helper()
	b, err := os.ReadFile("../../testdata/forms.html")
	if err != nil {
		t.Fatal(err)
	}
	m, fb := newTestModel(t)
	fb.pages["https://site.test/login"] = string(b)
	return open(t, m, "site.test/login"), fb
}

var (
	tabKey   = tea.KeyMsg{Type: tea.KeyTab}
	shiftTab = tea.KeyMsg{Type: tea.KeyShiftTab}
	enter    = tea.KeyMsg{Type: tea.KeyEnter}
	space    = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	right    = tea.KeyMsg{Type: tea.KeyRight}
	escKey   = tea.KeyMsg{Type: tea.KeyEsc}
)

func TestFormSubmission(t *testing.T) {
	tests := []struct {
		name        string
		keys        []tea.Msg
		wantValues  string // fmt of Submission.Values
		wantChecked string // fmt of Submission.Checked
		wantSubmit  int
		wantURL     string // request the fake echoes back
	}{
		{
			name: "login: type, tick, enter",
			keys: []tea.Msg{keys("i"), keys("1"),
				keys("alice"), tabKey, keys("s3cret"), tabKey, space, enter},
			wantValues:  "map[2:alice 3:s3cret]",
			wantChecked: "map[4:true]",
			wantSubmit:  -1,
			wantURL:     "POST https://site.test/session body=action=login&csrf=tok123&pass=s3cret&remember=on&user=alice",
		},
		{
			name: "login with the second button",
			keys: []tea.Msg{keys("i"), keys("1"),
				keys("bob"), shiftTab, enter}, // shift-tab from the first row wraps to the last button
			wantValues:  "map[2:bob]",
			wantChecked: "map[]",
			wantSubmit:  8,
			wantURL:     "POST https://site.test/session body=action=Sign+in+with+SSO&csrf=tok123&pass=&user=bob",
		},
		{
			name: "search: select and radio",
			keys: []tea.Msg{keys("i"), keys("2"),
				keys("tabs"), tabKey, right, tabKey, tabKey, space, enter},
			wantValues:  "map[0:tabs 1:API]",
			wantChecked: "map[2:false 3:true]",
			wantSubmit:  -1,
			wantURL:     "GET https://site.test/search?q=tabs&sec=API&sort=top",
		},
		{
			name: "form-less fields",
			keys: []tea.Msg{keys("i"), keys("3"),
				keys("me@example.com"), enter},
			wantValues:  "map[0:me@example.com]",
			wantChecked: "map[]",
			wantSubmit:  -1,
			wantURL:     "GET https://site.test/login body=", // the field has no name, so nothing is sent
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fb := formsPage(t)
			for _, k := range tt.keys {
				m = send(t, m, k)
			}
			if len(fb.submits) != 1 {
				t.Fatalf("submits = %d, view:\n%s", len(fb.submits), m.View())
			}
			sub := fb.submits[0]
			if got := fmt.Sprint(sub.Values); got != tt.wantValues {
				t.Errorf("values = %s, want %s", got, tt.wantValues)
			}
			if got := fmt.Sprint(sub.Checked); got != tt.wantChecked {
				t.Errorf("checked = %s, want %s", got, tt.wantChecked)
			}
			if sub.Submitter != tt.wantSubmit {
				t.Errorf("submitter = %d, want %d", sub.Submitter, tt.wantSubmit)
			}
			// Checked on the page itself: on screen the long line wraps.
			if !strings.Contains(m.tab.page.HTML, tt.wantURL) {
				t.Errorf("result page missing %q:\n%s", tt.wantURL, m.tab.page.HTML)
			}
			if m.input != modeNormal || currentURL(m) != "https://result.test/" {
				t.Errorf("mode %v, url %s", m.input, currentURL(m))
			}
			m = send(t, m, keys("H"))
			if currentURL(m) != "https://site.test/login" {
				t.Errorf("back after submit went to %s", currentURL(m))
			}
		})
	}
}

func TestFormEditorDetails(t *testing.T) {
	t.Run("password is masked", func(t *testing.T) {
		m, _ := formsPage(t)
		for _, k := range []tea.Msg{keys("i"), keys("1"), tabKey, keys("hunter2")} {
			m = send(t, m, k)
		}
		if v := m.View(); strings.Contains(v, "hunter2") || !strings.Contains(v, "•••••••") {
			t.Errorf("view:\n%s", v)
		}
	})
	t.Run("esc cancels without submitting", func(t *testing.T) {
		m, fb := formsPage(t)
		for _, k := range []tea.Msg{keys("i"), keys("1"), keys("alice"), escKey} {
			m = send(t, m, k)
		}
		if len(fb.submits) != 0 || m.input != modeNormal {
			t.Errorf("submits %d, mode %v", len(fb.submits), m.input)
		}
	})
	t.Run("hidden and disabled fields are not shown", func(t *testing.T) {
		m, _ := formsPage(t)
		m = send(t, m, keys("i"))
		m = send(t, m, keys("1"))
		v := m.View()
		for _, s := range []string{"Username", "Password", "Remember me", "Sign in with SSO"} {
			if !strings.Contains(v, s) {
				t.Errorf("missing %q", s)
			}
		}
		for _, s := range []string{"csrf", "tok123", "nick", "Show password"} {
			if strings.Contains(v, s) {
				t.Errorf("should not show %q", s)
			}
		}
	})
	t.Run("picker lists every fillable form", func(t *testing.T) {
		m, _ := formsPage(t)
		m = send(t, m, keys("i"))
		v := m.View()
		if m.input != modeFormPick || !strings.Contains(v, "login: Username, Password, Remember me") ||
			!strings.Contains(v, "fields outside a form: Email address") {
			t.Errorf("picker:\n%s", v)
		}
	})
	t.Run("a single form opens straight away", func(t *testing.T) {
		m, fb := newTestModel(t)
		fb.pages["https://one.test"] = `<form action="/go"><input name="q" aria-label="Query"></form>`
		m = open(t, m, "one.test")
		m = send(t, m, keys("i"))
		if m.input != modeForm {
			t.Errorf("mode = %v", m.input)
		}
	})
	t.Run("page without forms", func(t *testing.T) {
		m, _ := newTestModel(t)
		m = open(t, m, "plain.test")
		m = send(t, m, keys("i"))
		if !strings.Contains(m.View(), "no forms on this page") {
			t.Errorf("view:\n%s", m.View())
		}
	})
}
