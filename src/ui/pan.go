package ui

import (
	"strings"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/muesli/reflow/ansi"
)

// Horizontal panning of the whole text area (design B9), on the
// `less -S` model: the pager keeps one horizontal offset per
// document, applied to every rendered line at display time in
// refreshContent. Lines are never wrapped by the pager; a line
// wider than the viewport is clipped at its right edge, and the
// offset shifts the visible window over the line's full extent.
// The canonical content (cleanContent) always holds the full,
// unclipped lines, so link fragments, text selection and copying
// address true positions; only the string handed to the viewport
// is shifted and clipped.
//
// The offset is remembered per document: it rides the history
// entry and the saved session (design B11), and a newly opened
// document starts at zero.

// panConfig is the resolved B9 configuration: the pan step and
// the two overflow indicators.
type panConfig struct {
	step int
	indL string
	indR string
}

// panCfg resolves the B9 configuration. The step defaults to 8
// when unset or below 1. The indicators are taken as configured:
// main wires them from viper, whose defaults are " >" and "< ",
// and an explicitly empty configured value disables that side.
func (m *pagerModel) panCfg() panConfig {
	cfg := panConfig{step: 8}
	if m.common != nil {
		if m.common.cfg.PanStep > 0 {
			cfg.step = m.common.cfg.PanStep
		}
		cfg.indL = m.common.cfg.PanIndicatorLeft
		cfg.indR = m.common.cfg.PanIndicatorRight
	}
	return cfg
}

// maxHoff is the largest useful horizontal offset: how far the
// widest line extends past the viewport's right edge.
func (m *pagerModel) maxHoff() int {
	vw := m.viewport.Width()
	if vw <= 0 || m.maxLineWidth <= vw {
		return 0
	}
	return m.maxLineWidth - vw
}

// clampHoff keeps the offset within [0, maxHoff].
func (m *pagerModel) clampHoff() {
	if m.hoff < 0 {
		m.hoff = 0
	}
	if mh := m.maxHoff(); m.hoff > mh {
		m.hoff = mh
	}
}

// panBy moves the horizontal offset by delta columns (positive
// pans right, revealing more of each line's right side), clamped
// to the useful range. It reports whether the offset changed; a
// change repaints, and a manual pan that moves the selected link
// entirely out of the horizontal window clears the selection —
// the horizontal mirror of pruneSelection's vertical rule.
func (m *pagerModel) panBy(delta int) bool {
	old := m.hoff
	m.hoff += delta
	m.clampHoff()
	if m.hoff == old {
		return false
	}
	m.pruneSelectionX()
	m.refreshContent()
	return true
}

// panStep moves the offset by one configured step in dir
// (dirRight pans right, dirLeft pans left).
func (m *pagerModel) panStep(dir linkDir) bool {
	step := m.panCfg().step
	if dir == dirLeft {
		step = -step
	}
	return m.panBy(step)
}

// linkVisibleX reports whether any fragment of the link at idx
// intersects the horizontal window [hoff, hoff+viewportWidth).
// The window's left edge starts past the table-of-contents
// panel's occlusion (design B1): a fragment under the panel is
// not visible, however the pan offset sits.
func (m *pagerModel) linkVisibleX(idx int) bool {
	if idx < 0 || idx >= len(m.links) {
		return false
	}
	vw := m.viewport.Width()
	if vw <= 0 {
		return true
	}
	for _, f := range m.links[idx].frags {
		if f.cend > m.hoff+m.tocOcclusion() && f.cstart < m.hoff+vw {
			return true
		}
	}
	return false
}

// pruneSelectionX clears the selection when no fragment of the
// selected link intersects the horizontal window.
func (m *pagerModel) pruneSelectionX() {
	if m.selIdx >= 0 && !m.linkVisibleX(m.selIdx) {
		m.selIdx = -1
	}
}

