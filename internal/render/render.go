// Package render turns a page's HTML into text for the terminal.
//
// The pipeline has two stages, kept separate so the slow, width-dependent
// part can be redone on resize without re-extracting:
//
//  1. ToMarkdown: optional main-content extraction (go-readability, falling
//     back to the whole document), then HTML → Markdown.
//  2. Renderer.Render: Markdown → ANSI with glamour, wrapped to a width.
//
// Nothing here touches the network or the terminal, which is what makes the
// fixture-driven tests in render_test.go possible.
package render

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	readability "github.com/go-shiori/go-readability"
	"golang.org/x/net/html"
)

// Mode selects how much of the page is rendered.
type Mode int

const (
	// Reader renders only the main content as found by readability.
	Reader Mode = iota
	// Full renders the whole document body.
	Full
)

// String returns the label shown in the status bar.
func (m Mode) String() string {
	if m == Full {
		return "full"
	}
	return "reader"
}

// Document is the Markdown form of a page.
type Document struct {
	// Title is readability's idea of the article title, or "" if the
	// whole body was used (callers should then use the <title>).
	Title string
	// Markdown is the converted content. Links appear only as [N] hint
	// markers; Links maps each number to its URL.
	Markdown string
	// Links lists the page's followable links in hint-number order.
	Links []Link
	// Extracted reports whether reader extraction succeeded. It is false in
	// Full mode and when Reader mode fell back to the whole body.
	Extracted bool
}

// ToMarkdown converts a page's HTML to Markdown. pageURL is used to resolve
// relative links and may be empty.
func ToMarkdown(rawHTML, pageURL string, mode Mode) (Document, error) {
	var doc Document
	content := rawHTML

	if mode == Reader {
		if art, ok := extract(rawHTML, pageURL); ok {
			content = art.Content
			doc.Title = strings.TrimSpace(art.Title)
			doc.Extracted = true
		}
	}

	root, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return Document{}, fmt.Errorf("parsing HTML: %w", err)
	}
	dropControls(root)
	doc.Links = numberLinks(root, baseURL(pageURL))

	var opts []converter.ConvertOptionFunc
	if base := domainOf(pageURL); base != "" {
		// Still needed for image sources.
		opts = append(opts, converter.WithDomain(base))
	}
	out, err := newConverter().ConvertNode(root, opts...)
	if err != nil {
		return Document{}, fmt.Errorf("converting to markdown: %w", err)
	}
	md := string(out)

	// Readability moves the article's headline into Title and drops it from
	// the content; put it back so the page still starts with its heading.
	// (Readability keeps it when it differs from <title>; don't double it.)
	if doc.Extracted && doc.Title != "" && !strings.Contains(md, "# "+doc.Title) {
		md = "# " + doc.Title + "\n\n" + md
	}

	doc.Markdown = tidy(md)
	return doc, nil
}

// newConverter builds an HTML→Markdown converter with GitHub-flavoured
// extras (tables, strikethrough) that glamour knows how to draw.
// The base plugin drops <script>, <style>, <noscript> and friends.
func newConverter() *converter.Converter {
	return converter.NewConverter(converter.WithPlugins(
		base.NewBasePlugin(),
		commonmark.NewCommonmarkPlugin(),
		table.NewTablePlugin(),
		strikethrough.NewStrikethroughPlugin(),
	))
}

// minReaderShare is the smallest share of the page's words that reader
// extraction must keep to be trusted. On real pages articles keep 80–95%,
// while front pages and search results, where readability latches onto one
// box, keep 1–50%: DuckDuckGo results 12%, lobste.rs 1%. Below this the
// whole page is shown instead.
const minReaderShare = 0.4

// minWordsForShareCheck skips the share check on small pages, where a
// header and footer can outweigh a short but genuine article.
const minWordsForShareCheck = 200

