package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const mk = string(MarkOpen) + "12" + string(MarkClose)

func TestDecorate(t *testing.T) {
	tests := []struct {
		name  string
		theme string
		links LinkStyle
		show  bool
		in    string
		want  string
	}{
		{"badge restores the surrounding style", "dark", LinksBadge, false,
			"\x1b[1mbold " + mk + " more\x1b[0m",
			"\x1b[1mbold \x1b[38;5;203;48;5;236m[12]\x1b[0m\x1b[1m more\x1b[0m"},
		{"subtle is dim", "dark", LinksSubtle, false,
			"a " + mk + " b",
			"a \x1b[0;2m[12]\x1b[0m b"},
		{"hidden removes", "dark", LinksHidden, false,
			"word" + mk + " next\nline",
			"word next\nline"},
		{"hidden keeps table columns", "dark", LinksHidden, false,
			" x" + mk + "   │ y",
			" x       │ y"},
		{"hidden shows in hint mode", "dark", LinksHidden, true,
			"a" + mk,
			"a\x1b[38;5;203;48;5;236m[12]\x1b[0m"},
		{"no colour themes spell it plainly", "notty", LinksBadge, false,
			"a" + mk, "a[12]"},
		{"reset clears what is restored", "dark", LinksBadge, false,
			"\x1b[1mx\x1b[0m " + mk,
			"\x1b[1mx\x1b[0m \x1b[38;5;203;48;5;236m[12]\x1b[0m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(Style{Theme: tt.theme, Links: tt.links})
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Decorate(tt.in, tt.show); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// Showing and hiding markers must not change the line count, so the view
// doesn't jump when hint mode reveals hidden numbers.
func TestDecoratePreservesLines(t *testing.T) {
	doc, err := ToMarkdown(readFixture(t, "results.html"), "https://html.duckduckgo.com/html/", Options{Mode: Full})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := New(Style{Theme: "dark", Links: LinksHidden})
	out, err := r.Render(doc.Markdown, 80)
	if err != nil {
		t.Fatal(err)
	}
	hidden, shown := r.Decorate(out, false), r.Decorate(out, true)
	if strings.Count(hidden, "\n") != strings.Count(shown, "\n") {
		t.Error("line counts differ")
	}
	if strings.ContainsRune(hidden, MarkOpen) || strings.Contains(ansi.Strip(hidden), "[11]") {
		t.Error("hidden output still has markers")
	}
	if !strings.Contains(ansi.Strip(shown), "[11]") {
		t.Error("hint-mode output lacks markers")
	}
}

func TestMaxWidthCentres(t *testing.T) {
	r, err := New(Style{Theme: "notty", MaxWidth: 40})
	if err != nil {
		t.Fatal(err)
	}
	md := strings.Repeat("lighthouse keepers trimmed the wicks ", 10)
	out, _ := r.Render(md, 100)
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		if w := ansi.StringWidth(strings.TrimRight(line, " ")); w > 30+40 {
			t.Errorf("line wider than pad+cap: %d %q", w, line)
		}
		if !strings.HasPrefix(line, strings.Repeat(" ", 30)) {
			t.Errorf("not centred: %q", line)
		}
	}
	if r.TextWidth(100) != 40 || r.TextWidth(30) != 30 {
		t.Errorf("TextWidth = %d, %d", r.TextWidth(100), r.TextWidth(30))
	}
	// Narrow windows use their full width.
	narrow, _ := r.Render(md, 30)
	if strings.HasPrefix(strings.TrimLeft(narrow, "\n"), "   ") {
		t.Errorf("narrow window shouldn't be padded: %q", narrow[:40])
	}
}

func TestThemes(t *testing.T) {
	if _, err := New(Style{Theme: "dracula"}); err != nil {
		t.Errorf("built-in: %v", err)
	}
	if _, err := New(Style{Theme: "solarized"}); err == nil || !strings.Contains(err.Error(), "tokyo-night") {
		t.Errorf("unknown name should list themes: %v", err)
	}

	// A theme file, starting from a dumped built-in with the code colour changed.
	data, err := ThemeJSON("dark")
	if err != nil {
		t.Fatal(err)
	}
	custom := strings.Replace(string(data), `"color": "203"`, `"color": "#00ff00"`, 1)
	path := filepath.Join(t.TempDir(), "mine.json")
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := New(Style{Theme: path})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Decorate("a"+mk, false), "38;2;0;255;0") {
		t.Errorf("badge should use the file's code colour: %q", r.badge)
	}

	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Style{Theme: path}); err == nil {
		t.Error("expected an error for a broken theme file")
	}
	if _, err := ThemeJSON("nope"); err == nil {
		t.Error("ThemeJSON of unknown theme")
	}
}

