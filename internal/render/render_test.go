package render

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	readability "github.com/go-shiori/go-readability"
)

// update rewrites the golden files: go test ./internal/render -update
var update = flag.Bool("update", false, "rewrite golden files in testdata/golden")

const fixtureDir = "../../testdata"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	return string(b)
}

func TestToMarkdown(t *testing.T) {
	const base = "https://example.com/blog/post"

	tests := []struct {
		name          string
		fixture       string
		pageURL       string
		mode          Mode
		wantExtracted bool
		wantTitle     string
		contains      []string
		excludes      []string
		wantLinks     []string // URLs in hint order; nil skips the check
	}{
		{
			name:          "article reader keeps the story and drops the chrome",
			fixture:       "article.html",
			pageURL:       base,
			mode:          Reader,
			wantExtracted: true,
			wantTitle:     "The Lighthouse Keepers of Skerryvore",
			contains: []string{
				"# The Lighthouse Keepers of Skerryvore",
				"## Life on the rock",
				"Fresnel lens[1]",
				"- Trim the wicks at sunset",
				"> The sea was our only neighbour",
			},
			excludes:  []string{"Subscribe now", "Ten weird tricks", "Privacy policy", "trackingPixel", "font-family", "https://"},
			wantLinks: []string{"https://example.com/glossary/fresnel"},
		},
		{
			name:     "article full keeps nav and footer but never scripts or styles",
			fixture:  "article.html",
			pageURL:  base,
			mode:     Full,
			contains: []string{"Subscribe now", "Ten weird tricks", "# The Lighthouse Keepers", "Privacy policy"},
			excludes: []string{"trackingPixel", "font-family"},
		},
		{
			name:    "links become numbered hints resolved against the page URL",
			fixture: "links.html",
			pageURL: base,
			mode:    Full,
			contains: []string{
				"Read the introduction[1], the guide[2], or the external FAQ[3].",
				"Contact the team[4].",
				"The introduction[1] is worth", // same URL, same number
				"Fresnel lenses.[5]",           // citation text replaced by the hint
				"Toggle menu Back to top",      // unfollowable links become plain text
				"see apoc(1)[7]",               // no backticks inside <pre>
			},
			excludes: []string{"](https://example.com/docs", "](#", "javascript", "[1][5]"},
			wantLinks: []string{
				"https://example.com/docs/intro",
				"https://example.com/blog/guide.html",
				"https://other.example.net/faq",
				"mailto:hello@example.com",
				"https://example.com/blog/post#cite-1",
				"https://example.com/gallery",
				"https://example.com/man/apoc",
			},
		},
		{
			name:      "without a page URL links stay relative",
			fixture:   "links.html",
			pageURL:   "",
			mode:      Full,
			contains:  []string{"introduction[1]"},
			wantLinks: []string{"/docs/intro", "guide.html", "https://other.example.net/faq", "mailto:hello@example.com", "#cite-1", "/gallery", "/man/apoc"},
		},
		{
			name:    "structure: tables, code, ordered lists, emphasis",
			fixture: "structure.html",
			pageURL: base,
			mode:    Full,
			contains: []string{
				"# Release notes",
				"**2.4**",
				"*incremental*",
				"```\napoc --lite https://example.com\n```",
				"| Flag",
				"| --lite",
				"1. First step",
				"2. Second step",
			},
			excludes: []string{"injected", "Please enable JavaScript"},
		},
		{
			name:          "tiny page still renders its text",
			fixture:       "stub.html",
			pageURL:       base,
			mode:          Reader,
			wantExtracted: true,
			wantTitle:     "Status",
			contains:      []string{"All systems operational", "History[1]"},
			wantLinks:     []string{"https://status.example.org/history"},
		},
		{
			name:    "search results: reader falls back to the full page, redirects unwrapped",
			fixture: "results.html",
			pageURL: "https://html.duckduckgo.com/html/?q=lighthouse",
			mode:    Reader,
			// wantExtracted false: readability keeps only the infobox
			contains: []string{"## Result 1:", "## Result 10:", "site10.example/page[11]"},
			excludes: []string{"All Regions", "Argentina"}, // <select> options are not content
			wantLinks: []string{
				"https://en.wikipedia.org/wiki/Lighthouse",
				"https://site1.example/page", "https://site2.example/page", "https://site3.example/page",
				"https://site4.example/page", "https://site5.example/page", "https://site6.example/page",
				"https://site7.example/page", "https://site8.example/page", "https://site9.example/page",
				"https://site10.example/page",
			},
		},
		{
			name:    "empty document falls back without error",
			fixture: "empty.html",
			pageURL: base,
			mode:    Reader,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := ToMarkdown(readFixture(t, tt.fixture), tt.pageURL, Options{Mode: tt.mode})
			doc.Markdown = PlainMarkers(doc.Markdown)
			if err != nil {
				t.Fatalf("ToMarkdown: %v", err)
			}
			if doc.Extracted != tt.wantExtracted {
				t.Errorf("Extracted = %v, want %v", doc.Extracted, tt.wantExtracted)
			}
			if doc.Title != tt.wantTitle {
				t.Errorf("Title = %q, want %q", doc.Title, tt.wantTitle)
			}
			for _, s := range tt.contains {
				if !strings.Contains(doc.Markdown, s) {
					t.Errorf("markdown missing %q", s)
				}
			}
			for _, s := range tt.excludes {
				if strings.Contains(doc.Markdown, s) {
					t.Errorf("markdown should not contain %q", s)
				}
			}
			if tt.wantLinks != nil {
				var got []string
				for i, l := range doc.Links {
					if l.N != i+1 {
						t.Errorf("link %d has N=%d; numbers must be dense from 1", i, l.N)
					}
					got = append(got, l.URL)
				}
				if strings.Join(got, "\n") != strings.Join(tt.wantLinks, "\n") {
					t.Errorf("links:\n got %q\nwant %q", got, tt.wantLinks)
				}
			}
			if strings.Contains(doc.Markdown, "\n\n\n") {
				t.Error("markdown contains a run of blank lines")
			}
			if t.Failed() {
				t.Logf("markdown:\n%s", doc.Markdown)
			}
		})
	}
}

