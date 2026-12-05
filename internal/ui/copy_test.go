package ui

import (
	"strings"
	"testing"

	"github.com/Peejidle/apocrypha/internal/clip"
)

const codePage = `<p>Intro.</p>
<pre>package main</pre>
<p>Then:</p>
<pre>func main() {
	fmt.Println("hi")
}</pre>
<p>And finally:</p>
<pre>go run .</pre>`

func newCopyModel(t *testing.T, clipErr error) (Model, *fakeBackend, *[]string) {
	t.Helper()
	var copied []string
	m, fb := newTestModelWith(t, func(o *Options) {
		o.Clipboard = func(s string) error {
			copied = append(copied, s)
			return clipErr
		}
	})
	return m, fb, &copied
}

func TestCopyURL(t *testing.T) {
	m, fb, copied := newCopyModel(t, nil)
	m = send(t, m, keys("y"))
	if len(*copied) != 0 || !strings.Contains(m.View(), "no page") {
		t.Error("y on the welcome page")
	}
	fb.pages["https://docs.test/a"] = "<p>x</p>"
	m = open(t, m, "docs.test/a")
	m = send(t, m, keys("y"))
	if strings.Join(*copied, "|") != "https://docs.test/a" || !strings.Contains(m.View(), "copied https://docs.test/a") {
		t.Errorf("copied %v; view:\n%s", *copied, m.View())
	}
}

func TestCopyCodePick(t *testing.T) {
	m, fb, copied := newCopyModel(t, nil)
	fb.pages["https://docs.test/code"] = codePage
	m = open(t, m, "docs.test/code")

	m = send(t, m, keys("c"))
	if m.input != modeCodePick {
		t.Fatalf("several boxes on screen: want pick mode, got %v", m.input)
	}
	if !strings.Contains(m.vp.View(), "[2]") {
		t.Errorf("box numbers not shown:\n%s", m.vp.View())
	}
	m = send(t, m, keys("2"))
	want := "func main() {\n\tfmt.Println(\"hi\")\n}"
	if len(*copied) != 1 || (*copied)[0] != want {
		t.Errorf("copied %q, want %q", *copied, want)
	}
	if m.input != modeNormal || strings.Contains(m.vp.View(), "[2]") {
		t.Error("numbers should hide again after copying")
	}
	if !strings.Contains(m.View(), "copied 3 lines of code") {
		t.Errorf("status:\n%s", m.View())
	}

	// esc cancels without copying.
	m = send(t, m, keys("c"))
	m = send(t, m, escKey)
	if m.input != modeNormal || len(*copied) != 1 {
		t.Error("esc should cancel")
	}
}

func TestCopyCodeSingleBoxOnScreen(t *testing.T) {
	m, fb, copied := newCopyModel(t, nil)
	fb.pages["https://docs.test/one"] = "<p>Run it:</p><pre>go run .</pre>"
	m = open(t, m, "docs.test/one")
	m = send(t, m, keys("c"))
	if m.input != modeNormal || strings.Join(*copied, "|") != "go run ." {
		t.Errorf("mode %v, copied %v", m.input, *copied)
	}

	fb.pages["https://docs.test/none"] = "<p>No code here.</p>"
	m = open(t, m, "docs.test/none")
	m = send(t, m, keys("c"))
	if !strings.Contains(m.View(), "no code blocks") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestCopyFallsBackToOSC52(t *testing.T) {
	m, fb, _ := newCopyModel(t, clip.ErrNoTool)
	fb.pages["https://docs.test/a"] = "<p>x</p>"
	m = open(t, m, "docs.test/a")
	res, _ := m.Update(keys("y"))
	m = res.(Model)
	if !strings.HasPrefix(m.View(), clip.OSC52("https://docs.test/a")) {
		t.Errorf("expected the OSC 52 escape at the start of the frame")
	}
	if !strings.Contains(m.View(), "via the terminal") {
		t.Error("status should say how it was copied")
	}
}
