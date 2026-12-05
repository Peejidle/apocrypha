// Package config loads ~/.config/apocrypha/config.toml and keeps the
// bookmarks file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is the user's configuration. The zero value means "all defaults".
type Config struct {
	// StartPage is opened when apoc is started without a URL. Empty shows
	// the welcome page.
	StartPage string `toml:"start_page"`
	// SearchEngine is a URL template with %s for the query, or the name of
	// a built-in engine (see Engines). Empty means DuckDuckGo HTML.
	SearchEngine string `toml:"search_engine"`
	// Images turns inline images on or off at startup in terminals that
	// support them. Unset means on.
	Images *bool `toml:"images"`
	// History keeps a list of visited pages for URL-bar suggestions.
	// Unset means on.
	History *bool `toml:"history"`
	// Mouse turns on mouse wheel scrolling. Off by default: capturing the
	// mouse means holding shift to select text.
	Mouse bool `toml:"mouse"`
	// Shortcuts add to or override the built-in search shortcuts: a word
	// and a URL with %s for the rest of what was typed. "" removes one.
	Shortcuts map[string]string `toml:"shortcuts"`
	// Style controls how pages look.
	Style Style `toml:"style"`
	// Keys overrides normal-mode keybinds: action name → keys. Actions not
	// listed keep their defaults.
	Keys map[string]KeyList `toml:"keys"`
}

// Style is the [style] table.
type Style struct {
	// MaxWidth caps the text width in columns (wider windows centre it).
	// Unset means DefaultMaxWidth; 0 means no limit.
	MaxWidth *int `toml:"max_width"`
	// Theme is a built-in theme name or a JSON theme file. Unset (or
	// "auto") means "terminal", which follows the terminal's palette.
	Theme string `toml:"theme"`
	// Links is how link numbers are shown: badge, subtle or hidden.
	Links string `toml:"links"`
}

// DefaultMaxWidth is the text width used when max_width isn't set: about
// as wide as comfortable reading gets.
const DefaultMaxWidth = 100

// TextWidth is the configured max_width, with the default applied.
func (s Style) TextWidth() int {
	if s.MaxWidth == nil {
		return DefaultMaxWidth
	}
	return *s.MaxWidth
}

// KeyList is one or more keys, written in the config as a string or an
// array of strings.
type KeyList []string

// UnmarshalTOML implements toml.Unmarshaler.
func (k *KeyList) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case string:
		*k = KeyList{v}
	case []any:
		list := make(KeyList, 0, len(v))
		for _, e := range v {
			s, ok := e.(string)
			if !ok {
				return fmt.Errorf("keys must be strings, got %v", e)
			}
			list = append(list, s)
		}
		*k = list
	default:
		return fmt.Errorf("expected a key or a list of keys, got %v", v)
	}
	for _, s := range *k {
		if strings.TrimSpace(s) == "" {
			return errors.New("empty key")
		}
	}
	return nil
}

// Engines are the search engines that can be named in search_engine.
var Engines = map[string]string{
	"duckduckgo": "https://html.duckduckgo.com/html/?q=%s",
	"google":     "https://www.google.com/search?q=%s",
	"bing":       "https://www.bing.com/search?q=%s",
	"brave":      "https://search.brave.com/search?q=%s",
	"startpage":  "https://www.startpage.com/do/search?q=%s",
	"kagi":       "https://kagi.com/search?q=%s",
	"mojeek":     "https://www.mojeek.com/search?q=%s",
	"wikipedia":  "https://en.wikipedia.org/w/index.php?search=%s",
}

// Dir is the configuration directory: $XDG_CONFIG_HOME/apocrypha, or
// ~/.config/apocrypha.
func Dir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "apocrypha"), nil
}

// Path is the config file's location.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

// Load reads the config file at path. A missing file is not an error: it
// yields the defaults. On a problem it still returns as much configuration
// as it could use, with an error describing what was wrong, so a typo
// doesn't stop the browser from starting.
func Load(path string) (Config, error) {
	var c Config
	md, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}

	var problems []string
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		var all []string
		for _, k := range undecoded {
			all = append(all, k.String())
		}
		sort.Strings(all)
		// A table and its keys are all listed; name only the keys.
		var keys []string
		for i, k := range all {
			if i+1 < len(all) && strings.HasPrefix(all[i+1], k+".") {
				continue
			}
			keys = append(keys, k)
		}
		problems = append(problems, "unknown setting "+strings.Join(keys, ", "))
	}
	if c.Style.MaxWidth != nil && *c.Style.MaxWidth != 0 && *c.Style.MaxWidth < 40 {
		problems = append(problems, fmt.Sprintf("max_width = %d: use 0 (no limit) or at least 40", *c.Style.MaxWidth))
		c.Style.MaxWidth = nil
	}
	if c.SearchEngine != "" {
		tmpl, err := SearchTemplate(c.SearchEngine)
		if err != nil {
			problems = append(problems, err.Error())
			c.SearchEngine = ""
		} else {
			c.SearchEngine = tmpl
		}
	}
	if len(problems) > 0 {
		return c, fmt.Errorf("%s: %s", path, strings.Join(problems, "; "))
	}
	return c, nil
}

// SearchTemplate resolves a search_engine value: a built-in engine name, or
// an http(s) URL template containing %s exactly once.
func SearchTemplate(v string) (string, error) {
	if tmpl, ok := Engines[strings.ToLower(v)]; ok {
		return tmpl, nil
	}
	if !strings.HasPrefix(v, "https://") && !strings.HasPrefix(v, "http://") {
		names := make([]string, 0, len(Engines))
		for n := range Engines {
			names = append(names, n)
		}
		sort.Strings(names)
		return "", fmt.Errorf("search_engine %q: not a URL or one of %s", v, strings.Join(names, ", "))
	}
	if strings.Count(v, "%s") != 1 || strings.Count(v, "%") != 1 {
		return "", fmt.Errorf("search_engine %q: the URL needs exactly one %%s (where the query goes) and no other %%", v)
	}
	return v, nil
}
