package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Text selection (v1.3.0; refined in v1.3.1): a mouse drag over the
// rendered document selects a range of the rendered text, painted in
// reverse video. Selecting never copies (R22, v2.16.0): the
// selection persists after release and copy is explicit —
// Ctrl+C/y for Markdown source, Y for rendered; Shift+drag
// marks a rendered-form selection (bold underlined reverse).
// The selection is anchored in content coordinates —
// a rendered line and a cell column within it, margins included —
// the same space link fragments use. Painting and copying are
// confined to each line's text: the margins are never highlighted
// or copied, and the copy drops the margin the selected lines share
// while keeping their indentation relative to one another.

// textPoint is a position in the rendered content: a line index and
// a cell column within that line.
type textPoint struct {
	line, col int
}

// textSel is the pager's text-selection state. anchor is where the
// press landed; end is the current drag point (the cell under the
// pointer, included in the selection). active means a range is
// selected (painted, copyable); dragging means the button is still
// down.
type textSel struct {
	anchor, end    textPoint
	active         bool
	dragging       bool
	pressSet       bool
	pressX, pressY int
	// rendered marks a Shift+drag selection: the
	// rendered-copy form, painted distinct (R22).
	rendered bool
	// Click counting for double-click word and
	// triple-click paragraph selection (R22).
	lastClick time.Time
	clickX    int
	clickY    int
	clicks    int
}

// ordered returns the selection range with start <= end.
func (s textSel) ordered() (start, end textPoint) {
	a, b := s.anchor, s.end
	if b.line < a.line || (b.line == a.line && b.col < a.col) {
		return b, a
	}
	return a, b
}

// screenToContent maps a screen cell to a content position, clamped
// to the document. Screen row y shows content line y + YOffset;
// screen column x shows content column x + hoff (design B9).
func (m *pagerModel) screenToContent(x, y int) textPoint {
	line := y + m.viewport.YOffset()
	if line < 0 {
		line = 0
	}
	if n := m.viewport.TotalLineCount(); n > 0 && line >= n {
		line = n - 1
	}
	if x < 0 {
		x = 0
	}
	return textPoint{line: line, col: x + m.hoff}
}

// pressAt records a left-button press at screen column x: the
// anchor of a potential drag. panelY is the row in panel
// coordinates, textY the row in text-viewport coordinates —
// they differ by the breadcrumb's blank row while the bar
// shows (v2.1.1). Any existing selection is superseded.
// Nothing is followed yet — a press becomes a click (follow) or a
// drag (select) only when its motion and release are known.
// A second press on the same cell within 400ms selects the
// word, a third the paragraph, neither copying (R22); a
// drag after either extends from the selection.
func (m *pagerModel) pressAt(x, panelY, textY int) {
	y := textY
	// A press the table-of-contents panel claims (design B1)
	// never starts a text selection.
	if !m.sourceView && m.tocPressAt(x, panelY) {
		m.tsel.pressSet = false
		m.tsel.dragging = false
		return
	}
	// A press on the body moves keyboard focus there and
	// acts in one gesture (R7/R26), even on plain text
	// with no link to follow.
	m.focusBody()
	had := m.tsel.active
	m.tsel.pressSet = true
	m.tsel.pressX, m.tsel.pressY = x, y
	m.tsel.dragging = false
	m.tsel.active = false
	m.tsel.rendered = false
	m.tsel.anchor = m.screenToContent(x, y)
	m.tsel.end = m.tsel.anchor
	now := time.Now()
	if now.Sub(m.tsel.lastClick) < 400*time.Millisecond &&
		abs(x-m.tsel.clickX) <= 1 && y == m.tsel.clickY {
		m.tsel.clicks++
	} else {
		m.tsel.clicks = 1
	}
	m.tsel.lastClick, m.tsel.clickX, m.tsel.clickY = now, x, y
	if m.tsel.clicks == 2 || m.tsel.clicks == 3 {
		if m.selectWordOrParagraph(m.tsel.clicks == 3) {
			m.tsel.dragging = true
			m.tsel.active = true
			if m.selIdx >= 0 {
				m.selIdx = -1
			}
			m.tocSel = -1
		}
	} else if m.tsel.clicks > 3 {
		m.tsel.clicks = 1
	}
	if had || m.tsel.active {
		m.refreshContent()
	}
}

