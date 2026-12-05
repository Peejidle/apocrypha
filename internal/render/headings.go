package render

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Headings are tagged with a private-use character at the end of their
// text, one per level (U+E005 for h1 … U+E00A for h6), so the UI can list
// them and jump to them. Decorate always removes it. Being at the end, it
// doesn't move the heading's text when removed.

const headingMark0 = 0xE004 // headingMark(1) is U+E005

func headingMark(level int) string { return string(rune(headingMark0 + level)) }

func headingLevel(r rune) int {
	if r > headingMark0 && r <= headingMark0+6 {
		return int(r - headingMark0)
	}
	return 0
}

var headingMarks = strings.NewReplacer(
	headingMark(1), "", headingMark(2), "", headingMark(3), "",
	headingMark(4), "", headingMark(5), "", headingMark(6), "",
)

// stripHeadingMarks removes the heading tags from s.
func stripHeadingMarks(s string) string { return headingMarks.Replace(s) }

var headingAtoms = map[atom.Atom]int{
	atom.H1: 1, atom.H2: 2, atom.H3: 3, atom.H4: 4, atom.H5: 5, atom.H6: 6,
}

// markHeadings tags every heading with text, outside tables.
func markHeadings(root *html.Node) {
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.DataAtom == atom.Table {
				return
			}
			if level, ok := headingAtoms[n.DataAtom]; ok {
				if strings.TrimSpace(textContent(n)) != "" {
					n.AppendChild(&html.Node{Type: html.TextNode, Data: headingMark(level)})
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
}

// Heading is a heading found in rendered content.
type Heading struct {
	Level int
	Text  string
	Line  int // index of its first line
}

var linkMarkRe = regexp.MustCompile("\\d+")

// Headings lists the headings in rendered (undecorated) content.
func Headings(content string) []Heading {
	var hs []Heading
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		level := 0
		for _, r := range l {
			if lv := headingLevel(r); lv > 0 {
				level = lv
				break
			}
		}
		if level == 0 {
			continue
		}
		// A long heading wraps: start from its first line (headings are
		// set off by blank lines).
		first := i
		for first > 0 && i-first < 3 && strings.TrimSpace(ansi.Strip(lines[first-1])) != "" &&
			!strings.ContainsFunc(lines[first-1], func(r rune) bool { return headingLevel(r) > 0 }) {
			first--
		}
		var parts []string
		for _, p := range lines[first : i+1] {
			parts = append(parts, strings.TrimSpace(ansi.Strip(p)))
		}
		text := stripHeadingMarks(linkMarkRe.ReplaceAllString(strings.Join(parts, " "), ""))
		text = strings.TrimSpace(strings.TrimLeft(text, "# "))
		// Permalink anchors that doc sites put beside headings.
		text = strings.TrimSpace(strings.TrimRight(text, "¶§#🔗 "))
		if text == "" {
			continue
		}
		hs = append(hs, Heading{Level: level, Text: text, Line: first})
	}
	return hs
}
