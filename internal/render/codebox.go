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

		// Collect the block up to its end marker. Blocks with nothing but
		// blank lines between them (a snippet split into pieces) share one
		// box, separated by a blank line.
		indent := plain[:len(plain)-len(strings.TrimLeft(plain, " "))]
		var body []string
		end := i
		for {
			start := end + 1
			end = start
			for end < len(lines) && strings.TrimSpace(ansi.Strip(lines[end])) != codeEnd {
				end++
			}
			if len(body) > 0 {
				body = append(body, "")
			}
			body = append(body, trimBlank(lines[start:min(end, len(lines))])...)
			next := end + 1
			for next < len(lines) && strings.TrimSpace(ansi.Strip(lines[next])) == "" {
				next++
			}
			if end >= len(lines) || next >= len(lines) || strings.TrimSpace(ansi.Strip(lines[next])) != codeStart {
				break
			}
			end = next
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

// tableParts are the elements that make up a table's grid.
var tableParts = map[atom.Atom]bool{
	atom.Table: true, atom.Thead: true, atom.Tbody: true, atom.Tfoot: true,
	atom.Tr: true, atom.Td: true, atom.Th: true, atom.Caption: true,
}

// cellBlocks are block elements that don't belong in a data table's cells.
// A table whose cells hold them is being used for page layout.
var cellBlocks = map[atom.Atom]bool{
	atom.Pre: true, atom.P: true, atom.Div: true, atom.Ul: true, atom.Ol: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true,
	atom.H6: true, atom.Blockquote: true, atom.Table: true, atom.Section: true,
	atom.Article: true,
}

// unwrapLayoutTables turns tables used for page layout (like Go by
// Example's prose-beside-code rows) into plain blocks, so their contents
// read top to bottom and their code gets boxed. Data tables, whose cells
// hold only inline content, are kept.
func unwrapLayoutTables(root *html.Node) {
	var tables []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Table {
			tables = append(tables, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)

	for _, t := range tables {
		if !hasCellBlocks(t) {
			continue
		}
		var flatten func(*html.Node)
		flatten = func(n *html.Node) {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && tableParts[c.DataAtom] && c.DataAtom != atom.Table {
					c.DataAtom, c.Data, c.Attr = atom.Div, "div", nil
					flatten(c)
				}
			}
		}
		flatten(t)
		t.DataAtom, t.Data, t.Attr = atom.Div, "div", nil
	}
}

// hasCellBlocks reports whether any cell of table t (not of a nested
// table) contains a block element.
func hasCellBlocks(t *html.Node) bool {
	var found bool
	var walk func(n *html.Node, inCell bool)
	walk = func(n *html.Node, inCell bool) {
		for c := n.FirstChild; c != nil && !found; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if inCell && cellBlocks[c.DataAtom] {
				found = true
				return
			}
			if c.DataAtom == atom.Table {
				continue // a nested table is judged on its own
			}
			walk(c, inCell || c.DataAtom == atom.Td || c.DataAtom == atom.Th)
		}
	}
	walk(t, false)
	return found
}

// trimBlank drops blank lines (glamour's padding between the markers and
// the code) from both ends.
func trimBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
