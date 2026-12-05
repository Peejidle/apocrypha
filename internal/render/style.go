package render

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
)

// Style is how pages look.
type Style struct {
	// Theme is a glamour theme: a built-in name (terminal, dark, light,
	// dracula, tokyo-night, pink, ascii, notty) or the path of a JSON theme
	// file.
	Theme string
	// MaxWidth caps the text width in columns; wider windows centre the
	// text. 0 means use the whole window.
	MaxWidth int
	// Links is how link numbers are shown.
	Links LinkStyle
}

// LinkStyle is how link hint numbers are drawn.
type LinkStyle int

const (
	LinksBadge  LinkStyle = iota // coloured [N] badges, in the theme's code colours
	LinksSubtle                  // dim [N]
	LinksHidden                  // not shown until you press f
)

func (l LinkStyle) String() string {
	switch l {
	case LinksSubtle:
		return "subtle"
	case LinksHidden:
		return "hidden"
	}
	return "badge"
}

// ParseLinkStyle parses "badge", "subtle" or "hidden".
func ParseLinkStyle(s string) (LinkStyle, error) {
	for _, l := range []LinkStyle{LinksBadge, LinksSubtle, LinksHidden} {
		if strings.EqualFold(s, l.String()) {
			return l, nil
		}
	}
	return LinksBadge, fmt.Errorf("links = %q: use badge, subtle or hidden", s)
}

// ThemeNames lists the built-in themes.
func ThemeNames() []string {
	names := []string{"terminal"}
	for n := range styles.DefaultStyles {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LoadTheme returns a built-in theme by name, or reads a JSON theme file
// (anything containing a slash or ending in .json; ~ is expanded).
func LoadTheme(name string) (ansi.StyleConfig, error) {
	if name == "terminal" {
		return terminalTheme(), nil
	}
	if cfg, ok := styles.DefaultStyles[name]; ok {
		return *cfg, nil
	}
	if !strings.Contains(name, "/") && !strings.HasSuffix(name, ".json") {
		return ansi.StyleConfig{}, fmt.Errorf("theme %q: not a file or one of %s", name, strings.Join(ThemeNames(), ", "))
	}
	path := name
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, rest)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ansi.StyleConfig{}, fmt.Errorf("theme: %w", err)
	}
	var cfg ansi.StyleConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ansi.StyleConfig{}, fmt.Errorf("theme %s: %w", path, err)
	}
	return cfg, nil
}