// TestReaderShareFallback checks that the results fixture really exercises
// the share check: readability on its own extracts something, but too
// little of the page.
func TestReaderShareFallback(t *testing.T) {
	raw := readFixture(t, "results.html")
	art, err := readability.FromReader(strings.NewReader(raw), &url.URL{Scheme: "https", Host: "html.duckduckgo.com"})
	if err != nil || strings.TrimSpace(art.TextContent) == "" {
		t.Fatalf("fixture no longer extracts at all (err=%v); it should extract the infobox", err)
	}
	share := float64(len(strings.Fields(art.TextContent))) / float64(bodyWords(raw))
	if share >= minReaderShare {
		t.Fatalf("readability keeps %.2f of the fixture; it must be below %.2f to test the fallback", share, minReaderShare)
	}
	if _, ok := extract(raw, "https://html.duckduckgo.com/html/"); ok {
		t.Error("extract accepted a low-share extraction")
	}
	// The article fixture must still pass the check.
	if _, ok := extract(readFixture(t, "article.html"), "https://example.com/"); !ok {
		t.Error("extract rejected a genuine article")
	}
}

// TestGolden pins the exact Markdown for each fixture in both modes, so any
// change in extraction or conversion shows up as a reviewable diff.
func TestGolden(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join(fixtureDir, "*.html"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures found: %v", err)
	}
	for _, path := range fixtures {
		for _, mode := range []Mode{Reader, Full} {
			name := strings.TrimSuffix(filepath.Base(path), ".html") + "." + mode.String()
			t.Run(name, func(t *testing.T) {
				doc, err := ToMarkdown(readFixture(t, filepath.Base(path)), "https://example.com/blog/post", Options{Mode: mode})
				doc.Markdown = PlainMarkers(doc.Markdown)
				doc.Markdown = strings.ReplaceAll(doc.Markdown, "\uE002", "@@") // code-box markers, readably
				doc.Markdown = stripHeadingMarks(doc.Markdown)
				if err != nil {
					t.Fatal(err)
				}
				golden := filepath.Join(fixtureDir, "golden", name+".md")
				if *update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, []byte(doc.Markdown), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("missing golden file (run with -update): %v", err)
				}
				if doc.Markdown != string(want) {
					t.Errorf("markdown differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, doc.Markdown, want)
				}
			})
		}
	}
}

