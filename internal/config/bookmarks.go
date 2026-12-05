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

// Bookmark is a saved page.
type Bookmark struct {
	URL   string
	Title string
}

// Bookmarks is the bookmarks file: plain text, one bookmark per line, the
// URL then the title after a space. Lines starting with # are comments. It
// is meant to be easy to edit by hand; comments and blank lines are not
// preserved when apoc rewrites it.
//
//	https://en.wikipedia.org/wiki/Lighthouse Lighthouse - Wikipedia
type Bookmarks struct {
	path  string
	items []Bookmark
}

// BookmarksPath is the default bookmarks file, in the data directory next
// to the browser profile.
func BookmarksPath(dataDir string) string {
	return filepath.Join(dataDir, "bookmarks")
}

// LoadBookmarks reads the bookmarks file at path. A missing file is an
// empty list.
func LoadBookmarks(path string) (*Bookmarks, error) {
	b := &Bookmarks{path: path}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		url, title, _ := strings.Cut(line, " ")
		b.items = append(b.items, Bookmark{URL: url, Title: strings.TrimSpace(title)})
	}
	if err := sc.Err(); err != nil {
		return b, fmt.Errorf("reading %s: %w", path, err)
	}
	return b, nil
}

// List returns the bookmarks, oldest first.
func (b *Bookmarks) List() []Bookmark {
	return append([]Bookmark(nil), b.items...)
}

// Has reports whether url is bookmarked.
func (b *Bookmarks) Has(url string) bool {
	return b.index(url) >= 0
}

func (b *Bookmarks) index(url string) int {
	for i, bm := range b.items {
		if bm.URL == url {
			return i
		}
	}
	return -1
}

// Add bookmarks a page and saves the file. It reports false (and changes
// nothing) if the URL is already bookmarked.
func (b *Bookmarks) Add(url, title string) (bool, error) {
	if b.Has(url) {
		return false, nil
	}
	title = strings.Join(strings.Fields(title), " ") // one line
	b.items = append(b.items, Bookmark{URL: url, Title: title})
	if err := b.save(); err != nil {
		b.items = b.items[:len(b.items)-1]
		return false, err
	}
	return true, nil
}

// Remove deletes the bookmark for url and saves the file.
func (b *Bookmarks) Remove(url string) error {
	i := b.index(url)
	if i < 0 {
		return nil
	}
	old := b.items
	b.items = append(append([]Bookmark(nil), old[:i]...), old[i+1:]...)
	if err := b.save(); err != nil {
		b.items = old
		return err
	}
	return nil
}

// save writes the bookmarks file.
func (b *Bookmarks) save() error {
	var buf bytes.Buffer
	fmt.Fprintln(&buf, "# Apocrypha bookmarks: URL, a space, then the title.")
	for _, bm := range b.items {
		fmt.Fprintf(&buf, "%s %s\n", bm.URL, bm.Title)
	}
	if err := writeAtomic(b.path, buf.Bytes()); err != nil {
		return fmt.Errorf("saving bookmarks: %w", err)
	}
	return nil
}

// writeAtomic writes a file in the data directory: to a temporary file,
// then renamed over the old one, so a crash can't leave it half written.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
