package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/Peejidle/apocrypha/internal/media"
	"github.com/Peejidle/apocrypha/internal/render"
)

// Inline images with the kitty graphics protocol (I toggles).
//
// With graphics on, pages are converted with image slots: a standalone
// image gets a line of its own holding a slot token (render.SlotToken).
// After the page loads, those images are downloaded in the background.
// Each one that arrives is given a kitty image ID and transmitted to the
// terminal once; from then on, every render swaps its slot line for rows
// of placeholder cells (media.Placeholder). Slots without a picture
// (still loading, failed, or too wide for the window) are simply dropped,
// leaving the "[img: alt]" text below them as the caption.

const (
	maxImagesPerPage = 12                     // only the first N standalone images are fetched
	imageWorkers     = 4                      // parallel downloads
	maxImageCols     = 60                     // largest picture, in cells
	maxImageRows     = 20                     //
	gfxHold          = 150 * time.Millisecond // how long transmissions stay in the view
)

// pic is a picture that has been sent to the terminal.
type pic struct {
	id         uint32
	cols, rows int
}

type (
	// imagesMsg delivers a tab's downloaded images.
	imagesMsg struct {
		tabID, seq   int
		pics         map[int]*media.Picture // by image N
		cellW, cellH int
	}
	// gfxSentMsg says the pending transmissions have been drawn.
	gfxSentMsg struct{ gen int }
	// docMsg delivers a page re-extracted from its snapshot (after the
	// reader/full mode or graphics changed).
	docMsg struct {
		tabID, renderSeq int
		doc              render.Document
		opts             render.Options
		content          string
		width            int
		err              error
	}
)

// fillSlots swaps each slot line in rendered content for its picture, or
// removes it (and the blank line after it) if there is none to show.
func fillSlots(content string, pics map[int]pic, width int) string {
	if !strings.Contains(content, "IMGSLOT:") {
		return content
	}
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		n, ok := render.ParseSlot(ansi.Strip(lines[i]))
		if !ok {
			out = append(out, lines[i])
			continue
		}
		if p, ok := pics[n]; ok && p.cols+4 <= width {
			// Indent like the text around it (which may be centred).
			plain := ansi.Strip(lines[i])
			indent := plain[:len(plain)-len(strings.TrimLeft(plain, " "))]
			out = append(out, media.Placeholder(p.id, p.cols, p.rows, indent)...)
			continue
		}
		if i+1 < len(lines) && strings.TrimSpace(ansi.Strip(lines[i+1])) == "" {
			i++ // drop the paragraph gap too
		}
	}
	return strings.Join(out, "\n")
}

