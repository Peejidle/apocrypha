package render

import (
	"flag"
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
				"Fresnel lens`[1]`",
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
				"Read the introduction`[1]`, the guide`[2]`, or the external FAQ`[3]`.",
				"Contact the team`[4]`.",
				"The introduction`[1]` is worth", // same URL, same number
				"Fresnel lenses.`[5]`",           // citation text replaced by the hint
				"Toggle menu Back to top",        // unfollowable links become plain text
				"see apoc(1)[7]",                 // no backticks inside <pre>
			},
			excludes: []string{"](https://example.com/docs", "](#", "javascript", "[1]`[5]`"},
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
			contains:  []string{"introduction`[1]`"},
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
			contains:      []string{"All systems operational", "History`[1]`"},
			wantLinks:     []string{"https://status.example.org/history"},
		},
		{
			name:    "search results: reader falls back to the full page, redirects unwrapped",
			fixture: "results.html",
			pageURL: "https://html.duckduckgo.com/html/?q=lighthouse",
			mode:    Reader,
			// wantExtracted false: readability keeps only the infobox
			contains: []string{"## Result 1:", "## Result 10:", "site10.example/page`[11]`"},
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
			doc, err := ToMarkdown(readFixture(t, tt.fixture), tt.pageURL, tt.mode)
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
				doc, err := ToMarkdown(readFixture(t, filepath.Base(path)), "https://example.com/blog/post", mode)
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
	article, err := ToMarkdown(readFixture(t, "article.html"), "https://example.com/", Reader)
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
