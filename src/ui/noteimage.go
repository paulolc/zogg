package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Pager behaviour for sidenotes and images (designs
// B8/B28, v2.8.0): markers and placeholders are walk
// stops; Enter/click pins a note or loads/full-screens an
// image; tooltips and pinned notes composite over the
// painted frame; sixel sequences paint through tea.Raw
// (the cell renderer would discard DCS), positioned over
// the rows applyFolds reserved.

type imageLoadedMsg struct {
	idx int
	img *docImage
	err error
}

func (m *pagerModel) followNote(link docLink) (tea.Cmd, bool) {
	m.togglePin(link.noteIdx)
	return tea.ClearScreen, true
}

func (m *pagerModel) togglePin(idx int) {
	if idx < 0 || idx >= len(m.canonNotes) {
		return
	}
	if m.pinnedNotes == nil {
		m.pinnedNotes = map[int]bool{}
	}
	if m.pinnedNotes[idx] {
		delete(m.pinnedNotes, idx)
	} else {
		m.pinnedNotes[idx] = true
	}
}

func (m *pagerModel) followImage(link docLink) (tea.Cmd, bool) {
	idx := link.imageIdx
	if idx < 0 || idx >= len(m.canonImages) {
		return nil, true
	}
	im := &m.canonImages[idx]
	if im.expanded {
		im.prepareFull(m.common.width, m.common.height)
		m.fullImage = idx
		return tea.Batch(tea.ClearScreen, m.sixelPaintCmd()), true
	}
	snapshot := *m
	src := im.src
	textCols := int(m.common.cfg.GlamourMaxWidth)
	if vw := m.viewport.Width(); vw > 0 && textCols > vw {
		textCols = vw
	}
	load := func() tea.Msg {
		data, err := snapshot.loadImageBytes(src)
		if err != nil {
			return imageLoadedMsg{idx: idx, err: err}
		}
		decoded, err := decodeImage(data)
		if err != nil {
			return imageLoadedMsg{idx: idx, err: err}
		}
		loaded := *im
		loaded.decoded = decoded
		loaded.prepareThumbnail(max(textCols, 10))
		loaded.expanded = loaded.thumb != ""
		return imageLoadedMsg{idx: idx, img: &loaded}
	}
	return load, true
}

func (m *pagerModel) onImageLoaded(msg imageLoadedMsg) tea.Cmd {
	if msg.err != nil || msg.img == nil {
		return m.showStatusMessage(pagerStatusMessage{"Cannot load image: " + fmt.Sprint(msg.err), true})
	}
	if msg.idx < 0 || msg.idx >= len(m.canonImages) {
		return nil
	}
	keep := m.canonImages[msg.idx].canonLine
	m.canonImages[msg.idx] = *msg.img
	m.canonImages[msg.idx].canonLine = keep
	m.applyFolds()
	m.refreshContent()
	return tea.Batch(tea.ClearScreen, m.sixelPaintCmd())
}

// activeNoteIdx is the note whose tooltip shows: the
// selected marker, else the hovered one.
func (m pagerModel) activeNoteIdx() int {
	if m.selIdx >= 0 && m.selIdx < len(m.links) && m.links[m.selIdx].kind == kindNote {
		return m.links[m.selIdx].noteIdx
	}
	return m.hoverNote
}

func (m pagerModel) noteMarkerPos(idx int) (row, col int, ok bool) {
	for _, l := range m.links {
		if l.kind == kindNote && l.noteIdx == idx && len(l.frags) > 0 {
			row = l.frags[0].line - m.viewport.YOffset() + m.breadcrumbHeight() + m.crumbBlankHeight()
			col = l.frags[0].cstart - m.hoff
			return row, col, true
		}
	}
	return 0, 0, false
}

// paintNoteOverlays composites the tooltip and pinned
// margin notes over the frame.
func (m pagerModel) paintNoteOverlays(content string) string {
	if m.sourceView || len(m.canonNotes) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	splice := func(row, col int, box []string) {
		for i, bl := range box {
			r := row + i
			if r < 0 || r >= len(lines) {
				continue
			}
			w := plainWidth(bl)
			lines[r] = spliceCells(lines[r], col, col+w, bl)
		}
	}
	// Pinned notes in the margin, stacked without overlap.
	if len(m.pinnedNotes) > 0 {
		textCols := int(m.common.cfg.GlamourMaxWidth)
		rightX := m.margin + textCols + 2
		var idxs []int
		for idx := range m.pinnedNotes {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)
		nextRow := map[int]int{}
		for _, idx := range idxs {
			if idx < 0 || idx >= len(m.canonNotes) {
				continue
			}
			note := m.canonNotes[idx]
			row, _, ok := m.noteMarkerPos(idx)
			if !ok {
				continue // marker folded away or off-page
			}
			x, w := rightX, m.common.width-rightX
			if note.side < 0 {
				x, w = 0, m.margin-2
			}
			if w < 16 {
				continue
			}
			if row < nextRow[x] {
				row = nextRow[x]
			}
			box := noteTooltipBox(note, idx+1, w*2, true)
			// Trim box to margin width.
			for i := range box {
				if plainWidth(box[i]) > w {
					box[i] = spliceCells(box[i], 0, w, cellSlice(plainishLine(box[i]), 0, w))
				}
			}
			splice(row, x, box)
			nextRow[x] = row + len(box) + 1
		}
	}
	// Tooltip for the active, unpinned note.
	if idx := m.activeNoteIdx(); idx >= 0 && idx < len(m.canonNotes) && !m.pinnedNotes[idx] {
		if row, col, ok := m.noteMarkerPos(idx); ok {
			box := noteTooltipBox(m.canonNotes[idx], idx+1, m.common.width, false)
			bw := plainWidth(box[0])
			x := min(max(col, 0), max(m.common.width-bw, 0))
			y := row + 1
			if y+len(box) > len(lines)-1 {
				y = max(row-len(box), 0)
			}
			splice(y, x, box)
		}
	}
	return strings.Join(lines, "\n")
}

func plainWidth(s string) int {
	return len([]rune(buildPlainMap(s).plain))
}

func plainishLine(s string) string {
	return buildPlainMap(s).plain
}

// sixelPaintCmd paints visible thumbnails (or the
// full-screen image) at their screen positions.
func (m pagerModel) sixelPaintCmd() tea.Cmd {
	var b strings.Builder
	paint := func(row, col int, seq string) {
		if seq == "" || row < 0 {
			return
		}
		fmt.Fprintf(&b, "\x1b7\x1b[%d;%dH%s\x1b8", row+1, max(col, 0)+1, seq)
	}
	if m.fullImage >= 0 && m.fullImage < len(m.canonImages) {
		paint(0, 0, m.canonImages[m.fullImage].full)
	} else {
		for _, im := range m.canonImages {
			if !im.expanded || im.canonLine < 0 || im.canonLine >= len(m.canonToDisp) {
				continue
			}
			disp := m.canonToDisp[im.canonLine]
			if disp < 0 {
				continue
			}
			row := disp + 1 - m.viewport.YOffset() + m.breadcrumbHeight() + m.crumbBlankHeight()
			if row+im.rows < 0 || row >= m.viewport.Height() {
				continue
			}
			paint(row, m.margin-m.hoff, im.thumb)
		}
	}
	if b.Len() == 0 {
		return nil
	}
	return tea.Raw(b.String())
}

func (m pagerModel) hasExpandedImages() bool {
	for _, im := range m.canonImages {
		if im.expanded {
			return true
		}
	}
	return false
}

// thumbnailAt returns the image whose reserved rows cover
// screen cell (x, y) in viewport coordinates, or -1.
func (m pagerModel) thumbnailAt(x, y int) int {
	line := m.viewport.YOffset() + y
	for i, im := range m.canonImages {
		if !im.expanded || im.canonLine < 0 || im.canonLine >= len(m.canonToDisp) {
			continue
		}
		disp := m.canonToDisp[im.canonLine]
		if disp >= 0 && line > disp && line <= disp+im.rows {
			return i
		}
	}
	return -1
}
