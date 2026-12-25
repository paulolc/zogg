package ui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Collapsible sections (design B2, settled Dec 14, 2026):
// every heading is foldable — its section, everything up to
// the next heading of the same or higher level, folds down
// to the heading line — and <details>/<summary> regions fold
// the same way, to their summary line. The fold indicator is
// hidden at rest and is a stop in the navigation walk:
// walking onto it shows it in reverse video, Enter toggles.
// x expands all folds inside the selected section, z
// collapses all folds below it; E/C expand/collapse every
// fold in the document; X/Z expand/collapse all sections
// at the selected header level within the parent section
// only, children keeping their state (v2.6.0). A collapsed region carries the
// hidden-line count and a separator line below it (v2.5.1;
// the v2.5.0 box is gone), and the indicator glyphs are
// -/+ (unfolded/folded). Paragraphs are foldable too
// (v2.5.1; scope narrowed v2.6.1): collapsing one hides
// only the rest of that paragraph, its first line staying
// as the head. Collapsing a heading groups its
// child sections under it, each keeping its own fold state;
// z is what collapses the folds below. Navigation into
// folded content reveals it.
// Copying a selection that covers a collapsed section copies
// its full contents.
//
// Implementation: the canonical render always holds the full
// document (canonContent and friends); applyFolds derives
// the display content — hidden lines removed, indicator
// cells spliced in, separator under collapsed regions —
// and remaps
// links, anchors, TOC entries, the source map and search
// occurrences into display coordinates. Fold stops ride in
// m.links as kindFold entries, so the positional walk,
// pruning and click handling treat them as link stops.

type foldKind int

const (
	foldHeading foldKind = iota
	foldDetails
	foldParagraph
)

// foldable is one foldable region in canonical rendered
// coordinates: the heading (or summary) occupies
// [headLine, headEnd], the foldable body (headEnd, end].
type foldable struct {
	key           string
	kind          foldKind
	level         int // heading level; governing level for paragraphs; 99 for details
	headLine      int
	headEnd       int
	end           int
	title         string
	defaultFolded bool
}

// folded reports the effective state: the reader's explicit
// state wins over the default (headings unfolded, details
// per its open attribute).
func (m *pagerModel) folded(f foldable) bool {
	if v, ok := m.foldState[f.key]; ok {
		return v
	}
	return f.defaultFolded
}

// buildFoldables derives the foldable regions from the
// canonical headings and the details and paragraph regions
// the render found. Heading keys are slug plus occurrence,
// so duplicate headings keep separate state; details and
// paragraph keys are index plus title text. A paragraph
// folds to its first line, hiding only its own remaining
// lines (v2.6.1); a one-line paragraph has nothing to hide
// and gets no stop.
func (m *pagerModel) buildFoldables(details, paragraphs []foldable) []foldable {
	nLines := strings.Count(m.canonContent, "\n") + 1
	var out []foldable
	slugCount := map[string]int{}
	// Slug per heading line, from the canonical anchors.
	slugByLine := map[int]string{}
	for slug, line := range m.canonAnchors {
		if cur, ok := slugByLine[line]; !ok || slug < cur {
			slugByLine[line] = slug
		}
	}
	for i, h := range m.canonToc {
		end := nLines - 1
		for _, h2 := range m.canonToc[i+1:] {
			if h2.level <= h.level {
				end = h2.line - 1
				break
			}
		}
		if end <= h.endLine {
			continue // an empty section has nothing to fold
		}
		slug := slugByLine[h.line]
		if slug == "" {
			slug = h.text
		}
		n := slugCount[slug]
		slugCount[slug]++
		out = append(out, foldable{
			key:      fmt.Sprintf("h:%s#%d", slug, n),
			kind:     foldHeading,
			level:    h.level,
			headLine: h.line,
			headEnd:  max(h.endLine, h.line),
			end:      end,
			title:    h.text,
		})
	}
	for i, d := range details {
		if d.end <= d.headEnd {
			continue
		}
		d.key = fmt.Sprintf("d:%d:%s", i, d.title)
		d.kind = foldDetails
		d.level = 99
		out = append(out, d)
	}
	headTaken := map[int]bool{}
	for _, f := range out {
		headTaken[f.headLine] = true
	}
	for i, p := range paragraphs {
		if headTaken[p.headLine] {
			continue // a heading or summary already stops here
		}
		if p.headEnd <= p.headLine {
			continue // one rendered line: nothing to hide
		}
		// Only the paragraph itself collapses (v2.6.1):
		// its first line is the head, its remaining lines
		// the body. Paragraphs below stay visible.
		p.key = fmt.Sprintf("p:%d:%s", i, p.title)
		p.kind = foldParagraph
		p.end = p.headEnd
		p.headEnd = p.headLine
		p.defaultFolded = false
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].headLine != out[j].headLine {
			return out[i].headLine < out[j].headLine
		}
		return out[i].end > out[j].end
	})
	return out
}