func TestParseLinkStyle(t *testing.T) {
	for in, want := range map[string]LinkStyle{"badge": LinksBadge, "Subtle": LinksSubtle, "hidden": LinksHidden} {
		if got, err := ParseLinkStyle(in); err != nil || got != want {
			t.Errorf("%q → %v %v", in, got, err)
		}
	}
	if _, err := ParseLinkStyle("loud"); err == nil {
		t.Error("expected error")
	}
}

func TestCodeBoxes(t *testing.T) {
	raw := `<p>Before the code.</p>
<pre><code class="language-go">func main() {
	fmt.Println("hi")
}</code></pre>
<p>After.</p>
<ul><li>item <pre>in a list</pre></li></ul>
<table><tr><td><pre>in a table</pre></td></tr></table>`
	doc, err := ToMarkdown(raw, "https://x.test/", Options{Mode: Full})
	if err != nil {
		t.Fatal(err)
	}
	out, err := NewRenderer("notty").Render(doc.Markdown, 60)
	if err != nil {
		t.Fatal(err)
	}
	var box []string
	for _, l := range strings.Split(out, "\n") {
		if strings.ContainsAny(l, "╭│╰") {
			box = append(box, strings.TrimRight(l, " "))
		}
	}
	want := []string{
		"  ╭─────────────────────────╮",
		"  │  func main() {          │",
		`  │      fmt.Println("hi")  │`,
		"  │  }                      │",
		"  ╰─────────────────────────╯",
		// A <pre> in a cell makes it a layout table, so it's unwrapped
		// and its code boxed.
		"  ╭──────────────╮",
		"  │  in a table  │",
		"  ╰──────────────╯",
	}
	if strings.Join(box, "\n") != strings.Join(want, "\n") {
		t.Errorf("box:\n%s\nwant:\n%s\nfull output:\n%s", strings.Join(box, "\n"), strings.Join(want, "\n"), out)
	}
	if strings.ContainsRune(out, '') {
		t.Errorf("markers leaked:\n%q", out)
	}
	for _, s := range []string{"Before the code.", "After.", "in a list", "in a table"} {
		if !strings.Contains(out, s) {
			t.Errorf("lost %q", s)
		}
	}
}

func TestTerminalTheme(t *testing.T) {
	cfg, err := LoadTheme("terminal")
	if err != nil {
		t.Fatal(err)
	}
	if !usesPalette(cfg) {
		t.Error("terminal theme's code colours should all be palette colours")
	}
	dark, _ := LoadTheme("dark")
	if usesPalette(dark) {
		t.Error("dark uses RGB highlighting")
	}
	r := NewRenderer("terminal")
	doc, _ := ToMarkdown(`<h2>Title</h2><pre><code class="language-go">func f() {}</code></pre>`, "", Options{Mode: Full})
	out, err := r.Render(doc.Markdown, 60)
	if err != nil {
		t.Fatal(err)
	}
	// Only palette colours: no 256-colour or RGB sequences.
	if strings.Contains(out, "38;5;") || strings.Contains(out, "38;2;") {
		if i := strings.Index(out, "38;"); i >= 0 {
			t.Errorf("non-palette colour in output near %q", out[max(i-10, 0):min(i+20, len(out))])
		}
	}
	if !strings.Contains(out, "\x1b[35mfunc") {
		t.Errorf("keyword should be palette magenta:\n%q", out)
	}
}

func TestLayoutTables(t *testing.T) {
	raw := `<table><tr><td class="docs"><p>Loop forever.</p></td><td class="code"><pre>for {}</pre></td></tr>
<tr><td><p>Then stop.</p></td><td><pre>break</pre></td></tr></table>
<table><tr><th>Flag</th><th>Meaning</th></tr><tr><td>--lite</td><td>no <b>JavaScript</b></td></tr></table>
<pre>package main</pre> <pre>import "fmt"</pre>
<p><a href="/play"><img src="play.png" title="Run code"></a></p>`
	doc, err := ToMarkdown(raw, "https://x.test/", Options{Mode: Full})
	if err != nil {
		t.Fatal(err)
	}
	md := PlainMarkers(doc.Markdown)
	if strings.Contains(md, "Loop forever. |") || !strings.Contains(md, "| --lite | no **JavaScript** |") {
		t.Errorf("layout table should be unwrapped, data table kept:\n%s", md)
	}
	if !strings.Contains(md, `*\[img: Run code]*[1]`) {
		t.Errorf("image title should stand in for alt:\n%s", md)
	}
	out, _ := NewRenderer("notty").Render(doc.Markdown, 60)
	if got := strings.Count(out, "╭"); got != 3 {
		t.Errorf("want 3 boxes (two layout rows, one merged pair), got %d:\n%s", got, out)
	}
	if !strings.Contains(out, "│  package main  │\n  │                │\n  │  import \"fmt\"  │") {
		t.Errorf("adjacent blocks should share a box:\n%s", out)
	}
}
