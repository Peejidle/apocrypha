package media

import (
	"strings"
	"testing"
)

func TestIsVideo(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"https://m.youtube.com/watch?v=dQw4w9WgXcQ&t=10", true},
		{"https://youtube.com/shorts/abc123", true},
		{"https://youtu.be/dQw4w9WgXcQ", true},
		{"https://vimeo.com/76979871", true},
		{"https://example.com/media/storm.MP4", true},
		{"https://cdn.example.com/live/stream.m3u8?token=x", true},
		{"https://example.com/foghorn.ogg", true},
		{"https://www.youtube.com/", false},
		{"https://www.youtube.com/@somechannel", false},
		{"https://www.youtube.com/watch", false},
		{"https://youtu.be/", false},
		{"https://vimeo.com/channels/staffpicks", false},
		{"https://example.com/article.html", false},
		{"https://example.com/mp4-guide", false},
		{"file:///home/me/clip.mp4", false},
		{"mailto:a@b.c", false},
	}
	for _, tt := range tests {
		if got := IsVideo(tt.url); got != tt.want {
			t.Errorf("IsVideo(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestLauncherCommands(t *testing.T) {
	var ran []string
	l := Launcher{Start: func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}}
	_ = l.PlayVideo("https://youtu.be/x")
	_ = l.OpenExternal("https://example.com/")
	want := "mpv --force-window=immediate -- https://youtu.be/x|xdg-open https://example.com/"
	if got := strings.Join(ran, "|"); got != want {
		t.Errorf("ran %q, want %q", got, want)
	}
}

func TestStartDetachedMissingProgram(t *testing.T) {
	err := StartDetached("definitely-not-a-real-program-apoc")
	if err == nil || !strings.Contains(err.Error(), "is not installed") {
		t.Errorf("err = %v", err)
	}
}

func TestStartDetachedRuns(t *testing.T) {
	if err := StartDetached("true"); err != nil {
		t.Fatal(err)
	}
}
