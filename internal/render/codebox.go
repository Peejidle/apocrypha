package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Code blocks are drawn in a box, to set them apart from prose. Before
// conversion each <pre> gets a marker paragraph before and after it; after
// rendering, Render replaces the opening marker with the top of a box, the
// closing one with the bottom, and puts side borders on the lines between.

// codeStart and codeEnd are the marker paragraphs. They begin with a
// private-use character, so page text can't be mistaken for them.
const (
	codeStart = "code-start"
	codeEnd   = "code-end"
)

// markCodeBlocks brackets each top-level <pre> with marker paragraphs.
// Preformatted text inside tables and list items is left alone: a box
// can't be drawn inside a table cell, and in a list the marker would run
// into the item's text.
func markCodeBlocks(root *html.Node) {
	var pres []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Table, atom.Li, atom.Dd:
				return
			case atom.Pre:
				pres = append(pres, n)
				return // nested <pre> is part of this one
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	for _, pre := range pres {
		if strings.TrimSpace(textContent(pre)) == "" {
			continue
		}
		para := func(text string) *html.Node {
			p := elem(atom.P, "p")
			p.AppendChild(&html.Node{Type: html.TextNode, Data: text})
			return p
		}
		pre.Parent.InsertBefore(para(codeStart), pre)
		pre.Parent.InsertBefore(para(codeEnd), pre.NextSibling)
	}
}

// boxCode draws boxes around the code blocks in rendered output. Lines
// are measured without their trailing padding; the box is as wide as the
// widest line, up to maxWidth columns. A line too long for the box runs
// past its right edge rather than being cut.
func boxCode(out string, maxWidth int, color string) string {
	if !strings.Contains(out, codeStart) {
		return out
	}
	border := func(s string) string {
		if color == "" {
			return s
		}
		return color + s + "\x1b[0m"
	}

	lines := strings.Split(out, "\n")
	res := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		plain := ansi.Strip(lines[i])
		switch strings.TrimSpace(plain) {
		case codeEnd:
			continue // an end without a start: drop it
		case codeStart:
		default:
			if strings.Contains(plain, "\uE002") {
				// A marker that ended up inside other text: remove it.
				lines[i] = strings.NewReplacer(codeStart, "", codeEnd, "").Replace(lines[i])
			}
			res = append(res, lines[i])
			continue
		}

		// Collect the block up to its end marker.
		end := i + 1
		for end < len(lines) && strings.TrimSpace(ansi.Strip(lines[end])) != codeEnd {
			end++
		}
		indent := plain[:len(plain)-len(strings.TrimLeft(plain, " "))]
		body := lines[i+1 : end]
		// Glamour puts a blank line between the markers and the code.
		for len(body) > 0 && strings.TrimSpace(ansi.Strip(body[0])) == "" {
			body = body[1:]
		}
		for len(body) > 0 && strings.TrimSpace(ansi.Strip(body[len(body)-1])) == "" {
			body = body[:len(body)-1]
		}

		// Cut each line to its visible content after the indent.
		inner := 0
		for j, l := range body {
			l = strings.ReplaceAll(l, "\t", "    ")
			l = ansi.TruncateLeft(l, len(indent), "")
			w := ansi.StringWidth(strings.TrimRight(ansi.Strip(l), " "))
			body[j] = ansi.Truncate(l, w, "")
			if strings.Contains(body[j], "\x1b[") {
				body[j] += "\x1b[0m" // don't let code colours run into the border
			}
			inner = max(inner, w)
		}
		inner = min(inner+2, max(maxWidth-len(indent)-2, 4))

		res = append(res, indent+border("╭"+strings.Repeat("─", inner)+"╮"))
		for _, l := range body {
			pad := max(inner-ansi.StringWidth(l), 0)
			res = append(res, indent+border("│")+l+strings.Repeat(" ", pad)+border("│"))
		}
		res = append(res, indent+border("╰"+strings.Repeat("─", inner)+"╯"))
		i = end // skip the end marker
	}
	return strings.Join(res, "\n")
}