// selectWordOrParagraph selects the word at the press
// anchor, or the whole paragraph (contiguous non-blank
// rendered lines) when paragraph is set (R22).
func (m *pagerModel) selectWordOrParagraph(paragraph bool) bool {
	pt := m.tsel.anchor
	pl, ok := m.plainLineAt(pt.line)
	if !ok {
		return false
	}
	if paragraph {
		first, last := pt.line, pt.line
		for first > 0 {
			if s, ok := m.plainLineAt(first - 1); !ok || strings.TrimSpace(s) == "" {
				break
			}
			first--
		}
		for {
			if s, ok := m.plainLineAt(last + 1); !ok || strings.TrimSpace(s) == "" {
				break
			}
			last++
		}
		fl, _ := m.plainLineAt(first)
		ll, _ := m.plainLineAt(last)
		f0, _, fok := textExtent(fl)
		_, l1, lok := textExtent(ll)
		if !fok || !lok {
			return false
		}
		m.tsel.anchor = textPoint{first, f0}
		m.tsel.end = textPoint{last, l1}
		return true
	}
	// Cell column to rune index, then the word around it.
	runes := []rune(pl)
	col, idx := 0, len(runes)
	for i, r := range runes {
		w := max(runewidth.RuneWidth(r), 1)
		if col+w > pt.col {
			idx = i
			break
		}
		col += w
	}
	if idx >= len(runes) {
		idx = len(runes) - 1
	}
	if idx < 0 {
		return false
	}
	a, b := wordRangeAt(runes, idx)
	if a == b {
		return false
	}
	cellOf := func(n int) int {
		c := 0
		for _, r := range runes[:n] {
			c += max(runewidth.RuneWidth(r), 1)
		}
		return c
	}
	m.tsel.anchor = textPoint{pt.line, cellOf(a)}
	m.tsel.end = textPoint{pt.line, cellOf(b) - 1}
	return true
}

// dragTo extends the drag to screen cell (x, y). A motion event with
// no recorded press is how some terminals (Windows Terminal via
// ConPTY) report the press itself — the motion bit hides the click —
// so it is treated as the press. While the pointer sits on the
// first or last viewport row the view scrolls one line per event
// and the drag end follows the edge.
func (m *pagerModel) dragTo(x, panelY, textY int) {
	y := textY
	// A drag that began in the docnote editor is owned
	// and clipped by it (R26): motion extends the editor
	// selection and never anchors a body selection.
	if m.notes.dragSel {
		m.notesDragMotion(x, y+m.topChromeHeight())
		return
	}
	// Motion during a press the table-of-contents panel claimed
	// (design B1) is not a text drag.
	if !m.sourceView && m.tocPress != tocPressNone {
		return
	}
	if !m.tsel.pressSet {
		// Press-less motion is the terminal's press
		// report — but only in the region it lands in:
		// inside the open docnote panel it is an editor
		// press, never a body anchor (R26).
		if m.notes.sidebar.open && !m.sourceView {
			if x0, y0, w, h := m.notesPanelRect(); x >= x0 &&
				x < x0+w && y+m.topChromeHeight() >= y0 &&
				y+m.topChromeHeight() < y0+h {
				m.notesMouseClick(x, y+m.topChromeHeight())
				return
			}
		}
		m.pressAt(x, panelY, textY)
		return
	}
	if !m.tsel.dragging {
		if x == m.tsel.pressX && y == m.tsel.pressY {
			return // still a potential click
		}
		m.tsel.dragging = true
		m.tsel.active = true
		if m.selIdx >= 0 {
			m.selIdx = -1 // the text selection supersedes the walk's
		}
		m.tocSel = -1 // and the panel selection's (design B1)
	}
	if y <= 0 && m.viewport.YOffset() > 0 {
		m.viewport.SetYOffset(m.viewport.YOffset() - 1)
	} else if y >= m.viewport.Height()-1 {
		maxOff := max(m.viewport.TotalLineCount()-m.viewport.Height(), 0)
		if m.viewport.YOffset() < maxOff {
			m.viewport.SetYOffset(m.viewport.YOffset() + 1)
		}
	}
	m.tsel.end = m.screenToContent(x, y)
	m.refreshContent()
	// A drag auto-scroll anchors the panel like any scroll
	// (design B1); the panel is hidden in source view.
	if !m.sourceView {
		m.syncTocPanel()
	}
}

