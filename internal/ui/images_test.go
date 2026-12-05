package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
)

const picPage = `<h1>Gallery</h1>
<p><img src="/a.png" alt="first"></p>
<p>Text with an <img src="/icon.png" alt="icon"> inline.</p>
<figure><img src="/b.png" alt="second"><figcaption>Caption</figcaption></figure>
<p><img src="/missing.png" alt="gone"></p>`

// newGraphicsModel is newTestModel in a terminal with kitty graphics. Its
// images are 160×64 pixels (20×4 cells at the assumed 8×16 cell size),
// except URLs containing "missing", which fail.
func newGraphicsModel(t *testing.T) (Model, *fakeBackend, *[]string) {
	t.Helper()
	fb := &fakeBackend{pages: map[string]string{}}
	var mu sync.Mutex
	var fetched []string
	m := New(Options{
		Backend:  fb,
		Renderer: render.NewRenderer("notty"),
		Launcher: media.Launcher{Start: fb.launch},
		Graphics: true,
		ImageFetch: func(_ context.Context, url string) (*media.Picture, error) {
			mu.Lock()
			fetched = append(fetched, url)
			mu.Unlock()
			if strings.Contains(url, "missing") {
				return nil, errors.New("404")
			}
			return &media.Picture{PNG: []byte("png:" + url), Width: 160, Height: 64}, nil
		},
	})
	m.urlbar.Cursor.SetMode(cursor.CursorStatic)
	m.findbar.Cursor.SetMode(cursor.CursorStatic)
	m.cursorMode = cursor.CursorStatic
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	return m, fb, &fetched
}

func countPlaceholderRows(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.ContainsRune(line, '\U0010EEEE') {
			n++
		}
	}
	return n
}

func TestInlineImages(t *testing.T) {
	m, fb, fetched := newGraphicsModel(t)
	fb.pages["https://pics.test"] = picPage
	m = open(t, m, "pics.test")

	// Standalone images are fetched; the inline icon is not.
	if len(*fetched) != 3 {
		t.Fatalf("fetched %v", *fetched)
	}
	// Two pictures arrived, 4 rows each; the failed one leaves its caption.
	if got := countPlaceholderRows(m.tab.content); got != 8 {
		t.Errorf("placeholder rows = %d, want 8:\n%s", got, m.tab.content)
	}
	if strings.Contains(m.tab.content, "IMGSLOT") {
		t.Errorf("slot tokens leaked:\n%s", m.tab.content)
	}
	for _, s := range []string{"[img: first]", "[img: gone]", "[img: icon]"} {
		if !strings.Contains(m.tab.content, s) {
			t.Errorf("missing caption %q", s)
		}
	}
	// The transmissions were sent with a frame, then dropped.
	if m.gfx != "" {
		t.Error("graphics escapes still pending after the hold")
	}
	if len(m.tab.pics) != 2 || len(m.usedImageIDs) != 2 {
		t.Errorf("pics %v, ids %v", m.tab.pics, m.usedImageIDs)
	}
	cleanup := m.Cleanup()
	if strings.Count(cleanup, "a=d,d=I") != 2 {
		t.Errorf("cleanup = %q", cleanup)
	}

	// Navigating away frees them.
	fb.pages["https://plain.test"] = "<p>no pictures</p>"
	m = open(t, m, "plain.test")
	if len(m.usedImageIDs) != 0 || m.tab.pics != nil {
		t.Errorf("images not freed: %v", m.usedImageIDs)
	}
}

func TestImagesTransmittedInView(t *testing.T) {
	m, fb, _ := newGraphicsModel(t)
	fb.pages["https://pics.test"] = picPage
	m = open(t, m, "pics.test")
	m.tab.pics = nil
	res, _ := m.Update(imagesMsg{tabID: m.tab.id, seq: m.tab.seq, pics: map[int]*media.Picture{
		1: {PNG: []byte("x"), Width: 160, Height: 64},
	}})
	m = res.(Model)
	if v := m.View(); !strings.HasPrefix(v, "\x1b_Ga=T,U=1,f=100") || !strings.Contains(v, "c=20,r=4") {
		t.Errorf("view should start with the transmission: %q", v[:min(len(v), 80)])
	}
}

func TestToggleImages(t *testing.T) {
	m, fb, _ := newGraphicsModel(t)
	fb.pages["https://pics.test"] = picPage
	m = open(t, m, "pics.test")

	m = send(t, m, keys("I"))
	if m.graphics || countPlaceholderRows(m.tab.content) != 0 || len(m.usedImageIDs) != 0 {
		t.Errorf("images still shown after I")
	}
	if !strings.Contains(m.View(), "images off") {
		t.Error("no status message")
	}
	m = send(t, m, keys("I"))
	if countPlaceholderRows(m.tab.content) != 8 {
		t.Errorf("images not back after second I:\n%s", m.tab.content)
	}
}

func TestImagesUnsupportedTerminal(t *testing.T) {
	m, fb := newTestModel(t)
	fb.pages["https://pics.test"] = picPage
	m = open(t, m, "pics.test")
	if strings.Contains(m.tab.content, "IMGSLOT") || countPlaceholderRows(m.tab.content) != 0 {
		t.Error("placeholders without graphics support")
	}
	m = send(t, m, keys("I"))
	if !strings.Contains(m.View(), "need kitty graphics") {
		t.Errorf("expected explanation:\n%s", m.View())
	}
}

func TestFillSlotsTooNarrow(t *testing.T) {
	content := "a\nIMGSLOT:1\n\ncaption"
	pics := map[int]pic{1: {id: 3, cols: 40, rows: 2}}
	if got := fillSlots(content, pics, 30); got != "a\ncaption" {
		t.Errorf("narrow: %q", got)
	}
	if got := countPlaceholderRows(fillSlots(content, pics, 80)); got != 2 {
		t.Errorf("wide: %d rows", got)
	}
}