func TestRender(t *testing.T) {
	article, err := ToMarkdown(readFixture(t, "article.html"), "https://example.com/", Options{Mode: Reader})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		markdown string
		width    int
		contains []string
	}{
		{name: "article at 80 cols", markdown: article.Markdown, width: 80, contains: []string{"Life on the rock", "Trim the wicks"}},
		{name: "article at 40 cols", markdown: article.Markdown, width: 40, contains: []string{"Skerryvore"}},
		{name: "silly width is clamped", markdown: article.Markdown, width: 3, contains: []string{"Skerryvore"}},
		{name: "empty markdown", markdown: "", width: 80},
	}

	r := NewRenderer("notty")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := r.Render(tt.markdown, tt.width)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			limit := max(tt.width, 20)
			for i, line := range strings.Split(out, "\n") {
				// Long URLs can't be broken, so allow lines that are a
				// single unbreakable token.
				if w := ansi.StringWidth(line); w > limit && strings.Contains(strings.TrimSpace(line), " ") {
					t.Errorf("line %d is %d cols wide (limit %d): %q", i, w, limit, line)
				}
			}
			for _, s := range tt.contains {
				if !strings.Contains(out, s) {
					t.Errorf("output missing %q", s)
				}
			}
		})
	}
}

func TestMedia(t *testing.T) {
	raw := readFixture(t, "media.html")
	const page = "https://example.com/gallery/"

	t.Run("images", func(t *testing.T) {
		doc, err := ToMarkdown(raw, page, Options{Mode: Full})
		doc.Markdown = PlainMarkers(doc.Markdown)
		if err != nil {
			t.Fatal(err)
		}
		tests := []struct {
			alt, src string
			slot     bool
		}{
			{"The tower at dusk", "https://example.com/img/tower.jpg", true}, // own figure
			{"granite icon", "https://example.com/icons/granite.png", false}, // inline in a sentence
			{"Fresnel lens", "https://example.com/img/lens-lazy.jpg", true},  // lazy data-src beats a data: placeholder
			{"", "https://example.com/img/keeper-800.jpg", true},             // first srcset candidate
			{"RSS", "https://example.com/icons/rss.png", false},              // declared icon-sized
		}
		if len(doc.Images) != len(tests) {
			t.Fatalf("got %d images: %+v", len(doc.Images), doc.Images)
		}
		for i, tt := range tests {
			img := doc.Images[i]
			if img.N != i+1 || img.Alt != tt.alt || img.Src != tt.src || img.Slot != tt.slot {
				t.Errorf("image %d = %+v, want alt=%q src=%q slot=%v", i+1, img, tt.alt, tt.src, tt.slot)
			}
		}
		for _, s := range []string{
			`*\[img: The tower at dusk]*`,
			`granite *\[img: granite icon]* from`,
			`*\[img: Fresnel lens]*` + "[1]", // a linked image keeps its hint
			`*\[img]*`,
		} {
			if !strings.Contains(doc.Markdown, s) {
				t.Errorf("markdown missing %q:\n%s", s, doc.Markdown)
			}
		}
		if strings.Contains(doc.Markdown, "IMGSLOT") || strings.Contains(doc.Markdown, "](") {
			t.Errorf("slots off: no tokens or image links expected:\n%s", doc.Markdown)
		}
	})

	t.Run("slots", func(t *testing.T) {
		doc, err := ToMarkdown(raw, page, Options{Mode: Full, ImageSlots: true})
		doc.Markdown = PlainMarkers(doc.Markdown)
		if err != nil {
			t.Fatal(err)
		}
		var slots []int
		for _, line := range strings.Split(doc.Markdown, "\n") {
			if n, ok := ParseSlot(line); ok {
				slots = append(slots, n)
			}
		}
		if fmt.Sprint(slots) != "[1 3 4]" {
			t.Errorf("slot lines for images %v, want [1 3 4]:\n%s", slots, doc.Markdown)
		}
		// The placeholder text stays under the slot, as a caption.
		if !strings.Contains(doc.Markdown, "IMGSLOT:1\n\n*\\[img: The tower at dusk]*") {
			t.Errorf("slot not right above its placeholder:\n%s", doc.Markdown)
		}
	})

	t.Run("players become followable links", func(t *testing.T) {
		doc, err := ToMarkdown(raw, page, Options{Mode: Full})
		doc.Markdown = PlainMarkers(doc.Markdown)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range doc.Links {
			got = append(got, l.Text+" → "+l.URL)
		}
		want := []string{
			"[img: Fresnel lens] → https://example.com/gallery/lens",
			"[video: Storm footage] → https://example.com/media/storm.mp4",
			"[audio: foghorn.ogg] → https://example.com/media/foghorn.ogg",
			"[video: YouTube] → https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			"[video: Vimeo] → https://vimeo.com/76979871",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("links:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if strings.Contains(doc.Markdown, "ads.example") {
			t.Error("unknown iframes should be dropped")
		}
	})
}