// hiddenCanonLines marks canonical lines hidden by a folded
// ancestor (or their own folded region's body).
func (m *pagerModel) hiddenCanonLines() []bool {
	n := strings.Count(m.canonContent, "\n") + 1
	hidden := make([]bool, n)
	for _, f := range m.foldables {
		if !m.folded(f) {
			continue
		}
		for ln := f.headEnd + 1; ln <= f.end && ln < n; ln++ {
			hidden[ln] = true
		}
	}
	return hidden
}

// applyFolds derives the display state from the canonical
// render and the fold state. It does not move the viewport
// or the selection; callers that toggle folds adjust those.
func (m *pagerModel) applyFolds() {
	canonLines := strings.Split(m.canonContent, "\n")
	plainLines := strings.Split(buildPlainMap(m.canonContent).plain, "\n")
	hidden := m.hiddenCanonLines()

	// Foldables by head line (a heading and a details region
	// can share a line only pathologically; first wins for
	// the indicator, both still fold).
	byHead := map[int][]foldable{}
	for _, f := range m.foldables {
		byHead[f.headLine] = append(byHead[f.headLine], f)
	}

	textWidth := m.textColumnWidth()

	var disp []string
	m.dispToCanon = nil
	m.dispKind = nil
	m.canonToDisp = make([]int, len(canonLines))
	for i := range m.canonToDisp {
		m.canonToDisp[i] = -1
	}
	m.lineShift = map[int]int{}
	var dispSrc []srcRange
	srcFor := func(canon int) srcRange {
		if canon >= 0 && canon < len(m.canonSrcMap) {
			return m.canonSrcMap[canon]
		}
		return srcRange{-1, -1}
	}
	emit := func(text string, canon int, kind dispLineKind, src srcRange) {
		if canon >= 0 && kind == dispCanon {
			m.canonToDisp[canon] = len(disp)
		}
		disp = append(disp, text)
		m.dispToCanon = append(m.dispToCanon, canon)
		m.dispKind = append(m.dispKind, kind)
		dispSrc = append(dispSrc, src)
	}

	// Folded regions by head-end line: the hidden-line
	// count and the separator line follow the head's last
	// line (a wrapped heading, a multi-line paragraph).
	byHeadEnd := map[int][]foldable{}
	for _, f := range m.foldables {
		if m.folded(f) {
			byHeadEnd[f.headEnd] = append(byHeadEnd[f.headEnd], f)
		}
	}

	// The in-page site-search panel (v2.9.8) stands above
	// the document's first line as chrome: it scrolls with
	// the page, and canonical mapping (anchors, TOC,
	// search, folds, source) shifts past it untouched.
	panelLines, panelStopLine, panelCStart, panelCEnd := m.siteSearchPanelLines(textWidth)
	for _, pl := range panelLines {
		emit(pl, -1, dispChrome, srcRange{-1, -1})
	}

	for i, line := range canonLines {
		if hidden[i] {
			continue
		}
		out := line
		if folds := byHead[i]; len(folds) > 0 {
			// Indicator cells: the two blank cells left of
			// the heading/summary/paragraph text when they
			// exist, else two inserted cells shifting the
			// line. Blank at rest; the glyph is painted
			// only while the walk selects the stop.
			plain := plainLines[i]
			first, _, ok := textExtent(plain)
			if !ok {
				first = m.textColumnLeft()
			}
			indCol := first - 2
			shift := 0
			if indCol < 0 || strings.TrimSpace(cellSlice(plain, indCol, first)) != "" {
				indCol = first
				shift = 2
				out = spliceCells(out, first, first, "  ")
			}
			m.lineShift[i] = shift
			m.indicatorCol = setIndicatorCol(m.indicatorCol, i, indCol)
			// A collapsed region's indicator is always
			// visible (Paulo Dec 16, 2026): the + glyph
			// shows at rest, not only under the walk.
			// Unfolded regions keep the hidden indicator.
			for _, f := range folds {
				if m.folded(f) {
					out = spliceCells(out, indCol, indCol+1, "+")
					break
				}
			}
		}
		headSrc := srcFor(i)
		ending := byHeadEnd[i]
		if len(ending) > 0 {
			f := ending[0]
			// Source copy of the folded head expands to the
			// whole region's source (design B2/Q8).
			if endSrc := srcFor(f.end); headSrc.lo >= 0 && endSrc.hi > headSrc.hi {
				headSrc.hi = endSrc.hi
			}
			// Hidden-line count, to the last non-blank
			// hidden line.
			last := f.headEnd
			for ln := f.headEnd + 1; ln <= f.end && ln < len(plainLines); ln++ {
				if strings.TrimSpace(plainLines[ln]) != "" {
					last = ln
				}
			}
			if count := last - f.headEnd; count > 0 {
				out = strings.TrimRight(out, " ") +
					fmt.Sprintf(" (%d lines)", count)
			}
		}
		emit(out, i, dispCanon, headSrc)
		if len(ending) > 0 {
			// Separator line below the collapsed region
			// (v2.5.1, replacing the v2.5.0 box).
			sep := strings.Repeat(" ", m.textColumnLeft()) +
				strings.Repeat("─", textWidth)
			emit(sep, i, dispSep, headSrc)
		}
	}
	m.cleanContent = strings.Join(disp, "\n")
	m.cleanLines = disp
	m.srcMap = dispSrc
	m.maxLineWidth = widestLineWidth(m.cleanContent)

	// Display links: visible canonical links remapped, fold
	// stops merged in by position.
	var links []docLink
	for _, l := range m.canonLinks {
		var frags []spanFrag
		for _, fr := range l.frags {
			if fr.line < 0 || fr.line >= len(m.canonToDisp) {
				continue
			}
			dl := m.canonToDisp[fr.line]
			if dl < 0 {
				continue
			}
			nf := fr
			nf.line = dl
			nf.cstart += m.lineShift[fr.line]
			nf.cend += m.lineShift[fr.line]
			frags = append(frags, nf)
		}
		if len(frags) == 0 {
			continue
		}
		nl := l
		nl.report = m.linkReport(nl)
		nl.frags = frags
		nl.line, nl.col = frags[0].line, frags[0].cstart
		links = append(links, nl)
	}
	// One plain map for every fold stop (v2.9.0): building
	// it per foldable was O(foldables × document).
	pm := buildPlainMap(m.cleanContent)
	dispPlainLines := strings.Split(pm.plain, "\n")
	lineStarts := make([]int, len(dispPlainLines))
	{
		off := 0
		for i, ln := range dispPlainLines {
			lineStarts[i] = off
			off += len(ln) + 1
		}
	}
	for _, f := range m.foldables {
		dl := -1
		if f.headLine < len(m.canonToDisp) {
			dl = m.canonToDisp[f.headLine]
		}
		if dl < 0 {
			continue // inside a folded ancestor: not walkable
		}
		col := m.indicatorCol[f.headLine]
		// Tree convention (v2.5.1): - unfolded (collapse),
		// + folded (expand).
		glyph := "-"
		if m.folded(f) {
			glyph = "+"
		}
		// Byte offsets of the indicator cell in the display
		// content, for the selected-glyph painting.
		b0 := lineStarts[dl] + cellOffset(dispPlainLines[dl], col)
		links = append(links, docLink{
			text:      f.title,
			kind:      kindFold,
			foldKey:   f.key,
			foldGlyph: glyph,
			frags: []spanFrag{{
				line: dl, cstart: col, cend: col + 1,
				start: pm.rawOfPlain[b0], end: pm.rawOfPlain[b0+1],
			}},
			line: dl,
			col:  col,
		})
	}
	if panelStopLine >= 0 && m.siteSearch != nil {
		links = append(links, docLink{
			text: "Site search",
			dest: m.siteSearch.Host,
			kind: kindSiteSearch,
			frags: []spanFrag{{
				line: panelStopLine, cstart: panelCStart, cend: panelCEnd,
			}},
			line: panelStopLine,
			col:  panelCStart,
		})
	}
	sort.SliceStable(links, func(i, j int) bool {
		if links[i].line != links[j].line {
			return links[i].line < links[j].line
		}
		return links[i].col < links[j].col
	})
	// Fragment byte offsets address the display content,
	// which differs from the canonical content the link map
	// was built against (separator lines, count suffixes,
	// indicator shifts): recompute them from the display
	// line and cell columns, or the underline/reverse
	// painting lands on stale offsets and a walked link —
	// a table cell's, say — shows no highlight (v2.6.1).
	{
		lineStart := lineStarts
		for li := range links {
			for fi := range links[li].frags {
				fr := &links[li].frags[fi]
				if fr.line < 0 || fr.line >= len(dispPlainLines) {
					continue
				}
				plain := dispPlainLines[fr.line]
				b0 := lineStart[fr.line] + cellOffset(plain, fr.cstart)
				b1 := lineStart[fr.line] + cellOffset(plain, fr.cend)
				if b0 >= 0 && b1 > b0 && b1 < len(pm.rawOfPlain) {
					fr.start = pm.rawOfPlain[b0]
					fr.end = pm.rawOfPlain[b1]
				}
			}
		}
	}
	m.links = links
	// Annotation occurrence stops ride in the link
	// list (design B29), rebuilt with the display.
	m.rebuildAnnotationLinks()

	// Display anchors: visible headings only.
	m.anchors = map[string]int{}
	for slug, line := range m.canonAnchors {
		if line >= 0 && line < len(m.canonToDisp) && m.canonToDisp[line] >= 0 {
			m.anchors[slug] = m.canonToDisp[line]
		}
	}

	// Display TOC: every heading, line remapped; a hidden
	// heading points at its folded ancestor's display line
	// and is marked hidden (skipped by current-section and
	// breadcrumb) and folded state shown with the minus.
	m.toc = make([]tocEntry, len(m.canonToc))
	for i, e := range m.canonToc {
		ne := e
		ne.canonLine = e.line
		ne.folded = false
		ne.hidden = false
		for _, f := range m.foldables {
			if f.kind == foldHeading && f.headLine == e.line && m.folded(f) {
				ne.folded = true
			}
		}
		if e.line < len(m.canonToDisp) && m.canonToDisp[e.line] >= 0 {
			ne.line = m.canonToDisp[e.line]
			if e.endLine < len(m.canonToDisp) && m.canonToDisp[e.endLine] >= 0 {
				ne.endLine = m.canonToDisp[e.endLine]
			} else {
				ne.endLine = ne.line
			}
		} else {
			ne.hidden = true
			ne.line = m.foldedAncestorDispLine(e.line)
			ne.endLine = ne.line
		}
		m.toc[i] = ne
	}

	m.remapSearchOccurrences()
}

