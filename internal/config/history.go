package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MaxHistory is how many pages the history file keeps.
const MaxHistory = 2000

// Visit is a page in the history.
type Visit struct {
	URL, Title string
}

// History is the list of visited pages, most recent first, kept in a
// text file in the data directory (one "URL<tab>title" per line). It feeds
// the URL bar's suggestions.
type History struct {
	path   string
	visits []Visit
}

// HistoryPath is the history file's location in the data directory.
func HistoryPath(dataDir string) string {
	return filepath.Join(dataDir, "history")
}

// LoadHistory reads the history file. A missing file is an empty history.
func LoadHistory(path string) (*History, error) {
	h := &History{path: path}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return h, fmt.Errorf("reading history: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() && len(h.visits) < MaxHistory {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, title, _ := strings.Cut(line, "\t")
		h.visits = append(h.visits, Visit{URL: u, Title: title})
	}
	if err := sc.Err(); err != nil {
		return h, fmt.Errorf("reading history: %w", err)
	}
	return h, nil
}

// List returns the visits, most recent first.
func (h *History) List() []Visit {
	return h.visits
}

// Add records a visit, moving the page to the front if it's already there,
// and saves the file.
func (h *History) Add(url, title string) error {
	url = strings.TrimSpace(url)
	if url == "" || strings.ContainsAny(url, "\t\n") {
		return nil
	}
	title = strings.Join(strings.Fields(title), " ")
	visits := make([]Visit, 0, min(len(h.visits)+1, MaxHistory))
	visits = append(visits, Visit{URL: url, Title: title})
	for _, v := range h.visits {
		if v.URL != url && len(visits) < MaxHistory {
			visits = append(visits, v)
		}
	}
	h.visits = visits
	return h.save()
}

// Clear empties the history.
func (h *History) Clear() error {
	h.visits = nil
	return h.save()
}

func (h *History) save() error {
	var buf bytes.Buffer
	fmt.Fprintln(&buf, "# Apocrypha history, most recent first: URL, a tab, then the title.")
	for _, v := range h.visits {
		fmt.Fprintf(&buf, "%s\t%s\n", v.URL, v.Title)
	}
	if err := writeAtomic(h.path, buf.Bytes()); err != nil {
		return fmt.Errorf("saving history: %w", err)
	}
	return nil
}
