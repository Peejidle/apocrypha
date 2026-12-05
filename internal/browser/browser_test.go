package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "example.com", want: "https://example.com"},
		{in: "  example.com/path?q=1  ", want: "https://example.com/path?q=1"},
		{in: "http://example.com", want: "http://example.com"},
		{in: "localhost:8080/x", want: "http://localhost:8080/x"},
		{in: "127.0.0.1", want: "http://127.0.0.1"},
		{in: "about:blank", want: "about:blank"},
		{in: "file:///tmp/a.html", want: "file:///tmp/a.html"},
		{in: "", wantErr: true},
		{in: "ftp://example.com", wantErr: true},
		{in: "https://", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := NormalizeURL(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLiteNavigate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title> Hello </title></head><body><p>hi</p></body></html>"))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/text", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("a <b> c"))
	})
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	l := NewLite()
	ctx := context.Background()

	t.Run("redirect is followed and title extracted", func(t *testing.T) {
		p, err := l.Navigate(ctx, srv.URL+"/redirect")
		if err != nil {
			t.Fatal(err)
		}
		if p.URL != srv.URL+"/page" {
			t.Errorf("URL = %q", p.URL)
		}
		if p.Title != "Hello" {
			t.Errorf("Title = %q", p.Title)
		}
	})
	t.Run("plain text is escaped into pre", func(t *testing.T) {
		p, err := l.Navigate(ctx, srv.URL+"/text")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(p.HTML, "<pre>a &lt;b&gt; c</pre>") {
			t.Errorf("HTML = %q", p.HTML)
		}
	})
	t.Run("404 is an error", func(t *testing.T) {
		if _, err := l.Navigate(ctx, srv.URL+"/missing"); err == nil {
			t.Error("expected error")
		}
	})
	t.Run("binary is refused", func(t *testing.T) {
		if _, err := l.Navigate(ctx, srv.URL+"/bin"); err == nil {
			t.Error("expected error")
		}
	})
}

func TestResolveInput(t *testing.T) {
	const ddg = "https://html.duckduckgo.com/html/?q="
	tests := []struct {
		in   string
		want string
	}{
		{"go.dev", "https://go.dev"},
		{"example.com/path?q=1", "https://example.com/path?q=1"},
		{"https://example.com", "https://example.com"},
		{"localhost:3000", "http://localhost:3000"},
		{"192.168.1.1", "https://192.168.1.1"},
		{"en.wikipedia.org/wiki/Go", "https://en.wikipedia.org/wiki/Go"},
		{"golang", ddg + "golang"},
		{"rust borrow checker", ddg + "rust+borrow+checker"},
		{"what is example.com", ddg + "what+is+example.com"},
		{"3.14", ddg + "3.14"},
		{"v1.2", ddg + "v1.2"},
		{"c++ & go?", ddg + "c%2B%2B+%26+go%3F"},
		{"foo:bar", ddg + "foo%3Abar"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ResolveInput(tt.in, "")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	if got, _ := ResolveInput("cats", "https://search.example/?s=%s&lang=en"); got != "https://search.example/?s=cats&lang=en" {
		t.Errorf("custom template: %q", got)
	}
	if _, err := ResolveInput("   ", ""); err == nil {
		t.Error("blank input should error")
	}
}
