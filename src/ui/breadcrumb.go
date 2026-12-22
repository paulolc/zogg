package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	runewidth "github.com/mattn/go-runewidth"
)

// Breadcrumb bar (design B12, settled Dec 12, 2026): a one-line
// bar frozen at the top of the pager showing the heading chain
// governing the first visible line. The nearest (deepest)
// heading comes first, in full, bold in the default
// terminal colour (v2.4.5), retaining its styled CAPS and
// its rendered indentation (v2.2.0); its ancestors follow in
// ascending order as authored, dimmed, underlined and
// clickable, separated by " > " (hover bold, v2.2.0).
// The nearest heading and the heading itself
// are never visible together (v2.2.0): the bar takes a heading
// up only the moment it scrolls out of sight, so while the
// governing heading is on screen the nearest segment is its
// parent. Ancestors absorb all the compression: each may be
// abbreviated by cutting its middle, the remaining width shared
// by water-filling, so the chain fits to the edge of the
// screen. The bar takes a row from the viewport, with a blank
// row under it before the text (v2.1.1; the TOC panel's height
// is not affected — its top sits one row above the text's), is
// present whenever the
// document has headings — blank before the first heading, so
// the layout never jumps while scrolling — and is absent for
// headingless documents and in source view, the row returned.
// It never shifts with horizontal panning (design B9), and its
// segments do not join the keyboard walk.

const (
	crumbSep      = " > "
	crumbEllipsis = "..."
	// crumbMinCut is the narrowest middle-cut abbreviation:
	// one cell of head, the ellipsis, one of tail.
	crumbMinCut = 5
)

// The nearest heading is bold in the default terminal
// colour (v2.4.5; white bold before — no foreground colour
// SGR). Ancestors are dimmed and underlined to hint
// clickability; hovered, they are bold in the default
// colour, as navbar entries are (v2.2.0), the underline
// retained.
const (
	crumbNearestStyleOn  = "\x1b[1m"
	crumbAncestorStyleOn = "\x1b[2m\x1b[4m"
	crumbHoverStyleOn    = "\x1b[1m\x1b[4m"
	// The separator is not a link (v2.4.1): dimmed like the
	// ancestors it sits between, but never underlined — the
	// underline covers the hyperlinked segment text only.
	crumbSepStyleOn = "\x1b[2m"
	crumbStyleOff   = "\x1b[0m"
)

// breadcrumbVisible reports whether the bar currently takes its
// row: enabled in config, the document has headings, and the
// rendering (not the source) is showing.
func (m *pagerModel) breadcrumbVisible() bool {
	return m.common != nil && m.common.cfg.Breadcrumb &&
		len(m.toc) > 0 && !m.sourceView
}

// breadcrumbHeight is the row the bar itself takes, or 0 when
// it is absent.
func (m *pagerModel) breadcrumbHeight() int {
	if m.breadcrumbVisible() {
		return 1
	}
	return 0
}

// crumbBlankHeight is the blank row between the bar and the
// text (v2.1.1): present exactly when the bar is, taken from
// the text viewport only — the TOC panel keeps the height it
// had in v2.1.0, so its top sits one row above the text's.
func (m *pagerModel) crumbBlankHeight() int {
	return m.breadcrumbHeight()
}

// crumbChain is the heading chain governing the first visible
// line, as indices into m.toc: the nearest heading first, then
// its ancestors in ascending order. The nearest heading is
// the deepest heading that has scrolled wholly out of sight
// (v2.2.0): while the governing heading itself is on screen,
// the nearest segment is its parent — the bar never repeats a
// heading the reader can see. It is empty before the first
// heading has scrolled away. Ancestors derive from the
// heading list alone: scanning back from the nearest heading,
// each heading of strictly lower level than everything
// collected so far is an ancestor. The navbar's
// current-section mark (tocCurrent) is unchanged.
func (m *pagerModel) crumbChain() []int {
	top := m.viewport.YOffset()
	cur := -1
	for i, e := range m.toc {
		if e.hidden {
			continue
		}
		if max(e.endLine, e.line) >= top {
			break
		}
		cur = i
	}
	if cur < 0 {
		return nil
	}
	chain := []int{cur}
	level := m.toc[cur].level
	for i := cur - 1; i >= 0 && level > 1; i-- {
		if m.toc[i].level < level {
			chain = append(chain, i)
			level = m.toc[i].level
		}
	}
	return chain
}