// ThemeJSON returns a built-in theme as indented JSON, as a starting point
// for a custom theme file.
func ThemeJSON(name string) ([]byte, error) {
	if name == "terminal" {
		cfg := terminalTheme()
		return json.MarshalIndent(cfg, "", "  ")
	}
	cfg, ok := styles.DefaultStyles[name]
	if !ok {
		return nil, fmt.Errorf("no built-in theme %q (have %s)", name, strings.Join(ThemeNames(), ", "))
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// badgeSGR builds the escape that starts a badge: the theme's inline code
// colours, falling back to reverse video if it has none.
func badgeSGR(t ansi.StyleConfig) string {
	var codes []string
	if c := sgrColor(t.Code.Color, 38); c != "" {
		codes = append(codes, c)
	}
	if c := sgrColor(t.Code.BackgroundColor, 48); c != "" {
		codes = append(codes, c)
	}
	if len(codes) == 0 {
		return "\x1b[7m"
	}
	return "\x1b[" + strings.Join(codes, ";") + "m"
}

// sgrColor turns a glamour colour ("203" or "#ff5f5f") into SGR parameters;
// base is 38 for foreground, 48 for background.
func sgrColor(c *string, base int) string {
	if c == nil || *c == "" {
		return ""
	}
	if n, err := strconv.Atoi(*c); err == nil && n >= 0 && n < 256 {
		return fmt.Sprintf("%d;5;%d", base, n)
	}
	var r, g, b int
	if _, err := fmt.Sscanf(*c, "#%02x%02x%02x", &r, &g, &b); err == nil {
		return fmt.Sprintf("%d;2;%d;%d;%d", base, r, g, b)
	}
	return ""
}

// Show says which normally hidden labels Decorate should draw.
type Show struct {
	Links bool // link numbers, even in the hidden style (hint mode)
	Code  bool // code box numbers (picking a block to copy)
}

var codeLabel = regexp.MustCompile("\uE003(\\d+):\\d+\uE004")

// Decorate draws the hint markers and code box labels in rendered content:
// link numbers in the configured style, box numbers only when show.Code.
// Showing or hiding them never changes the number of lines or the width
// of anything, so the view doesn't move.
func (r *Renderer) Decorate(content string, show Show) string {
	content = stripHeadingMarks(content)
	if strings.ContainsRune(content, LabelOpen) {
		content = codeLabel.ReplaceAllStringFunc(content, func(m string) string {
			num := codeLabel.FindStringSubmatch(m)[1]
			w := len(num) + 2
			switch {
			case show.Code && r.plain:
				return "[" + num + "]"
			case show.Code:
				return "\x1b[0;7m[" + num + "]\x1b[0m"
			case r.plain:
				return strings.Repeat("─", w)
			default:
				return "\x1b[0;2m" + strings.Repeat("─", w) + "\x1b[0m"
			}
		})
	}
	if !strings.ContainsRune(content, MarkOpen) {
		return content
	}
	style := r.links
	if show.Links && style == LinksHidden {
		style = LinksBadge
	}
	if style == LinksHidden {
		return hideMarkers(content)
	}
	if r.plain {
		return PlainMarkers(content)
	}
	start := r.badge
	if style == LinksSubtle {
		start = "\x1b[0;2m"
	}

	var b strings.Builder
	b.Grow(len(content) + len(content)/8)
	active := "" // SGR sequences in force since the last reset, to restore after a marker
	for i := 0; i < len(content); {
		switch {
		case content[i] == '\n':
			active = ""
			b.WriteByte('\n')
			i++
		case content[i] == '\x1b':
			n := escapeLen(content[i:])
			seq := content[i : i+n]
			if strings.HasSuffix(seq, "m") && strings.HasPrefix(seq, "\x1b[") {
				if seq == "\x1b[0m" || seq == "\x1b[m" {
					active = ""
				} else {
					active += seq
				}
			}
			b.WriteString(seq)
			i += n
		case strings.HasPrefix(content[i:], string(MarkOpen)):
			end := strings.IndexRune(content[i:], MarkClose)
			if end < 0 {
				b.WriteString(content[i:])
				i = len(content)
				break
			}
			num := content[i+len(string(MarkOpen)) : i+end]
			b.WriteString(start + "[" + num + "]\x1b[0m" + active)
			i += end + len(string(MarkClose))
		default:
			b.WriteByte(content[i])
			i++
		}
	}
	return b.String()
}

// hideMarkers removes hint markers. In table rows (glamour pads cells to
// line up the │ separators) they become spaces instead, to keep the columns
// aligned.
func hideMarkers(content string) string {
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		if !strings.ContainsRune(l, MarkOpen) {
			continue
		}
		table := strings.ContainsRune(l, '│')
		var b strings.Builder
		for {
			open := strings.IndexRune(l, MarkOpen)
			if open < 0 {
				break
			}
			end := strings.IndexRune(l[open:], MarkClose)
			if end < 0 {
				break
			}
			end += open + len(string(MarkClose))
			b.WriteString(l[:open])
			if table {
				b.WriteString(strings.Repeat(" ", len([]rune(l[open:end]))))
			}
			l = l[end:]
		}
		b.WriteString(l)
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// escapeLen is the length of the ANSI escape sequence at the start of s
// (CSI, OSC or APC; anything else counts as two bytes).
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
		return len(s)
	case ']', '_', 'P':
		if i := strings.Index(s, "\x1b\\"); i >= 0 {
			return i + 2
		}
		if i := strings.IndexByte(s, '\a'); i >= 0 {
			return i + 1
		}
		return len(s)
	}
	return 2
}
