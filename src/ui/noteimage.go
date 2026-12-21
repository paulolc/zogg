package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Pager behaviour for sidenotes and images (designs
// B8/B28, v2.8.0; image overlay frame v2.8.3): markers
// and placeholders are walk stops; Enter/click pins a
// note or opens the image overlay frame; tooltips and
// pinned notes composite over the painted frame; sixel
// sequences paint through tea.Raw (the cell renderer
// would discard DCS), positioned inside the frame.

type imageLoadedMsg struct {
	idx  int
	path string // document the load was started from
	img  *docImage
	err  error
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
	if im.decoded != nil {
		m.openImageOverlay(idx)
		return tea.ClearScreen, true
	}
	snapshot := *m
	src := im.src
	load := func() tea.Msg {
		data, err := snapshot.loadImageBytes(src)
		if err != nil {
			return imageLoadedMsg{idx: idx, path: snapshot.currentDocument.localPath, err: err}
		}
		decoded, err := decodeImage(data)
		if err != nil {
			return imageLoadedMsg{idx: idx, path: snapshot.currentDocument.localPath, err: err}
		}
		loaded := *im
		loaded.decoded = decoded
		return imageLoadedMsg{idx: idx, path: snapshot.currentDocument.localPath, img: &loaded}
	}
	return load, true
}

// openImageOverlay shows image idx in the centred frame
// overlaying the text (v2.8.3). Scrolling is blocked
// while it is visible; Enter/Esc/click closes, `z`
// zooms full-screen centred.
func (m *pagerModel) openImageOverlay(idx int) {
	im := &m.canonImages[idx]
	im.prepareOverlay(m.common.width, m.common.height,
		m.common.cfg.SixelCellW, m.common.cfg.SixelCellH)
	m.overlayImage = idx
	m.overlayZoom = false
}

func (m *pagerModel) closeImageOverlay() {
	m.overlayImage = -1
	m.overlayZoom = false
	m.overlayPress = false
}

func (m *pagerModel) onImageLoaded(msg imageLoadedMsg) tea.Cmd {
	if msg.path != "" && msg.path != m.currentDocument.localPath {
		return nil // navigated away while loading (v2.8.2)
	}
	if msg.err != nil || msg.img == nil {
		return m.showStatusMessage(pagerStatusMessage{"Cannot load image: " + fmt.Sprint(msg.err), true})
	}
	if msg.idx < 0 || msg.idx >= len(m.canonImages) {
		return nil
	}
	keep := m.canonImages[msg.idx].canonLine
	m.canonImages[msg.idx] = *msg.img
	m.canonImages[msg.idx].canonLine = keep
	m.openImageOverlay(msg.idx)
	return tea.ClearScreen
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
			row = l.frags[0].line - m.viewport.YOffset() + m.topChromeHeight()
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
	// While the notes panel is open it owns the right
	// margin (design B38): pinned sidenotes fall back to
	// the tooltip below and return when it collapses.
	if len(m.pinnedNotes) > 0 && !m.notes.sidebar.open {
		textCols := int(m.common.cfg.GlamourMaxWidth)
		rightX := m.textColumnLeft() + textCols + 2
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
	// Tooltip for the active note: unpinned, or pinned
	// but fallen back while the notes panel is open.
	if idx := m.activeNoteIdx(); idx >= 0 && idx < len(m.canonNotes) &&
		(!m.pinnedNotes[idx] || m.notes.sidebar.open) {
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

// sixelRect is one sixel image's screen rectangle: the
// rows/cols it occupies and the sequence that paints it.
// The root model tracks the painted set so stale copies
// can be cleared (v2.8.2).
type sixelRect struct {
	row, col   int
	rows, cols int
	seq        string
}

// imageFrameBox is the bordered frame the overlay image
// sits in: alt text in the top border, hints in the
// bottom border, blank interior rows the sixel paints
// over. Outer width is image cols + 4 (border + one
// padding cell each side).
func (m pagerModel) imageFrameBox() []string {
	im := m.canonImages[m.overlayImage]
	cols, rows := im.cols, im.rows
	hint := "enter/esc: close · z: zoom"
	if m.overlayZoom {
		cols, rows = im.fullCols, im.fullRows
		hint = "z/esc: frame · enter: close"
	}
	inner := max(cols, 28) // wide enough for the hint
	title := strings.TrimSpace(im.alt)
	if title == "" {
		title = "image"
	}
	top := "╭─ " + fitModalText(title, inner) + " "
	top += strings.Repeat("─", max(inner+3-plainWidth(top), 0)) + "╮"
	bottom := "╰─ " + fitModalText(hint, inner) + " "
	bottom += strings.Repeat("─", max(inner+3-plainWidth(bottom), 0)) + "╯"
	box := []string{top}
	blank := "│ " + strings.Repeat(" ", inner) + " │"
	for r := 0; r < max(rows, 1); r++ {
		box = append(box, blank)
	}
	return append(box, bottom)
}

// desiredSixelRects is the image that should be on
// screen now: the overlay frame's interior, or the
// zoomed image centred. Any other overlay (source view,
// help, Save As) suppresses painting; the root clears
// what was painted, so closing restores the text.
func (m pagerModel) desiredSixelRects() []sixelRect {
	if m.sourceView || m.showHelp || m.saveAs != nil {
		return nil
	}
	if m.overlayImage < 0 || m.overlayImage >= len(m.canonImages) {
		return nil
	}
	im := m.canonImages[m.overlayImage]
	seq, cols, rows := im.overlay, im.cols, im.rows
	if m.overlayZoom {
		seq, cols, rows = im.full, im.fullCols, im.fullRows
	}
	if seq == "" {
		return nil
	}
	box := m.imageFrameBox()
	x, y := dialogOrigin(box, m.common.width, m.common.height)
	inner := max(cols, 28)
	return []sixelRect{{
		row: y + 1, col: x + 2 + (inner-max(cols, 1))/2,
		rows: max(rows, 1), cols: max(cols, 1),
		seq: seq,
	}}
}