// crumbWalkChain is the chain the BREADCRUMBS Tab group
// walks (v2.16.2): the governing chain, or — at the top
// of the document, where no heading has scrolled away
// yet and crumbChain is empty — the first heading, so
// the group always has a walkable segment while its bar
// is present.
func (m *pagerModel) crumbWalkChain() []int {
	if chain := m.crumbChain(); len(chain) > 0 {
		return chain
	}
	for i, e := range m.toc {
		if !e.hidden {
			return []int{i}
		}
	}
	return nil
}

// crumbSpan is one clickable segment of the laid-out bar: the
// screen cells [start, end) it occupies and the toc entry it
// jumps to.
type crumbSpan struct {
	start, end int
	idx        int
}

// crumbPiece is one laid-out segment's display text.
type crumbPiece struct {
	idx     int // toc index; -1 for the dropped-ancestors marker
	text    string
	nearest bool
}

// layoutBreadcrumb fits the chain into width cells and returns
// the display pieces in order. The nearest heading is shown in
// full unless it alone exceeds the width, in which case it is
// middle-cut and the ancestors are dropped. Ancestors share
// the remaining width by water-filling; when even minimal
// middle-cuts do not fit, the highest ancestors drop behind a
// trailing " > ..." marker — nearest and parent are the last
// to go.
func layoutBreadcrumb(chain []tocEntry, idxs []int, width int) []crumbPiece {
	if len(chain) == 0 || width <= 0 {
		return nil
	}
	nearest := chain[0].renderText
	if nearest == "" {
		nearest = chain[0].text
	}
	if runewidth.StringWidth(nearest) > width {
		return []crumbPiece{{idx: idxs[0], text: middleCut(nearest, width), nearest: true}}
	}
	pieces := []crumbPiece{{idx: idxs[0], text: nearest, nearest: true}}
	ancestors := chain[1:]
	if len(ancestors) == 0 {
		return pieces
	}
	remaining := width - runewidth.StringWidth(nearest)

	// How many ancestors fit, nearest first? Each shown
	// ancestor costs a separator plus at least its minimal
	// display (its full text when that is narrower than a
	// middle-cut); dropping any ancestor costs the trailing
	// marker. Keep the most ancestors that fit.
	shown := 0
	for k := len(ancestors); k >= 0; k-- {
		cost := 0
		for _, a := range ancestors[:k] {
			cost += len(crumbSep) + min(runewidth.StringWidth(a.text), crumbMinCut)
		}
		if k < len(ancestors) {
			cost += len(crumbSep) + len(crumbEllipsis)
		}
		if cost <= remaining {
			shown = k
			break
		}
	}
	dropped := shown < len(ancestors)
	budget := remaining - len(crumbSep)*shown
	if dropped {
		budget -= len(crumbSep) + len(crumbEllipsis)
	}
	widths := waterFill(ancestors[:shown], budget)
	for i := 0; i < shown; i++ {
		text := ancestors[i].text
		if runewidth.StringWidth(text) > widths[i] {
			text = middleCut(text, widths[i])
		}
		pieces = append(pieces, crumbPiece{idx: idxs[1+i], text: text})
	}
	if dropped {
		pieces = append(pieces, crumbPiece{idx: -1, text: crumbEllipsis})
	}
	return pieces
}