// ensureSelectionVisibleX pans the minimum amount that brings
// the selected link's nearest fragment into the horizontal
// window, after a link move selected it. A fragment wider than
// the window is aligned to its start.
func (m *pagerModel) ensureSelectionVisibleX() {
	if m.selIdx < 0 || m.selIdx >= len(m.links) || m.linkVisibleX(m.selIdx) {
		return
	}
	vw := m.viewport.Width()
	if vw <= 0 {
		return
	}
	// The window's visible left edge: the pan offset plus the
	// table-of-contents panel's occlusion (design B1).
	left := m.hoff + m.tocOcclusion()
	// The fragment nearest the window decides the target offset.
	best, bestDist := -1, 0
	for i, f := range m.links[m.selIdx].frags {
		d := 0
		switch {
		case f.cend <= left:
			d = left - f.cend
		case f.cstart >= m.hoff+vw:
			d = f.cstart - (m.hoff + vw)
		}
		if best < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	if best < 0 {
		return
	}
	f := m.links[m.selIdx].frags[best]
	cfg := m.panCfg()
	indLW := runewidth.StringWidth(cfg.indL)
	indRW := runewidth.StringWidth(cfg.indR)
	switch {
	case f.cend-f.cstart >= vw:
		// Wider than the window: align to its start, at the
		// window's visible left edge.
		m.hoff = max(0, f.cstart-m.tocOcclusion())
	case f.cstart < left:
		m.hoff = f.cstart - m.tocOcclusion()
		// A line cut at the left edge carries the left
		// indicator over the window's first cells; leave it
		// room when the fragment still fits with it. Under a
		// panel the indicator is hidden behind the panel, so
		// no headroom is needed for it.
		if indLW > 0 && m.tocOcclusion() == 0 && f.cend-f.cstart+indLW <= vw {
			m.hoff = max(0, f.cstart-indLW)
		}
	case f.cend > m.hoff+vw:
		m.hoff = f.cend - vw
		// Same for the right indicator.
		if indRW > 0 && f.cend-f.cstart+indRW <= vw {
			m.hoff += indRW
		}
	}
	m.clampHoff()
}

// applyPan shifts the styled content by the horizontal offset
// and clips it to the viewport width, drawing the overflow
// indicators. It is the last step before the content reaches
// the viewport; with no offset and no overflowing line it
// returns the content unchanged.
func (m *pagerModel) applyPan(s string) string {
	vw := m.viewport.Width()
	if vw <= 0 {
		return s
	}
	// Fast path (v2.9.0): unpanned and nothing wider than
	// the viewport — the per-line width scan over a
	// book-size document cost tens of milliseconds a frame.
	if m.hoff == 0 && m.maxLineWidth > 0 && m.maxLineWidth <= vw {
		return s
	}
	cfg := m.panCfg()
	// The left indicator paints at the visible left edge
	// of the text area (v2.9.9): right of the navbar
	// panel/strip that composites over the window's first
	// cells, where the marker used to hide. Source view
	// has no panel, so its edge is the window's.
	leftCol := 0
	if !m.sourceView {
		leftCol = m.tocOcclusion()
	}
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = panLineAt(ln, m.hoff, vw, cfg.indL, cfg.indR, leftCol)
	}
	return strings.Join(lines, "\n")
}

// panLine renders one line through the horizontal window: the
// line's cells [hoff, hoff+width) are kept, escape sequences
// preceding the cut are replayed in order so the SGR and OSC 8
// state at the cut point survives, and the overflow indicators
// overwrite the edge cells of lines that continue past an edge.
//
// A line counts as cut on the left only when a glyph falls
// left of the visible edge — content actually lost, not
// merely a shifted margin (Paulo's Q3 correction; the
// visible edge is hoff+leftCol, v2.9.9). A line
// counts as overflowing on the right when its full width
// extends past the window's right edge.
func panLine(line string, hoff, width int, indL, indR string) string {
	return panLineAt(line, hoff, width, indL, indR, 0)
}

