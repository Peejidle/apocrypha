// Package clip copies text to the system clipboard.
package clip

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrNoTool means no clipboard program is installed (or none suits the
// session). Callers can fall back to OSC52, which asks the terminal itself
// to set the clipboard.
var ErrNoTool = errors.New("no clipboard tool (install wl-clipboard or xclip)")

// tool is a clipboard program and the arguments that make it read stdin.
type tool struct {
	name string
	args []string
	env  string // the session it needs: WAYLAND_DISPLAY or DISPLAY
}

var tools = []tool{
	{"wl-copy", nil, "WAYLAND_DISPLAY"},
	{"xclip", []string{"-selection", "clipboard"}, "DISPLAY"},
	{"xsel", []string{"--clipboard", "--input"}, "DISPLAY"},
}

// Copy puts text on the clipboard with the first suitable program:
// wl-copy under Wayland, else xclip or xsel under X11.
func Copy(text string) error {
	for _, t := range tools {
		if os.Getenv(t.env) == "" {
			continue
		}
		bin, err := exec.LookPath(t.name)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, t.args...)
		cmd.Stdin = strings.NewReader(text)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v %s", t.name, err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return ErrNoTool
}

// OSC52 returns the escape sequence that asks the terminal to put text on
// the clipboard. Ghostty, kitty, foot and most modern terminals support it,
// over SSH too.
func OSC52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}
