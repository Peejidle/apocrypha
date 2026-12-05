package browser

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func loadForms(t *testing.T) []Form {
	t.Helper()
	b, err := os.ReadFile("../../testdata/forms.html")
	if err != nil {
		t.Fatal(err)
	}
	forms, err := ParseForms(string(b), "https://example.com/account/login")
	if err != nil {
		t.Fatal(err)
	}
	return forms
}

// describe renders a field compactly for comparison.
func describe(f Field) string {
	s := fmt.Sprintf("%d %s %q %s=%q", f.Index, f.Type, f.Label, f.Name, f.Value)
	if f.Checked {
		s += " checked"
	}
	if f.Disabled {
		s += " disabled"
	}
	return s
}

func TestParseForms(t *testing.T) {
	forms := loadForms(t)
	if len(forms) != 3 {
		t.Fatalf("got %d forms, want 3 (login, search, form-less)", len(forms))
	}

	tests := []struct {
		name   string
		form   Form
		header string // index name method action enctype
		fields []string
	}{
		{
			name:   "login",
			form:   forms[0],
			header: `0 login POST https://example.com/session`,
			fields: []string{
				`0 hidden "csrf" csrf="tok123"`,
				`1 fieldset "fieldset" =""`, // indexed like the browser does, never shown
				`2 text "Username" user=""`,
				`3 password "Password" pass=""`,
				`4 checkbox "Remember me" remember="on"`,
				`5 text "nick" nick="x" disabled`,
				`6 button "button" =""`,
				`7 submit "Sign in" action="login"`,
				`8 submit "Sign in with SSO" action="Sign in with SSO"`,
			},
		},
		{
			name:   "search (GET, relative action, select, radios)",
			form:   forms[1],
			header: `1  GET https://example.com/account/search`,
			fields: []string{
				`0 text "Search the docs" q=""`,
				`1 select "Section" sec="guides"`,
				`2 radio "Newest" sort="new" checked`,
				`3 radio "Top" sort="top"`,
			},
		},
		{
			name:   "controls outside any form",
			form:   forms[2],
			header: `-1 fields outside a form GET https://example.com/account/login`,
			fields: []string{
				`0 email "Email address" =""`,
				`1 submit "Subscribe" =""`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.form
			if got := fmt.Sprintf("%d %s %s %s", f.Index, f.Name, f.Method, f.Action); got != tt.header {
				t.Errorf("form = %q, want %q", got, tt.header)
			}
			var got []string
			for _, fl := range f.Fields {
				got = append(got, describe(fl))
			}
			if strings.Join(got, "\n") != strings.Join(tt.fields, "\n") {
				t.Errorf("fields:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.fields, "\n"))
			}
		})
	}

	if opts := forms[1].Fields[1].Options; fmt.Sprint(opts) != "[{all All} {guides Guides} {API API}]" {
		t.Errorf("options = %v", opts)
	}
	var editable []string
	for _, f := range forms[0].Editable() {
		editable = append(editable, f.Label)
	}
	if got := strings.Join(editable, ","); got != "Username,Password,Remember me,Sign in,Sign in with SSO" {
		t.Errorf("editable = %s", got)
	}
}

func TestSubmissionRequest(t *testing.T) {
	forms := loadForms(t)
	login, search := forms[0], forms[1]

	tests := []struct {
		name       string
		sub        Submission
		wantMethod string
		wantURL    string
		wantBody   string
	}{
		{
			name: "login with Enter: hidden token, first button, no unchecked box, no disabled field",
			sub: Submission{Form: login, Submitter: -1,
				Values: map[int]string{2: "alice", 3: "s3cret&="}},
			wantMethod: "POST",
			wantURL:    "https://example.com/session",
			wantBody:   "action=login&csrf=tok123&pass=s3cret%26%3D&user=alice",
		},
		{
			name: "login with the second button and remember ticked",
			sub: Submission{Form: login, Submitter: 8,
				Values:  map[int]string{2: "alice", 3: "pw"},
				Checked: map[int]bool{4: true}},
			wantMethod: "POST",
			wantURL:    "https://example.com/session",
			wantBody:   "action=Sign+in+with+SSO&csrf=tok123&pass=pw&remember=on&user=alice",
		},
		{
			name: "GET search: query string replaced, radio switched",
			sub: Submission{Form: search, Submitter: -1,
				Values:  map[int]string{0: "tabs & panes", 1: "API"},
				Checked: map[int]bool{2: false, 3: true}},
			wantMethod: "GET",
			wantURL:    "https://example.com/account/search?q=tabs+%26+panes&sec=API&sort=top",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method, target, body, _, err := tt.sub.Request()
			if err != nil {
				t.Fatal(err)
			}
			if method != tt.wantMethod || target != tt.wantURL {
				t.Errorf("%s %s, want %s %s", method, target, tt.wantMethod, tt.wantURL)
			}
			// url.Values encodes sorted by key, so the body is deterministic.
			if string(body) != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestMultipartSubmission(t *testing.T) {
	f := Form{Index: 0, Action: "https://x.test/up", Method: "POST", Enctype: "multipart/form-data",
		Fields: []Field{{Index: 0, Name: "title", Kind: KindText}}}
	_, _, body, ctype, err := Submission{Form: f, Submitter: -1, Values: map[int]string{0: "hi"}}.Request()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ctype, "multipart/form-data; boundary=") || !strings.Contains(string(body), "\r\n\r\nhi\r\n") {
		t.Errorf("ctype %q body %q", ctype, body)
	}
}