// releaseAt completes a press at screen cell (x, y). A drag
// leaves its selection in place and copies nothing (R22):
// copy is explicit (Ctrl+C/y source, Y rendered). A press
// released on its own cell is a click and follows the link
// there. A release on a different cell with no motion
// events in between completes as a selection spanning the
// two cells. shiftHeld marks the selection as the
// rendered-copy form (painted distinct); plain is the
// source form. In source view both forms are the source
// text as shown.
func (m *pagerModel) releaseAt(x, panelY, textY int, shiftHeld bool) (tea.Cmd, bool) {
	y := textY
	// A press the table-of-contents panel claimed completes
	// there (design B1): the strip expands, an entry follows,
	// a blank click focuses the panel.
	if m.tocPress != tocPressNone {
		return m.tocReleaseAt(x, panelY)
	}
	if !m.tsel.pressSet {
		return nil, false
	}
	m.tsel.pressSet = false
	wasDragging := m.tsel.dragging
	m.tsel.dragging = false
	switch {
	case wasDragging:
		// A double/triple-click selection released on
		// its press cell keeps its word/paragraph
		// range; a real drag ends under the pointer.
		if x != m.tsel.pressX || y != m.tsel.pressY {
			m.tsel.end = m.screenToContent(x, y)
		}
		m.tsel.rendered = shiftHeld && !m.sourceView
		m.refreshContent()
		return nil, true
	case x == m.tsel.pressX && y == m.tsel.pressY:
		return m.handleLinkClick(x, y)
	default:
		m.tsel.active = true
		if m.selIdx >= 0 {
			m.selIdx = -1
		}
		m.tocSel = -1
		m.tsel.end = m.screenToContent(x, y)
		m.tsel.rendered = shiftHeld && !m.sourceView
		m.refreshContent()
		return nil, true
	}
}

// copySelection copies the selection's rendered text
// (Y; in source view, the source text as shown) by
// OSC 52 and the native clipboard, recording the
// last-copy register, confirming in the status bar.
func (m *pagerModel) copySelection() tea.Cmd {
	// In source view the selection addresses the
	// logical source lines exactly (v2.15.1).
	var text string
	if m.sourceView {
		text = m.selectedSourceText()
	} else {
		text = m.selectedTextExpanded()
	}
	copyText(text)
	return m.showStatusMessage(pagerStatusMessage{"Copied selection", false})
}

// clearTextSelection drops the selection and repaints.
func (m *pagerModel) clearTextSelection() {
	if !m.tsel.active {
		m.tsel.dragging = false
		return
	}
	m.tsel.active = false
	m.tsel.dragging = false
	m.tsel.rendered = false
	m.refreshContent()
}

// textExtent returns the cell columns of a plain rendered line's
// text: the first and last (both inclusive) cells holding a
// non-space character. ok is false when the line is entirely
// spaces — such a line has no text to select.
func textExtent(pl string) (first, last int, ok bool) {
	first, last = -1, -1
	col := 0
	for _, r := range pl {
		w := runewidth.RuneWidth(r)
		if r != ' ' {
			if first < 0 {
				first = col
			}
			last = col + w - 1
		}
		col += w
	}
	return first, last, first >= 0
}

// selectionCells returns the cell range [c0, c1) the
// selection paints on one plain line, confined to the
// line's text (v1.3.1): the range is intersected with
// the text extent, so the margins are never painted, and
// an all-space line gets no range.
func selectionCells(pl string, start, end textPoint, line int) (int, int, bool) {
	first, last, ok := textExtent(pl)
	if !ok {
		return 0, 0, false
	}
	c0, c1 := first, last+1
	if line == start.line && start.col > c0 {
		c0 = start.col
	}
	if line == end.line && end.col+1 < c1 {
		c1 = end.col + 1 // the cell under the pointer is included
	}
	return c0, c1, c0 < c1
}

