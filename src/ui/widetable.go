package ui

import (
	"html"
	"regexp"
	"strings"

	runewidth "github.com/mattn/go-runewidth"
)

// Wide tables (v2.4.7, Paulo Dec 14, 2026): a table whose
// headers had to be shortened to fit the text column renders
// wider than the column, up to the full terminal width — or
// only as wide as necessary if it fits before the terminal
// edge — so it does not get crammed. Tables that fit the
// column render exactly as before.
//
// Trigger and width, documented: the trigger is header
// shortening, not body overflow (body cells wrap as they
// always have). A table needs, for its headers alone, the
// sum of the header cells' plain widths plus two padding
// cells per column and one border cell per column boundary
// (the heavy frame). When that need exceeds the width the
// column offers the table — column width less section indent
// and both document margins — the table renders wider,
// extending right only from where an unextended table starts
// (v2.4.8: left edge at the text body's left, section indent
// and document margin included), capped at the terminal's
// right edge. A table wider than the terminal still clips and
// pans as before (design B9). Only top-level tables qualify:
// a table nested in a blockquote or list keeps its block's
// width.

// wideTable is one table qualifying for the wide render: its
// source line range and the table width (frame included) to
// render at.
type wideTable struct {
	lo, hi int
	width  int
}

// findWideTables scans the markdown lines for GFM tables
// whose headers do not fit the column. width is the text
// column width, termWidth the terminal width, docMargin the
// style's document margin; a.lineIndent gives each line's
// section indent and a.codeLn the fenced-code lines, which
// never hold tables.
func findWideTables(lines []string, a *sourceAnalysis, width, termWidth, margin, docMargin int) []wideTable {
	var out []wideTable
	for i := 0; i+1 < len(lines); i++ {
		if a != nil && a.codeLn[i] {
			continue
		}
		header, ok := splitTableRow(lines[i])
		if !ok || len(header) == 0 {
			continue
		}
		delim, ok := splitTableRow(lines[i+1])
		if !ok || len(delim) != len(header) || !isDelimiterRow(delim) {
			continue
		}
		// Body rows: following non-blank lines holding a pipe.
		hi := i + 1
		for hi+1 < len(lines) && strings.TrimSpace(lines[hi+1]) != "" &&
			strings.Contains(lines[hi+1], "|") && !(a != nil && a.codeLn[hi+1]) {
			hi++
		}
		indent := 0
		if a != nil && i < len(a.lineIndent) {
			indent = a.lineIndent[i]
		}
		need := 1 // the frame's right border; each column adds its left
		for _, cell := range header {
			need += runewidth.StringWidth(plainCellText(cell)) + 3
		}
		avail := width - indent - 2*docMargin
		// Left-aligned with the text body (v2.4.8): the
		// frame starts at margin+indent+docMargin, where an
		// unextended table starts, and extends right only,
		// capped at the terminal's right edge.
		target := min(need, termWidth-(margin+indent+docMargin))
		if need > avail && target > avail {
			out = append(out, wideTable{lo: i, hi: hi, width: target})
		}
		i = hi
	}
	return out
}

var delimiterCellRe = regexp.MustCompile(`^:?-+:?$`)

func isDelimiterRow(cells []string) bool {
	for _, c := range cells {
		if !delimiterCellRe.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return len(cells) > 0
}

// splitTableRow splits one table row into its cells. The row
// must be top-level (at most three leading spaces, no
// blockquote marker) and hold at least one unescaped pipe
// outside code spans; escaped pipes and pipes inside code
// spans stay in their cell.
func splitTableRow(line string) ([]string, bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || strings.HasPrefix(trimmed, ">") {
		return nil, false
	}
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "|") {
		return nil, false
	}
	var cells []string
	var cur strings.Builder
	inCode := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteByte('|')
			i++
		case c == '`':
			inCode = !inCode
			cur.WriteByte(c)
		case c == '|' && !inCode:
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	cells = append(cells, cur.String())
	// The outer pipes produce empty first/last cells.
	if len(cells) > 0 && strings.TrimSpace(cells[0]) == "" && strings.HasPrefix(s, "|") {
		cells = cells[1:]
	}
	if len(cells) > 0 && strings.TrimSpace(cells[len(cells)-1]) == "" && strings.HasSuffix(s, "|") {
		cells = cells[:len(cells)-1]
	}
	if len(cells) == 0 {
		return nil, false
	}
	return cells, true
}

