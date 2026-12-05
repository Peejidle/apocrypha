package config

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "history")
	h, err := LoadHistory(path)
	if err != nil || len(h.List()) != 0 {
		t.Fatalf("empty: %v %v", h.List(), err)
	}
	for _, u := range []string{"https://a.test", "https://b.test", "https://a.test"} {
		if err := h.Add(u, "title of\n"+u); err != nil {
			t.Fatal(err)
		}
	}
	h2, err := LoadHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	got := h2.List()
	if len(got) != 2 || got[0].URL != "https://a.test" || got[1].URL != "https://b.test" {
		t.Errorf("reloaded = %+v", got)
	}
	if got[0].Title != "title of https://a.test" {
		t.Errorf("title = %q", got[0].Title)
	}

	for i := range MaxHistory + 10 {
		h.visits = append(h.visits, Visit{URL: fmt.Sprintf("https://x.test/%d", i)})
	}
	h.Add("https://new.test", "")
	if len(h.List()) != MaxHistory || h.List()[0].URL != "https://new.test" {
		t.Errorf("cap: %d, first %q", len(h.List()), h.List()[0].URL)
	}
	if err := h.Clear(); err != nil || len(h.List()) != 0 {
		t.Error("clear")
	}
}