func TestParseSlot(t *testing.T) {
	tests := []struct {
		line string
		n    int
		ok   bool
	}{
		{"IMGSLOT:3", 3, true},
		{"    IMGSLOT:12   ", 12, true},
		{"IMGSLOT:0", 0, false},
		{"see IMGSLOT:3", 0, false},
		{"IMGSLOT:x", 0, false},
	}
	for _, tt := range tests {
		n, ok := ParseSlot(tt.line)
		if n != tt.n || ok != tt.ok {
			t.Errorf("ParseSlot(%q) = %d, %v", tt.line, n, ok)
		}
	}
}

func TestCitationPattern(t *testing.T) {
	for s, want := range map[string]bool{
		"[1]": true, "[123]": true, "[a]": true, "[note 3]": true, "[nb 2]": true,
		"[video: Vimeo]": false, "[img: x]": false, "[edit]": false, "[citation needed]": false, "[]": false,
	} {
		if got := citation.MatchString(s); got != want {
			t.Errorf("citation(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestMainArea(t *testing.T) {
	nav := strings.Repeat("<a href='/n'>Navigation link</a> ", 40)
	words := strings.Repeat("result text ", 20)
	tests := []struct {
		name, body string
		want       bool
	}{
		{"main element", "<nav>" + nav + "</nav><main>" + words + "</main>", true},
		{"role=main", "<nav>" + nav + "</nav><div role='main'>" + words + "</div>", true},
		{"too short", "<nav>" + nav + "</nav><main>tiny</main>", false},
		{"none", "<nav>" + nav + "</nav><div>" + words + "</div>", false},
	}
	for _, tt := range tests {
		got := mainArea("<html><body>" + tt.body + "</body></html>")
		if (got != "") != tt.want {
			t.Errorf("%s: got %q", tt.name, got)
		}
		if got != "" && strings.Contains(got, "Navigation") {
			t.Errorf("%s: navigation leaked", tt.name)
		}
	}
}

func TestStripBanners(t *testing.T) {
	article := strings.Repeat("<p>The lighthouse keeper trimmed the wicks every evening at dusk.</p>", 20)
	raw := `<html><body>
<div id="onetrust-banner-sdk"><p>We use cookies to improve your experience.</p><button>Accept all</button></div>
<div class="cookie-recipes"><h2>Chocolate chip cookies</h2><p>Butter, sugar, flour and chocolate.</p></div>
<section class="consent-overlay"></section>
<main><h1>Lighthouses</h1>` + article + `</main>
<div class="fc-consent-root"><p>This site asks for consent to use your personal data.</p></div>
</body></html>`
	for _, mode := range []Mode{Full, Reader} {
		doc, err := ToMarkdown(raw, "https://x.test/", Options{Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		md := PlainMarkers(doc.Markdown)
		if strings.Contains(md, "We use cookies") || strings.Contains(md, "personal data") {
			t.Errorf("mode %v: banner left in:\n%s", mode, md)
		}
		if mode == Full && !strings.Contains(md, "Chocolate chip") {
			t.Errorf("a div about cookies isn't a banner:\n%s", md)
		}
		if !strings.Contains(md, "lighthouse keeper") {
			t.Errorf("mode %v: lost the article", mode)
		}
	}
	plain := "<p>nothing to see</p>"
	if stripBanners(plain) != plain {
		t.Error("pages without banners are returned as is")
	}
}
