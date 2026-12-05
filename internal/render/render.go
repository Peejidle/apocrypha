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
	"github.com/charmbracelet/glamour/ansi"
	readability "github.com/go-shiori/go-readability"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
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
	// Images lists the page's images in document order.
	Images []Image
	// Code holds the text of each boxed code block, numbered from 1 as in
	// the boxes' labels (see Renderer.Decorate and CodeBoxes).
	Code []string
	// Extracted reports whether reader extraction succeeded. It is false in
	// Full mode and when Reader mode fell back to the whole body.
	Extracted bool
	// MainArea reports that, with no article to extract, reader mode
	// showed the page's <main> area rather than the whole page.
	MainArea bool
}

// Options control conversion.
type Options struct {
	Mode Mode
	// ImageSlots puts a slot paragraph (SlotToken) before each standalone
	// image, where the UI can draw the picture.
	ImageSlots bool
}

// ToMarkdown converts a page's HTML to Markdown. pageURL is used to resolve
// relative links and may be empty.
func ToMarkdown(rawHTML, pageURL string, opts Options) (Document, error) {
	var doc Document
	rawHTML = stripBanners(rawHTML)
	content := rawHTML

	if opts.Mode == Reader {
		if art, ok := extract(rawHTML, pageURL); ok {
			content = art.Content
			doc.Title = strings.TrimSpace(art.Title)
			doc.Extracted = true
		} else if main := mainArea(rawHTML); main != "" {
			// No article (search results, listings), but the page marks
			// its main area: that still skips the site's navigation.
			content = main
			doc.MainArea = true
		}
	}

	root, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return Document{}, fmt.Errorf("parsing HTML: %w", err)
	}
	base := baseURL(pageURL)
	dropControls(root)
	unwrapLayoutTables(root)
	doc.Images = rewriteMedia(root, base, opts.ImageSlots)
	doc.Code = markCodeBlocks(root) // before links are numbered, so the text is clean
	doc.Links = numberLinks(root, base)
	markHeadings(root)

	out, err := newConverter().ConvertNode(root)
	if err != nil {
		return Document{}, fmt.Errorf("converting to markdown: %w", err)
	}
	md := string(out)

	// Readability moves the article's headline into Title and drops it from
	// the content; put it back so the page still starts with its heading.
	// (Readability keeps it when it differs from <title>; don't double it.)
	if doc.Extracted && doc.Title != "" && !strings.Contains(md, "# "+doc.Title) {
		md = "# " + doc.Title + headingMark(1) + "\n\n" + md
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
	theme    ansi.StyleConfig
	plain    bool // a theme without colour (notty, ascii)
	maxWidth int
	links    LinkStyle
	badge    string // SGR that starts a badge-style hint marker
	palette  bool   // highlight code with palette colours (see usesPalette)

	mu    sync.Mutex
	cache map[int]*glamour.TermRenderer
}

// New returns a Renderer for the given style. It fails only if the theme
// is neither a built-in name nor a readable theme file.
//
// The theme must be chosen up front rather than with glamour's auto style,
// because auto-detection queries the terminal and would race with Bubble
// Tea's input reader.
func New(st Style) (*Renderer, error) {
	theme, err := LoadTheme(st.Theme)
	if err != nil {
		return nil, err
	}
	theme.Code.Prefix, theme.Code.Suffix = "", "" // padding around [N] badges and code spans
	plain := st.Theme == "notty" || st.Theme == "ascii"
	return &Renderer{
		theme:    theme,
		plain:    plain,
		maxWidth: max(st.MaxWidth, 0),
		links:    st.Links,
		badge:    badgeSGR(theme),
		palette:  usesPalette(theme),
		cache:    make(map[int]*glamour.TermRenderer),
	}, nil
}

// NewRenderer returns a Renderer for a built-in theme such as "dark",
// "light" or "notty" (plain text, used by tests), with no width limit and
// badge-style link numbers. It panics on an unknown name.
func NewRenderer(theme string) *Renderer {
	r, err := New(Style{Theme: theme})
	if err != nil {
		panic(err)
	}
	return r
}

// TextWidth is how wide text is wrapped in a window width columns wide.
func (r *Renderer) TextWidth(width int) int {
	width = max(width, 20)
	if r.maxWidth > 0 && width > r.maxWidth {
		return max(r.maxWidth, 20)
	}
	return width
}

// Render renders md for a window width columns wide: wrapped to TextWidth
// and, if that is narrower than the window, centred. Hint markers are left
// as MarkOpen/MarkClose; see Decorate.
func (r *Renderer) Render(md string, width int) (string, error) {
	width = max(width, 20)
	wrap := r.TextWidth(width)

	r.mu.Lock()
	defer r.mu.Unlock()

	tr, ok := r.cache[wrap]
	if !ok {
		var err error
		opts := []glamour.TermRendererOption{
			glamour.WithStyles(r.theme),
			glamour.WithWordWrap(wrap),
		}
		if r.palette {
			opts = append(opts, glamour.WithChromaFormatter("terminal16"))
		}
		tr, err = glamour.NewTermRenderer(opts...)
		if err != nil {
			return "", fmt.Errorf("creating renderer: %w", err)
		}
		r.cache[wrap] = tr
	}

	out, err := tr.Render(md)
	if err != nil {
		return "", fmt.Errorf("rendering markdown: %w", err)
	}
	border := "\x1b[2m" // faint
	if r.plain {
		border = ""
	}
	out = boxCode(out, wrap, border)
	if pad := (width - wrap) / 2; pad > 0 {
		out = indent(out, strings.Repeat(" ", pad))
	}
	return out, nil
}

// indent prefixes every non-empty line.
func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n")
}

// mainArea returns the HTML of the page's main content area (<main>, or an
// element with role="main"), or "" if there is none worth using.
func mainArea(rawHTML string) string {
	root, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var main *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if main != nil {
			return
		}
		if n.Type == html.ElementNode && (n.DataAtom == atom.Main || attr(n, "role") == "main") {
			main = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if main == nil || len(strings.Fields(textContent(main))) < 20 {
		return ""
	}
	var b strings.Builder
	if err := html.Render(&b, main); err != nil {
		return ""
	}
	return b.String()
}