// waterFill shares budget cells among the ancestors: each takes
// the lesser of its natural width and an equal share, and what
// a short ancestor leaves unused is redistributed among those
// still cut, until the budget is spent or every ancestor is
// whole. Remainder cells go to the nearest ancestors first.
func waterFill(ancestors []tocEntry, budget int) []int {
	widths := make([]int, len(ancestors))
	natural := make([]int, len(ancestors))
	for i, a := range ancestors {
		natural[i] = runewidth.StringWidth(a.text)
	}
	left := budget
	for {
		// Ancestors not yet whole.
		var open []int
		for i := range ancestors {
			if widths[i] < natural[i] {
				open = append(open, i)
			}
		}
		if len(open) == 0 || left <= 0 {
			break
		}
		share := left / len(open)
		if share == 0 {
			// Fewer cells than open ancestors: one each,
			// nearest first.
			for _, i := range open {
				if left == 0 {
					break
				}
				widths[i]++
				left--
			}
			break
		}
		progressed := false
		for _, i := range open {
			give := min(share, natural[i]-widths[i])
			if give > 0 {
				widths[i] += give
				left -= give
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return widths
}

// middleCut abbreviates text to width cells by cutting its
// middle: head and tail kept, "..." between, the head taking
// the extra cell when the kept width is odd. Text that fits is
// returned whole; a width too narrow for the ellipsis form
// truncates plainly.
func middleCut(text string, width int) string {
	if runewidth.StringWidth(text) <= width {
		return text
	}
	if width <= len(crumbEllipsis) {
		return cellSlice(text, 0, max(0, width))
	}
	keep := width - len(crumbEllipsis)
	head := (keep + 1) / 2
	tail := keep - head
	total := runewidth.StringWidth(text)
	return cellSlice(text, 0, head) + crumbEllipsis + cellSlice(text, total-tail, total)
}

// breadcrumbView renders the bar at the viewport's width and
// returns it with its clickable segment spans. The chain is
// left-aligned to where the text body starts — the rendered
// column's margin (v2.1.1) — and extends to the screen's right
// edge, ancestors middle-cutting into the width that remains.
// Before the first heading the bar is blank — present, so the
// layout does not jump, but empty.
func (m pagerModel) breadcrumbView() (string, []crumbSpan) {
	width := m.viewport.Width()
	if width <= 0 {
		return "", nil
	}
	idxs := m.crumbChain()
	if len(idxs) == 0 && m.navFocus == navFocusBreadcrumbs {
		// The Tab walk stands in the group at the top
		// of the document: show its segment (v2.16.2).
		idxs = m.crumbWalkChain()
	}
	if len(idxs) == 0 {
		// Before the first heading the bar is blank,
		// but a bookmarked document still carries its
		// star in the gutter (v2.15.1).
		line := strings.Repeat(" ", width)
		if m.currentBookmarked() {
			line = m.paintBookmarkStar(line, m.bookmarkStarX(0))
		}
		return line, nil
	}
	chain := make([]tocEntry, len(idxs))
	for i, idx := range idxs {
		chain[i] = m.toc[idx]
	}
	// The nearest segment carries its heading's indentation
	// relative to the text column (v2.2.0), so it sits where
	// the heading sat; ancestors follow it.
	// The BACK/FORWARD pair stands on this line at the
	// screen's left edge (v2.12.2): the chain starts at
	// the text column, shifted right past the buttons
	// only when the margin is too narrow for both.
	offset := m.textColumnLeft() + chain[0].indent
	bookmarked := m.currentBookmarked()
	if right := m.navButtonsRight(); right > 0 {
		// Room for the star and its blank cell left
		// of the chain when bookmarked (v2.15.1).
		need := right + 1
		if bookmarked {
			need = right + 3
		}
		if offset < need {
			offset = need
		}
	}
	offset = min(max(offset, 0), width)
	chainWidth := width - offset
	pieces := layoutBreadcrumb(chain, idxs, chainWidth)

	var b strings.Builder
	var spans []crumbSpan
	b.WriteString(strings.Repeat(" ", offset))
	col := offset
	for i, p := range pieces {
		if i > 0 {
			b.WriteString(crumbSepStyleOn + crumbSep + crumbStyleOff)
			col += len(crumbSep)
		}
		w := runewidth.StringWidth(p.text)
		switch {
		case m.navFocus == navFocusBreadcrumbs && p.idx >= 0 &&
			p.idx == m.crumbSel:
			// The Tab walk stands on this segment.
			b.WriteString(revVideoOn + p.text + revVideoOff)
		case p.nearest:
			b.WriteString(crumbNearestStyleOn + p.text + crumbStyleOff)
		case p.idx >= 0 && p.idx == m.crumbHover:
			b.WriteString(crumbHoverStyleOn + p.text + crumbStyleOff)
		default:
			b.WriteString(crumbAncestorStyleOn + p.text + crumbStyleOff)
		}
		if p.idx >= 0 {
			spans = append(spans, crumbSpan{start: col, end: col + w, idx: p.idx})
		}
		col += w
	}
	if col < width {
		b.WriteString(strings.Repeat(" ", width-col))
	}
	line := b.String()
	if bookmarked {
		line = m.paintBookmarkStar(line, m.bookmarkStarX(offset))
	}
	return line, spans
}

// bookmarkStarX is the star's cell on the breadcrumb
// row (v2.15.1): the gutter cell at the centring
// margin, immediately left of the bar; when the
// BACK/FORWARD pair stands over the gutter, the cell
// two left of the shifted chain (blank between).
// chainOffset 0 is the blank bar, where the star
// stands just right of the buttons.
func (m pagerModel) bookmarkStarX(chainOffset int) int {
	x := m.margin
	if right := m.navButtonsRight(); right > 0 && x < right {
		if chainOffset > 0 {
			x = chainOffset - 2
		} else {
			x = right + 1
		}
	}
	return max(x, 0)
}

// paintBookmarkStar splices the bookmark star into a
// row at cell x, replacing what stands there.
func (m pagerModel) paintBookmarkStar(line string, x int) string {
	if x < 0 {
		return line
	}
	return replaceCells(line, x, x+1, "★")
}

// crumbSegmentAt returns the toc index of the breadcrumb
// segment covering screen column x, or -1.
func (m *pagerModel) crumbSegmentAt(x int) int {
	_, spans := m.breadcrumbView()
	for _, s := range spans {
		if x >= s.start && x < s.end {
			return s.idx
		}
	}
	return -1
}

// crumbHoverAt records the segment under a no-button mouse
// motion on the bar's row (v2.2.0): ancestors hover bold
// bold, as navbar entries do.
func (m *pagerModel) crumbHoverAt(x int) {
	m.crumbHover = m.crumbSegmentAt(x)
}

// crumbPressAt records a left-button press on the breadcrumb
// row. The press is claimed — it never starts a text selection
// — whether or not it landed on a segment.
func (m *pagerModel) crumbPressAt(x int) {
	m.crumbPress = true
	m.crumbPressRow = m.navButtonsRowHeight()
	// The BACK/FORWARD buttons share this line at the
	// left edge (v2.12.2) and claim their cells first.
	if idx := m.navButtonAtX(x); idx < -1 {
		m.crumbPressIdx = idx
		return
	}
	m.crumbPressIdx = m.crumbSegmentAt(x)
}

// navButtonPressAt records a left-button press on the
// BACK/FORWARD row (v2.10.0), claimed the same way.
func (m *pagerModel) navButtonPressAt(x int) {
	m.crumbPress = true
	m.crumbPressRow = 0
	m.crumbPressIdx = m.navButtonAtX(x)
}

// crumbReleaseAt completes a press claimed by crumbPressAt: a
// release on the same segment follows it, jumping to its
// heading as a normal anchor history stop, by heading line so
// duplicate headings land on their own instance — the TOC
// follow's semantics. The second result reports the press was
// consumed.
func (m *pagerModel) crumbReleaseAt(x, y int) (tea.Cmd, bool) {
	if !m.crumbPress {
		return nil, false
	}
	idx := m.crumbPressIdx
	row := m.crumbPressRow
	m.crumbPress = false
	m.crumbPressIdx = -1
	if y != row {
		return nil, true // released off the pressed row
	}
	if idx < -1 && m.navButtonAtX(x) == idx {
		if idx == -2 {
			return m.historyMove(-1)
		}
		return m.historyMove(1)
	}
	if idx >= 0 && m.crumbSegmentAt(x) == idx {
		m.tocSel = -1 // the walk is in the text now (design B1)
		m.clearTextSelection()
		return m.followTocEntry(idx)
	}
	return nil, true
}
