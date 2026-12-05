package ui

import (
	"os"
	"strings"
	"testing"
)

func TestReaderToggle(t *testing.T) {
	article, err := os.ReadFile("../../testdata/article.html")
	if err != nil {
		t.Fatal(err)
	}
	m, fb := newTestModel(t)
	fb.pages["https://news.test/story"] = string(article)
	m = open(t, m, "news.test/story")

	if strings.Contains(m.tab.content, "Ten weird tricks") {
		t.Fatal("reader mode should drop the sidebar")
	}
	if got := m.modeLabel(); got != "reader" {
		t.Errorf("label = %q", got)
	}
	m = send(t, m, keys("G"))

	m = send(t, m, keys("R"))
	if !strings.Contains(m.tab.content, "Ten weird tricks") || !strings.Contains(m.View(), "full page") {
		t.Errorf("R should show the full page:\n%s", m.View())
	}
	if m.vp.YOffset != 0 {
		t.Errorf("mode change should start at the top, at %d", m.vp.YOffset)
	}
	if len(fb.calls) != 1 {
		t.Errorf("R re-fetched the page: %v", fb.calls)
	}
	// Hints follow the new document: link 1 is now the site nav.
	if l, ok := m.link(1); !ok || !strings.HasSuffix(l.URL, "/") {
		t.Errorf("link 1 = %+v", l)
	}

	m = send(t, m, keys("R"))
	if strings.Contains(m.tab.content, "Ten weird tricks") || !strings.Contains(m.View(), "reader mode") {
		t.Error("second R should return to reader mode")
	}
}

func TestReaderLabelWhenNothingExtracted(t *testing.T) {
	// A results page: readability finds only a small box, so the whole
	// page is shown even in reader mode.
	results, err := os.ReadFile("../../testdata/results.html")
	if err != nil {
		t.Fatal(err)
	}
	m, fb := newTestModel(t)
	fb.pages["https://html.duckduckgo.com/html/"] = string(results)
	m = open(t, m, "https://html.duckduckgo.com/html/")
	if got := m.modeLabel(); got != "reader: full page" {
		t.Errorf("label = %q", got)
	}
	m = send(t, m, keys("R"))
	if got := m.modeLabel(); got != "full" {
		t.Errorf("label after R = %q", got)
	}
}

func TestReaderModeAppliesToOtherTabsWhenShown(t *testing.T) {
	article, _ := os.ReadFile("../../testdata/article.html")
	m, fb := newTestModel(t)
	fb.pages["https://news.test/story"] = string(article)
	fb.pages["https://other.test"] = "<p>other</p>"
	m = open(t, m, "news.test/story")
	m = openTab(t, m, "other.test")
	m = send(t, m, keys("R"))
	m = send(t, m, keys("gT"))
	if !strings.Contains(m.tab.content, "Ten weird tricks") {
		t.Errorf("background tab not converted to full page on switch:\n%s", m.tab.content)
	}
}