// copyPics snapshots a tab's pictures for use inside a command.
func copyPics(src map[int]pic) map[int]pic {
	dst := make(map[int]pic, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// fetchImages downloads t's standalone images that aren't shown yet.
func (m *Model) fetchImages(t *tab) tea.Cmd {
	if !m.graphics {
		return nil
	}
	var want []render.Image
	for _, img := range t.doc.Images {
		if _, have := t.pics[img.N]; img.Slot && !have {
			want = append(want, img)
		}
		if len(want) == maxImagesPerPage {
			break
		}
	}
	if len(want) == 0 {
		return nil
	}
	id, seq, fetch := t.id, t.seq, m.imageFetch
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		var mu sync.Mutex
		got := map[int]*media.Picture{}
		sem := make(chan struct{}, imageWorkers)
		var wg sync.WaitGroup
		for _, img := range want {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer func() { <-sem; wg.Done(); _ = recover() }()
				if p, err := fetch(ctx, img.Src); err == nil {
					mu.Lock()
					got[img.N] = p
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		cw, ch := media.CellSize()
		return imagesMsg{tabID: id, seq: seq, pics: got, cellW: cw, cellH: ch}
	}
}

// handleImages sends newly downloaded pictures to the terminal and redraws
// the page with them in place.
func (m Model) handleImages(msg imagesMsg) (tea.Model, tea.Cmd) {
	t := m.tabByID(msg.tabID)
	if t == nil || msg.seq != t.seq || !m.graphics || len(msg.pics) == 0 {
		return m, nil
	}
	if t.pics == nil {
		t.pics = map[int]pic{}
	}
	var gfx strings.Builder
	for n, p := range msg.pics {
		cols, rows := media.Fit(p.Width, p.Height, msg.cellW, msg.cellH,
			min(maxImageCols, m.renderer.TextWidth(m.vp.Width)-4), min(maxImageRows, max(m.vp.Height-2, 1)))
		if cols == 0 {
			continue
		}
		id := m.allocImageID()
		t.pics[n] = pic{id: id, cols: cols, rows: rows}
		gfx.WriteString(media.Transmit(id, p.PNG, cols, rows))
	}
	return m, tea.Batch(m.emitGraphics(gfx.String()), m.rerender(t))
}

// allocImageID hands out kitty image IDs 1–255 (the placeholder colour
// carries the ID as a 256-colour index). After 255 they wrap; the terminal
// replaces an image when its ID is reused, by which time the page that
// showed it is long gone.
func (m *Model) allocImageID() uint32 {
	m.nextImageID = m.nextImageID%255 + 1
	m.usedImageIDs[m.nextImageID] = true
	return m.nextImageID
}

// emitGraphics queues escape sequences for the terminal. They ride along at
// the start of the next frame (zero-width, so layout is unaffected) and are
// dropped shortly after, so they are sent once rather than with every
// redraw.
func (m *Model) emitGraphics(seq string) tea.Cmd {
	if seq == "" {
		return nil
	}
	m.gfx += seq
	m.gfxGen++
	gen := m.gfxGen
	return tea.Tick(gfxHold, func(time.Time) tea.Msg { return gfxSentMsg{gen: gen} })
}

// forgetImages frees a tab's pictures in the terminal (when it navigates
// away or closes).
func (m *Model) forgetImages(t *tab) tea.Cmd {
	var del strings.Builder
	for _, p := range t.pics {
		del.WriteString(media.Delete(p.id))
		delete(m.usedImageIDs, p.id)
	}
	t.pics = nil
	return m.emitGraphics(del.String())
}

// Cleanup returns escapes that free every image this session sent. main
// writes them after the program exits, so the terminal doesn't keep them.
func (m Model) Cleanup() string {
	var b strings.Builder
	for id := range m.usedImageIDs {
		b.WriteString(media.Delete(id))
	}
	return b.String()
}

// toggleGraphics turns inline images on or off.
func (m *Model) toggleGraphics() tea.Cmd {
	if !m.graphicsOK {
		m.setInfo("inline images need kitty graphics (kitty or Ghostty); showing [img] placeholders")
		return nil
	}
	m.graphics = !m.graphics
	if m.graphics {
		m.setInfo("images on")
		return m.reextract(m.tab) // other tabs catch up when shown
	}
	m.setInfo("images off")
	cmds := []tea.Cmd{m.reextract(m.tab)}
	for _, t := range m.tabs {
		cmds = append(cmds, m.forgetImages(t))
	}
	return tea.Batch(cmds...)
}

// renderOptions are the conversion options the current settings call for.
func (m Model) renderOptions() render.Options {
	return render.Options{Mode: m.mode, ImageSlots: m.graphics}
}

// reextract rebuilds t's document from the page snapshot with the current
// options. It is how mode and graphics changes take effect without
// reloading the page.
func (m *Model) reextract(t *tab) tea.Cmd {
	if t.page == nil {
		return m.rerender(t)
	}
	t.renderSeq++
	id, seq, page, opts := t.id, t.renderSeq, t.page, m.renderOptions()
	width, r, pics := m.vp.Width, m.renderer, copyPics(t.pics)
	return func() (msg tea.Msg) {
		defer func() {
			if p := recover(); p != nil {
				msg = docMsg{tabID: id, renderSeq: seq, err: fmt.Errorf("internal error: %v", p)}
			}
		}()
		doc, err := render.ToMarkdown(page.HTML, page.URL, opts)
		if err != nil {
			return docMsg{tabID: id, renderSeq: seq, err: err}
		}
		out, err := r.Render(doc.Markdown, width)
		if err != nil {
			return docMsg{tabID: id, renderSeq: seq, err: err}
		}
		return docMsg{tabID: id, renderSeq: seq, doc: doc, opts: opts,
			content: fillSlots(out, pics, width), width: width}
	}
}

// handleDoc installs a re-extracted document.
func (m Model) handleDoc(msg docMsg) (tea.Model, tea.Cmd) {
	t := m.tabByID(msg.tabID)
	if t == nil || msg.renderSeq != t.renderSeq {
		return m, nil
	}
	if msg.err != nil {
		m.setError(msg.err)
		return m, nil
	}
	modeChanged := msg.opts.Mode != t.docOpts.Mode
	t.doc, t.docOpts = msg.doc, msg.opts
	t.content, t.contentWidth = msg.content, msg.width
	if t == m.tab {
		m.search = searchState{}
		if modeChanged {
			// Different text altogether: keeping the relative position
			// would land somewhere arbitrary.
			m.setView(msg.content)
			m.vp.GotoTop()
		} else {
			m.setContentKeepPosition(msg.content)
		}
	} else if modeChanged {
		t.offset = 0
	}
	return m, m.fetchImages(t)
}
