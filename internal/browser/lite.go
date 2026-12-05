package browser

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// maxBodyBytes caps how much of a response the lite backend will read, so a
// huge or endless download cannot exhaust memory.
const maxBodyBytes = 16 << 20

// userAgent is sent by the lite backend. Some sites serve an empty shell to
// unknown clients, so it looks like a mainstream browser.
const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Apocrypha/0.1"

// Lite is a Backend that fetches pages with net/http. It runs no JavaScript,
// but it is fast and has no external dependencies. Cookies persist for the
// lifetime of the process only.
type Lite struct {
	client *http.Client
}

// NewLite returns a lite backend with an in-memory cookie jar.
func NewLite() *Lite {
	jar, _ := cookiejar.New(nil) // never errors with nil options
	return &Lite{client: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// Name implements Backend.
func (l *Lite) Name() string { return "lite" }

// Close implements Backend. The lite backend holds nothing that needs closing.
func (l *Lite) Close() error { return nil }

// NewSession implements Backend. Lite sessions are stateless apart from the
// shared cookie jar, so every tab can use the same client.
func (l *Lite) NewSession() Session { return liteSession{l} }

// liteSession adapts Lite to the Session interface.
type liteSession struct{ l *Lite }

func (s liteSession) Navigate(ctx context.Context, rawURL string) (*Page, error) {
	return s.l.Navigate(ctx, rawURL)
}

func (s liteSession) Submit(ctx context.Context, sub Submission) (*Page, error) {
	return s.l.Submit(ctx, sub)
}

func (s liteSession) Close() error { return nil }

// Navigate fetches rawURL. It is what every lite session calls.
func (l *Lite) Navigate(ctx context.Context, rawURL string) (*Page, error) {
	if rawURL == "about:blank" {
		return &Page{URL: rawURL, HTML: "<html><body></body></html>"}, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	return l.do(req)
}

// Submit implements form submission without JavaScript: it builds the
// request a browser would send (see Submission.Request). The shared cookie
// jar keeps any session a login sets up.
func (l *Lite) Submit(ctx context.Context, sub Submission) (*Page, error) {
	method, target, body, ctype, err := sub.Request()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	return l.do(req)
}

// do sends req and turns the response into a Page.
func (l *Lite) do(req *http.Request) (*Page, error) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,text/plain;q=0.8,*/*;q=0.5")

	resp, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}

	ctype := resp.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(ctype)
	if mediaType != "" && !strings.HasPrefix(mediaType, "text/") &&
		mediaType != "application/xhtml+xml" {
		return nil, fmt.Errorf("cannot display %s content", mediaType)
	}

	// Transcode to UTF-8 using the Content-Type header or <meta charset>.
	body, err := charset.NewReader(io.LimitReader(resp.Body, maxBodyBytes), ctype)
	if err != nil {
		return nil, fmt.Errorf("decoding body: %w", err)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}

	doc := string(raw)
	if mediaType == "text/plain" {
		doc = "<html><body><pre>" + html.EscapeString(doc) + "</pre></body></html>"
	}

	return &Page{
		URL:   resp.Request.URL.String(), // final URL after redirects
		Title: extractTitle(doc),
		HTML:  doc,
	}, nil
}

// extractTitle returns the text of the first <title> element, or "".
func extractTitle(doc string) string {
	z := html.NewTokenizer(strings.NewReader(doc))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			name, _ := z.TagName()
			if string(name) == "title" {
				if z.Next() == html.TextToken {
					return strings.TrimSpace(string(z.Text()))
				}
				return ""
			}
		}
	}
}
