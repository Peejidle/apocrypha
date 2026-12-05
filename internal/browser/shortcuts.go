package browser

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Search shortcuts: when the first word typed in the URL bar is a
// shortcut, the rest goes to that site's search instead of the search
// engine: "pkg slices" searches pkg.go.dev for "slices". A shortcut whose
// URL has no %s is a plain alias, used when typed on its own ("gh" opens
// GitHub).

// DefaultShortcuts are built in; the config's [shortcuts] adds to and
// overrides them.
var DefaultShortcuts = map[string]string{
	"pkg": "https://pkg.go.dev/search?q=%s",
	// MDN's own search builds its results in script and buries them.
	"mdn":  "https://html.duckduckgo.com/html/?q=site%3Adeveloper.mozilla.org+%s",
	"rs":   "https://docs.rs/releases/search?query=%s",
	"py":   "https://docs.python.org/3/search.html?q=%s",
	"arch": "https://wiki.archlinux.org/index.php?search=%s",
	"wiki": "https://en.wikipedia.org/w/index.php?search=%s",
	"gh":   "https://github.com/search?q=%s&type=repositories",
	// Stack Overflow's own search shows headless browsers a captcha.
	"so": "https://html.duckduckgo.com/html/?q=site%3Astackoverflow.com+%s",
}

// Resolver turns URL-bar input into a URL: shortcuts first, then an
// address, then a search.
type Resolver struct {
	SearchURL string            // search engine template; "" means DefaultSearchURL
	Shortcuts map[string]string // first word → URL template
}

// Resolve resolves input as described on Resolver.
func (r Resolver) Resolve(input string) (string, error) {
	s := strings.TrimSpace(input)
	word, rest, _ := strings.Cut(s, " ")
	rest = strings.TrimSpace(rest)
	if tmpl, ok := r.Shortcuts[word]; ok {
		switch {
		case strings.Contains(tmpl, "%s") && rest != "":
			return strings.Replace(tmpl, "%s", url.QueryEscape(rest), 1), nil
		case !strings.Contains(tmpl, "%s") && rest == "":
			return tmpl, nil
		}
	}
	return ResolveInput(s, r.SearchURL)
}

// MergeShortcuts returns the defaults with overrides applied: an empty
// URL removes a shortcut. Invalid entries are skipped and reported.
func MergeShortcuts(overrides map[string]string) (map[string]string, error) {
	merged := make(map[string]string, len(DefaultShortcuts)+len(overrides))
	for k, v := range DefaultShortcuts {
		merged[k] = v
	}
	var bad []string
	names := make([]string, 0, len(overrides))
	for k := range overrides {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := strings.TrimSpace(overrides[k])
		switch {
		case v == "":
			delete(merged, k)
		case strings.ContainsAny(k, " \t") || k == "":
			bad = append(bad, fmt.Sprintf("%q: a shortcut is one word", k))
		case !strings.HasPrefix(v, "https://") && !strings.HasPrefix(v, "http://"):
			bad = append(bad, fmt.Sprintf("%s: %q is not an http(s) URL", k, v))
		case strings.Count(v, "%s") > 1:
			bad = append(bad, fmt.Sprintf("%s: use at most one %%s", k))
		default:
			merged[k] = v
		}
	}
	if len(bad) > 0 {
		return merged, fmt.Errorf("shortcuts: %s", strings.Join(bad, "; "))
	}
	return merged, nil
}