// foldedAncestorDispLine is the display line of the folded
// region hiding canonLine, or 0.
func (m *pagerModel) foldedAncestorDispLine(canonLine int) int {
	best := 0
	bestHead := -1
	for _, f := range m.foldables {
		if m.folded(f) && f.headLine < canonLine && canonLine <= f.end &&
			f.headLine > bestHead {
			if f.headLine < len(m.canonToDisp) && m.canonToDisp[f.headLine] >= 0 {
				best = m.canonToDisp[f.headLine]
				bestHead = f.headLine
			}
		}
	}
	return best
}

type dispLineKind int

const (
	dispCanon dispLineKind = iota
	dispSep
	dispBlank
	// dispChrome is display-only chrome (the in-page
	// site-search panel, v2.9.8): no canonical line, no
	// source range, excluded from copy.
	dispChrome
)

func setIndicatorCol(m map[int]int, line, col int) map[int]int {
	if m == nil {
		m = map[int]int{}
	}
	m[line] = col
	return m
}

// foldableByKey finds a foldable by key.
func (m *pagerModel) foldableByKey(key string) (foldable, bool) {
	for _, f := range m.foldables {
		if f.key == key {
			return f, true
		}
	}
	return foldable{}, false
}

// selectedFold returns the foldable whose indicator is the
// walk selection, if any.
func (m *pagerModel) selectedFold() (foldable, bool) {
	if m.selIdx < 0 || m.selIdx >= len(m.links) {
		return foldable{}, false
	}
	l := m.links[m.selIdx]
	if l.kind != kindFold {
		return foldable{}, false
	}
	return m.foldableByKey(l.foldKey)
}

