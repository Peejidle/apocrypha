package render

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Link is a followable link on a rendered page. N is the hint number shown
// inline as [N]; numbers start at 1 and are dense, so Links[i].N == i+1.
type Link struct {
	N    int
	URL  string // absolute
	Text string // visible text, for previews; may be empty
}

// citation matches link text that is already a footnote marker, such as
// Wikipedia's "[12]", "[a]", "[note 3]" or "[nb 2]". It must not match other
// bracketed labels like "[video: Vimeo]".
var citation = regexp.MustCompile(`^\[(\d{1,4}|[a-z]{1,2}|(note|nb|n|lower-alpha) ?\d{1,3})\]$`)

// numberLinks rewrites every followable <a href> under root in place: the
// anchor is unwrapped (its contents stay) and a hint marker [N] is appended.
// With the anchor gone, the Markdown carries no URLs, which keeps them out
// of the rendered text; the returned slice is how a number maps back to its
// URL.
//
// The same URL always gets the same number, so a page that links to its
// home page ten times uses up one number, not ten.
func numberLinks(root *html.Node, base *url.URL) []Link {
	// Collect first, then mutate: rewriting the tree while walking it would
	// skip or revisit nodes.
	var anchors []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.A {
			anchors = append(anchors, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)

	var links []Link
	byURL := make(map[string]int)

	for _, a := range anchors {
		if a.Parent == nil {
			continue
		}
		target, ok := resolveHref(attr(a, "href"), base)
		if !ok {
			// Not followable (javascript:, "#", no href): keep the text,
			// drop the link so no junk URL is rendered.
			unwrap(a, true)
			continue
		}

		n, seen := byURL[target]
		if !seen {
			n = len(links) + 1
			byURL[target] = n
			links = append(links, Link{N: n, URL: target, Text: linkText(a)})
		}

		// A link whose text is itself a footnote marker would render as
		// "[12][57]"; show just our marker instead.
		keepText := !citation.MatchString(strings.TrimSpace(textContent(a)))
		a.Parent.InsertBefore(marker(n, insidePre(a)), a.NextSibling)
		unwrap(a, keepText)
	}
	return links
}

// unwrap removes element n from the tree, moving its children into its
// place if keepChildren is set.
func unwrap(n *html.Node, keepChildren bool) {
	parent := n.Parent
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		if keepChildren {
			parent.InsertBefore(c, n)
		}
		c = next
	}
	parent.RemoveChild(n)
}

// marker builds the [N] hint node. The brackets are written as the private
// characters MarkOpen and MarkClose, which pass through Markdown and glamour
// untouched and take one column each, just like "[" and "]". After
// rendering, Renderer.Decorate turns them into a styled "[N]" (or hides
// them) without changing how the text was wrapped.
func marker(n int, _ bool) *html.Node {
	return &html.Node{Type: html.TextNode, Data: string(MarkOpen) + strconv.Itoa(n) + string(MarkClose)}
}

// MarkOpen and MarkClose delimit a link's hint number in Markdown and in
// rendered text (Unicode private-use characters, so they never clash with
// page text).
const (
	MarkOpen  = '\uE000'
	MarkClose = '\uE001'
)

// PlainMarkers spells hint markers as "[N]", for display without styling
// and for tests.
func PlainMarkers(s string) string {
	return markerSpeller.Replace(s)
}

var markerSpeller = strings.NewReplacer(string(MarkOpen), "[", string(MarkClose), "]")

// resolveHref turns an href into an absolute URL worth numbering. Script
// pseudo-links and bare "#" placeholders are skipped.
func resolveHref(href string, base *url.URL) (string, bool) {
	href = strings.TrimSpace(href)
	if href == "" || href == "#" || strings.HasPrefix(strings.ToLower(href), "javascript:") {
		return "", false
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", false
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return unwrapRedirect(u).String(), true
}

// unwrapRedirect returns the destination of a known click-tracking redirect,
// so hints show and follow the real URL. DuckDuckGo's HTML results link
// every hit through duckduckgo.com/l/?uddg=<destination>.
func unwrapRedirect(u *url.URL) *url.URL {
	if (u.Host == "duckduckgo.com" || strings.HasSuffix(u.Host, ".duckduckgo.com")) && u.Path == "/l/" {
		if dest, err := url.Parse(u.Query().Get("uddg")); err == nil && dest.IsAbs() {
			return dest
		}
	}
	return u
}

// linkText is the human-readable label for a link: its text, else its
// title or aria-label, else an image's alt text.
func linkText(a *html.Node) string {
	if t := strings.Join(strings.Fields(textContent(a)), " "); t != "" {
		return t
	}
	for _, k := range []string{"title", "aria-label"} {
		if v := strings.TrimSpace(attr(a, k)); v != "" {
			return v
		}
	}
	var alt string
	var find func(*html.Node)
	find = func(n *html.Node) {
		if alt == "" && n.Type == html.ElementNode && n.DataAtom == atom.Img {
			alt = strings.TrimSpace(attr(n, "alt"))
		}
		for c := n.FirstChild; c != nil && alt == ""; c = c.NextSibling {
			find(c)
		}
	}
	find(a)
	return alt
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func insidePre(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && p.DataAtom == atom.Pre {
			return true
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
