// Package media handles what a terminal page can't: images (drawn with the
// kitty graphics protocol where the terminal supports it) and handing video
// and non-web links to other programs.
package media

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strings"
	"syscall"
)

// IsVideo reports whether a URL is better played in mpv than read as a
// page: YouTube and Vimeo videos, and direct links to video files and
// streams. mpv (through yt-dlp) handles all of these.
func IsVideo(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	host = strings.TrimPrefix(host, "m.")
	switch {
	case host == "youtube.com" || host == "music.youtube.com":
		return u.Path == "/watch" && u.Query().Get("v") != "" ||
			strings.HasPrefix(u.Path, "/shorts/") || strings.HasPrefix(u.Path, "/live/")
	case host == "youtu.be":
		return len(u.Path) > 1
	case host == "vimeo.com":
		seg := strings.Trim(u.Path, "/")
		return seg != "" && strings.Trim(seg, "0123456789") == ""
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".mp4", ".webm", ".mkv", ".mov", ".m4v", ".avi", ".m3u8", ".ogv",
		".mp3", ".ogg", ".oga", ".opus", ".flac", ".m4a", ".wav":
		return true
	}
	return false
}

// Launcher starts external programs. The zero value runs them for real;
// tests replace Start.
type Launcher struct {
	// Start runs a command detached from the terminal. If nil, StartDetached
	// is used.
	Start func(name string, args ...string) error
}

func (l Launcher) start(name string, args ...string) error {
	if l.Start != nil {
		return l.Start(name, args...)
	}
	return StartDetached(name, args...)
}

// PlayVideo opens a video URL in mpv, in its own window.
func (l Launcher) PlayVideo(raw string) error {
	return l.start("mpv", "--force-window=immediate", "--", raw)
}

// OpenExternal hands a URL to the desktop's default handler: the real web
// browser for pages, the mail client for mailto:, and so on.
func (l Launcher) OpenExternal(raw string) error {
	return l.start("xdg-open", raw)
}

// StartDetached runs a program in its own session with no terminal I/O, so
// it neither draws over the TUI nor dies when apoc exits. It returns once
// the program has started; the exit status is collected in the background.
func StartDetached(name string, args ...string) error {
	bin, err := exec.LookPath(name)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%s is not installed", name)
		}
		return err
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()

	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", name, err)
	}
	go func() { _ = cmd.Wait() }() // reap it; we don't care how it ends
	return nil
}
