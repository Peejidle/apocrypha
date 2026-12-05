package render

import (
	"net/url"
	"path"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Image is a picture on the page. N numbers images in document order from
// 1; it ties a slot in the Markdown (see SlotToken) to the image.
type Image struct {
	N   int
	Src string // absolute URL; "" if the page gave none
	Alt string
	// Slot reports whether the image stands on its own (not inline in a
	// sentence), so it can be drawn as a picture when graphics are on.
	Slot bool
}

// SlotToken is the paragraph written where a standalone image can be drawn
// when Options.ImageSlots is set. The UI swaps the line holding it for the
// picture, or drops it if the picture isn't available.
func SlotToken(n int) string { return "IMGSLOT:" + strconv.Itoa(n) }

// ParseSlot reports whether line (ANSI stripped) is exactly a slot token,
// and which image it is for.
func ParseSlot(line string) (int, bool) {
	s := strings.TrimSpace(line)
	rest, ok := strings.CutPrefix(s, "IMGSLOT:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}

// rewriteMedia replaces media elements with text the terminal can show:
//
//   - <img> becomes "[img: alt]" (inside a link it then gets a hint like any
//     link text). With slots on, a standalone image is preceded by its own
//     slot paragraph.
//   - <video>, <audio> and YouTube/Vimeo <iframe> embeds become links to
//     their media, labelled "[video: …]", so a hint can follow them (the UI
//     hands video links to mpv).
func rewriteMedia(root *html.Node, base *url.URL, slots bool) []Image {
	var imgs, players []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Img:
				imgs = append(imgs, n)
			case atom.Video, atom.Audio, atom.Iframe:
				players = append(players, n)
				return // <source>/<track> children are handled with it
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)

	var images []Image
	for _, n := range imgs {
		if n.Parent == nil {
			continue
		}
		img := Image{
			N:   len(images) + 1,
			Src: absURL(imageSrc(n), base),
			// Icon buttons often have no alt text, only a tooltip.
			Alt: strings.Join(strings.Fields(firstNonEmptyStr(attr(n, "alt"), attr(n, "title"), attr(n, "aria-label"))), " "),
		}
		img.Slot = img.Src != "" && standalone(n) && !tiny(n)
		images = append(images, img)

		label := "[img]"
		if img.Alt != "" {
			label = "[img: " + img.Alt + "]"
		}
		em := elem(atom.Em, "em")
		em.AppendChild(&html.Node{Type: html.TextNode, Data: label})
		if slots && img.Slot {
			p := elem(atom.P, "p")
			p.AppendChild(&html.Node{Type: html.TextNode, Data: SlotToken(img.N)})
			top := inlineTop(n)
			top.Parent.InsertBefore(p, top)
		}
		n.Parent.InsertBefore(em, n)
		n.Parent.RemoveChild(n)
	}

	for _, n := range players {
		if n.Parent == nil {
			continue
		}
		src, label := playerTarget(n, base)
		if src == "" {
			n.Parent.RemoveChild(n)
			continue
		}
		a := elem(atom.A, "a")
		a.Attr = []html.Attribute{{Key: "href", Val: src}}
		a.AppendChild(&html.Node{Type: html.TextNode, Data: label})
		p := elem(atom.P, "p")
		p.AppendChild(a)
		n.Parent.InsertBefore(p, n)
		n.Parent.RemoveChild(n)
	}
	return images
}

// imageSrc picks the best source: src, then the lazy-loading attributes
// sites use before scripts swap them in, then the first srcset candidate.
func imageSrc(n *html.Node) string {
	for _, k := range []string{"src", "data-src", "data-original", "data-lazy-src"} {
		if v := strings.TrimSpace(attr(n, k)); v != "" && !strings.HasPrefix(v, "data:") {
			return v
		}
	}
	for _, k := range []string{"srcset", "data-srcset"} {
		if v := strings.TrimSpace(attr(n, k)); v != "" {
			first, _, _ := strings.Cut(v, ",")
			if f := strings.Fields(first); len(f) > 0 {
				return f[0]
			}
		}
	}
	return ""
}

// playerTarget returns the URL and label for a <video>, <audio> or embed.
func playerTarget(n *html.Node, base *url.URL) (src, label string) {
	switch n.DataAtom {
	case atom.Iframe:
		u, err := url.Parse(absURL(attr(n, "src"), base))
		if err != nil {
			return "", ""
		}
		if id, ok := youtubeEmbedID(u); ok {
			return "https://www.youtube.com/watch?v=" + id, "[video: YouTube]"
		}
		if strings.HasSuffix(u.Host, "player.vimeo.com") && strings.HasPrefix(u.Path, "/video/") {
			return "https://vimeo.com/" + path.Base(u.Path), "[video: Vimeo]"
		}
		return "", "" // other iframes (ads, widgets) are dropped
	}

	src = attr(n, "src")
	for c := n.FirstChild; c != nil && src == ""; c = c.NextSibling {
		if c.Type == html.ElementNode && c.DataAtom == atom.Source {
			src = attr(c, "src")
		}
	}
	src = absURL(src, base)
	kind := "video"
	if n.DataAtom == atom.Audio {
		kind = "audio"
	}
	name := firstNonEmptyStr(attr(n, "title"), attr(n, "aria-label"))
	if name == "" && src != "" {
		if u, err := url.Parse(src); err == nil {
			name = path.Base(u.Path)
		}
	}
	if name == "" || name == "/" || name == "." {
		return src, "[" + kind + "]"
	}
	return src, "[" + kind + ": " + name + "]"
}

// youtubeEmbedID extracts the video ID from a YouTube embed URL.
func youtubeEmbedID(u *url.URL) (string, bool) {
	host := strings.TrimPrefix(u.Host, "www.")
	if host != "youtube.com" && host != "youtube-nocookie.com" {
		return "", false
	}
	id, ok := strings.CutPrefix(u.Path, "/embed/")
	return id, ok && id != "" && !strings.Contains(id, "/")
}

// blockTags are elements that start a new block; everything else is inline.
var blockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "body": true,
	"dd": true, "div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hr": true, "li": true,
	"main": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true,
	"table": true, "td": true, "th": true, "tr": true, "ul": true,
}

// inlineTop climbs from n through inline ancestors (a, span, picture…) and
// returns the outermost one: the node that sits directly in a block.
func inlineTop(n *html.Node) *html.Node {
	for n.Parent != nil && n.Parent.Type == html.ElementNode && !blockTags[n.Parent.Data] {
		n = n.Parent
	}
	return n
}

// standalone reports whether an image is alone in its line of text: none of
// the inline content around it (within its block) has any words. A photo in
// its own paragraph or figure is standalone; an icon in a sentence is not.
func standalone(n *html.Node) bool {
	top := inlineTop(n)
	if strings.TrimSpace(textContent(top)) != "" {
		// Text inside the same inline wrapper (e.g. a link with a caption).
		// Alt text isn't a text node, so this is genuine text.
		return false
	}
	for _, dir := range []func(*html.Node) *html.Node{
		func(x *html.Node) *html.Node { return x.PrevSibling },
		func(x *html.Node) *html.Node { return x.NextSibling },
	} {
		for s := dir(top); s != nil; s = dir(s) {
			if s.Type == html.ElementNode && blockTags[s.Data] {
				break // a block sibling ends this line of inline content
			}
			if s.Type == html.ElementNode && s.Data == "br" {
				break
			}
			if strings.TrimSpace(textContent(s)) != "" {
				return false
			}
		}
	}
	return true
}

// tiny reports whether the page declares the image as icon-sized.
func tiny(n *html.Node) bool {
	for _, k := range []string{"width", "height"} {
		if v, err := strconv.Atoi(strings.TrimSuffix(attr(n, k), "px")); err == nil && v > 0 && v < 48 {
			return true
		}
	}
	return false
}

func absURL(ref string, base *url.URL) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return u.String()
}

func elem(a atom.Atom, name string) *html.Node {
	return &html.Node{Type: html.ElementNode, DataAtom: a, Data: name}
}

func firstNonEmptyStr(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