var (
	cellImageRe = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	cellLinkRe  = regexp.MustCompile(`\[([^\]]*)\]\((?:[^)]*)\)`)
	cellRefRe   = regexp.MustCompile(`\[([^\]]*)\]\[[^\]]*\]`)
	cellTagRe   = regexp.MustCompile(`<[^>]+>`)
)

// plainCellText is a header cell's rendered plain text, close
// enough for width arithmetic: links and images reduce to
// their text, code ticks and emphasis markers drop, HTML
// tags drop, entities unescape.
func plainCellText(cell string) string {
	s := strings.TrimSpace(cell)
	s = cellImageRe.ReplaceAllString(s, "$1")
	s = cellLinkRe.ReplaceAllString(s, "$1")
	s = cellRefRe.ReplaceAllString(s, "$1")
	s = cellTagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "~~", "")
	s = strings.ReplaceAll(s, "*", "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// expandWideTableSegments splits prose segments around wide
// tables, giving each wide table a segment of its own with
// its render width. The table's left edge stays where an
// unextended table starts (v2.4.8) — the segment carries the
// section indent, the rendered segment its document margin,
// and the column's centring margin prefix applies whole —
// and it extends right only, capped at the terminal's right
// edge by findWideTables.
func expandWideTableSegments(segs []sourceSegment, lines []string, tables []wideTable, width, termWidth, margin, docMargin int) []sourceSegment {
	if len(tables) == 0 {
		return segs
	}
	var out []sourceSegment
	for _, seg := range segs {
		if seg.code {
			out = append(out, seg)
			continue
		}
		lo := seg.lo
		flush := func(hi int) {
			if hi < lo {
				return
			}
			sub := seg
			sub.lo, sub.hi = lo, hi
			sub.text = strings.Join(lines[lo:hi+1], "\n")
			sub.heading = seg.heading && lo == seg.lo
			out = append(out, sub)
		}
		for _, t := range tables {
			if t.lo < seg.lo || t.hi > seg.hi || t.lo < lo {
				continue
			}
			flush(t.lo - 1)
			out = append(out, sourceSegment{
				indent:      seg.indent,
				text:        strings.Join(lines[t.lo:t.hi+1], "\n"),
				lo:          t.lo,
				hi:          t.hi,
				tableWidth:  t.width,
				borderless:  seg.borderless,
				emptyHeader: seg.emptyHeader,
				shift:       seg.indent,
				hasShift:    true,
			})
			lo = t.hi + 1
		}
		flush(seg.hi)
	}
	return out
}

// shiftLines moves every line by n cells: positive indents,
// negative strips up to -n leading spaces (the document
// margin and centring spaces a wide table breaks into),
// skipping over ANSI escapes, which stay.
func shiftLines(s string, n int) string {
	if n == 0 {
		return s
	}
	if n > 0 {
		return indentLines(s, n)
	}
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		strip := -n
		var b strings.Builder
		for j := 0; j < len(ln); {
			if ln[j] == '\x1b' {
				// Copy the escape sequence whole.
				k := j + 1
				for k < len(ln) && !(ln[k] >= '@' && ln[k] <= '~') {
					k++
				}
				if k < len(ln) {
					k++
				}
				b.WriteString(ln[j:k])
				j = k
				continue
			}
			if ln[j] == ' ' && strip > 0 {
				strip--
				j++
				continue
			}
			b.WriteString(ln[j:])
			break
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// expandBorderlessTableSegments splits prose segments
// around layout tables marked by conversion
// (<!--zogg-borderless-table-->, v2.9.10), giving each
// its own borderless segment; the marker line itself is
// dropped. The table range is the contiguous pipe lines
// after the marker (blank lines between allowed).
func expandBorderlessTableSegments(segs []sourceSegment, lines []string) []sourceSegment {
	var out []sourceSegment
	for _, seg := range segs {
		if seg.code {
			out = append(out, seg)
			continue
		}
		lo := seg.lo
		flush := func(hi int) {
			if hi < lo {
				return
			}
			sub := seg
			sub.lo, sub.hi = lo, hi
			sub.text = strings.Join(lines[lo:hi+1], "\n")
			sub.heading = seg.heading && lo == seg.lo
			out = append(out, sub)
		}
		for i := seg.lo; i <= seg.hi && i < len(lines); i++ {
			if !borderlessMarkerRe.MatchString(lines[i]) {
				continue
			}
			j := i + 1
			for j <= seg.hi && j < len(lines) &&
				(strings.TrimSpace(lines[j]) == "" ||
					strings.TrimSpace(anchorMarkerStripRe.ReplaceAllString(
						lines[j], "")) == "") {
				// Blank lines and anchor-marker lines may
				// sit between the borderless marker and
				// its table (a footnote table's anchor,
				// v2.13.4).
				j++
			}
			if j > seg.hi || j >= len(lines) ||
				!strings.Contains(lines[j], "|") {
				continue
			}
			hi := j
			for hi+1 <= seg.hi && hi+1 < len(lines) &&
				strings.TrimSpace(lines[hi+1]) != "" &&
				strings.Contains(lines[hi+1], "|") {
				hi++
			}
			flush(i - 1)
			out = append(out, sourceSegment{
				indent:     seg.indent,
				text:       strings.Join(lines[j:hi+1], "\n"),
				lo:         i,
				hi:         hi,
				borderless: true,
			})
			lo = hi + 1
			i = hi
		}
		flush(seg.hi)
	}
	return out
}

// emptyHeaderTableAt reports whether lines[i] opens a
// GFM table whose header cells are all empty, and the
// table's last line (v2.13.4).
func emptyHeaderTableAt(lines []string, i int) (int, bool) {
	if i+1 >= len(lines) {
		return 0, false
	}
	header, ok := splitTableRow(lines[i])
	if !ok || len(header) == 0 {
		return 0, false
	}
	for _, cell := range header {
		if plainCellText(cell) != "" {
			return 0, false
		}
	}
	delim, ok := splitTableRow(lines[i+1])
	if !ok || len(delim) != len(header) || !isDelimiterRow(delim) {
		return 0, false
	}
	hi := i + 1
	for hi+1 < len(lines) && strings.TrimSpace(lines[hi+1]) != "" &&
		strings.Contains(lines[hi+1], "|") {
		hi++
	}
	return hi, true
}

// expandEmptyHeaderTableSegments splits prose segments
// around tables with an all-empty header row, flagging
// each so the render drops the header row and separator
// (v2.13.4) — converted HTML tables without <th> arrive
// with a generated empty header, and it must not render.
// A borderless segment whose table qualifies is flagged
// in place.
func expandEmptyHeaderTableSegments(segs []sourceSegment, lines []string) []sourceSegment {
	var out []sourceSegment
	for _, seg := range segs {
		if seg.code {
			out = append(out, seg)
			continue
		}
		if seg.borderless {
			if _, ok := emptyHeaderTableAt(strings.Split(seg.text, "\n"), 0); ok {
				seg.emptyHeader = true
			}
			out = append(out, seg)
			continue
		}
		lo := seg.lo
		flush := func(hi int) {
			if hi < lo {
				return
			}
			sub := seg
			sub.lo, sub.hi = lo, hi
			sub.text = strings.Join(lines[lo:hi+1], "\n")
			sub.heading = seg.heading && lo == seg.lo
			out = append(out, sub)
		}
		for i := seg.lo; i <= seg.hi && i < len(lines); i++ {
			hi, ok := emptyHeaderTableAt(lines, i)
			if !ok || hi > seg.hi {
				continue
			}
			flush(i - 1)
			out = append(out, sourceSegment{
				indent:      seg.indent,
				text:        strings.Join(lines[i:hi+1], "\n"),
				lo:          i,
				hi:          hi,
				emptyHeader: true,
			})
			lo = hi + 1
			i = hi
		}
		flush(seg.hi)
	}
	return out
}
