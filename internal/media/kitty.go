package media

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// The kitty graphics protocol, Unicode-placeholder flavour.
//
// A TUI can't simply print an image escape where the picture should go: the
// screen is redrawn line by line, and the image would not scroll with the
// text. Instead the image is transmitted once with a "virtual placement"
// (U=1) of a given size in cells, and then shown by ordinary text: cells of
// the placeholder character U+10EEEE, coloured with the image ID, carrying
// combining diacritics that say which row and column of the image they are.
// Those cells scroll, clip and redraw like any other text.
//
// Supported by kitty (0.28+) and Ghostty. foot, and terminals inside tmux,
// get the text placeholders instead.

// placeholder is the kitty image placeholder character.
const placeholder = '\U0010EEEE'

// chunkSize is the most base64 data the protocol allows per escape.
const chunkSize = 4096

// Supported reports whether the terminal we are running in understands
// kitty graphics with Unicode placeholders.
func Supported() bool {
	return GraphicsSupported(os.Getenv("TERM"), os.Getenv("TERM_PROGRAM"), os.Getenv("KITTY_WINDOW_ID"))
}

// GraphicsSupported is Supported with the environment passed in.
func GraphicsSupported(term, termProgram, kittyWindowID string) bool {
	if strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux") {
		return false // multiplexers swallow the escapes
	}
	return term == "xterm-kitty" || kittyWindowID != "" ||
		term == "xterm-ghostty" || termProgram == "ghostty"
}

// Transmit returns the escapes that send a PNG to the terminal as image id
// and create a virtual placement of cols×rows cells for it. The terminal
// scales the image to fit that box. q=2 suppresses replies, which would
// otherwise arrive as input.
func Transmit(id uint32, png []byte, cols, rows int) string {
	data := base64.StdEncoding.EncodeToString(png)
	var b strings.Builder
	for first := true; first || data != ""; first = false {
		chunk := data
		if len(chunk) > chunkSize {
			chunk = chunk[:chunkSize]
		}
		data = data[len(chunk):]
		more := 0
		if data != "" {
			more = 1
		}
		if first {
			fmt.Fprintf(&b, "\x1b_Ga=T,U=1,f=100,t=d,q=2,i=%d,c=%d,r=%d,m=%d;%s\x1b\\", id, cols, rows, more, chunk)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return b.String()
}

// Delete returns the escape that frees image id in the terminal.
func Delete(id uint32) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,q=2,i=%d\x1b\\", id)
}

// Placeholder returns the lines of text that display image id at cols×rows
// cells, each prefixed with indent. The image ID goes in the foreground
// colour (256-colour form, so IDs must be 1–255); every row's first cell
// names its row and column 0, and the cells after it continue the row.
func Placeholder(id uint32, cols, rows int, indent string) []string {
	rows = min(rows, len(diacritics))
	cols = min(cols, len(diacritics))
	tail := strings.Repeat(string(placeholder), max(cols-1, 0))
	lines := make([]string, rows)
	for r := range rows {
		lines[r] = fmt.Sprintf("%s\x1b[38;5;%dm%c%c%c%s\x1b[39m",
			indent, id, placeholder, diacritics[r], diacritics[0], tail)
	}
	return lines
}

// Fit works out how many cells to give an image of w×h pixels: as large as
// it naturally is, but at most maxCols×maxRows, keeping its aspect ratio
// given the terminal's cell size in pixels.
func Fit(w, h, cellW, cellH, maxCols, maxRows int) (cols, rows int) {
	if w <= 0 || h <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0
	}
	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = 8, 16 // a typical cell is twice as tall as wide
	}
	cols = min(ceilDiv(w, cellW), maxCols)
	rows = ceilDiv(cols*cellW*h, w*cellH) // rows that keep the aspect ratio
	if rows > maxRows {
		rows = maxRows
		cols = max(ceilDiv(rows*cellH*w, h*cellW), 1)
		cols = min(cols, maxCols)
	}
	return cols, max(rows, 1)
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

// CellSize returns the terminal's cell size in pixels, or 0, 0 if the
// terminal doesn't report its pixel size.
func CellSize() (w, h int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return 0, 0
	}
	return int(ws.Xpixel) / int(ws.Col), int(ws.Ypixel) / int(ws.Row)
}