// setFolds applies fold-state changes, keeping the view
// anchored: the anchor foldable's head line stays at the
// same screen row, and the walk selection is restored by
// identity (fold key, or link destination and line).
func (m *pagerModel) setFolds(changes map[string]bool, anchorKey string) {
	if len(changes) == 0 {
		return
	}
	// Selection identity.
	selFoldKey := ""
	selDest := ""
	selCanonLine := -1
	if m.selIdx >= 0 && m.selIdx < len(m.links) {
		l := m.links[m.selIdx]
		if l.kind == kindFold {
			selFoldKey = l.foldKey
		} else {
			selDest = l.dest
			if l.line < len(m.dispToCanon) {
				selCanonLine = m.dispToCanon[l.line]
			}
		}
	}
	anchorDispBefore := -1
	if f, ok := m.foldableByKey(anchorKey); ok && f.headLine < len(m.canonToDisp) {
		anchorDispBefore = m.canonToDisp[f.headLine]
	}
	yoff := m.viewport.YOffset()

	if m.foldState == nil {
		m.foldState = map[string]bool{}
	}
	for k, v := range changes {
		m.foldState[k] = v
	}
	m.tsel = textSel{}
	m.applyFolds()

	// Restore selection by identity.
	m.selIdx = -1
	for i, l := range m.links {
		if selFoldKey != "" && l.kind == kindFold && l.foldKey == selFoldKey {
			m.selIdx = i
			break
		}
		if selDest != "" && l.kind != kindFold && l.dest == selDest &&
			l.line < len(m.dispToCanon) && m.dispToCanon[l.line] == selCanonLine {
			m.selIdx = i
			break
		}
	}
	if anchorDispBefore >= 0 {
		if f, ok := m.foldableByKey(anchorKey); ok && f.headLine < len(m.canonToDisp) {
			if after := m.canonToDisp[f.headLine]; after >= 0 {
				yoff += after - anchorDispBefore
			}
		}
	}
	m.refreshContent()
	m.viewport.SetYOffset(max(0, yoff))
	m.syncTocPanel()
	m.saveSession()
}