// plainLineAt is the plain text of one display line:
// rendered lines from cleanLines, source lines from the
// wrap map — per line, never a whole-document plain map
// (v2.9.7).
func (m pagerModel) plainLineAt(line int) (string, bool) {
	if m.sourceView {
		if line < 0 || line >= len(m.sourceViewWrap) {
			return "", false
		}
		seg := m.sourceViewWrap[line]
		if seg.src < 0 || seg.src >= len(m.sourceViewLines) {
			return "", false
		}
		return cellSlice(m.sourceViewLines[seg.src], seg.start, seg.end), true
	}
	if line < 0 || line >= len(m.cleanLines) {
		return "", false
	}
	return buildPlainMap(m.cleanLines[line]).plain, true
}

// paintTextSelection overlays the text selection's
// reverse video on the painted viewport rows (v2.9.7),
// as paintSelection does for the link walk: a drag
// motion then restyles nothing — before, every motion
// event restyled, re-panned and re-wrapped the whole
// document (~180 ms a motion on Gutenberg pg1497).
// Only visible rows paint; the panel's occlusion and
// the pan window clip as they do for the link overlay.
func (m pagerModel) paintTextSelection(content string) string {
	if !m.tsel.active {
		return content
	}
	start, end := m.tsel.ordered()
	top := m.viewport.YOffset()
	bottom := top + m.viewport.Height()
	rowBase := m.topChromeHeight()
	lines := strings.Split(content, "\n")
	for line := max(start.line, top); line <= end.line && line < bottom; line++ {
		row := rowBase + line - top
		if row < 0 || row >= len(lines) {
			continue
		}
		pl, ok := m.plainLineAt(line)
		if !ok {
			continue
		}
		c0, c1, ok := selectionCells(pl, start, end, line)
		if !ok {
			continue
		}
		x0, x1 := c0-m.hoff, c1-m.hoff
		if !m.sourceView {
			x0 = max(x0, m.tocOcclusion())
		}
		x0 = max(x0, 0)
		x1 = min(x1, m.viewport.Width())
		if x0 >= x1 {
			continue
		}
		text := cellSlice(pl, x0+m.hoff, x1+m.hoff)
		style := revVideoOn
		if m.tsel.rendered {
			// Rendered-form selection (Shift+drag)
			// reads distinct from source form (R22).
			style = revVideoOn + "\x1b[1;4m"
		}
		lines[row] = replaceCells(lines[row], x0, x1,
			style+text+revVideoOff+"\x1b[24;22m")
	}
	return strings.Join(lines, "\n")
}

// selectedText returns the selected plain text: one line per
// rendered line, confined to each line's text (v1.3.1). The copy
// drops the margin the selected lines share — the centring and
// document margins — while keeping their indentation relative to
// one another: each line starts at its first text cell, less the
// allowance K, the smallest first-text offset among the lines the
// selection covers from their left edge. A selection that starts
// inside a line's text keeps that start. All-space lines
// contribute an empty line.
func (m *pagerModel) selectedText(pm plainMap) string {
	if !m.tsel.active {
		return ""
	}
	start, end := m.tsel.ordered()
	plainLines := strings.Split(pm.plain, "\n")
	// selStart is the selection's start column projected onto a
	// line: the anchor column on the first line, the left edge on
	// every later line.
	selStart := func(line int) int {
		if line == start.line {
			return start.col
		}
		return 0
	}
	// K, the relative-indent allowance: the minimum, over selected
	// non-blank lines whose selection start is left of their first
	// text cell, of (firstText - selStart). Zero when no line
	// qualifies — e.g. a single-line selection starting mid-text.
	k := 0
	for line := start.line; line <= end.line && line < len(plainLines); line++ {
		first, _, ok := textExtent(plainLines[line])
		if !ok {
			continue
		}
		if ss := selStart(line); ss < first && (k == 0 || first-ss < k) {
			// Qualifying differences are >= 1, so k == 0
			// still means no line has qualified.
			k = first - ss
		}
	}
	var out []string
	for line := start.line; line <= end.line && line < len(plainLines); line++ {
		pl := plainLines[line]
		first, last, ok := textExtent(pl)
		if !ok {
			out = append(out, "")
			continue
		}
		c0 := selStart(line)
		if c0 < first {
			// Start at the text, less the shared-margin
			// allowance, so deeper-indented lines keep
			// their extra indent relative to the rest.
			if a := min(k, first); a > c0 {
				c0 = a
			}
		}
		c1 := last + 1
		if line == end.line && end.col+1 < c1 {
			c1 = end.col + 1
		}
		out = append(out, strings.TrimRight(cellSlice(pl, c0, c1), " "))
	}
	return strings.Join(out, "\n")
}

