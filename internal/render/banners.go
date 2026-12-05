package render

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Cookie and consent banners are removed before anything else, so they
// neither clutter the page nor get mistaken for its content. A banner is an
// element whose id, class, aria-label or role says so (cookie, consent,
// gdpr, or a known consent platform), whose text is short, and which reads
// like a banner. The last two keep an article about cookies, or a recipe
// in a div called "cookies", from vanishing.

var (
	// bannerName matches ids and classes of consent banners.
	bannerName = regexp.MustCompile(`(?i)cookie|consent|gdpr|onetrust|cookiebot|usercentrics|didomi|truste\b|trustarc|osano|termly|qc-cmp|\bcmp[-_]|[-_]cmp\b|cc[-_](banner|window)|iubenda|quantcast`)
	// bannerText matches what banners say.
	bannerText = regexp.MustCompile(`(?i)\b(uses?|using) cookies|cookies? (policy|notice|settings|preferences)|consent|privacy|personal data|accept|agree|partners`)
)

// maxBannerWords is the most text an element can hold and still be taken
// for a banner (some list every "partner" at length, but those are rare
// and long ones are usually collapsed).
const maxBannerWords = 400

// stripBanners returns rawHTML without its consent banners, or unchanged
// if it has none.
func stripBanners(rawHTML string) string {
	if !bannerName.MatchString(rawHTML) {
		return rawHTML // the common case: no reparse
	}
	root, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return rawHTML
	}
	var doomed []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && isBanner(n) {
			doomed = append(doomed, n)
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if len(doomed) == 0 {
		return rawHTML
	}
	for _, n := range doomed {
		n.Parent.RemoveChild(n)
	}
	var b strings.Builder
	if err := html.Render(&b, root); err != nil {
		return rawHTML
	}
	return b.String()
}

func isBanner(n *html.Node) bool {
	switch n.Data {
	case "html", "body", "main", "article", "head", "script", "style", "a", "span", "p", "li":
		return false // never the page itself, and too small to be a banner
	}
	name := attr(n, "id") + " " + attr(n, "class") + " " + attr(n, "aria-label") + " " + attr(n, "data-nosnippet")
	if !bannerName.MatchString(name) {
		return false
	}
	text := textContent(n)
	words := len(strings.Fields(text))
	return words <= maxBannerWords && (words == 0 || bannerText.MatchString(text))
}