// toggleFold flips one foldable (Enter/click on its
// indicator). Inner folds keep their state.
func (m *pagerModel) toggleFold(key string) {
	if f, ok := m.foldableByKey(key); ok {
		m.setFolds(map[string]bool{key: !m.folded(f)}, key)
	}
}

// foldKeyAction implements the fold keys (design B2):
// x expands the selected section and every fold inside it;
// z collapses every fold below the selected heading — its
// descendant folds, not the section itself. E/C expand/
// collapse every fold in the document (v2.6.0; C took over
// the old Z, E the old X). X/Z expand/collapse all sections
// at the selected header level within the parent section
// only — at H2, all H2 sections under the same H1, not H2s
// under other H1s — without changing children's collapse
// status.
func (m *pagerModel) foldKeyAction(key string) bool {
	switch key {
	case "E", "C":
		changes := map[string]bool{}
		for _, f := range m.foldables {
			changes[f.key] = key == "C"
		}
		anchor := ""
		if f, ok := m.selectedFold(); ok {
			anchor = f.key
		}
		m.setFolds(changes, anchor)
		return true
	case "X", "Z":
		f, ok := m.selectedFold()
		if !ok || f.kind != foldHeading {
			// No heading indicator selected: act on the
			// heading governing the top of the view.
			f, ok = m.governingHeadingFold()
			if !ok {
				return false
			}
		}
		// Parent section: nearest preceding heading of a
		// higher level; its end bounds the sibling set.
		parentEnd := int(^uint(0) >> 1)
		for _, g := range m.foldables {
			if g.kind == foldHeading && g.level < f.level &&
				g.headLine < f.headLine && f.headLine <= g.end {
				if g.end < parentEnd {
					parentEnd = g.end
				}
			}
		}
		changes := map[string]bool{}
		for _, g := range m.foldables {
			if g.kind == foldHeading && g.level == f.level &&
				g.headLine <= parentEnd {
				// Same level and inside the parent: a
				// sibling. Headings before the parent
				// cannot share the level inside its
				// range unless the parent is the
				// document itself.
				if parentEnd == int(^uint(0)>>1) || g.headLine > parentStart(m, f) {
					changes[g.key] = key == "Z"
				}
			}
		}
		m.setFolds(changes, f.key)
		return true
	case "x", "z":
		f, ok := m.selectedFold()
		if !ok {
			return false
		}
		changes := map[string]bool{}
		for _, g := range m.foldables {
			inside := g.headLine > f.headLine && g.end <= f.end
			if key == "x" && (inside || g.key == f.key) {
				changes[g.key] = false
			}
			if key == "z" && inside {
				changes[g.key] = true
			}
		}
		m.setFolds(changes, f.key)
		return true
	}
	return false
}

