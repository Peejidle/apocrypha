package ui

// entry is one page in a tab's history. Offset remembers how far the user
// had scrolled, so going back lands where they left off.
type entry struct {
	URL    string
	Offset int
}

// History is a browser-style back/forward list. The zero value is an empty
// history.
//
// It is owned by the UI rather than Chromium so both backends behave the
// same, and so navigation that fails never pollutes the list: the UI only
// records a page once it has actually loaded.
type History struct {
	entries []entry
	idx     int // index of the current entry; meaningless when empty
}

// Len returns the number of entries.
func (h *History) Len() int { return len(h.entries) }

// Current returns the current entry, if any.
func (h *History) Current() (entry, bool) {
	if len(h.entries) == 0 {
		return entry{}, false
	}
	return h.entries[h.idx], true
}

// Push records a newly visited page, discarding any forward entries as
// browsers do. Pushing the URL that is already current is a no-op, so
// following a link to the page you are on doesn't create a duplicate.
func (h *History) Push(url string) {
	if cur, ok := h.Current(); ok && cur.URL == url {
		return
	}
	if len(h.entries) > 0 {
		h.entries = h.entries[:h.idx+1]
	}
	h.entries = append(h.entries, entry{URL: url})
	h.idx = len(h.entries) - 1
}

// Peek returns the URL delta steps from the current entry (-1 is back,
// +1 is forward) without moving.
func (h *History) Peek(delta int) (string, bool) {
	i := h.idx + delta
	if len(h.entries) == 0 || i < 0 || i >= len(h.entries) {
		return "", false
	}
	return h.entries[i].URL, true
}

// Move steps delta entries and reports whether that was possible.
func (h *History) Move(delta int) bool {
	if _, ok := h.Peek(delta); !ok {
		return false
	}
	h.idx += delta
	return true
}

// SetURL replaces the current entry's URL, used when a back/forward/reload
// ends up somewhere else after redirects.
func (h *History) SetURL(url string) {
	if len(h.entries) > 0 {
		h.entries[h.idx].URL = url
	}
}

// SetOffset records the scroll position for the current entry.
func (h *History) SetOffset(off int) {
	if len(h.entries) > 0 {
		h.entries[h.idx].Offset = off
	}
}