// panLineAt is panLine with the left indicator painted at
// screen column leftCol — the visible left edge of the
// text area, past the navbar's occlusion (v2.9.9) —
// instead of the window's first cell.
func panLineAt(line string, hoff, width int, indL, indR string, leftCol int) string {
	if width <= 0 {
		return line
	}
	if hoff == 0 && ansi.PrintableRuneWidth(line) <= width {
		return line
	}
	pm := buildPlainMap(line)
	plain := pm.plain
	total := runewidth.StringWidth(plain)

	startByte := cellOffset(plain, hoff)
	endByte := cellOffset(plain, hoff+width)
	cutRaw := pm.rawOfPlain[startByte]
	endRaw := pm.rawOfPlain[endByte]
	shifted := escapesBefore(line, cutRaw) + line[cutRaw:endRaw] + escapesAt(line, endRaw)
	if endByte < len(plain) && strings.Contains(line[:endRaw], "\x1b") {
		// The window cut the line's tail, so the closers its
		// styling relied on (resets, the hyperlink close) fell
		// outside it: close the state the cut replayed, or it
		// bleeds past the line's end.
		shifted += "\x1b]8;;\x1b\\\x1b[0m"
	}

	// The right indicator replaces the window's last cells on a
	// line that continues past the right edge.
	if indR != "" && total > hoff+width {
		if w := runewidth.StringWidth(indR); w > 0 {
			visW := runewidth.StringWidth(plain[startByte:endByte])
			shifted = replaceCells(shifted, visW-w, visW, indR)
		}
	}
	// The left indicator replaces the visible left edge's
	// cells on a line whose content the pan actually cut
	// there (v2.9.9): a glyph sits left of the visible
	// edge (hoff+leftCol in content cells) and some of
	// the line still shows at or past the marker column.
	// A line panned wholly out of view, or one whose
	// glyphs all survive, carries no marker — the mirror
	// of the right indicator's overflow rule.
	if indL != "" && hoff > 0 {
		blanks := leadingBlanks(plain)
		visW := runewidth.StringWidth(plain[startByte:endByte])
		if blanks < total && blanks < hoff+leftCol && total > hoff+leftCol && visW > leftCol {
			if w := runewidth.StringWidth(indL); w > 0 && leftCol+w <= visW {
				shifted = replaceCells(shifted, leftCol, leftCol+w, indL)
			}
		}
	}
	return shifted
}

// widestLineWidth returns the plain width, in cells, of the
// widest line in a rendered document.
func widestLineWidth(s string) int {
	pm := buildPlainMap(s)
	w := 0
	for _, ln := range strings.Split(pm.plain, "\n") {
		if lw := runewidth.StringWidth(ln); lw > w {
			w = lw
		}
	}
	return w
}

// leadingBlanks returns the width in cells of a plain line's
// leading run of spaces.
func leadingBlanks(plain string) int {
	w := 0
	for _, r := range plain {
		if r != ' ' {
			break
		}
		w += runewidth.RuneWidth(r)
	}
	return w
}

// replaceCells replaces the visible cells [start, end) of a
// styled line with text. Plain bytes map one-to-one onto raw
// bytes in the plain map, so the replaced raw span runs from
// the first replaced plain byte to just past the last one:
// escape sequences before, between and after the replaced
// cells — the styling of what follows and any trailing
// resets — are all kept.
func replaceCells(line string, start, end int, text string) string {
	pm := buildPlainMap(line)
	if start < 0 {
		start = 0
	}
	loByte := cellOffset(pm.plain, start)
	hiByte := cellOffset(pm.plain, end)
	if hiByte < loByte {
		return line
	}
	lo := pm.rawOfPlain[loByte]
	hi := lo
	if hiByte > loByte {
		hi = pm.rawOfPlain[hiByte-1] + 1
	}
	return line[:lo] + text + line[hi:]
}

// escapesBefore returns the concatenation of the escape
// sequences in line[:cut], in order. Replaying them reproduces
// the escape state at the cut point, which is always a plain
// byte boundary, so no sequence straddles it.
func escapesBefore(line string, cut int) string {
	if cut <= 0 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < cut; {
		if line[i] == 0x1b {
			end := escapeSeqEnd(line, i)
			if end > cut || end <= i {
				break
			}
			b.WriteString(line[i:end])
			i = end
			continue
		}
		i++
	}
	return b.String()
}

// escapesAt returns the escape sequences starting exactly at
// offset from in line — the resets that close a clipped line.
func escapesAt(line string, from int) string {
	var b strings.Builder
	for from < len(line) && line[from] == 0x1b {
		end := escapeSeqEnd(line, from)
		if end <= from {
			break
		}
		b.WriteString(line[from:end])
		from = end
	}
	return b.String()
}