// parentStart is the head line of f's parent heading, or -1
// when f is at the top level.
func parentStart(m *pagerModel, f foldable) int {
	start := -1
	bestLevel := -1
	for _, g := range m.foldables {
		if g.kind == foldHeading && g.level < f.level &&
			g.headLine < f.headLine && f.headLine <= g.end &&
			g.level > bestLevel {
			bestLevel = g.level
			start = g.headLine
		}
	}
	return start
}

// governingHeadingFold is the foldable heading governing the
// top visible line, for X/Z with no indicator selected.
func (m *pagerModel) governingHeadingFold() (foldable, bool) {
	top := m.viewport.YOffset()
	canon := -1
	if top >= 0 && top < len(m.dispToCanon) {
		canon = m.dispToCanon[top]
	}
	var best foldable
	found := false
	for _, f := range m.foldables {
		if f.kind != foldHeading {
			continue
		}
		if canon >= 0 && f.headLine <= canon && canon <= f.end {
			if !found || f.level > best.level {
				best, found = f, true
			}
		}
	}
	if found {
		return best, true
	}
	// Above the first heading: the first heading foldable.
	for _, f := range m.foldables {
		if f.kind == foldHeading {
			return f, true
		}
	}
	return foldable{}, false
}

// revealCanonLine unfolds every folded region whose body
// contains the canonical line (navigation always reveals,
// design B2/Q7), including the region whose head is the
// line itself: jumping to a folded heading opens it.
func (m *pagerModel) revealCanonLine(canonLine int) {
	changes := map[string]bool{}
	for _, f := range m.foldables {
		if m.folded(f) && f.headLine <= canonLine && canonLine <= f.end {
			changes[f.key] = false
		}
	}
	if len(changes) > 0 {
		m.setFolds(changes, "")
	}
}

// copyFolds returns a copy of a fold-state map for history
// entries.
func copyFolds(in map[string]bool) map[string]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// --- <details> preprocessing ---

// detailsRegionSrc is a details region in transformed-source
// coordinates, before rendering.
type detailsRegionSrc struct {
	summaryLine int // transformed line of the summary
	endLine     int // transformed line of the closing tag
	open        bool
	title       string
}

