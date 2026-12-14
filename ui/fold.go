package ui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	runewidth "github.com/mattn/go-runewidth"
)

// Collapsible sections (design B2, settled Dec 14, 2026):
// every heading is foldable — its section, everything up to
// the next heading of the same or higher level, folds down
// to the heading line — and <details>/<summary> regions fold
// the same way, to their summary line. The fold indicator is
// hidden at rest and is a stop in the navigation walk:
// walking onto it shows it in reverse video, Enter toggles.
// x expands all folds inside the selected section, z
// collapses all folds below it; X/Z expand/collapse every
// fold in the document. A folded heading section (not a
// details region) is boxed, with the hidden-line count on
// the heading. Navigation into folded content reveals it.
// Copying a selection that covers a collapsed section copies
// its full contents.
//
// Implementation: the canonical render always holds the full
// document (canonContent and friends); applyFolds derives
// the display content — hidden lines removed, indicator
// cells spliced in, folded headings boxed — and remaps
// links, anchors, TOC entries, the source map and search
// occurrences into display coordinates. Fold stops ride in
// m.links as kindFold entries, so the positional walk,
// pruning and click handling treat them as link stops.

type foldKind int

const (
	foldHeading foldKind = iota
	foldDetails
)

// foldable is one foldable region in canonical rendered
// coordinates: the heading (or summary) occupies
// [headLine, headEnd], the foldable body (headEnd, end].
type foldable struct {
	key           string
	kind          foldKind
	level         int // heading level; 99 for details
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
// canonical headings and the details regions the render
// found. Heading keys are slug plus occurrence, so duplicate
// headings keep separate state; details keys are index plus
// summary text.
func (m *pagerModel) buildFoldables(details []foldable) []foldable {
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

	textWidth := int(m.common.cfg.GlamourMaxWidth) //nolint:gosec
	if vw := m.viewport.Width(); vw > 0 && textWidth > vw {
		textWidth = vw
	}
	if textWidth < 10 {
		textWidth = 10
	}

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

	for i, line := range canonLines {
		if hidden[i] {
			continue
		}
		folds := byHead[i]
		if len(folds) == 0 {
			emit(line, i, dispCanon, srcFor(i))
			continue
		}
		f := folds[0]
		isFolded := m.folded(f)
		// Indicator cells: the two blank cells left of the
		// heading/summary text when they exist, else two
		// inserted cells shifting the line.
		plain := plainLines[i]
		first, _, ok := textExtent(plain)
		if !ok {
			first = m.margin
		}
		indCol := first - 2
		shift := 0
		// The indicator cells are blank at rest; the glyph
		// is painted only while the walk selects the stop.
		out := line
		if indCol >= 0 && strings.TrimSpace(cellSlice(plain, indCol, first)) == "" {
			// Blank cells already there: nothing to splice.
		} else {
			indCol = first
			shift = 2
			out = spliceCells(out, first, first, "  ")
		}
		m.lineShift[i] = shift
		m.indicatorCol = setIndicatorCol(m.indicatorCol, i, indCol)

		headSrc := srcFor(i)
		if isFolded {
			// Source copy of the folded head expands to the
			// whole section's source (design B2/Q8).
			if endSrc := srcFor(f.end); headSrc.lo >= 0 && endSrc.hi > headSrc.hi {
				headSrc.hi = endSrc.hi
			}
			hiddenCount := 0
			for ln := f.headEnd + 1; ln <= f.end; ln++ {
				if strings.TrimSpace(plainLines[ln]) != "" {
					hiddenCount++
				}
			}
			// Trim trailing blanks from the count's span by
			// counting only up to the last non-blank line.
			_ = hiddenCount
			count := 0
			last := f.headEnd
			for ln := f.headEnd + 1; ln <= f.end; ln++ {
				if strings.TrimSpace(plainLines[ln]) != "" {
					last = ln
				}
			}
			count = last - f.headEnd
			if count > 0 {
				out = strings.TrimRight(out, " ") +
					fmt.Sprintf(" (%d lines)", count)
			}
		}

		boxed := isFolded && f.kind == foldHeading
		if boxed {
			left := m.margin
			right := left + textWidth - 1
			if w := runewidth.StringWidth(buildPlainMap(out).plain); w+1 > right {
				right = w + 1
			}
			top := strings.Repeat(" ", left) + "╭" +
				strings.Repeat("─", max(0, right-left-1)) + "╮"
			bottom := strings.Repeat(" ", left) + "╰" +
				strings.Repeat("─", max(0, right-left-1)) + "╯"
			emit(top, i, dispBox, headSrc)
			// Side borders: left at the margin, right at the
			// box edge, padding the line out to it.
			if pw := runewidth.StringWidth(buildPlainMap(out).plain); pw < right {
				out += strings.Repeat(" ", right-pw)
			}
			out = replaceCells(out, left, left+1, "│")
			out = replaceCells(out, right, right+1, "│")
			emit(out, i, dispCanon, headSrc)
			// Wrapped heading continuation lines stay inside
			// the box; they are emitted by the main loop, so
			// only single-line headings box cleanly — a
			// wrapped heading's box bottom follows its last
			// line via the pending flag below.
			if f.headEnd == i {
				emit(bottom, i, dispBox, headSrc)
			} else {
				m.pendingBoxBottom = &pendingBox{afterCanon: f.headEnd, text: bottom, src: headSrc}
			}
		} else {
			emit(out, i, dispCanon, headSrc)
		}
		// A blank separator after a folded region whose next
		// visible line is not blank, so the box/summary does
		// not sit flush against what follows.
		if isFolded {
			next := -1
			for ln := f.end + 1; ln < len(canonLines); ln++ {
				if !hidden[ln] {
					next = ln
					break
				}
			}
			if next >= 0 && strings.TrimSpace(plainLines[next]) != "" {
				emit("", -1, dispBlank, headSrc)
			}
		}
		if m.pendingBoxBottom != nil && m.pendingBoxBottom.afterCanon == i {
			emit(m.pendingBoxBottom.text, i, dispBox, m.pendingBoxBottom.src)
			m.pendingBoxBottom = nil
		}
	}
	m.cleanContent = strings.Join(disp, "\n")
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
		nl.frags = frags
		nl.line, nl.col = frags[0].line, frags[0].cstart
		links = append(links, nl)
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
		glyph := "▾"
		if m.folded(f) {
			glyph = "▸"
		}
		// Byte offsets of the indicator cell in the display
		// content, for the selected-glyph painting.
		pm := buildPlainMap(m.cleanContent)
		dispPlainLines := strings.Split(pm.plain, "\n")
		lineStart := 0
		for ln := 0; ln < dl && ln < len(dispPlainLines); ln++ {
			lineStart += len(dispPlainLines[ln]) + 1
		}
		b0 := lineStart + cellOffset(dispPlainLines[dl], col)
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
	sort.SliceStable(links, func(i, j int) bool {
		if links[i].line != links[j].line {
			return links[i].line < links[j].line
		}
		return links[i].col < links[j].col
	})
	m.links = links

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
	dispBox
	dispBlank
)

type pendingBox struct {
	afterCanon int
	text       string
	src        srcRange
}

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

// foldKeyAction implements x/z on the selected indicator
// and X/Z anywhere (design B2). x expands the selected
// section and every fold inside it; z collapses every fold
// below the selected heading — its descendant folds, not
// the section itself. X expands all document folds; Z
// collapses all.
func (m *pagerModel) foldKeyAction(key string) bool {
	switch key {
	case "X", "Z":
		changes := map[string]bool{}
		for _, f := range m.foldables {
			changes[f.key] = key == "Z"
		}
		anchor := ""
		if f, ok := m.selectedFold(); ok {
			anchor = f.key
		}
		m.setFolds(changes, anchor)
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
	detailsOpenRe  = regexp.MustCompile(`(?i)^\s*<details(\s[^>]*)?>\s*(.*)$`)
	detailsCloseRe = regexp.MustCompile(`(?i)^\s*</details\s*>\s*$`)
	summaryRe      = regexp.MustCompile(`(?i)<summary(\s[^>]*)?>(.*?)</summary\s*>`)
	htmlTagRe      = regexp.MustCompile(`<[^>]+>`)
)

// transformDetails rewrites block-level <details> regions
// into ordinary Markdown — the summary as a bold paragraph,
// the body as-is — so glamour renders the body as Markdown
// instead of literal HTML. It returns the transformed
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
		idx         int // index into regions
		summaryLine int
	}
	var stack []openRegion
	emit := func(s string, origLo, origHi int) int {
		out = append(out, s)
		lineMap = append(lineMap, srcRange{origLo, origHi})
		return len(out) - 1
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
		if m := detailsOpenRe.FindStringSubmatch(line); m != nil {
			open := regexp.MustCompile(`(?i)\bopen\b`).MatchString(m[1])
			rest := m[2]
			// Summary on the same line, or on following lines.
			title := ""
			summaryOrig := i
			bodyStart := i + 1
			if sm := summaryRe.FindStringSubmatch(rest); sm != nil {
				title = strings.TrimSpace(htmlTagRe.ReplaceAllString(sm[2], ""))
				rest = strings.TrimSpace(summaryRe.ReplaceAllString(rest, ""))
			} else {
				// Look ahead a few lines for <summary>.
				for j := i + 1; j < len(lines) && j <= i+3; j++ {
					if sm := summaryRe.FindStringSubmatch(lines[j]); sm != nil {
						title = strings.TrimSpace(htmlTagRe.ReplaceAllString(sm[2], ""))
						summaryOrig = j
						bodyStart = j + 1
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
			emit("", i, i)
			summaryLine := emit("**"+title+"**", i, summaryOrig)
			emit("", summaryOrig, summaryOrig)
			regions = append(regions, detailsRegionSrc{
				summaryLine: summaryLine, open: open, title: title,
			})
			stack = append(stack, openRegion{idx: len(regions) - 1, summaryLine: summaryLine})
			if rest != "" {
				// Body text sharing the opening line.
				emit(rest, i, i)
			}
			i = bodyStart - 1
			continue
		}
		if detailsCloseRe.MatchString(line) && len(stack) > 0 {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			emit("", i, i)
			end := emit("", i, i)
			regions[top.idx].endLine = end
			continue
		}
		emit(line, i, i)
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
	for _, r := range regions {
		head, end := -1, -1
		for ln, sr := range srcMap {
			if sr.lo < 0 {
				continue
			}
			if head < 0 && sr.lo <= r.summaryLine && r.summaryLine <= sr.hi {
				head = ln
			}
			if sr.lo <= r.endLine {
				end = ln
			}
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