// selectedTextExpanded is the rendered copy (design B2/Q8):
// selecting across a collapsed section copies its full
// contents. Display lines map back to canonical lines —
// box borders and fold chrome (indicator, hidden count)
// are not copied — and a folded head line expands to its
// whole section.
func (m *pagerModel) selectedTextExpanded() string {
	if !m.tsel.active {
		return ""
	}
	start, end := m.tsel.ordered()
	// Plain text per needed line only (v2.9.7): building
	// plain maps of the whole display and canonical
	// documents made copy-on-release cost like a drag
	// motion used to on a book-size document.
	dispPlainAt := func(dl int) string {
		pl, _ := m.plainLineAt(dl)
		return pl
	}
	canonPlainAt := func(ln int) string {
		if ln < 0 || ln >= len(m.canonLines) {
			return ""
		}
		return buildPlainMap(m.canonLines[ln]).plain
	}
	type copyLine struct {
		text     string
		selStart int // selection start column; -1 = left edge
		endCol   int // selection end column inclusive; -1 = line end
	}
	var lines []copyLine
	for dl := start.line; dl <= end.line && dl < len(m.cleanLines); dl++ {
		if dl < len(m.dispKind) && m.dispKind[dl] != dispCanon {
			continue // box borders and fold separators
		}
		canon := -1
		if dl < len(m.dispToCanon) {
			canon = m.dispToCanon[dl]
		}
		text := dispPlainAt(dl)
		if canon >= 0 && canon < len(m.canonLines) {
			text = canonPlainAt(canon)
		}
		cl := copyLine{text: text, selStart: -1, endCol: -1}
		if dl == start.line {
			cl.selStart = start.col
		}
		if dl == end.line {
			cl.endCol = end.col
		}
		lines = append(lines, cl)
		// Expand a folded head to its full section.
		if canon >= 0 {
			for _, f := range m.foldables {
				if f.headLine == canon && m.folded(f) {
					last := f.headEnd
					for ln := f.headEnd + 1; ln <= f.end; ln++ {
						if strings.TrimSpace(canonPlainAt(ln)) != "" {
							last = ln
						}
					}
					for ln := f.headEnd + 1; ln <= last; ln++ {
						lines = append(lines, copyLine{
							text: canonPlainAt(ln), selStart: -1, endCol: -1})
					}
				}
			}
		}
	}
	// The selectedText margin logic over the expanded lines.
	selStart := func(i int) int {
		if lines[i].selStart >= 0 {
			return lines[i].selStart
		}
		return 0
	}
	k := 0
	for i := range lines {
		first, _, ok := textExtent(lines[i].text)
		if !ok {
			continue
		}
		if ss := selStart(i); ss < first && (k == 0 || first-ss < k) {
			k = first - ss
		}
	}
	var out []string
	for i := range lines {
		pl := lines[i].text
		first, last, ok := textExtent(pl)
		if !ok {
			out = append(out, "")
			continue
		}
		c0 := selStart(i)
		if c0 < first {
			if a := min(k, first); a > c0 {
				c0 = a
			}
		}
		c1 := last + 1
		if lines[i].endCol >= 0 && lines[i].endCol+1 < c1 {
			c1 = lines[i].endCol + 1
		}
		out = append(out, strings.TrimRight(cellSlice(pl, c0, c1), " "))
	}
	return strings.Join(out, "\n")
}
