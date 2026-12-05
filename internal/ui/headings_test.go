package ui

import (
	"fmt"
	"strings"
	"testing"
)

func TestHeadingJump(t *testing.T) {
	m, fb := newTestModel(t)
	var page strings.Builder
	for i := 1; i <= 4; i++ {
		fmt.Fprintf(&page, "<h2>Section %d</h2>", i)
		for range 30 {
			page.WriteString("<p>Filler paragraph.</p>")
		}
	}
	page.WriteString("<h3>Last bit</h3><p>end</p>")
	fb.pages["https://docs.test/long"] = page.String()
	m = open(t, m, "docs.test/long")

	m = send(t, m, keys("h"))
	if m.input != modeHeadings {
		t.Fatalf("mode %v; view:\n%s", m.input, m.View())
	}
	v := m.View()
	if !strings.Contains(v, "Section 3") || !strings.Contains(v, "      Last bit") {
		t.Errorf("list (h3 indented):\n%s", v)
	}
	m = send(t, m, keys("j"))
	m = send(t, m, keys("j"))
	m = send(t, m, enter)
	if m.input != modeNormal {
		t.Fatal("enter should close the list")
	}
	if top := strings.SplitN(m.vp.View(), "\n", 2)[0]; !strings.Contains(top, "Section 3") {
		t.Errorf("top line after jump: %q", top)
	}

	// Reopened, the cursor starts at the section being read.
	m = send(t, m, keys("h"))
	if m.hdCursor != 2 {
		t.Errorf("cursor = %d, want 2", m.hdCursor)
	}
	m = send(t, m, escKey)

	fb.pages["https://docs.test/flat"] = "<p>no headings</p>"
	m = open(t, m, "docs.test/flat")
	m = send(t, m, keys("h"))
	if m.input != modeNormal || !strings.Contains(m.View(), "no headings") {
		t.Error("no-heading page")
	}
}
