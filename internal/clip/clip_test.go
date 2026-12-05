package clip

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOSC52(t *testing.T) {
	if got := OSC52("hi"); got != "\x1b]52;c;aGk=\x07" {
		t.Errorf("OSC52 = %q", got)
	}
}

func TestCopyUsesWlCopy(t *testing.T) {
	// A fake wl-copy that saves its input.
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := "#!/bin/sh\n/usr/bin/cat > " + out + "\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-copy"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	t.Setenv("PATH", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("DISPLAY", "")
	if err := Copy("func main() {}"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "func main() {}" {
		t.Errorf("copied %q", got)
	}
}

func TestCopyNoTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("DISPLAY", ":0")
	if err := Copy("x"); err != ErrNoTool {
		t.Errorf("err = %v", err)
	}
}
