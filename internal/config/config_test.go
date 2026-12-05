package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		check   func(t *testing.T, c Config)
		wantErr string // substring; "" for none
	}{
		{
			name: "everything",
			body: `
start_page = "https://lobste.rs"
search_engine = "brave"
images = false

[keys]
quit = "Q"
down = ["j", "ctrl+n"]
`,
			check: func(t *testing.T, c Config) {
				if c.StartPage != "https://lobste.rs" || c.SearchEngine != Engines["brave"] {
					t.Errorf("got %+v", c)
				}
				if c.Images == nil || *c.Images {
					t.Error("images should be false")
				}
				if strings.Join(c.Keys["quit"], ",") != "Q" || strings.Join(c.Keys["down"], ",") != "j,ctrl+n" {
					t.Errorf("keys = %v", c.Keys)
				}
			},
		},
		{
			name: "style",
			body: "[style]\nmax_width = 0\ntheme = \"dracula\"\nlinks = \"hidden\"",
			check: func(t *testing.T, c Config) {
				if c.Style.TextWidth() != 0 || c.Style.Theme != "dracula" || c.Style.Links != "hidden" {
					t.Errorf("style = %+v", c.Style)
				}
			},
		},
		{
			name: "default max width",
			body: `start_page = "x"`,
			check: func(t *testing.T, c Config) {
				if c.Style.TextWidth() != DefaultMaxWidth {
					t.Errorf("TextWidth = %d", c.Style.TextWidth())
				}
			},
		},
		{
			name:    "silly max width",
			body:    "[style]\nmax_width = 10",
			wantErr: "max_width = 10",
			check: func(t *testing.T, c Config) {
				if c.Style.TextWidth() != DefaultMaxWidth {
					t.Errorf("should fall back to the default: %d", c.Style.TextWidth())
				}
			},
		},
		{
			name: "custom search URL",
			body: `search_engine = "https://search.example/?q=%s&lang=en"`,
			check: func(t *testing.T, c Config) {
				if c.SearchEngine != "https://search.example/?q=%s&lang=en" {
					t.Errorf("got %q", c.SearchEngine)
				}
			},
		},
		{
			name:    "bad search engine is dropped with an error",
			body:    `search_engine = "askjeeves"` + "\nstart_page = \"https://a.test\"",
			wantErr: `search_engine "askjeeves"`,
			check: func(t *testing.T, c Config) {
				if c.SearchEngine != "" || c.StartPage != "https://a.test" {
					t.Errorf("rest of the config should survive: %+v", c)
				}
			},
		},
		{
			name:    "search URL without %s",
			body:    `search_engine = "https://search.example/"`,
			wantErr: "exactly one %s",
		},
		{
			name:    "unknown settings are reported",
			body:    "startpage = \"x\"\n[colors]\nbg = 1",
			wantErr: "unknown setting colors.bg, startpage",
		},
		{
			name:    "syntax error",
			body:    "start_page = ",
			wantErr: "config.toml",
		},
		{
			name:    "key of the wrong type",
			body:    "[keys]\nquit = 3",
			wantErr: "expected a key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load(writeConfig(t, tt.body))
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("error = %v, want it to mention %q", err, tt.wantErr)
			}
			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil || c.StartPage != "" || c.Keys != nil {
		t.Errorf("got %+v, %v", c, err)
	}
}

func TestPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	if p, _ := Path(); p != "/cfg/apocrypha/config.toml" {
		t.Errorf("Path = %q", p)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	c, err := Load("../../config.example.toml")
	if err != nil {
		t.Fatal(err)
	}
	if c.SearchEngine == "" || len(c.Keys) == 0 {
		t.Errorf("example config looks empty: %+v", c)
	}
}

func TestBookmarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "bookmarks")
	b, err := LoadBookmarks(path)
	if err != nil || len(b.List()) != 0 {
		t.Fatalf("missing file: %v %v", b.List(), err)
	}

	if added, err := b.Add("https://a.test/", "A\n  page"); !added || err != nil {
		t.Fatalf("Add: %v %v", added, err)
	}
	if added, _ := b.Add("https://a.test/", "again"); added {
		t.Error("duplicate added")
	}
	if _, err := b.Add("https://b.test/", ""); err != nil {
		t.Fatal(err)
	}

	// Hand-written lines with comments and blank lines load too.
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(raw, []byte("\n# mine\nhttps://c.test/   C site  \n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err = LoadBookmarks(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Bookmark{{"https://a.test/", "A page"}, {"https://b.test/", ""}, {"https://c.test/", "C site"}}
	if got := b.List(); len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("List = %+v", got)
	}

	if err := b.Remove("https://b.test/"); err != nil {
		t.Fatal(err)
	}
	b, _ = LoadBookmarks(path)
	if b.Has("https://b.test/") || !b.Has("https://c.test/") || len(b.List()) != 2 {
		t.Errorf("after Remove: %+v", b.List())
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
