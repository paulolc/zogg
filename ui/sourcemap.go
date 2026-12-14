package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/muesli/termenv"
)

// Source copy (design B10, settled Dec 12, 2026): selecting in
// the rendered view and releasing with Shift held — or pressing
// `Y` with a selection active — copies the Markdown source the
// selection came from, instead of the rendered text. Gesture
// and visuals are exactly the ordinary selection's; only the
// copy form changes, and the status bar confirms
// `copied N source lines`.
//
// The mapping is structural, whole-source-line granularity.
// The renderer knows each segment's source line range and its
// rendered line range; within a prose segment, rendered words
// are aligned monotonically to source words, so each rendered
// line learns the source lines its words came from. A
// selection expands to the union of the source ranges it
// touches: fenced blocks (code and mermaid art alike) expand
// to the whole fence, table body rows map one-to-one (rows
// only, no header prepended), generated lines (table borders,
// blank spacing) attach to their neighbours, headings map to
// their `#` line in original case, links to their whole
// source line with the destination. All source, nothing
// rendered; with block expansion nothing selectable is
// unmappable, and rendered text is never substituted.

// srcRange is an inclusive source line range.
type srcRange struct{ lo, hi int }

// renderedSegment is one render segment's coordinates: the
// substituted-source lines it came from and the rendered lines
// it produced (renLo < 0 when it rendered to nothing).
type renderedSegment struct {
	code         bool
	srcLo, srcHi int
	renLo, renHi int
	// prefixTrim: centring-margin cells this segment's
	// lines omit (wide tables, v2.4.7).
	prefixTrim int
}

// buildSourceMap maps every rendered line to the original
// source line range it came from. rendered is the final
// content (plain-mapped here); segs are the render segments in
// substituted-source coordinates; subst maps substituted lines
// to original ranges; substLines are the substituted source
// lines the alignment reads.
func buildSourceMap(rendered string, segs []renderedSegment, subst []srcRange, substLines []string) []srcRange {
	plainLines := strings.Split(buildPlainMap(rendered).plain, "\n")
	out := make([]srcRange, len(plainLines))
	for i := range out {
		out[i] = srcRange{-1, -1}
	}
	toOrig := func(subLo, subHi int) srcRange {
		if subLo < 0 || subLo >= len(subst) {
			return srcRange{-1, -1}
		}
		if subHi >= len(subst) {
			subHi = len(subst) - 1
		}
		if subHi < subLo {
			subHi = subLo
		}
		return srcRange{subst[subLo].lo, subst[subHi].hi}
	}
	for _, seg := range segs {
		if seg.renLo < 0 {
			continue
		}
		renHi := min(seg.renHi, len(plainLines)-1)
		if seg.code {
			// A fenced block expands whole: every rendered
			// line of it maps to the entire fence.
			r := toOrig(seg.srcLo, seg.srcHi)
			for ln := seg.renLo; ln <= renHi; ln++ {
				out[ln] = r
			}
			continue
		}
		alignSegment(out, plainLines, seg, substLines, toOrig)
	}
	// Lines no segment claimed (the joining blanks, margins of
	// the combined output) attach to their neighbours: the gap
	// between the source ranges above and below.
	fillUnmapped(out)
	return out
}

// wordTok is one alignment token: a lowercased word and the
// line it sits on.
type wordTok struct {
	word string
	line int
}

func tokenizeWords(lines []string, lo, hi int) []wordTok {
	var toks []wordTok
	for ln := lo; ln <= hi && ln < len(lines); ln++ {
		if ln < 0 {
			continue
		}
		var cur []rune
		flush := func() {
			if len(cur) > 0 {
				toks = append(toks, wordTok{strings.ToLower(string(cur)), ln})
				cur = nil
			}
		}
		for _, r := range lines[ln] {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				cur = append(cur, r)
			} else {
				flush()
			}
		}
		flush()
	}
	return toks
}

// alignSegment aligns a prose segment's rendered words to its
// source words monotonically and records, per rendered line,
// the source range its matched words span. Greedy with
// confirmation: a candidate match is scored by how many of the
// following rendered words also match shortly after it in the
// source, so generated words (image labels, bullets' text)
// do not steal a later source word and drag the pointer past
// real content.
func alignSegment(out []srcRange, plainLines []string, seg renderedSegment, substLines []string, toOrig func(int, int) srcRange) {
	ren := tokenizeWords(plainLines, seg.renLo, min(seg.renHi, len(plainLines)-1))
	src := tokenizeWords(substLines, seg.srcLo, seg.srcHi)
	if len(ren) == 0 || len(src) == 0 {
		return
	}
	// Match window (v2.5.1): a rendered word's source origin
	// is almost always within a few dozen source words of
	// the pointer — syntax and link destinations account for
	// the gap. A wide window lets repeated boilerplate (the
	// same table in section after section, wrapped cell
	// continuations repeating words the pointer already
	// passed) match a far identical phrase and drag the
	// pointer, and with it the source map, toward the
	// document's end: view source then landed at the end
	// from anywhere. The window widens only on a sustained
	// unmatched streak, resyncing after a large source skip
	// (an HTML block, a reference-definition list) that
	// rendered to few or no words.
	sIdx := 0
	unmatched := 0
	for ri, rt := range ren {
		window := 48 << min(unmatched/12, 3)
		best, bestScore, bestAdj := -1, -1, -100
		for j := sIdx; j < len(src) && j < sIdx+window; j++ {
			if src[j].word != rt.word {
				continue
			}
			score := confirmScore(ren, ri, src, j)
			// Distance penalty (v2.5.1): repeated prose —
			// the same table headers and boilerplate in
			// section after section — otherwise lets a far
			// identical phrase outscore the true near match
			// (whose confirmation breaks on link syntax)
			// and drags the pointer, and with it the
			// source map, toward the document's end. The
			// true match is almost always within a few
			// dozen words: syntax and destinations.
			adj := score
			switch d := j - sIdx; {
			case d > 120:
				adj -= 3
			case d > 40:
				adj -= 2
			case d > 8:
				adj--
			}
			if adj > bestAdj {
				best, bestScore, bestAdj = j, score, adj
				if score >= 4 && j == sIdx {
					break
				}
			}
		}
		if best < 0 {
			unmatched++
			continue // generated word; no source counterpart
		}
		if bestScore == 0 && best-sIdx > 40 {
			// An unconfirmed far match is likelier a
			// coincidence than the word's origin.
			unmatched++
			continue
		}
		unmatched = 0
		sIdx = best + 1
		r := toOrig(src[best].line, src[best].line)
		cur := out[rt.line]
		if cur.lo < 0 {
			out[rt.line] = r
		} else {
			out[rt.line] = srcRange{min(cur.lo, r.lo), max(cur.hi, r.hi)}
		}
	}
}

