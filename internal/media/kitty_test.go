package media

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

func TestGraphicsSupported(t *testing.T) {
	tests := []struct {
		term, prog, kittyID string
		want                bool
	}{
		{"xterm-kitty", "", "", true},
		{"xterm-256color", "", "3", true}, // kitty with TERM overridden
		{"xterm-ghostty", "ghostty", "", true},
		{"xterm-256color", "ghostty", "", true},
		{"foot", "", "", false},
		{"xterm-256color", "", "", false},
		{"tmux-256color", "", "3", false},
		{"screen-256color", "ghostty", "", false},
	}
	for _, tt := range tests {
		if got := GraphicsSupported(tt.term, tt.prog, tt.kittyID); got != tt.want {
			t.Errorf("GraphicsSupported(%q, %q, %q) = %v", tt.term, tt.prog, tt.kittyID, got)
		}
	}
}

func TestTransmitChunks(t *testing.T) {
	payload := bytes.Repeat([]byte("apocrypha"), 1000) // 9000 bytes → 12000 base64 → 3 chunks
	out := Transmit(42, payload, 30, 10)

	re := regexp.MustCompile(`\x1b_G([^;]*);([^\x1b]*)\x1b\\`)
	parts := re.FindAllStringSubmatch(out, -1)
	if len(parts) != 3 || strings.Join(re.Split(out, -1), "") != "" {
		t.Fatalf("got %d escapes (and stray text?): %q", len(parts), out[:80])
	}
	if parts[0][1] != "a=T,U=1,f=100,t=d,q=2,i=42,c=30,r=10,m=1" || parts[1][1] != "m=1" || parts[2][1] != "m=0" {
		t.Errorf("control data: %q, %q, %q", parts[0][1], parts[1][1], parts[2][1])
	}
	var data string
	for _, p := range parts {
		if len(p[2]) > chunkSize {
			t.Errorf("chunk of %d bytes exceeds %d", len(p[2]), chunkSize)
		}
		data += p[2]
	}
	if got, _ := base64.StdEncoding.DecodeString(data); !bytes.Equal(got, payload) {
		t.Error("payload does not round-trip")
	}

	if small := Transmit(1, []byte("x"), 1, 1); strings.Count(small, "\x1b_G") != 1 || !strings.Contains(small, "m=0;") {
		t.Errorf("single chunk: %q", small)
	}
}

func TestPlaceholder(t *testing.T) {
	lines := Placeholder(7, 3, 2, "  ")
	want := []string{
		"  \x1b[38;5;7m\U0010EEEE̅̅\U0010EEEE\U0010EEEE\x1b[39m",
		"  \x1b[38;5;7m\U0010EEEE̍̅\U0010EEEE\U0010EEEE\x1b[39m",
	}
	if fmt.Sprintf("%q", lines) != fmt.Sprintf("%q", want) {
		t.Errorf("got  %q\nwant %q", lines, want)
	}
	if len(diacritics) != 297 || diacritics[0] != 0x305 || diacritics[296] != 0x1D244 {
		t.Errorf("diacritics table looks wrong: %d entries", len(diacritics))
	}
}

func TestFit(t *testing.T) {
	tests := []struct {
		name                                 string
		w, h, cellW, cellH, maxCols, maxRows int
		wantCols, wantRows                   int
	}{
		{"small image keeps its size", 80, 32, 8, 16, 60, 20, 10, 2},
		{"wide image limited by columns", 1600, 400, 8, 16, 60, 20, 60, 8},
		{"tall image limited by rows", 400, 1600, 8, 16, 60, 20, 10, 20},
		{"unknown cell size assumes 8x16", 160, 160, 0, 0, 60, 20, 20, 10},
		{"no room", 100, 100, 8, 16, 0, 20, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, r := Fit(tt.w, tt.h, tt.cellW, tt.cellH, tt.maxCols, tt.maxRows)
			if c != tt.wantCols || r != tt.wantRows {
				t.Errorf("Fit = %d×%d, want %d×%d", c, r, tt.wantCols, tt.wantRows)
			}
		})
	}
}

func TestDecode(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2400, 600))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var jpg, pngBuf bytes.Buffer
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&pngBuf, image.NewGray(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}

	big, err := Decode(jpg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if big.Width != maxImagePixels || big.Height != 300 {
		t.Errorf("large JPEG scaled to %d×%d, want %d×300", big.Width, big.Height, maxImagePixels)
	}
	if _, err := png.Decode(bytes.NewReader(big.PNG)); err != nil {
		t.Errorf("output is not a PNG: %v", err)
	}

	small, err := Decode(pngBuf.Bytes())
	if err != nil || small.Width != 40 || small.Height != 30 {
		t.Errorf("small PNG: %+v %v", small, err)
	}

	if _, err := Decode([]byte("<svg/>")); err == nil {
		t.Error("expected an error for non-image data")
	}
}