var (
	detailsOpenRe  = regexp.MustCompile(`(?i)<details(\s[^>]*)?>`)
	detailsCloseRe = regexp.MustCompile(`(?i)</details\s*>`)
	summaryRe      = regexp.MustCompile(`(?i)<summary(\s[^>]*)?>(.*?)</summary\s*>`)
	htmlTagRe      = regexp.MustCompile(`<[^>]+>`)
	listItemRe     = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])(\s+)`)
)

// listContentIndent is the indentation of a list item's
// content — where continuation paragraphs align — or "" when
// the line is not a list item.
func listContentIndent(line string) string {
	m := listItemRe.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return strings.Repeat(" ", len(m[0]))
}

// transformDetails rewrites <details> regions into ordinary
// Markdown — the summary as a bold paragraph, the body
// as-is — so glamour renders the body as Markdown instead
// of literal HTML. Block-level regions and inline regions
// alike (v2.5.1): a one-line
// `<details><summary>Answer</summary>…</details>` following
// a numbered question folds to its summary inside the list
// item, numbering intact. It returns the transformed
// source, a per-transformed-line map to original source
// ranges (for source copy), and the regions found. Details
// inside fenced code are left alone.
func transformDetails(src string) (string, []srcRange, []detailsRegionSrc) {
	if !strings.Contains(strings.ToLower(src), "<details") {
		return src, nil, nil
	}
	lines := strings.Split(src, "\n")
	var out []string
	var lineMap []srcRange
	var regions []detailsRegionSrc
	type openRegion struct {
		idx    int // index into regions
		indent string
	}
	var stack []openRegion
	emit := func(s string, origLo, origHi int) int {
		out = append(out, s)
		lineMap = append(lineMap, srcRange{origLo, origHi})
		return len(out) - 1
	}
	emitBlank := func(orig int) {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			emit("", orig, orig)
		}
	}
	// indentBody aligns a body line under the region's
	// indent when it does not already carry it, so an
	// unindented body stays inside its list item.
	indentBody := func(s, indent string) string {
		if indent == "" || strings.TrimSpace(s) == "" ||
			strings.HasPrefix(s, indent) {
			return s
		}
		return indent + strings.TrimLeft(s, " ")
	}

	// List context of the previous original line, for a
	// region that starts right after a list item with no
	// blank line between: it belongs to that item.
	prevNonBlank := ""
	blankSincePrev := true

	// process handles one original line's content, which
	// may hold a whole region, an opening, a closing, or
	// several regions in sequence. It returns how many
	// following original lines it consumed (a summary
	// looked ahead to).
	var process func(content string, orig int) int
	process = func(content string, orig int) int {
		consumed := 0
		for {
			openLoc := detailsOpenRe.FindStringIndex(content)
			closeLoc := detailsCloseRe.FindStringIndex(content)
			// A closing tag before any opening closes the
			// innermost region; text before it is body,
			// text after it is processed afresh.
			if len(stack) > 0 && closeLoc != nil &&
				(openLoc == nil || closeLoc[0] < openLoc[0]) {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if before := strings.TrimSpace(content[:closeLoc[0]]); before != "" {
					emit(indentBody(before, top.indent), orig, orig)
				}
				emitBlank(orig)
				regions[top.idx].endLine = emit("", orig, orig)
				content = content[closeLoc[1]:]
				if strings.TrimSpace(content) == "" {
					return consumed
				}
				// A suffix sharing the closing line: a new
				// paragraph at the parent indent, unless it
				// opens another region or is a list item.
				if detailsOpenRe.MatchString(content) ||
					listItemRe.MatchString(content) {
					continue
				}
				indent := ""
				if len(stack) > 0 {
					indent = stack[len(stack)-1].indent
				}
				emit(indentBody(strings.TrimSpace(content), indent), orig, orig)
				return consumed
			}
			if openLoc == nil {
				// Ordinary line; inside a region it is body.
				if len(stack) > 0 {
					content = indentBody(content, stack[len(stack)-1].indent)
				}
				emit(content, orig, orig)
				return consumed
			}
			// An opening tag. The prefix before it is
			// emitted as its own line; the region's indent
			// follows the prefix's list context, else the
			// previous line's, else the line's own indent.
			prefix := content[:openLoc[0]]
			attrs := detailsOpenRe.FindStringSubmatch(content[openLoc[0]:openLoc[1]])[1]
			open := regexp.MustCompile(`(?i)\bopen\b`).MatchString(attrs)
			rest := content[openLoc[1]:]
			indent := ""
			switch {
			case strings.TrimSpace(prefix) != "":
				emit(strings.TrimRight(prefix, " "), orig, orig)
				if li := listContentIndent(prefix); li != "" {
					indent = li
				} else {
					indent = prefix[:len(prefix)-len(strings.TrimLeft(prefix, " "))]
				}
			case len(stack) > 0:
				indent = stack[len(stack)-1].indent
				if li := listContentIndent(prevNonBlank); li != "" && !blankSincePrev {
					indent = li
				}
			case !blankSincePrev && listContentIndent(prevNonBlank) != "":
				indent = listContentIndent(prevNonBlank)
			default:
				indent = prefix // the line's own leading spaces
			}
			// Summary on the same line, or on following
			// lines when the rest is blank.
			title := ""
			summaryOrig := orig
			if sm := summaryRe.FindStringSubmatch(rest); sm != nil {
				title = strings.TrimSpace(htmlTagRe.ReplaceAllString(sm[2], ""))
				rest = summaryRe.ReplaceAllString(rest, "")
			} else if strings.TrimSpace(rest) == "" {
				for j := orig + 1; j < len(lines) && j <= orig+3; j++ {
					if sm := summaryRe.FindStringSubmatch(lines[j]); sm != nil {
						title = strings.TrimSpace(htmlTagRe.ReplaceAllString(sm[2], ""))
						summaryOrig = j
						consumed = j - orig
						break
					}
					if strings.TrimSpace(lines[j]) != "" {
						break
					}
				}
			}
			if title == "" {
				title = "Details"
			}
			emitBlank(orig)
			summaryLine := emit(indent+"**"+title+"**", orig, summaryOrig)
			emit("", summaryOrig, summaryOrig)
			regions = append(regions, detailsRegionSrc{
				summaryLine: summaryLine, open: open, title: title,
			})
			stack = append(stack, openRegion{idx: len(regions) - 1, indent: indent})
			content = strings.TrimSpace(rest)
			if content == "" {
				return consumed
			}
			// Body text sharing the opening line, possibly
			// with the closing tag: loop to handle it.
		}
	}

	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if fence, _, ok := parseFenceOpen(line); ok && !inFence {
			inFence, fenceChar, fenceLen = true, fence[0], len(fence)
			emit(line, i, i)
			continue
		}
		if inFence {
			emit(line, i, i)
			if isFenceClose(line, strings.Repeat(string(fenceChar), fenceLen)) {
				inFence = false
			}
			continue
		}
		i += process(line, i)
		if strings.TrimSpace(line) == "" {
			blankSincePrev = true
		} else {
			prevNonBlank = line
			blankSincePrev = false
		}
	}
	// Unclosed regions run to the end.
	for _, top := range stack {
		regions[top.idx].endLine = len(out) - 1
	}
	return strings.Join(out, "\n"), lineMap, regions
}

// detailsFoldables maps transformed-source regions to
// canonical rendered coordinates through the source map
// (which at this point maps rendered lines to transformed
// source lines).
func detailsFoldables(regions []detailsRegionSrc, srcMap []srcRange) []foldable {
	var out []foldable
	prevHead := -1
	for _, r := range regions {
		head, end := -1, -1
		for ln, sr := range srcMap {
			if sr.lo < 0 || ln <= prevHead {
				continue
			}
			if head < 0 && sr.lo <= r.summaryLine && r.summaryLine <= sr.hi {
				head = ln
			}
			if head >= 0 && sr.lo <= r.endLine {
				end = ln
			}
		}
		if head >= 0 {
			prevHead = head
		}
		if head < 0 || end <= head {
			continue
		}
		out = append(out, foldable{
			kind:          foldDetails,
			headLine:      head,
			headEnd:       head,
			end:           end,
			title:         r.title,
			defaultFolded: !r.open,
		})
	}
	return out
}

// paragraphFoldables maps top-level paragraphs to canonical
// rendered coordinates. Paragraph source lines are in
// substituted coordinates (mermaid art in place); subst maps
// them to transformed lines, and srcMap — still addressing
// transformed lines at this point — maps rendered lines
// back to them. The section end is computed in
// buildFoldables, which knows the headings.
func paragraphFoldables(paras []paraInfo, subst []srcRange, srcMap []srcRange) []foldable {
	var out []foldable
	prevHead := -1
	for _, p := range paras {
		lo, hi := p.lo, p.hi
		if lo >= 0 && lo < len(subst) && subst[lo].lo >= 0 {
			lo = subst[lo].lo
		}
		if hi >= 0 && hi < len(subst) && subst[hi].hi >= 0 {
			hi = subst[hi].hi
		}
		head, headEnd := -1, -1
		for ln, sr := range srcMap {
			if sr.lo < 0 || ln < prevHead {
				continue
			}
			if head < 0 && sr.lo <= hi && lo <= sr.hi {
				head = ln
			}
			if head >= 0 && sr.lo <= hi && lo <= sr.hi {
				headEnd = ln
			}
		}
		if head < 0 {
			continue
		}
		prevHead = head
		out = append(out, foldable{
			kind:     foldParagraph,
			level:    p.level,
			headLine: head,
			headEnd:  headEnd,
			title:    p.title,
		})
	}
	return out
}