// extract runs readability over the page. It reports false, so the caller
// falls back to the full body, when readability errors, finds no text, or
// keeps too little of the page to be the main content.
func extract(rawHTML, pageURL string) (art readability.Article, ok bool) {
	// go-readability is a port of a large JS library; don't let a bug in it
	// on some odd page take the whole browser down.
	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()

	u, _ := url.Parse(pageURL)
	if u == nil || u.Scheme == "" {
		u = &url.URL{Scheme: "about", Opaque: "blank"}
	}
	art, err := readability.FromReader(strings.NewReader(rawHTML), u)
	if err != nil || strings.TrimSpace(art.TextContent) == "" {
		return art, false
	}
	if total := bodyWords(rawHTML); total >= minWordsForShareCheck {
		kept := len(strings.Fields(art.TextContent))
		if float64(kept)/float64(total) < minReaderShare {
			return art, false
		}
	}
	return art, true
}

// bodyWords counts the words a reader would see in the page body, ignoring
// scripts, styles and other non-text elements.
func bodyWords(rawHTML string) int {
	root, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return 0
	}
	n := 0
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "script", "style", "noscript", "template", "svg", "head":
				return
			}
		}
		if node.Type == html.TextNode {
			n += len(strings.Fields(node.Data))
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return n
}

// domainOf returns the URL itself if it is an absolute http(s) URL, which is
// what html-to-markdown's WithDomain needs to resolve relative links against
// the page's path, or "" otherwise.
func domainOf(pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

// dropControls removes form widgets whose text is not content: a <select>
// would otherwise render as every option run together ("All Regions
// Argentina Australia Austria …"). Forms are handled separately (i).
func dropControls(root *html.Node) {
	var doomed []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "select", "datalist", "textarea":
				doomed = append(doomed, n)
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	for _, n := range doomed {
		n.Parent.RemoveChild(n)
	}
}

// baseURL parses pageURL for resolving relative links, or returns nil if it
// is not an absolute URL (links then stay as written).
func baseURL(pageURL string) *url.URL {
	u, err := url.Parse(pageURL)
	if err != nil || !u.IsAbs() {
		return nil
	}
	return u
}

// styleOption returns the glamour style, adjusted for link hints. Hints are
// inline code spans, and the stock styles pad those with a space either
// side, which leaves gaps like "Weser [3]  estuary" and "County [7] ,".
// The padding is removed so a hint sits against its link text; the badge
// colour still sets it apart.
func styleOption(name string) glamour.TermRendererOption {
	base, ok := styles.DefaultStyles[name]
	if !ok {
		// Unknown name: let glamour report it when the renderer is built.
		return glamour.WithStandardStyle(name)
	}
	cfg := *base // a shallow copy is enough: only string fields change
	cfg.Code.Prefix, cfg.Code.Suffix = "", ""
	return glamour.WithStyles(cfg)
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

// tidy normalises whitespace: trailing spaces and runs of blank lines are
// common in converted HTML and waste vertical space in a terminal.
func tidy(md string) string {
	lines := strings.Split(md, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	md = strings.Join(lines, "\n")
	md = blankRuns.ReplaceAllString(md, "\n\n")
	return strings.TrimSpace(md) + "\n"
}

// Renderer converts Markdown to ANSI text with glamour. It caches one glamour
// renderer per wrap width, since building one parses the whole style sheet.
// It is safe for concurrent use.
type Renderer struct {
	style string

	mu    sync.Mutex
	cache map[int]*glamour.TermRenderer
}

// NewRenderer returns a Renderer using a glamour standard style name such as
// "dark", "light" or "notty" (plain text, used by tests).
//
// The style must be chosen up front rather than with glamour's auto style,
// because auto-detection queries the terminal and would race with Bubble
// Tea's input reader.
func NewRenderer(style string) *Renderer {
	return &Renderer{style: style, cache: make(map[int]*glamour.TermRenderer)}
}

// Render renders md wrapped to width columns.
func (r *Renderer) Render(md string, width int) (string, error) {
	if width < 20 {
		width = 20
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	tr, ok := r.cache[width]
	if !ok {
		var err error
		tr, err = glamour.NewTermRenderer(
			styleOption(r.style),
			glamour.WithWordWrap(width),
		)
		if err != nil {
			return "", fmt.Errorf("creating renderer: %w", err)
		}
		r.cache[width] = tr
	}

	out, err := tr.Render(md)
	if err != nil {
		return "", fmt.Errorf("rendering markdown: %w", err)
	}
	return out, nil
}
