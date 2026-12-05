package media

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	_ "image/gif"  // register decoders
	_ "image/jpeg" //
)

// maxImageBytes caps a download; bigger images are skipped.
const maxImageBytes = 10 << 20

// maxImagePixels is the largest side we send to the terminal. Bigger
// images are scaled down first: the terminal would scale them anyway, and
// smaller PNGs transmit faster.
const maxImagePixels = 1200

// Picture is a downloaded image, re-encoded as PNG for the terminal.
type Picture struct {
	PNG           []byte
	Width, Height int // pixels, after any scaling
}

// Fetch downloads and decodes an image (PNG, JPEG, GIF or WebP), scales it
// down if it is large, and re-encodes it as PNG. SVG and other formats are
// reported as unsupported.
func Fetch(ctx context.Context, client *http.Client, url string) (*Picture, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Apocrypha/0.1")
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "svg") {
		return nil, fmt.Errorf("unsupported image type %s", ct)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("image larger than %d MB", maxImageBytes>>20)
	}
	return Decode(data)
}

// Decode turns image bytes into a Picture.
func Decode(data []byte) (*Picture, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decoding image: %w", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return nil, fmt.Errorf("empty image")
	}
	if w > maxImagePixels || h > maxImagePixels {
		scale := float64(maxImagePixels) / float64(max(w, h))
		nw, nh := max(int(float64(w)*scale), 1), max(int(float64(h)*scale), 1)
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img, w, h = dst, nw, nh
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &Picture{PNG: buf.Bytes(), Width: w, Height: h}, nil
}

// DefaultClient is used for image downloads.
var DefaultClient = &http.Client{Timeout: 15 * time.Second}