// confirmScore counts how many of the rendered words following
// ren[ri] match source words shortly after src[sj], allowing
// small source-side skips (link destinations, syntax).
func confirmScore(ren []wordTok, ri int, src []wordTok, sj int) int {
	score := 0
	s := sj + 1
	for k := 1; k <= 4 && ri+k < len(ren); k++ {
		found := -1
		for j := s; j < len(src) && j < s+8; j++ {
			if src[j].word == ren[ri+k].word {
				found = j
				break
			}
		}
		if found < 0 {
			break
		}
		score++
		s = found + 1
	}
	return score
}

// fillUnmapped assigns generated/unclaimed rendered lines the
// gap between their mapped neighbours, so a selection spanning
// blocks includes the blank source lines between them and a
// table border attaches to its table.
func fillUnmapped(out []srcRange) {
	n := len(out)
	for i := 0; i < n; {
		if out[i].lo >= 0 {
			i++
			continue
		}
		j := i
		for j < n && out[j].lo < 0 {
			j++
		}
		var prev, next srcRange
		hasPrev, hasNext := i > 0, j < n
		if hasPrev {
			prev = out[i-1]
		}
		if hasNext {
			next = out[j]
		}
		var r srcRange
		switch {
		case hasPrev && hasNext:
			r = srcRange{prev.hi + 1, next.lo - 1}
			if r.lo > r.hi {
				// Adjacent source lines (a table's inner
				// border): attach to both neighbours.
				r = srcRange{prev.hi, next.lo}
			}
		case hasPrev:
			r = srcRange{prev.hi, prev.hi}
		case hasNext:
			r = srcRange{next.lo, next.lo}
		default:
			r = srcRange{0, 0}
		}
		for k := i; k < j; k++ {
			out[k] = r
		}
		i = j
	}
}

// fenceRanges returns the inclusive line ranges of fenced code
// blocks in the original source.
func fenceRanges(lines []string) []srcRange {
	var ranges []srcRange
	inFence := false
	var fenceChar byte
	var fenceLen, start int
	for i, ln := range lines {
		if c, n, ok := fenceMarker(ln); ok {
			if !inFence {
				inFence, fenceChar, fenceLen, start = true, c, n, i
				continue
			}
			if c == fenceChar && n >= fenceLen {
				inFence = false
				ranges = append(ranges, srcRange{start, i})
				continue
			}
		}
	}
	if inFence {
		ranges = append(ranges, srcRange{start, len(lines) - 1})
	}
	return ranges
}

// selectionSourceText returns the Markdown source the current
// selection came from and its line count: the union of the
// selected rendered lines' source ranges, expanded to whole
// fences where it touches one.
func (m *pagerModel) selectionSourceText() (string, int) {
	if !m.tsel.active || len(m.srcMap) == 0 || len(m.srcLines) == 0 {
		return "", 0
	}
	start, end := m.tsel.ordered()
	lo, hi := -1, -1
	for ln := start.line; ln <= end.line && ln < len(m.srcMap); ln++ {
		r := m.srcMap[ln]
		if r.lo < 0 {
			continue
		}
		if lo < 0 || r.lo < lo {
			lo = r.lo
		}
		if r.hi > hi {
			hi = r.hi
		}
	}
	if lo < 0 {
		return "", 0
	}
	for _, f := range fenceRanges(m.srcLines) {
		if f.lo <= hi && f.hi >= lo {
			lo = min(lo, f.lo)
			hi = max(hi, f.hi)
		}
	}
	lo = max(lo, 0)
	hi = min(hi, len(m.srcLines)-1)
	if hi < lo {
		return "", 0
	}
	lines := m.srcLines[lo : hi+1]
	// Trailing blank source lines are spacing, not content.
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n"), len(lines)
}

// copySelectionSource copies the selection's Markdown source
// (design B10) by the usual two routes and confirms with the
// line count.
func (m *pagerModel) copySelectionSource() tea.Cmd {
	text, n := m.selectionSourceText()
	if n == 0 {
		return m.copySelection()
	}
	termenv.Copy(text)
	_ = clipboard.WriteAll(text)
	return m.showStatusMessage(pagerStatusMessage{
		fmt.Sprintf("copied %d source lines", n), false})
}
